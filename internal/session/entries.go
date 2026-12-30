package session

import (
	"context"
	"errors"
	"slices"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/pushsync"
	"github.com/jessejcollins/opentodo-cli-plus/internal/timer"
)

const entryEntity = "time_entry"

// maxNumber is the highest session number that a time entry can have.
const maxNumber = 99

// entryEnd is the end of a time entry that the server hasn't heard of.
type entryEnd struct {
	id     string
	at     int64
	remove bool // the entry should never have been: delete it as well
}

// commit writes next as the session, together with what it means for the time
// entries, in one exchange: work that runs in next is a new stretch, with an
// entry of its own, and the entry that ran before ends. The session stays as
// it was when the server can't be reached or refuses the record. When it only
// refuses an entry, the session goes on and the note says so.
func (s *Session) commit(ctx context.Context, next timer.Session, now int64) (note string, err error) {
	next.Rev, next.Entry = newID(), ""
	starts := next.Working()

	var changes []pushsync.Change
	ended := ""
	if starts || s.st.Entry != "" {
		running, err := s.api.RunningEntry(ctx)
		if err != nil {
			return "", explain(err)
		}
		// The user has one running entry at most. New work ends it, whatever
		// it is; otherwise it only matters if it is this session's.
		if running != nil && (starts || running.ID == s.st.Entry) {
			at := now
			if starts {
				at = next.Run.Since
			}
			ended = running.ID
			changes = append(changes, endOf(running, at))
		}
	}
	if starts {
		next.Entry = newID()
		changes = append(changes, s.newEntry(next.Entry, next, nil))
	}
	changes = append(changes, recordOf(next))

	ops, refused, err := s.send(ctx, changes)
	if err != nil {
		return "", err
	}
	if reason(refused, prefsID) != "" {
		s.unwritten = false // asking again wouldn't help
		s.takeBack(ctx, ops, next.Entry, ended)
		return "", explain(refused)
	}
	s.unwritten, s.earlier = false, nil
	if why := reason(refused, next.Entry); why != "" {
		note = "its time isn't being logged: OpenTodo refused the time entry (" + why + ")"
		next = s.withoutEntry(ctx, ops, next)
	} else if why := reason(refused, ended); why != "" {
		note = "the time before may not be logged correctly (" + why + ")"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st = State{Session: next, Here: true}
	return note, nil
}

// takeBack undoes what an exchange did to the time entries when the server
// refused the record in it: the new entry goes, and the one it ended runs on.
func (s *Session) takeBack(ctx context.Context, ops []api.Op, created, ended string) {
	now := s.Now()
	var changes []pushsync.Change
	if wrote(ops, created) {
		changes = append(changes, removal(created, now))
	}
	if wrote(ops, ended) {
		changes = append(changes, pushsync.Change{Entity: entryEntity, ID: ended, Fields: map[string]any{"ended_at": nil}})
	}
	if len(changes) == 0 {
		return
	}
	if _, _, err := s.send(ctx, changes); err != nil && wrote(ops, created) {
		s.owed = append(s.owed, entryEnd{id: created, at: now, remove: true})
	}
}

// withoutEntry writes the session again without the time entry that the server
// refused, so that the other devices don't look for it.
func (s *Session) withoutEntry(ctx context.Context, ops []api.Op, next timer.Session) timer.Session {
	refusedID := next.Entry
	next.Entry = ""
	again := next
	again.Rev = newID()
	changes := []pushsync.Change{recordOf(again)}
	if wrote(ops, refusedID) { // some of its fields
		changes = slices.Insert(changes, 0, removal(refusedID, s.Now()))
	}
	if _, refused, err := s.send(ctx, changes); err != nil || reason(refused, prefsID) != "" {
		s.unwritten = true
		return next
	}
	return again
}

// leave sees to the time entry of the work under way, which stops at the given
// moment without the user doing anything: deliver tells the server.
func (s *Session) leave(at int64) {
	switch {
	case s.st.Entry != "":
		s.owed = append(s.owed, entryEnd{id: s.st.Entry, at: at})
	case s.unwritten:
		s.unlogged = append(s.unlogged, s.newEntry(newID(), s.st.Session, &at))
	}
	s.unwritten = false
}

// deliver tells the server what followed by itself, now that it answers: the
// ends of time entries, and work that started by itself on this device.
func (s *Session) deliver(ctx context.Context) error {
	if err := s.deliverEnds(ctx); err != nil {
		return err
	}
	if len(s.unlogged) > 0 {
		if _, _, err := s.send(ctx, s.unlogged); err != nil {
			return err
		}
		s.unlogged = nil
	}
	if !s.unwritten {
		return nil
	}
	// The user did nothing: what they see is still this session.
	seen := append(s.earlier, s.st.Rev)
	if _, err := s.commit(ctx, s.st.Session, s.Now()); err != nil {
		return err
	}
	s.earlier = seen
	return nil
}

// deliverEnds ends the time entries that are over, unless another device did.
// One that the server refuses to end is let go.
func (s *Session) deliverEnds(ctx context.Context) error {
	if len(s.owed) == 0 {
		return nil
	}
	running, err := s.api.RunningEntry(ctx)
	if err != nil {
		return explain(err)
	}
	for _, e := range s.owed {
		if running == nil || running.ID != e.id {
			continue
		}
		change := endOf(running, e.at)
		if e.remove {
			change = removal(e.id, e.at)
		}
		if _, _, err := s.send(ctx, []pushsync.Change{change}); err != nil {
			return err
		}
	}
	s.owed = nil
	return nil
}

// send makes changes in one exchange. It returns what was written and what the
// server refused; an error means that nothing was written.
func (s *Session) send(ctx context.Context, changes []pushsync.Change) ([]api.Op, pushsync.RefusedError, error) {
	ops, err := s.dev.WriteAll(ctx, changes)
	s.reader.Apply(ops)
	var refused pushsync.RefusedError
	if err == nil || errors.As(err, &refused) {
		return ops, refused, nil
	}
	if len(ops) > 0 {
		// The server has it all. Only the device's own file couldn't be saved,
		// and the next exchange tries that again.
		return ops, nil, nil
	}
	return nil, nil, explain(err)
}

// newEntry is a new time entry for the stretch of work that runs in work. end
// is nil while it goes on.
func (s *Session) newEntry(id string, work timer.Session, end *int64) pushsync.Change {
	number := 0
	if work.Mode == timer.Pomodoro {
		number = min(work.Number, maxNumber)
	}
	var planned any
	if at, ok := work.EndsAt(); ok {
		planned = at
	}
	return pushsync.Change{Entity: entryEntity, ID: id, Fields: map[string]any{
		"task_id":        work.Task,
		"user_id":        s.user,
		"started_at":     work.Run.Since,
		"ended_at":       end,
		"device_id":      s.dev.ID(),
		"created_at":     s.Now(),
		"deleted_at":     nil,
		"focus_mode":     work.Mode,
		"focus_session":  number,
		"planned_end_at": planned,
	}}
}

// endOf ends a time entry, never before it started.
func endOf(e *api.TimeEntry, at int64) pushsync.Change {
	return pushsync.Change{Entity: entryEntity, ID: e.ID, Fields: map[string]any{"ended_at": max(at, e.StartedAt)}}
}

// removal ends and deletes a time entry that shouldn't be there.
func removal(id string, at int64) pushsync.Change {
	return pushsync.Change{Entity: entryEntity, ID: id, Fields: map[string]any{"ended_at": at, "deleted_at": at}}
}

// recordOf writes the session for the other devices.
func recordOf(next timer.Session) pushsync.Change {
	return pushsync.Change{Entity: prefsEntity, ID: prefsID, Fields: map[string]any{timer.FieldRun: next.Record()}}
}

// reason is why the server refused to write to the entity with the given id,
// or "" when it didn't.
func reason(refused pushsync.RefusedError, id string) string {
	for _, r := range refused {
		if r.ID == id {
			return r.Reason
		}
	}
	return ""
}

// wrote reports whether any of ops is about the entity with the given id.
func wrote(ops []api.Op, id string) bool {
	return slices.ContainsFunc(ops, func(op api.Op) bool { return op.EntityID == id })
}

// newID is a random id. Go's random source never returns an error.
func newID() string {
	id, _ := pushsync.NewID()
	return id
}
