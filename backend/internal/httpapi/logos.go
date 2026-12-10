package httpapi

import (
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/jackc/pgx/v5"

	"vesmo/internal/logos"
)

// logo serves an app's logo: the owner's upload, else the bundled Simple
// Icons tile, else 404 no_logo (the app then draws a letter tile).
func (a *api) logo(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	var ct string
	var data []byte
	err := a.DB.QueryRow(r.Context(), `SELECT content_type, data FROM service_logos WHERE product=$1`, slug).Scan(&ct, &data)
	if err == nil {
		serveLogo(w, ct, data)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		a.fail(w, r, err)
		return
	}
	var name string
	err = a.DB.QueryRow(r.Context(), `SELECT name FROM services WHERE slug=$1`, slug).Scan(&name)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		a.fail(w, r, err)
		return
	}
	ic := logos.Match(slug, name)
	if err != nil || ic == nil {
		writeError(w, http.StatusNotFound, "no_logo", "No logo for this app.", nil)
		return
	}
	serveLogo(w, "image/svg+xml", logos.Tile(ic))
}

func serveLogo(w http.ResponseWriter, ct string, data []byte) {
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Cache-Control", "public, max-age=3600")
	h.Set("X-Content-Type-Options", "nosniff")
	// An uploaded SVG opened directly in a browser must not run anything.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// logoSource says where an app's logo comes from: "upload", "bundled" or "".
func logoSource(uploaded bool, slug, name string) any {
	switch {
	case uploaded:
		return "upload"
	case logos.Match(slug, name) != nil:
		return "bundled"
	}
	return nil
}

func (a *api) adminPutLogo(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	data, err := io.ReadAll(io.LimitReader(r.Body, logos.MaxUpload+1))
	if err != nil {
		badRequest(w, "Couldn't read the upload.")
		return
	}
	if err := logos.CheckUpload(ct, data); err != nil {
		badRequest(w, err.Error())
		return
	}
	tag, err := a.DB.Exec(r.Context(), `INSERT INTO service_logos (product, content_type, data)
		SELECT slug, $2, $3 FROM services WHERE slug=$1
		ON CONFLICT (product) DO UPDATE SET content_type=EXCLUDED.content_type, data=EXCLUDED.data, updated_at=now()`,
		slug, ct, data)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "not_found", "No such app.", nil)
		return
	}
	a.audit(r, "service.logo.upload", slug, map[string]any{"content_type": ct, "bytes": len(data)})
	writeJSON(w, http.StatusOK, map[string]any{"logo_source": "upload"})
}

func (a *api) adminDeleteLogo(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	tag, err := a.DB.Exec(r.Context(), `DELETE FROM service_logos WHERE product=$1`, slug)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "not_found", "This app has no uploaded logo.", nil)
		return
	}
	a.audit(r, "service.logo.remove", slug, nil)
	var name string
	_ = a.DB.QueryRow(r.Context(), `SELECT name FROM services WHERE slug=$1`, slug).Scan(&name)
	writeJSON(w, http.StatusOK, map[string]any{"logo_source": logoSource(false, slug, name)})
}
