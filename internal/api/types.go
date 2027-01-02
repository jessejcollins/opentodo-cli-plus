// Package api is a small client for the OpenTodo REST API (/api/v1).
//
// Only the parts this tool needs are modeled. The server only adds fields
// within 1.x, so unknown response fields are ignored.
package api

import (
	"encoding/json"
	"strings"
	"time"
)

// Due is a task's planned do-on date, with an optional wall-clock time and zone.
type Due struct {
	Date string `json:"date"`           // YYYY-MM-DD
	Time string `json:"time,omitempty"` // HH:MM
	TZ   string `json:"tz,omitempty"`   // IANA zone, only with Time
}

// Task is the subset of OpenTodo's task record this client reads.
type Task struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Due         *Due     `json:"due"`
	Deadline    *string  `json:"deadline"`
	Start       *string  `json:"start"`
	Evening     bool     `json:"evening"`
	DayPart     *string  `json:"day_part"`
	Priority    int      `json:"priority"`
	ProjectID   *string  `json:"project_id"`
	SectionID   *string  `json:"section_id"`
	ParentID    *string  `json:"parent_id"`
	Labels      []string `json:"labels"`
	Recurrence  *string  `json:"recurrence"`
	// ReopenSubtasks is set on a repeating task whose completed subtasks the
	// server opens again each time it moves to its next date (OpenTodo 1.21.1).
	ReopenSubtasks bool     `json:"reopen_subtasks"`
	SeriesID       *string  `json:"series_id"`
	OccurrenceDate *string  `json:"occurrence_date"`
	Skipped        bool     `json:"skipped"`
	CompletedAt    *int64   `json:"completed_at"`
	DeletedAt      *int64   `json:"deleted_at"`
	CreatedAt      int64    `json:"created_at"`
	Position       float64  `json:"position"`
	Estimate       *int     `json:"estimate_minutes"`
	Habit          bool     `json:"habit"`
	Energy         *string  `json:"energy"`      // deep, medium, low or minimal
	Sector         *string  `json:"sector"`      // 2026-W45, 2026-11 or 2026-Q4
	BlockedBy      []string `json:"blocked_by"`  // ids of the tasks this one waits for
	AssigneeID     *string  `json:"assignee_id"` // account id of the assignee
	// OriginRaw is where the task came from, as the server sends it: an
	// object, or one ciphertext string on an encrypted account. The store
	// reads it into Origin.
	OriginRaw json.RawMessage `json:"origin"`
	Origin    *Origin         `json:"-"`
}

// Origin is where a task came from: a captured page, an email, an issue.
type Origin struct {
	Kind     string `json:"kind"`     // url, email, issue, import…
	Provider string `json:"provider"` // github, linear, todoist…
}

// Section is a named part of one project.
type Section struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	ProjectID string  `json:"project_id"`
	Position  float64 `json:"position"`
	Deleted   *int64  `json:"deleted_at"`
}

// View is a saved view: a named filter query with the way to show its
// tasks. A dashboard (Kind "dashboard") shows other views side by side and
// has no query of its own.
type View struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Query         string   `json:"query"`
	Kind          string   `json:"kind"`     // list (also when empty) or dashboard
	GroupBy       string   `json:"group_by"` // project, due, deadline, priority, label, none
	SortBy        string   `json:"sort_by"`  // due, priority, position, created, deadline, title…
	SortDir       string   `json:"sort_dir"` // asc or desc
	Pinned        bool     `json:"pinned"`
	Position      float64  `json:"position"`
	ShowCompleted bool     `json:"show_completed"`
	Subtasks      string   `json:"subtasks"` // nested, or "" for a flat list
	ManualOrder   []string `json:"manual_order"`
	Deleted       *int64   `json:"deleted_at"`
}

// IsSeries reports whether the task is a recurring series (it has a rule).
func (t Task) IsSeries() bool { return t.Recurrence != nil && *t.Recurrence != "" }

// IsOccurrenceRecord reports whether the task is a single, detached occurrence
// of a series (for example one that was moved to another day).
func (t Task) IsOccurrenceRecord() bool { return t.SeriesID != nil && *t.SeriesID != "" }

// OccurrenceKey returns the series id and occurrence date that identify this
// task's current occurrence for the occurrence routes, and false when the task
// is not recurring at all.
func (t Task) OccurrenceKey() (seriesID, date string, ok bool) {
	switch {
	case t.IsSeries() && t.Due != nil:
		return t.ID, t.Due.Date, true
	case t.IsOccurrenceRecord():
		d := ""
		if t.OccurrenceDate != nil {
			d = *t.OccurrenceDate
		} else if t.Due != nil {
			d = t.Due.Date
		}
		return *t.SeriesID, d, d != ""
	}
	return "", "", false
}

// Project is a list of tasks.
type Project struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Color    string  `json:"color"`
	Archived bool    `json:"archived"`
	Deleted  *int64  `json:"deleted_at"`
	Position float64 `json:"position"`
	ParentID *string `json:"parent_id"` // the project this is a sub-project of
	FlowMode string  `json:"flow_mode"` // how its tasks go: FlowArea is all that matters here
	// OutOfAnytime keeps its tasks out of Anytime, and those of its
	// sub-projects, which say false themselves (since OpenTodo v1.35).
	OutOfAnytime bool `json:"out_of_anytime"`
	// OwnerID and Role are set on projects shared with you (as the export
	// documents); they are empty for your own.
	OwnerID string `json:"owner_id"`
	Role    string `json:"role"`
}

// FlowArea is the FlowMode of an area: a project that is an ongoing list and
// is never finished.
const FlowArea = "area"

// Label is a tag on tasks.
type Label struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Color    string  `json:"color"`
	Position float64 `json:"position"`
	Deleted  *int64  `json:"deleted_at"`
}

// Note is a page of writing that isn't a task.
type Note struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description string  `json:"description"` // Markdown
	ProjectID   *string `json:"project_id"`
	BodyVersion string  `json:"body_version"`
	CreatedAt   int64   `json:"created_at"`
	Deleted     *int64  `json:"deleted_at"`
}

// Me is the subset of GET /api/v1/me this client reads.
type Me struct {
	User struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"user"`
	Auth struct {
		Method string `json:"method"`
		Scope  string `json:"scope"`
	} `json:"auth"`
	Encryption struct {
		Enabled    bool `json:"enabled"`
		KeyVersion int  `json:"keyVersion"`
	} `json:"encryption"`
	DayParts bool `json:"day_parts"`
	// KeepOpenSubtasks is true when completing a task leaves its open
	// subtasks open (Settings → Tasks → Complete subtasks with parent).
	KeepOpenSubtasks bool `json:"keep_open_subtasks"`
	// ClosedList carries today's focus as stored: the day it was picked on and
	// up to three comma-separated task ids (ids only, never content).
	ClosedList struct {
		Limit     int    `json:"limit"`
		FocusDate string `json:"focus_date"`
		Focus     string `json:"focus"`
	} `json:"closed_list"`
}

// FocusIDs returns the task ids of the focus stored for day (YYYY-MM-DD), in
// order; a focus picked on another day is empty, as in OpenTodo's apps.
func (m *Me) FocusIDs(day string) []string {
	if m == nil || m.ClosedList.FocusDate != day {
		return nil
	}
	var ids []string
	for _, id := range strings.Split(m.ClosedList.Focus, ",") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// Op is one field write in OpenTodo's sync protocol (docs/sync.md).
type Op struct {
	ID       string          `json:"id"`
	Entity   string          `json:"entity"`
	EntityID string          `json:"entityId"`
	Field    string          `json:"field"`
	Value    json.RawMessage `json:"value"`
	TS       int64           `json:"ts"`
	Device   string          `json:"device"`
}

// SyncRequest is the body of POST /api/v1/sync.
type SyncRequest struct {
	Device   string   `json:"device"`
	Cursor   int64    `json:"cursor"`
	Ops      []Op     `json:"ops"`
	Features []string `json:"features,omitempty"`
}

// SyncRejection is an op the server refused, and why.
type SyncRejection struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// SyncResponse is the answer to an exchange.
type SyncResponse struct {
	Applied    int             `json:"applied"`
	Duplicates int             `json:"duplicates"`
	Rejected   []SyncRejection `json:"rejected"`
	ServerTime int64           `json:"serverTime"`

	// What a pull returns (see pushsync.Reader): the changes after the
	// cursor sent, up to the new one. Generation changes when the server is
	// restored from a backup, and cursors then start over.
	Ops        []Op   `json:"ops"`
	Cursor     int64  `json:"cursor"`
	HasMore    bool   `json:"hasMore"`
	Generation string `json:"generation"`
}

// TimeEntry is one stretch of tracked work on a task. EndedAt is nil while it
// runs, and Focus is set when a focus session wrote it.
type TimeEntry struct {
	ID        string `json:"id"`
	TaskID    string `json:"taskId"`
	UserID    string `json:"userId"`
	StartedAt int64  `json:"startedAt"`
	EndedAt   *int64 `json:"endedAt"`
	Focus     *struct {
		Mode string `json:"mode"`
	} `json:"focus"`
}

// QuickAddLabel is a label named in a quick-add line. ID is empty when no
// label of that name exists yet.
type QuickAddLabel struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

// QuickAddReminder is a reminder named in a quick-add line.
type QuickAddReminder struct {
	Kind          string `json:"kind"` // relative or absolute
	OffsetMinutes *int   `json:"offset_minutes,omitempty"`
	Date          string `json:"date,omitempty"`
	Time          string `json:"time,omitempty"`
}

// QuickAddFields is what a quick-add line sets, in POST /tasks form plus the
// extras that need their own requests after the task exists.
type QuickAddFields struct {
	Due          *Due               `json:"due,omitempty"`
	Deadline     *string            `json:"deadline,omitempty"`
	Start        *string            `json:"start,omitempty"`
	Evening      *bool              `json:"evening,omitempty"`
	DayPart      *string            `json:"day_part,omitempty"`
	Energy       *string            `json:"energy,omitempty"`
	ProjectID    *string            `json:"project_id,omitempty"`
	Priority     *int               `json:"priority,omitempty"`
	Estimate     *int               `json:"estimate_minutes,omitempty"`
	Recurrence   *string            `json:"recurrence,omitempty"`
	Sector       *string            `json:"sector,omitempty"`
	Labels       []QuickAddLabel    `json:"labels,omitempty"`
	Reminders    []QuickAddReminder `json:"reminders,omitempty"`
	Links        []string           `json:"links,omitempty"`
	SpentMinutes *int               `json:"spent_minutes,omitempty"`
}

// QuickAddChip is one highlighted span of a parsed quick-add line.
type QuickAddChip struct {
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// QuickAddResult is the answer of POST /api/v1/quick-add/parse.
type QuickAddResult struct {
	Title     string         `json:"title"`
	Fields    QuickAddFields `json:"fields"`
	Chips     []QuickAddChip `json:"chips"`
	Unmatched []string       `json:"unmatched"`
}

// NowMillis returns the current time as Unix milliseconds.
func NowMillis() int64 { return time.Now().UnixMilli() }
