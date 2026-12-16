package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// release serves a release's files the way GitHub does, under /v<version>/.
func release(t *testing.T, version string, files map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, ok := strings.CutPrefix(r.URL.Path, "/v"+version+"/")
		body, found := files[name]
		if !ok || !found {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// installer is an Installer for this system, so that replace works as it
// will for real, reading from srv.
func installer(srv *httptest.Server) Installer {
	return Installer{BaseURL: srv.URL, Client: srv.Client(), GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}
}

func oldProgram(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "otclip")
	if err := os.WriteFile(exe, []byte("old program"), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

func TestInstallReplacesTheProgram(t *testing.T) {
	if !Supported(runtime.GOOS, runtime.GOARCH) {
		t.Skip("no release for this system")
	}
	asset := AssetName(runtime.GOOS, runtime.GOARCH)
	srv := release(t, "0.2.0", map[string]string{
		"checksums.txt": sum("other") + "  otclip-plan9-386\n" + sum("new program") + "  " + asset + "\n",
		asset:           "new program",
	})
	exe := oldProgram(t)
	if err := installer(srv).Install(context.Background(), "0.2.0", exe); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(exe)
	if err != nil || string(b) != "new program" {
		t.Fatalf("program is %q, %v", b, err)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(exe); fi.Mode().Perm()&0o100 == 0 {
			t.Errorf("not executable: %v", fi.Mode())
		}
	}
	// Nothing is left beside it but, on Windows, the old program.
	entries, _ := os.ReadDir(filepath.Dir(exe))
	for _, e := range entries {
		if e.Name() != "otclip" && e.Name() != "otclip.old" {
			t.Errorf("left behind: %s", e.Name())
		}
	}
	CleanUp(exe)
	if _, err := os.Stat(exe + ".old"); !os.IsNotExist(err) {
		t.Errorf("the old program is still there: %v", err)
	}
}

func TestInstallKeepsTheProgramOnAProblem(t *testing.T) {
	if !Supported(runtime.GOOS, runtime.GOARCH) {
		t.Skip("no release for this system")
	}
	asset := AssetName(runtime.GOOS, runtime.GOARCH)
	for name, files := range map[string]map[string]string{
		"checksum mismatch": {"checksums.txt": sum("new program") + "  " + asset + "\n", asset: "tampered"},
		"not in checksums":  {"checksums.txt": sum("x") + "  otclip-plan9-386\n", asset: "new program"},
		"no checksums":      {asset: "new program"},
		"no program":        {"checksums.txt": sum("new program") + "  " + asset + "\n"},
		"bad checksum":      {"checksums.txt": "zz  " + asset + "\n", asset: "new program"},
	} {
		srv := release(t, "0.2.0", files)
		exe := oldProgram(t)
		if err := installer(srv).Install(context.Background(), "0.2.0", exe); err == nil {
			t.Errorf("%s: no error", name)
		}
		if b, _ := os.ReadFile(exe); string(b) != "old program" {
			t.Errorf("%s: program changed to %q", name, b)
		}
		if entries, _ := os.ReadDir(filepath.Dir(exe)); len(entries) != 1 {
			t.Errorf("%s: %d files left", name, len(entries))
		}
	}
}

func TestInstallRefusesWhatIsNotReleased(t *testing.T) {
	exe := oldProgram(t)
	if err := (Installer{GOOS: "plan9", GOARCH: "386"}).Install(context.Background(), "0.2.0", exe); err == nil ||
		!strings.Contains(err.Error(), "build it from source") {
		t.Errorf("plan9: %v", err)
	}
	if err := (Installer{GOOS: "linux", GOARCH: "amd64"}).Install(context.Background(), "../../evil", exe); err == nil {
		t.Error("a malformed version was accepted")
	}
}

func TestAssetName(t *testing.T) {
	if got := AssetName("windows", "arm64"); got != "otclip-windows-arm64.exe" {
		t.Errorf("windows: %s", got)
	}
	if got := AssetName("darwin", "amd64"); got != "otclip-darwin-amd64" {
		t.Errorf("darwin: %s", got)
	}
}
