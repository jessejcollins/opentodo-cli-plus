// Package api is a small client for the OpenTodo REST API (/api/v1).
//
// Only the parts this tool needs are modelled. The server only adds fields
// within 1.x, so unknown response fields are ignored.
package api

import "time"

// Due is a task's planned do-on date, with an optional wall-clock time and zone.
type Due struct {
	Date string `json:"date"`           // YYYY-MM-DD
	Time string `json:"time,omitempty"` // HH:MM
	TZ   string `json:"tz,omitempty"`   // IANA zone, only with Time
}

// Task is the subset of OpenTodo's task record this client reads.
type Task struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Description    string   `json:"description"`
	Due            *Due     `json:"due"`
	Deadline       *string  `json:"deadline"`
	Start          *string  `json:"start"`
	Evening        bool     `json:"evening"`
	DayPart        *string  `json:"day_part"`
	Priority       int      `json:"priority"`
	ProjectID      *string  `json:"project_id"`
	SectionID      *string  `json:"section_id"`
	ParentID       *string  `json:"parent_id"`
	Labels         []string `json:"labels"`
	Recurrence     *string  `json:"recurrence"`
	SeriesID       *string  `json:"series_id"`
	OccurrenceDate *string  `json:"occurrence_date"`
	Skipped        bool     `json:"skipped"`
	CompletedAt    *int64   `json:"completed_at"`
	DeletedAt      *int64   `json:"deleted_at"`
	CreatedAt      int64    `json:"created_at"`
	Position       float64  `json:"position"`
	Estimate       *int     `json:"estimate_minutes"`
	Habit          bool     `json:"habit"`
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
	// OwnerID and Role are set on projects shared with you (as the export
	// documents); they are empty for your own.
	OwnerID string `json:"owner_id"`
	Role    string `json:"role"`
}

// Label is a tag on tasks.
type Label struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Color   string `json:"color"`
	Deleted *int64 `json:"deleted_at"`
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
