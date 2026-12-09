package main

import (
	"context"
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
	"github.com/jessejcollins/opentodo-cli-plus/internal/store"
)

// Wednesday, 2 December 2026.
var testNow = time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local)

// fakeStore is a store connected to a fake server's account.
func fakeStore(t *testing.T, encrypted bool) (*fakeserver.Server, *store.Store) {
	t.Helper()
	opt := fakeserver.Options{Today: testNow}
	if encrypted {
		opt.Passphrase, opt.Iterations = "pw", 1000
	}
	srv, err := fakeserver.New(opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	c, _ := api.New(srv.URL, fakeserver.Token, "test")
	me, err := c.Me(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.New(c, me, srv.Key())
	if err != nil {
		t.Fatal(err)
	}
	return srv, st
}
