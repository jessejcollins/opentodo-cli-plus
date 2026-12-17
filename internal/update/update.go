// Package update asks GitHub whether a newer otclip has been released, and
// installs it when the user says so. It sends nothing about the user: a GET
// for the project's latest release, and for the release's files.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// LatestURL is GitHub's record of otclip's latest release.
	LatestURL = "https://api.github.com/repos/jessejcollins/opentodo-cli-plus/releases/latest"
	// DownloadURL is where a person gets it.
	DownloadURL = "https://github.com/jessejcollins/opentodo-cli-plus/releases/latest"
)

// Checker looks up the latest release.
type Checker struct {
	URL       string       // LatestURL when empty
	UserAgent string       // sent as is; it names otclip, never the user
	Client    *http.Client // a client with a 5 second timeout when nil
}

// Latest returns the version of the latest release, without its "v".
func (c Checker) Latest(ctx context.Context) (string, error) {
	url := c.URL
	if url == "" {
		url = LatestURL
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("latest release: %s", resp.Status)
	}
	var rel struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return "", fmt.Errorf("latest release: %w", err)
	}
	v := strings.TrimPrefix(strings.TrimSpace(rel.Tag), "v")
	if _, ok := parse(v); !ok {
		return "", fmt.Errorf("latest release: unexpected tag %q", rel.Tag)
	}
	return v, nil
}

// Newer returns the latest release's version when it is newer than current,
// and "" when current is up to date (or ahead, as a build from source can be).
func (c Checker) Newer(ctx context.Context, current string) (string, error) {
	latest, err := c.Latest(ctx)
	if err != nil {
		return "", err
	}
	if IsNewer(latest, current) {
		return latest, nil
	}
	return "", nil
}

// IsNewer reports whether version a is newer than b. Versions are numbers
// separated by dots, with or without a leading "v"; one that isn't is never
// newer, and nothing is newer than it.
func IsNewer(a, b string) bool {
	pa, oka := parse(a)
	pb, okb := parse(b)
	if !oka || !okb {
		return false
	}
	for i := 0; i < max(len(pa), len(pb)); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func parse(v string) ([]int, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "" {
		return nil, false
	}
	var out []int
	for _, part := range strings.Split(v, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || len(part) > 9 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}
