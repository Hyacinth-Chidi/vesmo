package httpapi_test

import (
	"reflect"
	"testing"
)

// Signing in or up answers with the profile too (the same as GET /v1/me), so
// the app needs no second trip before showing the signed-in home.
func TestSignInAnswersWithTheProfile(t *testing.T) {
	e := setup(t)
	reg := e.do(t, "POST", "/v1/auth/register", "", map[string]string{"email": "fast@x.com", "password": "password123", "name": "Ada"})
	me, ok := reg.body["me"].(map[string]any)
	if reg.status != 201 || !ok || me["email"] != "fast@x.com" || me["name"] != "Ada" || me["balance"] != float64(0) || me["email_verified"] != false {
		t.Fatalf("register: %d %v", reg.status, reg.body)
	}
	if reg.body["access_token"] == nil || reg.body["refresh_token"] == nil {
		t.Fatalf("register lost its tokens: %v", reg.body)
	}

	login := e.do(t, "POST", "/v1/auth/login", "", map[string]string{"email": "fast@x.com", "password": "password123"})
	if login.status != 200 {
		t.Fatalf("login: %d %v", login.status, login.body)
	}
	tok, _ := login.body["access_token"].(string)
	got := e.do(t, "GET", "/v1/me", tok, nil)
	if !reflect.DeepEqual(login.body["me"], any(got.body)) {
		t.Fatalf("login's profile %v differs from GET /v1/me %v", login.body["me"], got.body)
	}
}

// A token refresh happens quietly in the background: tokens only.
func TestRefreshAnswersWithTokensOnly(t *testing.T) {
	e := setup(t)
	reg := e.do(t, "POST", "/v1/auth/register", "", map[string]string{"email": "r@x.com", "password": "password123", "name": "A"})
	r := e.do(t, "POST", "/v1/auth/refresh", "", map[string]any{"refresh_token": reg.body["refresh_token"]})
	if r.status != 200 || r.body["access_token"] == nil {
		t.Fatalf("refresh: %d %v", r.status, r.body)
	}
	if _, has := r.body["me"]; has {
		t.Fatalf("refresh should not carry the profile: %v", r.body)
	}
}
