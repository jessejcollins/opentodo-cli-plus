package pushsync

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

func open(t *testing.T, srv *fakeserver.Server, path string) *Device {
	t.Helper()
	c, err := api.New(srv.URL, fakeserver.Token, "test")
	if err != nil {
		t.Fatal(err)
	}
	d, err := Open(c, path, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func fake(t *testing.T) *fakeserver.Server {
	t.Helper()
	srv, err := fakeserver.New(fakeserver.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	return srv
}

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestDeviceIsStableAndPrivate(t *testing.T) {
	srv := fake(t)
	path := Path(t.TempDir(), srv.URL)
	d := open(t, srv, path)
	if !uuidV4.MatchString(d.ID()) {
		t.Fatalf("device id %q is not a UUID v4", d.ID())
	}
	if err := d.Write(context.Background(), "review", "me", map[string]any{"focus_date": "2026-12-02", "focus": "a,b"}); err != nil {
		t.Fatal(err)
	}
	if date, ids := srv.Focus(); date != "2026-12-02" || ids != "a,b" {
		t.Fatalf("stored %q %q", date, ids)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("device file mode %v", info.Mode().Perm())
	}
	again := open(t, srv, path)
	if again.ID() != d.ID() || again.st.Clock != d.st.Clock {
		t.Errorf("reopened as %q clock %d, want %q clock %d", again.ID(), again.st.Clock, d.ID(), d.st.Clock)
	}
	// Each server gets its own file.
	if Path("/c", "https://a.example") == Path("/c", "https://b.example") {
		t.Error("two servers share a device file")
	}
}

func TestClockOnlyMovesForward(t *testing.T) {
	d := &Device{now: func() int64 { return 1000 }}
	a, b := d.next(), d.next()
	if a != 1000 || b != 1001 {
		t.Fatalf("stamps %d %d", a, b)
	}
	d.now = func() int64 { return 500 } // the wall clock jumps back
	if c := d.next(); c != 1002 {
		t.Fatalf("stamp after a jump back = %d", c)
	}
}

func TestFastClockIsCorrectedAndResent(t *testing.T) {
	srv := fake(t)
	srv.ClockAhead = -10 * time.Minute // this computer runs 10 minutes fast
	d := open(t, srv, filepath.Join(t.TempDir(), "d.json"))
	if err := d.Write(context.Background(), "review", "me", map[string]any{"focus_date": "2026-12-02", "focus": "x"}); err != nil {
		t.Fatal(err)
	}
	if _, ids := srv.Focus(); ids != "x" {
		t.Fatalf("focus = %q after the resend", ids)
	}
	if off := time.Duration(d.st.Offset) * time.Millisecond; off > -9*time.Minute || off < -11*time.Minute {
		t.Errorf("offset = %v, want about -10m", off)
	}
}

func TestReservedDeviceIDsAreReplaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.json")
	if err := os.WriteFile(path, []byte(`{"device":"agent:x","clock":5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := Open(nil, path, "https://x.example")
	if err != nil {
		t.Fatal(err)
	}
	if !uuidV4.MatchString(d.ID()) {
		t.Fatalf("kept reserved id %q", d.ID())
	}
}
