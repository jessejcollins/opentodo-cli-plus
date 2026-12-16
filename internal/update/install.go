package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ReleaseURL is where a release's files are, by tag (vX.Y.Z).
const ReleaseURL = "https://github.com/jessejcollins/opentodo-cli-plus/releases/download/"

// maxProgram is the most otclip downloads for a program: the release builds
// are around 10 MB.
const maxProgram = 100 << 20

// Installer downloads a release and puts it in place of the running program.
type Installer struct {
	BaseURL   string       // ReleaseURL when empty
	UserAgent string       // sent as is; it names otclip, never the user
	Client    *http.Client // a client with a 2 minute timeout when nil
	GOOS      string       // runtime.GOOS when empty
	GOARCH    string       // runtime.GOARCH when empty
}

// AssetName is the release file for a system, as the release workflow
// names it: otclip-<os>-<arch>, with .exe on Windows.
func AssetName(goos, goarch string) string {
	name := "otclip-" + goos + "-" + goarch
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

// Supported reports whether releases are built for a system.
func Supported(goos, goarch string) bool {
	switch goos {
	case "linux", "darwin", "windows":
		return goarch == "amd64" || goarch == "arm64"
	}
	return false
}

// Executable is the path of the running program, with links followed: the
// file an update replaces.
func Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// Install downloads release version (without its "v") for this system,
// checks it against the release's checksums.txt and replaces the program at
// exe with it. Nothing is replaced unless the download is whole and matches.
func (in Installer) Install(ctx context.Context, version, exe string) error {
	goos, goarch := in.GOOS, in.GOARCH
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	if !Supported(goos, goarch) {
		return fmt.Errorf("there is no ready-made otclip for %s/%s: build it from source", goos, goarch)
	}
	if _, ok := parse(version); !ok {
		return fmt.Errorf("unexpected version %q", version)
	}
	base := in.BaseURL
	if base == "" {
		base = ReleaseURL
	}
	base = strings.TrimSuffix(base, "/") + "/v" + strings.TrimPrefix(version, "v") + "/"
	asset := AssetName(goos, goarch)

	sums, err := in.get(ctx, base+"checksums.txt", 1<<20)
	if err != nil {
		return fmt.Errorf("downloading the checksums: %w", err)
	}
	want, err := checksumFor(sums, asset)
	if err != nil {
		return err
	}
	prog, err := in.get(ctx, base+asset, maxProgram)
	if err != nil {
		return fmt.Errorf("downloading %s: %w", asset, err)
	}
	got := sha256.Sum256(prog)
	if hex.EncodeToString(got[:]) != want {
		return fmt.Errorf("%s doesn't match its checksum: nothing was changed", asset)
	}
	return replace(exe, prog)
}

func (in Installer) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	client := in.Client
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if in.UserAgent != "" {
		req.Header.Set("User-Agent", in.UserAgent)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("the file is larger than expected")
	}
	return b, nil
}

// checksumFor finds a file's SHA-256 in sha256sum's output.
func checksumFor(sums []byte, name string) (string, error) {
	sc := bufio.NewScanner(strings.NewReader(string(sums)))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			sum := strings.ToLower(f[0])
			if b, err := hex.DecodeString(sum); err != nil || len(b) != sha256.Size {
				return "", fmt.Errorf("checksums.txt has a malformed checksum for %s", name)
			}
			return sum, nil
		}
	}
	return "", fmt.Errorf("checksums.txt has no checksum for %s", name)
}

// replace puts prog in place of the program at exe. The new program is
// written next to it first, so a failure leaves the old one as it was. A
// running program can't be overwritten on Windows, but it can be renamed:
// the old one is moved aside to exe.old and removed at the next update.
func replace(exe string, prog []byte) error {
	dir := filepath.Dir(exe)
	mode := os.FileMode(0o755)
	if fi, err := os.Stat(exe); err == nil {
		mode = fi.Mode().Perm() | 0o100
	}
	tmp, err := os.CreateTemp(dir, ".otclip-update-*")
	if err != nil {
		return permissionHint(err, dir)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // gone already when the rename worked
	if _, err := tmp.Write(prog); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil && runtime.GOOS != "windows" {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		old := exe + ".old"
		_ = os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			return permissionHint(err, dir)
		}
		if err := os.Rename(tmpName, exe); err != nil {
			_ = os.Rename(old, exe)
			return permissionHint(err, dir)
		}
		return nil
	}
	if err := os.Rename(tmpName, exe); err != nil {
		return permissionHint(err, dir)
	}
	return nil
}

func permissionHint(err error, dir string) error {
	if errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("can't replace otclip in %s (permission denied): download the update yourself, or run the update with permission to write there", dir)
	}
	return err
}

// CleanUp removes what an update on Windows left behind: the old program,
// moved aside because it was running. It is harmless anywhere else.
func CleanUp(exe string) {
	_ = os.Remove(exe + ".old")
}
