package session

import (
	"errors"
	"slices"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/pushsync"
)

// explain turns a refusal that the user can do something about into an error
// that says what. Other errors stay as they are.
func explain(err error) error {
	var answer *api.Error
	if errors.As(err, &answer) {
		switch answer.Code {
		case "insufficient_scope":
			return errors.New("the focus timer needs an API token with Full access")
		case "token_restricted":
			return errors.New("a token limited to some workspaces can't use the focus timer; use one for the whole account")
		}
	}
	var refused pushsync.RefusedError
	if errors.As(err, &refused) {
		unknown := func(r pushsync.Refusal) bool { return r.Reason == "unknown_field" }
		if slices.ContainsFunc(refused, unknown) {
			return errors.New("the focus timer needs OpenTodo " + MinVersion + " or newer")
		}
	}
	return err
}
