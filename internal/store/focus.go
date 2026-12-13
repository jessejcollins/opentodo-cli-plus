package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// FocusMax is how many tasks today's focus holds, as in OpenTodo.
const FocusMax = 3

// ErrFocusChanged means the focus written was not the one stored afterward:
// another device changed it at the same moment and its change won.
var ErrFocusChanged = errors.New("today's focus was changed on another device at the same time; refresh and try again")

// SetFocus replaces today's focus (day is YYYY-MM-DD) with ids, in order. The
// focus lives on the personal review row, which has no REST route, so it is
// written through sync, as the apps do, and then read back. Task ids are not
// content, so they are never encrypted. The focus it replaces goes in ctx's
// journal, when it has one.
func (s *Store) SetFocus(ctx context.Context, day string, ids []string) error {
	j := api.JournalOf(ctx)
	if j == nil {
		return s.setFocus(ctx, day, ids)
	}
	me, err := s.API.Me(ctx)
	if err != nil {
		return err
	}
	before := me.FocusIDs(day) // another day's focus is as good as none
	if err := s.setFocus(ctx, day, ids); err != nil {
		return err
	}
	j.Add(func(ctx context.Context) error { return s.SetFocus(ctx, day, before) })
	return nil
}

func (s *Store) setFocus(ctx context.Context, day string, ids []string) error {
	if s.Device == nil {
		return errors.New("changing today's focus is not available")
	}
	focus := strings.Join(ids, ",")
	if err := s.Device.Write(ctx, "review", "me", map[string]any{"focus_date": day, "focus": focus}); err != nil {
		var ae *api.Error
		if errors.As(err, &ae) {
			switch ae.Code {
			case "insufficient_scope":
				return errors.New("changing today's focus needs an API token with Full access")
			case "token_restricted":
				return errors.New("a token limited to some workspaces can't change today's focus; use one for the whole account")
			}
		}
		return err
	}
	me, err := s.API.Me(ctx)
	if err != nil {
		return err
	}
	if me.ClosedList.FocusDate != day || me.ClosedList.Focus != focus {
		return ErrFocusChanged
	}
	return nil
}
