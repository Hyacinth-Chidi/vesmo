package httpapi

import (
	"net/http"
	"time"

	"vesmo/internal/auth"
)

type tokensJSON struct {
	AccessToken     string    `json:"access_token"`
	AccessExpiresAt time.Time `json:"access_expires_at"`
	RefreshToken    string    `json:"refresh_token"`
}

func writeTokens(w http.ResponseWriter, status int, t auth.Tokens) {
	writeJSON(w, status, tokensJSON{t.AccessToken, t.AccessExpiresAt.UTC(), t.RefreshToken})
}

// writeSignedIn answers a sign-in or sign-up: the tokens plus the profile,
// so the app shows the signed-in home without a second trip.
func (a *api) writeSignedIn(w http.ResponseWriter, r *http.Request, status int, t auth.Tokens) {
	me, err := a.loadMe(r.Context(), t.UserID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, status, struct {
		tokensJSON
		Me meJSON `json:"me"`
	}{tokensJSON{t.AccessToken, t.AccessExpiresAt.UTC(), t.RefreshToken}, me})
}

func (a *api) register(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password, Name string }
	if !decode(w, r, &in) {
		return
	}
	t, err := a.Auth.Register(r.Context(), in.Email, in.Password, in.Name, auth.ClientApp)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.writeSignedIn(w, r, http.StatusCreated, t)
}

func (a *api) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password string }
	if !decode(w, r, &in) {
		return
	}
	t, err := a.Auth.Login(r.Context(), in.Email, in.Password, auth.ClientApp)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.writeSignedIn(w, r, http.StatusOK, t)
}

func (a *api) google(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDToken string `json:"id_token"`
	}
	if !decode(w, r, &in) {
		return
	}
	if a.Auth.Google == nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "Google sign-in is not available right now.", nil)
		return
	}
	t, err := a.Auth.GoogleSignIn(r.Context(), in.IDToken, auth.ClientApp)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.writeSignedIn(w, r, http.StatusOK, t)
}

type refreshIn struct {
	RefreshToken string `json:"refresh_token"`
}

func (a *api) refresh(w http.ResponseWriter, r *http.Request) {
	var in refreshIn
	if !decode(w, r, &in) {
		return
	}
	t, err := a.Auth.Refresh(r.Context(), in.RefreshToken)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeTokens(w, http.StatusOK, t)
}

func (a *api) logout(w http.ResponseWriter, r *http.Request) {
	var in refreshIn
	if !decode(w, r, &in) {
		return
	}
	if err := a.Auth.Logout(r.Context(), in.RefreshToken); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email string }
	if !decode(w, r, &in) {
		return
	}
	if err := a.Auth.ForgotPassword(r.Context(), in.Email); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Code, Password string }
	if !decode(w, r, &in) {
		return
	}
	if err := a.Auth.ResetPassword(r.Context(), in.Email, in.Code, in.Password); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) verifyEmail(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code string }
	if !decode(w, r, &in) {
		return
	}
	if err := a.Auth.VerifyEmail(r.Context(), userID(r), in.Code); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) resendVerification(w http.ResponseWriter, r *http.Request) {
	if err := a.Auth.SendVerifyCode(r.Context(), userID(r)); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
