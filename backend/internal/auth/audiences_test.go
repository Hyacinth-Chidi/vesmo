package auth

import (
	"context"
	"reflect"
	"testing"

	"vesmo/internal/secrets"
)

func TestAudiencesMergeWebClientID(t *testing.T) {
	val := func(s string, err error) func(context.Context) (string, error) {
		return func(context.Context) (string, error) { return s, err }
	}
	cases := []struct {
		name        string
		listed, web func(context.Context) (string, error)
		want        []string
	}{
		{"merge and dedupe", val("a, b,,a", nil), val("w", nil), []string{"a", "b", "w"}},
		{"web already listed", val("a,w", nil), val(" w ", nil), []string{"a", "w"}},
		{"listed not set", val("", secrets.ErrNotSet), val("w", nil), []string{"w"}},
		{"both empty", val("", nil), val("", nil), []string{}},
	}
	for _, c := range cases {
		got, err := Audiences(c.listed, c.web)(context.Background())
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got == nil {
			got = []string{}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
