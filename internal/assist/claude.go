package assist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/jessejcollins/opentodo-cli-plus/internal/safetext"
)

// Tool is an AI command-line tool installed on this computer.
type Tool interface {
	// Name is what the interface calls it, such as "Claude".
	Name() string
	// Company is who it sends the tasks to, such as "Anthropic".
	Company() string
	// Ready says why the tool can't be used, if it can't.
	Ready() error
	// Models and Efforts are what can be chosen, besides the tool's own
	// default. A model's full name works too.
	Models() []Choice
	Efforts() []Choice
	// Ask sends q and returns the answer: JSON that follows q.Schema.
	Ask(ctx context.Context, q Question) ([]byte, error)
}

// Choice is a model or an effort, with a few words about it.
type Choice struct{ ID, Note string }

// Question is what a tool is asked, and how. An empty Model or Effort is
// the tool's own default.
type Question struct {
	Instructions, Request, Schema string
	Model, Effort                 string
}

// Claude is Claude Code, the claude command, with the account it is signed
// in to.
type Claude struct {
	// command replaces "claude", for tests.
	command string
}

func (c Claude) Name() string    { return "Claude" }
func (c Claude) Company() string { return "Anthropic" }

// Models are Claude Code's names for the newest model of each kind.
func (c Claude) Models() []Choice {
	return []Choice{{"opus", "for harder plans"}, {"sonnet", "faster, and uses less of your plan"},
		{"haiku", "the fastest"}, {"fable", "may need usage credits"}}
}

func (c Claude) Efforts() []Choice {
	return []Choice{{"low", "the quickest answers"}, {"medium", ""}, {"high", ""}, {"xhigh", ""}, {"max", "the most thought, and the longest wait"}}
}

func (c Claude) path() (string, error) {
	name := c.command
	if name == "" {
		name = "claude"
	}
	return exec.LookPath(name)
}

func (c Claude) Ready() error {
	if _, err := c.path(); err != nil {
		return errors.New("Claude Code isn't installed here: get it at claude.com/claude-code")
	}
	return nil
}

// args are claude's. It answers once and gets nothing to work with: no
// tools, no MCP servers, no settings, hooks or CLAUDE.md of the user's, and
// it keeps no session. The tasks go through standard input, because other
// users of the computer can see a command's arguments.
func (c Claude) args(q Question) []string {
	args := []string{
		"--print",
		"--output-format", "json",
		"--json-schema", q.Schema,
		"--system-prompt", q.Instructions,
		"--tools", "",
		"--restricted",
		"--strict-mcp-config",
		"--disable-slash-commands",
		"--no-session-persistence",
	}
	if q.Model != "" {
		args = append(args, "--model", q.Model)
	}
	if q.Effort != "" {
		args = append(args, "--effort", q.Effort)
	}
	return args
}

func (c Claude) Ask(ctx context.Context, q Question) ([]byte, error) {
	path, err := c.path()
	if err != nil {
		return nil, c.Ready()
	}
	// An empty folder: there is no project for it to look at.
	dir, err := os.MkdirTemp("", "otclip-claude-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	cmd := exec.CommandContext(ctx, path, c.args(q)...)
	cmd.Dir = dir
	cmd.Env = withoutOpenTodo(os.Environ())
	cmd.Stdin = strings.NewReader(q.Request)
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return claudeAnswer(stdout.Bytes(), stderr.String(), runErr)
}

// withoutOpenTodo is env without OpenTodo's server and token, which are none
// of the tool's business.
func withoutOpenTodo(env []string) []string {
	var out []string
	for _, v := range env {
		if !strings.HasPrefix(strings.ToUpper(v), "OPENTODO_") {
			out = append(out, v)
		}
	}
	return out
}

// claudeAnswer reads what claude printed: the structured answer, or why
// there is none.
func claudeAnswer(stdout []byte, stderr string, runErr error) ([]byte, error) {
	var res struct {
		IsError    bool            `json:"is_error"`
		Result     string          `json:"result"`
		Structured json.RawMessage `json:"structured_output"`
	}
	err := json.Unmarshal(bytes.TrimSpace(stdout), &res)
	switch {
	case err == nil && !res.IsError && runErr == nil && len(res.Structured) > 0 && string(res.Structured) != "null":
		return res.Structured, nil
	case err == nil && res.Result != "":
		return nil, fmt.Errorf("Claude answered: %s", short(res.Result))
	case strings.Contains(stderr, "unknown option"):
		return nil, fmt.Errorf("this Claude Code is too old for otclip (%s): run `claude update`", short(stderr))
	case strings.TrimSpace(stderr) != "":
		return nil, fmt.Errorf("claude failed: %s", short(stderr))
	case runErr != nil:
		return nil, fmt.Errorf("claude failed: %w", runErr)
	}
	return nil, errors.New("Claude gave no answer otclip can read")
}

// short is s on one line, cut to a length that fits a message.
func short(s string) string {
	s = strings.Join(strings.Fields(safetext.Line(s)), " ")
	if r := []rune(s); len(r) > 200 {
		return string(r[:199]) + "…"
	}
	return s
}
