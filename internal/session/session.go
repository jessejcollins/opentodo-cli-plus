// Package session runs the user's focus session, which all their devices
// share, against the OpenTodo server.
//
// The devices share one record of the session, among the user's preferences.
// Each works out from it and the time what follows by itself, such as a run
// that reaches its end, and writes a new record only for what the user does.
// The rules for that are in package timer. The time worked is logged as time
// entries, one for each stretch of work without a pause.
package session

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/pushsync"
	"github.com/jessejcollins/opentodo-cli-plus/internal/timer"
)

// MinVersion is the first OpenTodo version with a focus timer.
const MinVersion = "1.20"

// ErrMoved is returned instead of acting on a session that isn't the one the
// user was looking at.
var ErrMoved = errors.New("the session changed on another device: this is how it is now")

// The entity that holds the record and the settings.
const (
	prefsEntity = "user_prefs"
	prefsID     = "me"
)

// localCountdown is the name of the last countdown's length among what the
// reader keeps on this computer.
const localCountdown = "countdown_minutes"

// State is the session as this device sees it. State.None says that there is
// none.
type State struct {
	timer.Session
	// Here is set when this device was the last to write the session. It is
	// the one that rings then, and that logs work which starts by itself.
	Here bool
}

// Session follows the user's focus session and carries out what they do.
type Session struct {
	api    *api.Client
	dev    *pushsync.Device
	reader *pushsync.Reader
	user   string

	// reading is set while a Pull is under way.
	reading atomic.Bool

	// busy is held for a whole operation, which can take minutes. mu is held
	// only to read or change st and set, for the screen, which asks for them
	// many times a second. They change with both held, so that an operation
	// can read them without mu.
	busy sync.Mutex
	mu   sync.Mutex
	st   State
	set  timer.Settings

	// What the server has yet to hear, under busy: see deliver.
	owed      []entryEnd        // ends of time entries
	unlogged  []pushsync.Change // whole time entries, of work that is over
	unwritten bool              // the work under way, which has no entry

	// earlier are the revs that the session had before this program itself
	// wrote it again: whoever saw one of them saw this session. Under busy.
	earlier []string
}

// Open prepares the session of the user with the given account id. devicePath
// is dev's file. What was read before is there at once.
func Open(c *api.Client, dev *pushsync.Device, devicePath, server, user string) (*Session, error) {
	reader, err := pushsync.OpenReader(c, pushsync.ReaderPath(devicePath), server, prefsEntity, prefsID, timer.Fields())
	if err != nil {
		return nil, err
	}
	s := &Session{api: c, dev: dev, reader: reader, user: user, set: timer.DefaultSettings()}
	if reader.Copied() {
		s.adopt()
	}
	return s, nil
}

// Known reports whether the whole history was read once. Until then what was
// read is old, and there is no session and nothing but the default settings.
func (s *Session) Known() bool { return s.reader.Copied() }

// Reading reports whether the first read of the history has begun, now or the
// last time otclip ran, and isn't done.
func (s *Session) Reading() bool {
	return !s.reader.Copied() && (s.reading.Load() || s.reader.Started())
}

// Progress is how much of the history the first read has done, from 0 to 1, or
// false while that isn't known.
func (s *Session) Progress() (float64, bool) { return s.reader.Progress() }

// State is the session now.
func (s *Session) State() State {
	if !s.Known() {
		return State{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st
}

// Prefs are the user's settings for the timer.
func (s *Session) Prefs() timer.Settings {
	if !s.Known() {
		return timer.DefaultSettings()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	set := s.set
	set.Presets = slices.Clone(set.Presets)
	return set
}

// Now is the time on the server's clock, which the session's moments are on.
func (s *Session) Now() int64 { return s.dev.Now() }

// CountdownMinutes is the length of the last countdown started on this
// computer, or what to offer before the first.
func (s *Session) CountdownMinutes() int {
	n := s.reader.Local(localCountdown)
	if n < timer.CountdownLeast || n > timer.CountdownMost {
		return timer.CountdownDefault
	}
	return n
}

// Sync reads what the other devices did, settles what is over, and pauses work
// whose time entry was stopped elsewhere.
func (s *Session) Sync(ctx context.Context) error {
	s.busy.Lock()
	defer s.busy.Unlock()
	if err := s.refresh(ctx); err != nil {
		return err
	}
	return s.checkEntry(ctx)
}

// Tick settles a run that has reached its end. While none has, it doesn't ask
// the server for anything.
func (s *Session) Tick(ctx context.Context) error {
	if !s.State().Due(s.Now()) {
		return nil
	}
	s.busy.Lock()
	defer s.busy.Unlock()
	if !s.State().Due(s.Now()) {
		return nil // settled while this waited
	}
	return s.refresh(ctx)
}

// SetPrefs writes some of the settings, by their field names.
func (s *Session) SetPrefs(ctx context.Context, fields map[string]any) error {
	s.busy.Lock()
	defer s.busy.Unlock()
	_, refused, err := s.send(ctx, []pushsync.Change{{Entity: prefsEntity, ID: prefsID, Fields: fields}})
	if err != nil {
		return err
	}
	if s.Known() {
		s.adopt()
	}
	if len(refused) > 0 {
		return explain(refused)
	}
	return nil
}

// refresh brings the session up to date before anything else is done with it.
// Without a connection it still settles what is over, and says so with an
// error: what the server has to hear of that waits for the next time.
func (s *Session) refresh(ctx context.Context) error {
	s.reading.Store(true)
	err := s.reader.Pull(ctx)
	s.reading.Store(false)
	if !s.Known() {
		return explain(err)
	}
	if err == nil {
		s.adopt()
	}
	s.settle()
	if err != nil {
		return explain(err)
	}
	return s.deliver(ctx)
}

// adopt takes over what the reader holds: the settings, and the session when
// its rev is a new one. A record that can't be read counts as not written.
func (s *Session) adopt() {
	for _, f := range timer.Fields() {
		s.dev.Seen(s.reader.Value(f).TS)
	}
	set := timer.ParseSettings(func(f string) json.RawMessage { return s.reader.Value(f).JSON })
	st := s.st
	run := s.reader.Value(timer.FieldRun)
	if next, err := parseRun(run.JSON); err == nil && next.Rev != st.Rev {
		if st.Working() && st.Entry != "" && st.Entry != next.Entry {
			s.owed = append(s.owed, entryEnd{id: st.Entry, at: st.ReplacedAt(next, s.Now())})
		}
		st = State{Session: next, Here: run.Device == s.dev.ID()}
		s.unlogged, s.unwritten, s.earlier = nil, false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st, s.set = st, set
}

// parseRun reads the value of timer.FieldRun: a JSON text that holds JSON.
func parseRun(value json.RawMessage) (timer.Session, error) {
	var text string
	if err := json.Unmarshal(value, &text); err != nil {
		return timer.Session{}, err
	}
	return timer.ParseRecord(text)
}

// settle takes the session past every run that is over by now.
func (s *Session) settle() {
	now := s.Now()
	for {
		next, ok := s.st.Advance(now, s.set)
		if !ok {
			return
		}
		end, _ := s.st.EndsAt()
		s.leave(end)
		s.hold(next)
		s.unwritten = s.st.Here && next.Working()
	}
}

// hold makes next the session, without a word to the other devices.
func (s *Session) hold(next timer.Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st.Session = next
}

// checkEntry pauses work whose time entry was stopped on another device.
func (s *Session) checkEntry(ctx context.Context) error {
	if !s.st.Working() || s.st.Entry == "" {
		return nil
	}
	running, err := s.api.RunningEntry(ctx)
	if err != nil {
		return explain(err)
	}
	if running == nil || running.ID != s.st.Entry {
		s.hold(s.st.PauseElsewhere(s.Now()))
	}
	return nil
}
