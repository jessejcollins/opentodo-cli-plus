package config

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestSetKeysKeepsTheRestOfTheFile(t *testing.T) {
	t.Setenv(EnvServer, "")
	t.Setenv(EnvToken, "")
	before := `# mine
server = "https://todo.example.com"
token = "ot_x"  # a dummy
`
	p := write(t, before, 0o600)
	step := func(name string, keys []string, want string) {
		t.Helper()
		if err := SetKeys(p, name, keys); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(p)
		if string(data) != want {
			t.Fatalf("%s = %q:\n%s\nwant:\n%s", name, keys, data, want)
		}
	}
	step("edit", nil, before) // it wasn't there
	step("edit", []string{"f5"}, before+"\n[keys]\nedit = \"f5\"\n")
	step("new", []string{"a", `"`, `\`}, before+"\n[keys]\nedit = \"f5\"\nnew = [\"a\", \"\\\"\", \"\\\\\"]\n")
	step("edit", []string{}, before+"\n[keys]\nedit = []\nnew = [\"a\", \"\\\"\", \"\\\\\"]\n")
	// Another setting still goes above the table.
	if err := Set(p, "theme", "nord"); err != nil {
		t.Fatal(err)
	}
	r, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string][]string{"edit": {}, "new": {"a", `"`, `\`}}; !reflect.DeepEqual(r.Keys, want) || r.Theme != "nord" {
		t.Errorf("loaded %q, theme %q", r.Keys, r.Theme)
	}
	if err := SetKeys(p, "edit", nil); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(p); strings.Contains(string(data), "edit") || !strings.Contains(string(data), "# a dummy") {
		t.Errorf("after taking it out:\n%s", data)
	}
	if err := SetKeys(p, "the keys", []string{"a"}); err == nil {
		t.Error("a bad name was accepted")
	}
}

func TestSetKeysInATableWrittenByHand(t *testing.T) {
	p := write(t, `server = "https://todo.example.com"

[ keys ] # my keys
edit = [
  "f5", # one
  "ctrl+e",
]
"delete" = "X"

[other]
edit = "not this one"
`, 0o600)
	if err := SetKeys(p, "edit", []string{"f6"}); err != nil {
		t.Fatal(err)
	}
	if err := SetKeys(p, "quit", []string{"ctrl+q", "["}); err != nil {
		t.Fatal(err)
	}
	want := `server = "https://todo.example.com"

[ keys ] # my keys
edit = "f6"
"delete" = "X"
quit = ["ctrl+q", "["]

[other]
edit = "not this one"
`
	if data, _ := os.ReadFile(p); string(data) != want {
		t.Errorf("got:\n%s", data)
	}
	// What can't be changed safely is left alone.
	if err := SetKeys(p, "delete", []string{"Z"}); err == nil {
		t.Error("a name in quotes was set twice")
	}
	if data, _ := os.ReadFile(p); string(data) != want {
		t.Errorf("a refused change wrote:\n%s", data)
	}
}

func TestKeysMustBeText(t *testing.T) {
	for _, bad := range []string{"edit = 5", "edit = [5]", "edit = true"} {
		if _, err := Read(write(t, "[keys]\n"+bad+"\n", 0o600)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	// `otclip init` writes the file anew, with the keys.
	p := write(t, "[keys]\nedit = \"f5\"\nnew = []\n", 0o600)
	c, err := Read(p)
	if err != nil {
		t.Fatal(err)
	}
	c.Server = "https://todo.example.com"
	if err := Write(p, c); err != nil {
		t.Fatal(err)
	}
	again, err := Read(p)
	if err != nil || !reflect.DeepEqual(again, c) {
		t.Errorf("read back %+v, %v", again, err)
	}
}
