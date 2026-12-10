package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCleanRemovesControlCharacters(t *testing.T) {
	data := `{"tasks":[{"id":"t1","title":"Pay \u001b]52;c;ZXZpbA==\u0007rent","description":"one\r\ntwo",
		"due":{"date":"2026-12-02","time":"09:30\u001b[2J"},"origin":{"kind":"url"}}]}`
	var out struct {
		Tasks []Task `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(data), &out); err != nil {
		t.Fatal(err)
	}
	Clean(&out)
	tk := out.Tasks[0]
	if tk.Title != "Pay ]52;c;ZXZpbA==rent" || tk.Description != "one\ntwo" || tk.Due.Time != "09:30[2J" {
		t.Errorf("not cleaned: %q %q %q", tk.Title, tk.Description, tk.Due.Time)
	}
	if string(tk.OriginRaw) != `{"kind":"url"}` {
		t.Errorf("raw JSON changed: %s", tk.OriginRaw)
	}

	m := map[string]any{"a": "x\x1by", "b": []any{"\x07z"}, "c": 3.0}
	Clean(&m)
	if m["a"] != "xy" || m["b"].([]any)[0] != "z" || m["c"] != 3.0 {
		t.Errorf("map not cleaned: %#v", m)
	}
}

func TestErrorMessagesAreCleaned(t *testing.T) {
	e := &Error{Status: 400, Code: "bad\x1b[2J", Message: "no\x1b]0;title\x07pe"}
	if got := e.Error(); got != "no]0;titlepe (bad[2J, HTTP 400)" {
		t.Errorf("Error() = %q", got)
	}
}

func TestInsecure(t *testing.T) {
	for server, want := range map[string]bool{
		"https://todo.example.com": false,
		"http://todo.example.com":  true,
		"http://192.168.1.20:8080": true,
		"http://localhost:8080":    false,
		"http://127.0.0.1:41234":   false,
		"http://[::1]:8080":        false,
		"todo.example.com":         false, // init adds https://
	} {
		if got := Insecure(server); got != want {
			t.Errorf("Insecure(%q) = %v, want %v", server, got, want)
		}
	}
}

// A redirect from https to http is refused, so the token isn't sent over
// plain http.
func TestRedirectToHTTPIsRefused(t *testing.T) {
	var leaked bool
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = r.Header.Get("Authorization") != ""
	}))
	defer plain.Close()
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+r.URL.Path, http.StatusFound)
	}))
	defer tls.Close()
	c, err := New(tls.URL, "ot_secret", "test")
	if err != nil {
		t.Fatal(err)
	}
	c.http.Transport = tls.Client().Transport
	_, err = c.Me(context.Background())
	if err == nil || !strings.Contains(err.Error(), "isn't https") {
		t.Errorf("err = %v", err)
	}
	if leaked {
		t.Error("the token reached the http server")
	}
}
