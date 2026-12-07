package agenda

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
)

// SearchKey is the Key of the search results group.
const SearchKey = "search"

// Search returns the open tasks that match query, as one group. A word of the
// query must be in the title, in any order and case. A word that starts with
// @ names a label the task must have (see LabelsMatching), so "@errands"
// lists every open task with that label and "@errands milk" those of them
// with milk in the title; "@" alone is any label.
//
// Titles where every word starts a word come first ("b" ranks "Buy milk"
// above "Email about"); within each, dated tasks by date (overdue ones
// first), then undated ones. Any open task can match, not only those of Today
// and Upcoming. An empty query matches nothing.
func Search(tasks []api.Task, labels map[string]api.Label, today time.Time, query string) Group {
	g := Group{Key: SearchKey, Title: "Search"}
	var words []string
	var wanted []map[string]bool // per @word, the ids it names; nil is any label
	for _, w := range strings.Fields(strings.ToLower(query)) {
		name, isLabel := strings.CutPrefix(w, "@")
		switch {
		case !isLabel:
			words = append(words, w)
		case name == "":
			wanted = append(wanted, nil)
		default:
			ids := map[string]bool{}
			for _, l := range LabelsMatching(labels, name) {
				ids[l.ID] = true
			}
			wanted = append(wanted, ids)
		}
	}
	if len(words) == 0 && len(wanted) == 0 {
		return g
	}
	g.Title = "Tasks matching “" + strings.Join(strings.Fields(query), " ") + "”"
	for _, t := range tasks {
		if isOpen(t) && matches(strings.ToLower(t.Title), words) && hasLabels(t, wanted) {
			g.Tasks = append(g.Tasks, t)
		}
	}
	rank := map[string]int{}
	for _, t := range g.Tasks {
		if !atWordStarts(strings.ToLower(t.Title), words) {
			rank[t.ID] = 1
		}
	}
	slices.SortStableFunc(g.Tasks, func(a, b api.Task) int {
		if r := cmp.Compare(rank[a.ID], rank[b.ID]); r != 0 {
			return r
		}
		da, db := dueDate(a), dueDate(b)
		switch {
		case da == "" && db != "":
			return 1
		case da != "" && db == "":
			return -1
		}
		return cmp.Or(cmp.Compare(da, db), byDayOrder(a, b), cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)))
	})
	return g
}

// FoldName folds a project or label name for matching: case doesn't count,
// and - and _ stand for spaces, so my-label finds “My label”.
func FoldName(s string) string {
	return strings.ToLower(strings.NewReplacer("-", " ", "_", " ").Replace(strings.TrimSpace(s)))
}

// LabelsMatching returns the labels a typed name stands for, by name: the
// label of exactly that name when there is one, otherwise every label whose
// name starts with it, so a search follows the name as it is typed. Names
// are compared as FoldName folds them.
func LabelsMatching(labels map[string]api.Label, name string) []api.Label {
	name = FoldName(name)
	var exact, prefix []api.Label
	for _, l := range labels {
		switch n := FoldName(l.Name); {
		case n == name:
			exact = append(exact, l)
		case strings.HasPrefix(n, name):
			prefix = append(prefix, l)
		}
	}
	out := prefix
	if len(exact) > 0 {
		out = exact
	}
	slices.SortFunc(out, func(a, b api.Label) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// hasLabels reports whether t has a label of each wanted set.
func hasLabels(t api.Task, wanted []map[string]bool) bool {
	for _, ids := range wanted {
		if ids == nil {
			if len(t.Labels) == 0 {
				return false
			}
			continue
		}
		if !slices.ContainsFunc(t.Labels, func(id string) bool { return ids[id] }) {
			return false
		}
	}
	return true
}

func matches(title string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(title, w) {
			return false
		}
	}
	return true
}

// atWordStarts reports whether every word begins a word of title.
func atWordStarts(title string, words []string) bool {
	for _, w := range words {
		found := false
		for i := 0; !found; {
			j := strings.Index(title[i:], w)
			if j < 0 {
				break
			}
			at := i + j
			prev, _ := utf8.DecodeLastRuneInString(title[:at])
			found = at == 0 || !(unicode.IsLetter(prev) || unicode.IsDigit(prev))
			i = at + 1
		}
		if !found {
			return false
		}
	}
	return true
}

func dueDate(t api.Task) string {
	if t.Due == nil {
		return ""
	}
	return t.Due.Date
}
