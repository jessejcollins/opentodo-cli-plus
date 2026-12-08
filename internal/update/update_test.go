package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.0.6", "0.0.5", true},
		{"v0.0.6", "0.0.5", true},
		{"0.1.0", "0.0.9", true},
		{"1.0.0", "0.9.9", true},
		{"0.0.10", "0.0.9", true}, // numbers, not text
		{"0.1", "0.0.9", true},
		{"0.0.5", "0.0.5", false},
		{"0.0.5", "0.0.5.0", false},
		{"0.0.4", "0.0.5", false}, // a build ahead of the release
		{"", "0.0.5", false},
		{"0.0.6-beta", "0.0.5", false}, // not a plain version: never offered
		{"0.0.6", "dev", false},
		{"latest", "0.0.5", false},
	} {
		if got := IsNewer(c.a, c.b); got != c.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestNewer(t *testing.T) {
	var agent, accept string
	body, status := `{"tag_name":"v0.0.6","name":"v0.0.6"}`, http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent, accept = r.Header.Get("User-Agent"), r.Header.Get("Accept")
		if r.Header.Get("Authorization") != "" || r.URL.RawQuery != "" || r.Method != http.MethodGet {
			t.Errorf("the check sent more than a GET: %s %s %v", r.Method, r.URL, r.Header)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	c := Checker{URL: srv.URL, UserAgent: "otclip/0.0.5"}
	ctx := context.Background()

	if got, err := c.Newer(ctx, "0.0.5"); err != nil || got != "0.0.6" {
		t.Errorf("Newer(0.0.5) = %q, %v", got, err)
	}
	if agent != "otclip/0.0.5" || accept != "application/vnd.github+json" {
		t.Errorf("headers: User-Agent %q, Accept %q", agent, accept)
	}
	for _, current := range []string{"0.0.6", "0.0.7"} {
		if got, err := c.Newer(ctx, current); err != nil || got != "" {
			t.Errorf("Newer(%s) = %q, %v", current, got, err)
		}
	}
	// A reply that isn't a release is an error, never an offer.
	for _, bad := range []string{`{"tag_name":"nightly"}`, `{}`, `not json`} {
		body = bad
		if got, err := c.Newer(ctx, "0.0.5"); err == nil || got != "" {
			t.Errorf("reply %q: %q, %v", bad, got, err)
		}
	}
	body, status = `{"message":"API rate limit exceeded"}`, http.StatusForbidden
	if got, err := c.Newer(ctx, "0.0.5"); err == nil || got != "" {
		t.Errorf("a refused request: %q, %v", got, err)
	}
	srv.Close()
	if got, err := c.Newer(ctx, "0.0.5"); err == nil || got != "" {
		t.Errorf("no server: %q, %v", got, err)
	}
}
