package notify

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/api/fcm/v1"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"

	"vesmo/internal/secrets"
)

const (
	fcmTimeout    = 10 * time.Second
	fcmConcurrent = 8
)

// FCMNotifier sends a push notification to the customer's devices when an
// SMS arrives. Credentials are the admin-managed Firebase service-account key.
// It never logs the code or the SMS text.
type FCMNotifier struct {
	DB    *pgxpool.Pool
	Creds func(context.Context) (string, error)
	Log   *slog.Logger // optional

	// Endpoint and HTTP are for tests: a fake server, no authentication.
	Endpoint string
	HTTP     *http.Client

	once sync.Once
	sem  chan struct{}
	wg   sync.WaitGroup

	mu      sync.Mutex
	svc     *fcm.Service
	project string
	hash    [32]byte
}

var _ Notifier = (*FCMNotifier)(nil)

// CodeReceived sends in the background so the order poller is never held up.
// When too many sends are already in flight the notification is dropped (the
// app shows the code anyway).
func (n *FCMNotifier) CodeReceived(ctx context.Context, userID int64, orderPublicID uuid.UUID, code, text string) error {
	n.once.Do(func() { n.sem = make(chan struct{}, fcmConcurrent) })
	select {
	case n.sem <- struct{}{}:
	default:
		logger(n.Log).WarnContext(ctx, "notify: push dropped (too many in flight)", "user", userID)
		return nil
	}
	n.wg.Add(1)
	go func() {
		defer func() { <-n.sem; n.wg.Done() }()
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), fcmTimeout)
		defer cancel()
		if err := n.Send(sctx, userID, orderPublicID, code, text); err != nil {
			logger(n.Log).WarnContext(sctx, "notify: push failed", "user", userID, "err", err)
		}
	}()
	return nil
}

// Wait blocks until background sends finish (tests, shutdown).
func (n *FCMNotifier) Wait() { n.wg.Wait() }

func (n *FCMNotifier) service(ctx context.Context) (*fcm.Service, string, error) {
	creds, err := n.Creds(ctx)
	if errors.Is(err, secrets.ErrNotSet) || (err == nil && creds == "") {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("notify: firebase credentials: %w", err)
	}
	h := sha256.Sum256([]byte(creds))
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.svc != nil && n.hash == h {
		return n.svc, n.project, nil
	}
	var sa struct {
		ProjectID string `json:"project_id"`
	}
	if err := json.Unmarshal([]byte(creds), &sa); err != nil || sa.ProjectID == "" {
		return nil, "", errors.New("notify: firebase credentials have no project_id")
	}
	var opts []option.ClientOption
	if n.Endpoint != "" {
		opts = []option.ClientOption{option.WithEndpoint(n.Endpoint), option.WithoutAuthentication()}
		if n.HTTP != nil {
			opts = append(opts, option.WithHTTPClient(n.HTTP))
		}
	} else {
		if err := secrets.ValidateServiceAccount(creds); err != nil {
			return nil, "", err
		}
		opts = []option.ClientOption{option.WithAuthCredentialsJSON(option.ServiceAccount, []byte(creds))}
	}
	svc, err := fcm.NewService(context.Background(), opts...)
	if err != nil {
		return nil, "", fmt.Errorf("notify: fcm service: %w", err)
	}
	n.svc, n.project, n.hash = svc, sa.ProjectID, h
	return svc, sa.ProjectID, nil
}

func firstRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// Send pushes to every device of the user, removing tokens Firebase no
// longer recognises. Not configured → nothing sent, no error.
func (n *FCMNotifier) Send(ctx context.Context, userID int64, orderPublicID uuid.UUID, code, text string) error {
	svc, project, err := n.service(ctx)
	if err != nil || svc == nil {
		return err
	}
	rows, err := n.DB.Query(ctx, `SELECT token FROM push_tokens WHERE user_id = $1`, userID)
	if err != nil {
		return fmt.Errorf("notify: push tokens: %w", err)
	}
	var tokens []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return err
		}
		tokens = append(tokens, t)
	}
	rows.Close()
	title, body := "Your code: "+code, "Tap to open your number"
	if code == "" {
		title, body = "SMS received", firstRunes(text, 100)
	}
	var failed int
	for _, tok := range tokens {
		msg := &fcm.Message{
			Token:        tok,
			Notification: &fcm.Notification{Title: title, Body: body},
			Data:         map[string]string{"type": "sms", "order_id": orderPublicID.String()},
			Android: &fcm.AndroidConfig{Priority: "high",
				Notification: &fcm.AndroidNotification{ChannelId: "codes"}},
		}
		_, err := svc.Projects.Messages.Send("projects/"+project, &fcm.SendMessageRequest{Message: msg}).Context(ctx).Do()
		if err == nil {
			continue
		}
		var ge *googleapi.Error
		if errors.As(err, &ge) && (ge.Code == http.StatusNotFound || strings.Contains(ge.Body, "UNREGISTERED")) {
			if _, derr := n.DB.Exec(ctx, `DELETE FROM push_tokens WHERE token = $1`, tok); derr != nil {
				return derr
			}
			continue
		}
		failed++
		logger(n.Log).WarnContext(ctx, "notify: push send failed", "user", userID, "err", err)
	}
	if failed > 0 {
		return fmt.Errorf("notify: %d of %d pushes failed", failed, len(tokens))
	}
	return nil
}
