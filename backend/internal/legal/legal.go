// Package legal stores the site's terms, privacy and delete-account pages.
// The owner edits them as Markdown in the admin panel; until a page is saved
// the default shipped in defaults/ is served.
package legal

import (
	"context"
	"embed"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed defaults/*.md
var defaults embed.FS

// Docs are the pages, in display order.
var Docs = []string{"terms", "privacy", "delete-account"}

var titles = map[string]string{
	"terms":          "Terms of use",
	"privacy":        "Privacy policy",
	"delete-account": "Delete your account",
}

// DefaultDate is the "last updated" date of the shipped drafts.
var DefaultDate = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

// MaxBody is the largest page body accepted (100 KB).
const MaxBody = 100 * 1024

var (
	ErrUnknown = errors.New("legal: unknown document")
	ErrInvalid = errors.New("legal: invalid document")
)

// Doc is one page.
type Doc struct {
	Doc       string    `json:"doc"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	UpdatedAt time.Time `json:"updated_at"`
	Edited    bool      `json:"edited"`
}

func known(doc string) bool { _, ok := titles[doc]; return ok }

func fallback(doc string) Doc {
	b, _ := defaults.ReadFile("defaults/" + doc + ".md")
	return Doc{Doc: doc, Title: titles[doc], Body: string(b), UpdatedAt: DefaultDate}
}

// Store reads and saves pages.
type Store struct{ DB *pgxpool.Pool }

// Get returns the saved page, or the shipped default.
func (s *Store) Get(ctx context.Context, doc string) (Doc, error) {
	if !known(doc) {
		return Doc{}, ErrUnknown
	}
	d := Doc{Doc: doc, Edited: true}
	err := s.DB.QueryRow(ctx, `SELECT title, body, updated_at FROM legal_docs WHERE doc=$1`, doc).Scan(&d.Title, &d.Body, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return fallback(doc), nil
	}
	d.UpdatedAt = d.UpdatedAt.UTC()
	return d, err
}

// All returns every page in display order.
func (s *Store) All(ctx context.Context) ([]Doc, error) {
	out := make([]Doc, 0, len(Docs))
	for _, doc := range Docs {
		d, err := s.Get(ctx, doc)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// Save stores a page after checking it; adminID is recorded as the editor.
func (s *Store) Save(ctx context.Context, doc, title, body string, adminID int64) (Doc, error) {
	if !known(doc) {
		return Doc{}, ErrUnknown
	}
	title = strings.TrimSpace(title)
	if title == "" || strings.TrimSpace(body) == "" || len(body) > MaxBody {
		return Doc{}, ErrInvalid
	}
	d := Doc{Doc: doc, Title: title, Body: body, Edited: true}
	err := s.DB.QueryRow(ctx, `INSERT INTO legal_docs (doc, title, body, updated_by) VALUES ($1, $2, $3, NULLIF($4, 0))
		ON CONFLICT (doc) DO UPDATE SET title=EXCLUDED.title, body=EXCLUDED.body, updated_at=now(), updated_by=EXCLUDED.updated_by
		RETURNING updated_at`, doc, title, body, adminID).Scan(&d.UpdatedAt)
	d.UpdatedAt = d.UpdatedAt.UTC()
	return d, err
}
