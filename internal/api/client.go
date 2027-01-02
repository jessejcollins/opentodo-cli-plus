package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/safetext"
)

// Client talks to one OpenTodo server with a bearer token.
type Client struct {
	base      string // e.g. https://todo.example.com/api/v1
	token     string
	http      *http.Client
	userAgent string
}

// New returns a client for the server at serverURL (scheme and host, with or
// without a trailing slash or /api/v1).
func New(serverURL, token, userAgent string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid server URL %q: want something like https://todo.example.com", serverURL)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("invalid server URL %q: scheme must be https or http", serverURL)
	}
	p := strings.TrimSuffix(u.Path, "/")
	p = strings.TrimSuffix(p, "/api/v1")
	u.Path = p + "/api/v1"
	u.RawQuery, u.Fragment = "", ""
	// A load sends six requests at once, and over HTTP/1.1 each takes a
	// connection. Go keeps only two of them open by default, so every load
	// would set up the others again.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 8
	return &Client{
		base:      u.String(),
		token:     token,
		http:      &http.Client{Timeout: 20 * time.Second, CheckRedirect: keepHTTPS, Transport: transport},
		userAgent: userAgent,
	}, nil
}

// keepHTTPS refuses a redirect from https to plain http. Go keeps the
// Authorization header on a redirect to the same host, so following one
// would send the API token unencrypted.
func keepHTTPS(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return fmt.Errorf("the server redirected to %s, which isn't https: refusing to send the API token there", req.URL.Host)
	}
	return nil
}

// Insecure reports whether serverURL is plain http to another computer, so
// that the API token would cross the network unencrypted. http to this
// computer (localhost, 127.0.0.1, ::1) is fine.
func Insecure(serverURL string) bool {
	u, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil || u.Scheme != "http" {
		return false
	}
	switch h := u.Hostname(); {
	case h == "localhost", strings.HasSuffix(h, ".localhost"):
		return false
	default:
		ip := net.ParseIP(h)
		return ip == nil || !ip.IsLoopback()
	}
}

// Error is an error answer from the server.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	// The message is the server's: keep it to one plain line.
	msg, code := safetext.Line(e.Message), safetext.Line(e.Code)
	if _, why, ok := strings.Cut(msg, "invalid recurrence rule: "); ok {
		return "OpenTodo doesn't know this repeat rule: " + why
	}
	switch {
	case msg != "" && code != "":
		return fmt.Sprintf("%s (%s, HTTP %d)", msg, code, e.Status)
	case msg != "":
		return fmt.Sprintf("%s (HTTP %d)", msg, e.Status)
	default:
		return fmt.Sprintf("HTTP %d", e.Status)
	}
}

// IsUnauthorized reports whether err is a 401 from the server.
func IsUnauthorized(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == http.StatusUnauthorized
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	return c.doIf(ctx, method, path, "", body, out)
}

// doIf is do, with an If-Match header when version isn't empty: the server
// then refuses to write over a text that changed since.
func (c *Client) doIf(ctx context.Context, method, path, version string, body, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if version != "" {
		req.Header.Set("If-Match", `"`+version+`"`)
	}
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		e := &Error{Status: resp.StatusCode}
		var env struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &env) == nil {
			e.Code, e.Message = env.Error.Code, env.Error.Message
		}
		if e.Status == http.StatusUnauthorized && e.Message == "" {
			e.Message = "not signed in: check your API token"
		}
		return e
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decoding %s %s: %w", method, path, err)
	}
	Clean(out)
	return nil
}

// KeyRecord returns the account's wrapped encryption key record, or nil when
// the account does not use end-to-end encryption. out receives the "keys" object.
func (c *Client) KeyRecord(ctx context.Context, out any) (bool, error) {
	var env struct {
		Keys json.RawMessage `json:"keys"`
	}
	err := c.do(ctx, http.MethodGet, "/encryption/keys", nil, &env)
	var e *Error
	if errors.As(err, &e) && (e.Code == "encryption_disabled" || e.Status == http.StatusNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if len(env.Keys) == 0 || string(env.Keys) == "null" {
		return false, nil
	}
	return true, json.Unmarshal(env.Keys, out)
}

// Me returns the signed-in account.
func (c *Client) Me(ctx context.Context) (*Me, error) {
	var me Me
	return &me, c.do(ctx, http.MethodGet, "/me", nil, &me)
}

// Sync sends one exchange: the server applies ops and, unless the request says
// push_only, returns the changes after its cursor (docs/sync.md). It needs a
// full-access token.
func (c *Client) Sync(ctx context.Context, req SyncRequest) (*SyncResponse, error) {
	var out SyncResponse
	return &out, c.do(ctx, http.MethodPost, "/sync", req, &out)
}

// RunningEntry is the user's own running time entry, or nil.
func (c *Client) RunningEntry(ctx context.Context) (*TimeEntry, error) {
	var out struct {
		Entry *TimeEntry `json:"entry"`
	}
	return out.Entry, c.do(ctx, http.MethodGet, "/time-entries/running", nil, &out)
}

// TimeEntries lists the newest time entries the user can read, other members'
// in shared projects included.
func (c *Client) TimeEntries(ctx context.Context, limit int) ([]TimeEntry, error) {
	var out struct {
		Entries []TimeEntry `json:"entries"`
	}
	return out.Entries, c.do(ctx, http.MethodGet, fmt.Sprintf("/time-entries?limit=%d", limit), nil, &out)
}

// Tasks lists every task the account can see (open and completed, not deleted).
func (c *Client) Tasks(ctx context.Context) ([]Task, error) {
	var out struct {
		Tasks []Task `json:"tasks"`
	}
	return out.Tasks, c.do(ctx, http.MethodGet, "/tasks", nil, &out)
}

// TasksWithDeleted lists every task the account can see, the ones in the
// Trash included.
func (c *Client) TasksWithDeleted(ctx context.Context) ([]Task, error) {
	var out struct {
		Tasks []Task `json:"tasks"`
	}
	return out.Tasks, c.do(ctx, http.MethodGet, "/tasks?include_deleted=true", nil, &out)
}

// Projects lists the account's projects.
func (c *Client) Projects(ctx context.Context) ([]Project, error) {
	var out struct {
		Projects []Project `json:"projects"`
	}
	return out.Projects, c.do(ctx, http.MethodGet, "/projects", nil, &out)
}

// Views lists the account's saved views.
func (c *Client) Views(ctx context.Context) ([]View, error) {
	var out struct {
		Views []View `json:"views"`
	}
	return out.Views, c.do(ctx, http.MethodGet, "/views", nil, &out)
}

// Sections lists the sections of the account's projects.
func (c *Client) Sections(ctx context.Context) ([]Section, error) {
	var out struct {
		Sections []Section `json:"sections"`
	}
	return out.Sections, c.do(ctx, http.MethodGet, "/sections", nil, &out)
}

// Labels lists the account's labels.
func (c *Client) Labels(ctx context.Context) ([]Label, error) {
	var out struct {
		Labels []Label `json:"labels"`
	}
	return out.Labels, c.do(ctx, http.MethodGet, "/labels", nil, &out)
}

// Notes lists the account's standalone notes.
func (c *Client) Notes(ctx context.Context) ([]Note, error) {
	var out struct {
		Notes []Note `json:"notes"`
	}
	return out.Notes, c.do(ctx, http.MethodGet, "/notes", nil, &out)
}

// CreateNote creates a note from a POST /notes body (title, description).
func (c *Client) CreateNote(ctx context.Context, body map[string]any) (*Note, error) {
	var n Note
	return &n, c.do(ctx, http.MethodPost, "/notes", body, &n)
}

// UpdateNote applies a partial update to a note. With a version, the note's
// BodyVersion as it was read, the write is refused (body_changed) when the
// text changed since.
func (c *Client) UpdateNote(ctx context.Context, id, version string, fields map[string]any) error {
	return c.doIf(ctx, http.MethodPatch, "/notes/"+url.PathEscape(id), version, fields, nil)
}

// CreateLabel creates a label from a POST /labels body (name, color). An
// existing label of the same plaintext name is returned instead.
func (c *Client) CreateLabel(ctx context.Context, body map[string]any) (*Label, error) {
	var l Label
	return &l, c.do(ctx, http.MethodPost, "/labels", body, &l)
}

// UpdateLabel applies a partial update to a label.
func (c *Client) UpdateLabel(ctx context.Context, id string, fields map[string]any) error {
	return c.do(ctx, http.MethodPatch, "/labels/"+url.PathEscape(id), fields, nil)
}

// CreateTask creates a task from a POST /tasks body.
func (c *Client) CreateTask(ctx context.Context, body map[string]any) (*Task, error) {
	var t Task
	return &t, c.do(ctx, http.MethodPost, "/tasks", body, &t)
}

// UpdateTask applies a partial update. A nil value in fields clears that field.
// What puts the old values back goes in ctx's journal, when it has one.
func (c *Client) UpdateTask(ctx context.Context, id string, fields map[string]any) (*Task, error) {
	var t Task
	j := JournalOf(ctx)
	if j == nil {
		return &t, c.do(ctx, http.MethodPatch, "/tasks/"+url.PathEscape(id), fields, &t)
	}
	reverse, err := c.reverseOf(ctx, id, fields)
	if err != nil {
		return &t, err
	}
	if err := c.do(ctx, http.MethodPatch, "/tasks/"+url.PathEscape(id), fields, &t); err != nil {
		return &t, err
	}
	j.Add(reverse)
	return &t, nil
}

// DeleteTask moves a task to the Trash.
func (c *Client) DeleteTask(ctx context.Context, id string) error {
	if err := c.do(ctx, http.MethodDelete, "/tasks/"+url.PathEscape(id), nil, nil); err != nil {
		return err
	}
	JournalOf(ctx).Add(func(ctx context.Context) error {
		_, err := c.UpdateTask(ctx, id, map[string]any{"deleted_at": nil})
		return err
	})
	return nil
}

// CompleteTask completes a task. On a recurring series this records the
// current occurrence as done and moves the series to its next date; the
// returned task is then the series with its new due.
func (c *Client) CompleteTask(ctx context.Context, id string) (*Task, error) {
	return c.UpdateTask(ctx, id, map[string]any{"completed_at": NowMillis()})
}

// SkipOccurrence skips one occurrence of a series. On the series' current
// occurrence the series moves on and the answer is the series itself.
func (c *Client) SkipOccurrence(ctx context.Context, seriesID, date string) (*Task, error) {
	var t Task
	p := "/tasks/" + url.PathEscape(seriesID) + "/occurrences/" + url.PathEscape(date) + "/skip"
	return &t, c.do(ctx, http.MethodPost, p, nil, &t)
}

// Occurrence is one date of a series, as its dates ahead list it.
type Occurrence struct {
	Date string `json:"date"`
	Time string `json:"time,omitempty"`
	// State is "current" for the series' own due date, "projected" for the
	// dates after it, and "open", "done" or "skipped" for a date with an
	// occurrence record.
	State string `json:"state"`
}

// DatesAhead lists the occurrences of series id from from to to
// (YYYY-MM-DD, both included, at most 366 days apart), in date order: what
// OpenTodo draws as its projected occurrences. It holds dates only, nothing
// encrypted. A task that doesn't repeat is refused with not_recurring.
func (c *Client) DatesAhead(ctx context.Context, id, from, to string) ([]Occurrence, error) {
	var out struct {
		Occurrences []Occurrence `json:"occurrences"`
	}
	q := url.Values{"from": {from}, "to": {to}}
	p := "/tasks/" + url.PathEscape(id) + "/occurrences?" + q.Encode()
	return out.Occurrences, c.do(ctx, http.MethodGet, p, nil, &out)
}

// UpdateOccurrence moves or edits one occurrence of a series alone and returns
// the occurrence's record.
func (c *Client) UpdateOccurrence(ctx context.Context, seriesID, date string, fields map[string]any) (*Task, error) {
	var t Task
	p := "/tasks/" + url.PathEscape(seriesID) + "/occurrences/" + url.PathEscape(date)
	return &t, c.do(ctx, http.MethodPatch, p, fields, &t)
}

// CreateReminder adds a reminder to a task.
func (c *Client) CreateReminder(ctx context.Context, body map[string]any) error {
	return c.do(ctx, http.MethodPost, "/reminders", body, nil)
}

// AddLink attaches a URL to a task.
func (c *Client) AddLink(ctx context.Context, taskID, link string) error {
	name := link
	if u, err := url.Parse(link); err == nil && u.Host != "" {
		name = u.Host
	}
	return c.do(ctx, http.MethodPost, "/tasks/"+url.PathEscape(taskID)+"/attachments",
		map[string]any{"url": link, "name": name}, nil)
}

// ParseQuickAdd reads a line with the server's quick-add grammar. It writes nothing.
func (c *Client) ParseQuickAdd(ctx context.Context, line string, now time.Time) (*QuickAddResult, error) {
	var r QuickAddResult
	body := map[string]any{
		"line":  line,
		"today": now.Format(time.DateOnly),
		"now":   now.Format("15:04"),
		"url":   strings.TrimSuffix(c.base, "/api/v1") + "/",
	}
	return &r, c.do(ctx, http.MethodPost, "/quick-add/parse", body, &r)
}
