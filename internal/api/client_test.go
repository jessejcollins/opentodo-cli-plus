package api

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

// A load sends several requests at once, and the next one uses the same
// connections again: setting one up takes longer than most answers.
func TestConnectionsAreKept(t *testing.T) {
	const atOnce, loads = 6, 5
	var together sync.WaitGroup // every request of a load has a connection
	var opened atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		together.Done()
		together.Wait()
		w.Write([]byte(`{"tasks":[]}`))
	}))
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			opened.Add(1)
		}
	}
	srv.Start()
	defer srv.Close()
	c, err := New(srv.URL, "token", "test")
	if err != nil {
		t.Fatal(err)
	}
	for range loads {
		together.Add(atOnce)
		var wg sync.WaitGroup
		for range atOnce {
			wg.Go(func() {
				if _, err := c.Tasks(context.Background()); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
	}
	// A connection can be handed back a moment too late for the next load.
	if n := opened.Load(); n > 2*atOnce {
		t.Errorf("%d connections for %d loads of %d requests", n, loads, atOnce)
	}
}
