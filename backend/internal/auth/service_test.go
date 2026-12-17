package auth

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"vesmo/internal/dbtest"
)

type capMailer struct {
	mu   sync.Mutex
	msgs []sent
}
type sent struct{ to, subject, body string }

func (m *capMailer) Send(_ context.Context, to, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.msgs = append(m.msgs, sent{to, subject, body})
	return nil
}

var codeRe = regexp.MustCompile(`\b(\d{6})\b`)

func (m *capMailer) lastCode(t *testing.T) string {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.msgs) == 0 {
		t.Fatal("no mail sent")
	}
	c := codeRe.FindString(m.msgs[len(m.msgs)-1].body)
	if c == "" {
		t.Fatalf("no code in %q", m.msgs[len(m.msgs)-1].body)
	}
	return c
}

type fakeGoogle struct {
	id  GoogleIdentity
	err error
}

func (f *fakeGoogle) Verify(context.Context, string) (GoogleIdentity, error) { return f.id, f.err }

type env struct {
	svc  *Service
	pool *pgxpool.Pool
	mail *capMailer
	g    *fakeGoogle
	now  *time.Time
}

func setup(t *testing.T) *env {
	t.Helper()
	pool := dbtest.New(t)
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	e := &env{pool: pool, mail: &capMailer{}, g: &fakeGoogle{}, now: &now}
	e.svc = &Service{
		DB: pool, Mail: e.mail, Google: e.g,
		JWTSecret:  []byte("test-secret-test-secret-test-secret"),
		Now:        func() time.Time { return *e.now },
		bcryptCost: bcrypt.MinCost,
	}
	return e
}

func userID(t *testing.T, e *env, email string) int64 {
	t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM users WHERE email=$1`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestRegisterLoginRefresh(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tok, err := e.svc.Register(ctx, "a@x.com", "password1", "A", ClientApp)
	if err != nil {
		t.Fatal(err)
	}
	c, err := e.svc.Authenticate(tok.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if c.UserID != userID(t, e, "a@x.com") {
		t.Fatalf("claims = %+v", c)
	}
	if len(e.mail.msgs) != 1 || e.mail.msgs[0].subject != "Your Vesmo code" ||
		!strings.Contains(e.mail.msgs[0].body, "verification code is") {
		t.Fatalf("mail = %+v", e.mail.msgs)
	}
	if _, err := e.svc.Login(ctx, "a@x.com", "wrong-pass", ClientApp); !errors.Is(err, ErrBadCredentials) {
		t.Fatalf("bad pw err = %v", err)
	}
	if _, err := e.svc.Login(ctx, "nobody@x.com", "password1", ClientApp); !errors.Is(err, ErrBadCredentials) {
		t.Fatalf("unknown err = %v", err)
	}
	if _, err := e.svc.Login(ctx, " A@X.com ", "password1", ClientApp); err != nil {
		t.Fatalf("login: %v", err)
	}

	t2, err := e.svc.Refresh(ctx, tok.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if t2.RefreshToken == tok.RefreshToken || t2.RefreshToken == "" {
		t.Fatal("refresh token not rotated")
	}
	// A rotated token used again after the grace window looks like theft:
	// every session ends, the new one included.
	*e.now = e.now.Add(reuseGrace + time.Second)
	if _, err := e.svc.Refresh(ctx, tok.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("reuse err = %v", err)
	}
	if _, err := e.svc.Refresh(ctx, t2.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("new token after reuse err = %v", err)
	}
}

// A renewal whose answer never arrived, or two renewals racing, presents the
// old token again within seconds. That request fails, but the session that
// did rotate keeps working, so one lost answer can't sign out every device.
func TestReuseRightAfterRotationKeepsTheNewSession(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tok, err := e.svc.Register(ctx, "a@x.com", "password1", "", ClientWeb)
	if err != nil {
		t.Fatal(err)
	}
	other, err := e.svc.Login(ctx, "a@x.com", "password1", ClientApp)
	if err != nil {
		t.Fatal(err)
	}
	t2, err := e.svc.Refresh(ctx, tok.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	*e.now = e.now.Add(reuseGrace - time.Second)
	if _, err := e.svc.Refresh(ctx, tok.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("reuse inside the grace window: err = %v, want ErrInvalidToken", err)
	}
	if _, err := e.svc.Refresh(ctx, t2.RefreshToken); err != nil {
		t.Fatalf("the rotated session was ended: %v", err)
	}
	if _, err := e.svc.Refresh(ctx, other.RefreshToken); err != nil {
		t.Fatalf("another device was signed out: %v", err)
	}
}

func TestRegisterDuplicateEmailCaseInsensitive(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.svc.Register(ctx, "A@x.com", "password1", "", ClientApp); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("err = %v", err)
	}
}

func TestRegisterValidation(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.svc.Register(ctx, "a@x.com", "short", "", ClientApp); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("short err = %v", err)
	}
	if _, err := e.svc.Register(ctx, "nope", "password1", "", ClientApp); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("email err = %v", err)
	}
	if _, err := e.svc.Register(ctx, "@x.com", "password1", "", ClientApp); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("email err = %v", err)
	}
}

func TestRegisterRejectsLongPassword(t *testing.T) {
	e := setup(t)
	if _, err := e.svc.Register(context.Background(), "a@x.com", strings.Repeat("a", 73), "", ClientApp); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("err = %v", err)
	}
	if _, err := e.svc.Register(context.Background(), "b@x.com", strings.Repeat("a", 72), "", ClientApp); err != nil {
		t.Fatalf("72 bytes should be ok: %v", err)
	}
}

func verifiedAt(t *testing.T, e *env, id int64) *time.Time {
	t.Helper()
	var v *time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT email_verified_at FROM users WHERE id=$1`, id).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestVerifyEmailCode(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp); err != nil {
		t.Fatal(err)
	}
	id := userID(t, e, "a@x.com")
	code := e.mail.lastCode(t)
	if len(code) != 6 {
		t.Fatalf("code %q", code)
	}
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	if err := e.svc.VerifyEmail(ctx, id, wrong); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("wrong err = %v", err)
	}
	if verifiedAt(t, e, id) != nil {
		t.Fatal("verified on wrong code")
	}
	if err := e.svc.VerifyEmail(ctx, id, code); err != nil {
		t.Fatal(err)
	}
	if verifiedAt(t, e, id) == nil {
		t.Fatal("not verified")
	}
	// code is single-use
	if err := e.svc.VerifyEmail(ctx, id, code); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("reuse err = %v", err)
	}
}

func TestVerifyEmailTooManyAttempts(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp)
	id := userID(t, e, "a@x.com")
	code := e.mail.lastCode(t)
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	var err error
	for i := 0; i < 5; i++ {
		err = e.svc.VerifyEmail(ctx, id, wrong)
	}
	if !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("5th err = %v", err)
	}
	// code is dead even when correct
	if err := e.svc.VerifyEmail(ctx, id, code); err == nil {
		t.Fatal("dead code accepted")
	}
	if verifiedAt(t, e, id) != nil {
		t.Fatal("verified with dead code")
	}
}

func TestVerifyEmailExpiredCode(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp)
	id := userID(t, e, "a@x.com")
	code := e.mail.lastCode(t)
	*e.now = e.now.Add(16 * time.Minute)
	if err := e.svc.VerifyEmail(ctx, id, code); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("err = %v", err)
	}
}

func TestNewCodeInvalidatesOld(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp)
	id := userID(t, e, "a@x.com")
	old := e.mail.lastCode(t)
	var fresh string
	for fresh == "" || fresh == old {
		if err := e.svc.SendVerifyCode(ctx, id); err != nil {
			t.Fatal(err)
		}
		fresh = e.mail.lastCode(t)
		if fresh == old {
			// vanishingly rare collision; keep trying within rate limit
			continue
		}
	}
	if err := e.svc.VerifyEmail(ctx, id, old); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("old code err = %v", err)
	}
	if err := e.svc.VerifyEmail(ctx, id, fresh); err != nil {
		t.Fatal(err)
	}
}

func TestCodeRateLimit(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp) // code #1
	id := userID(t, e, "a@x.com")
	for i := 0; i < 4; i++ {
		if err := e.svc.SendVerifyCode(ctx, id); err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
	}
	if err := e.svc.SendVerifyCode(ctx, id); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("6th err = %v", err)
	}
	*e.now = e.now.Add(61 * time.Minute)
	if err := e.svc.SendVerifyCode(ctx, id); err != nil {
		t.Fatalf("after window: %v", err)
	}
}

func TestResetPasswordRevokesSessions(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tok, _ := e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp)
	id := userID(t, e, "a@x.com")
	if err := e.svc.ForgotPassword(ctx, "A@x.com"); err != nil {
		t.Fatal(err)
	}
	if len(e.mail.msgs) != 2 || !strings.Contains(e.mail.msgs[1].body, "password reset code") {
		t.Fatalf("mail = %+v", e.mail.msgs)
	}
	code := e.mail.lastCode(t)
	if err := e.svc.ResetPassword(ctx, "a@x.com", "999999x", "newpassword"); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("bad code err = %v", err)
	}
	if err := e.svc.ResetPassword(ctx, "a@x.com", code, "short"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("weak err = %v", err)
	}
	if err := e.svc.ResetPassword(ctx, "a@x.com", code, "newpassword"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Refresh(ctx, tok.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("refresh after reset err = %v", err)
	}
	if _, err := e.svc.Login(ctx, "a@x.com", "password1", ClientApp); !errors.Is(err, ErrBadCredentials) {
		t.Fatalf("old pw err = %v", err)
	}
	if _, err := e.svc.Login(ctx, "a@x.com", "newpassword", ClientApp); err != nil {
		t.Fatal(err)
	}
	if verifiedAt(t, e, id) == nil {
		t.Fatal("reset should verify email")
	}
}

func TestForgotPasswordUnknownEmailNoError(t *testing.T) {
	e := setup(t)
	if err := e.svc.ForgotPassword(context.Background(), "ghost@x.com"); err != nil {
		t.Fatal(err)
	}
	if len(e.mail.msgs) != 0 {
		t.Fatal("mail sent to unknown address")
	}
	if err := e.svc.ResetPassword(context.Background(), "ghost@x.com", "123456", "newpassword"); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("err = %v", err)
	}
}

func TestGoogleLinksVerifiedEmail(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.svc.Register(ctx, "a@x.com", "password1", "A", ClientApp)
	id := userID(t, e, "a@x.com")
	e.g.id = GoogleIdentity{Sub: "g-1", Email: "A@x.com", Name: "A G", EmailVerified: true}
	tok, err := e.svc.GoogleSignIn(ctx, "idtok", ClientApp)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := e.svc.Authenticate(tok.AccessToken)
	if c.UserID != id {
		t.Fatalf("linked to %d want %d", c.UserID, id)
	}
	var sub string
	e.pool.QueryRow(ctx, `SELECT google_sub FROM users WHERE id=$1`, id).Scan(&sub)
	if sub != "g-1" || verifiedAt(t, e, id) == nil {
		t.Fatalf("sub=%q verified=%v", sub, verifiedAt(t, e, id))
	}
	// second time logs in via google_sub
	if _, err := e.svc.GoogleSignIn(ctx, "idtok", ClientApp); err != nil {
		t.Fatal(err)
	}
}

func TestGoogleUnverifiedEmailDoesNotLink(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.svc.Register(ctx, "a@x.com", "password1", "A", ClientApp)
	e.g.id = GoogleIdentity{Sub: "g-1", Email: "a@x.com", EmailVerified: false}
	if _, err := e.svc.GoogleSignIn(ctx, "idtok", ClientApp); !errors.Is(err, ErrBadCredentials) {
		t.Fatalf("err = %v", err)
	}
}

func TestGoogleCreatesVerifiedUserAndCannotPasswordLogin(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.g.id = GoogleIdentity{Sub: "g-2", Email: "New@x.com", Name: "New", EmailVerified: true}
	if _, err := e.svc.GoogleSignIn(ctx, "idtok", ClientApp); err != nil {
		t.Fatal(err)
	}
	id := userID(t, e, "new@x.com")
	if verifiedAt(t, e, id) == nil {
		t.Fatal("not verified")
	}
	if _, err := e.svc.Login(ctx, "new@x.com", "anything1", ClientApp); !errors.Is(err, ErrBadCredentials) {
		t.Fatalf("err = %v", err)
	}
	if _, err := e.svc.Register(ctx, "new@x.com", "password1", "", ClientApp); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("register err = %v", err)
	}
	e.g.err = errors.New("bad token")
	if _, err := e.svc.GoogleSignIn(ctx, "x", ClientApp); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("verifier err = %v", err)
	}
}

func TestBlockedUserCannotLogin(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tok, _ := e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp)
	e.g.id = GoogleIdentity{Sub: "g-1", Email: "a@x.com", EmailVerified: true}
	if _, err := e.pool.Exec(ctx, `UPDATE users SET blocked_at=now(), google_sub='g-1' WHERE email='a@x.com'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Login(ctx, "a@x.com", "password1", ClientApp); !errors.Is(err, ErrBlocked) {
		t.Fatalf("login err = %v", err)
	}
	if _, err := e.svc.GoogleSignIn(ctx, "x", ClientApp); !errors.Is(err, ErrBlocked) {
		t.Fatalf("google err = %v", err)
	}
	if _, err := e.svc.Refresh(ctx, tok.RefreshToken); !errors.Is(err, ErrBlocked) {
		t.Fatalf("refresh err = %v", err)
	}
}

func TestLogout(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tok, _ := e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp)
	if err := e.svc.Logout(ctx, tok.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Refresh(ctx, tok.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("err = %v", err)
	}
	if err := e.svc.Logout(ctx, "garbage"); err != nil {
		t.Fatalf("logout unknown: %v", err)
	}
}

func TestRefreshExpired(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tok, _ := e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp)
	*e.now = e.now.Add(61 * 24 * time.Hour) // app sessions last 60 days since last use
	if _, err := e.svc.Refresh(ctx, tok.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("err = %v", err)
	}
}

func TestAppSessionLasts60DaysSinceLastUse(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tok, err := e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp)
	if err != nil {
		t.Fatal(err)
	}
	day := 24 * time.Hour
	*e.now = e.now.Add(59 * day)
	if tok, err = e.svc.Refresh(ctx, tok.RefreshToken); err != nil {
		t.Fatalf("day 59: %v", err)
	}
	*e.now = e.now.Add(59 * day) // 118 days after sign-up, 59 since last use
	if tok, err = e.svc.Refresh(ctx, tok.RefreshToken); err != nil {
		t.Fatalf("59 days after the last refresh: %v", err)
	}
	*e.now = e.now.Add(61 * day)
	if _, err := e.svc.Refresh(ctx, tok.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("61 days idle: err = %v", err)
	}
}

func TestWebSessionLasts30DaysSinceLastUse(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp); err != nil {
		t.Fatal(err)
	}
	tok, err := e.svc.Login(ctx, "a@x.com", "password1", ClientWeb)
	if err != nil {
		t.Fatal(err)
	}
	day := 24 * time.Hour
	*e.now = e.now.Add(29 * day)
	if tok, err = e.svc.Refresh(ctx, tok.RefreshToken); err != nil {
		t.Fatalf("day 29: %v", err)
	}
	*e.now = e.now.Add(31 * day)
	if _, err := e.svc.Refresh(ctx, tok.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("31 days idle: err = %v", err)
	}
}

func TestRotationKeepsClient(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp); err != nil {
		t.Fatal(err)
	}
	tok, err := e.svc.Login(ctx, "a@x.com", "password1", ClientWeb)
	if err != nil {
		t.Fatal(err)
	}
	next, err := e.svc.Refresh(ctx, tok.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if next.Client != ClientWeb || !next.RefreshExpiresAt.Equal(e.now.Add(30*24*time.Hour)) {
		t.Fatalf("client = %q, expires %v", next.Client, next.RefreshExpiresAt)
	}
	var client string
	if err := e.pool.QueryRow(ctx, `SELECT client FROM refresh_tokens WHERE token_hash = $1`,
		hashToken(next.RefreshToken)).Scan(&client); err != nil {
		t.Fatal(err)
	}
	if client != "web" {
		t.Fatalf("stored client = %q", client)
	}
}

func TestConcurrentRefreshOnlyOneWins(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tok, _ := e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	got := make([]Tokens, 2)
	start := make(chan struct{})
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			got[i], errs[i] = e.svc.Refresh(ctx, tok.RefreshToken)
		}()
	}
	close(start)
	wg.Wait()
	ok := 0
	var winner Tokens
	for i, err := range errs {
		if err == nil {
			ok++
			winner = got[i]
		} else if !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("unexpected err %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("successes = %d, errs = %v", ok, errs)
	}
	// The loser must not end the winner's session.
	if _, err := e.svc.Refresh(ctx, winner.RefreshToken); err != nil {
		t.Fatalf("winner's session was ended by the losing refresh: %v", err)
	}
}

func TestAuthenticateRejects(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tok, _ := e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp)
	if _, err := e.svc.Authenticate(tok.AccessToken); err != nil {
		t.Fatal(err)
	}
	// expired
	*e.now = e.now.Add(16 * time.Minute)
	if _, err := e.svc.Authenticate(tok.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired err = %v", err)
	}
	*e.now = e.now.Add(-16 * time.Minute)
	// garbage
	if _, err := e.svc.Authenticate("not.a.jwt"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("garbage err = %v", err)
	}
	// wrong secret
	other := &Service{JWTSecret: []byte("another-secret-another-secret-xx"), Now: e.svc.Now}
	bad, _, _ := other.newAccessToken(1)
	if _, err := e.svc.Authenticate(bad); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("wrong secret err = %v", err)
	}
}

func TestAuthenticateRejectsAlgNone(t *testing.T) {
	e := setup(t)
	claims := jwt.RegisteredClaims{
		Subject:   "1",
		IssuedAt:  jwt.NewNumericDate(*e.now),
		ExpiresAt: jwt.NewNumericDate(e.now.Add(time.Minute)),
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Authenticate(s); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("alg none err = %v", err)
	}
	// HS512 is also rejected
	s, _ = jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString(e.svc.JWTSecret)
	if _, err := e.svc.Authenticate(s); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("HS512 err = %v", err)
	}
}

func TestDailyCodeCap(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.svc.Register(ctx, "a@x.com", "password1", "", ClientApp) // code #1
	id := userID(t, e, "a@x.com")
	for i := 2; i <= 10; i++ {
		*e.now = e.now.Add(61 * time.Minute)
		if err := e.svc.SendVerifyCode(ctx, id); err != nil {
			t.Fatalf("code %d: %v", i, err)
		}
	}
	*e.now = e.now.Add(61 * time.Minute)
	if err := e.svc.SendVerifyCode(ctx, id); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("11th code err = %v, want ErrTooManyAttempts", err)
	}
	sent := len(e.mail.msgs)
	if err := e.svc.ForgotPassword(ctx, "a@x.com"); err != nil || len(e.mail.msgs) != sent {
		t.Fatalf("reset code sent past the daily cap (err %v, mails %d→%d)", err, sent, len(e.mail.msgs))
	}
	*e.now = e.now.Add(24 * time.Hour)
	if err := e.svc.SendVerifyCode(ctx, id); err != nil {
		t.Fatalf("next day: %v", err)
	}
}
