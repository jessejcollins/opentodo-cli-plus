package quickadd

import (
	"cmp"
	"slices"
	"strings"
)

// findProject returns the project that typed, the text after #, names: a name
// such as "Home", or a path such as "Home/Docs". A name is more forgiving than
// a path: of several projects with that name it means the one nearest to the
// top, and the start of a name will do when only one project has it.
func findProject(typed string, projects []Name) (Name, bool) {
	steps := strings.Split(typed, "/")
	for i, step := range steps {
		steps[i] = FoldProject(step)
	}
	if slices.Contains(steps, "") {
		return Name{}, false
	}
	tree := newProjectTree(projects)
	found := matching(projects, func(p Name) bool { return tree.hasPath(p, steps) })
	if len(steps) == 1 {
		if len(found) > 0 {
			return slices.MinFunc(found, tree.compareDepth), true
		}
		found = matching(projects, func(p Name) bool { return strings.HasPrefix(FoldProject(p.Name), steps[0]) })
	}
	if len(found) != 1 {
		return Name{}, false
	}
	return found[0], true
}

func matching(projects []Name, fits func(Name) bool) []Name {
	var out []Name
	for _, p := range projects {
		if fits(p) {
			out = append(out, p)
		}
	}
	return out
}

// projectTree holds the projects by ID, to find the parent of one. It isn't
// always a tree: the projects come from a synced account, where a parent can
// be missing and parents can form a loop.
type projectTree map[string]Name

func newProjectTree(projects []Name) projectTree {
	t := make(projectTree, len(projects))
	for _, p := range projects {
		t[p.ID] = p
	}
	return t
}

// hasPath reports whether p has the last of the folded names in steps, its
// parent the one before, and so on up to the first.
func (t projectTree) hasPath(p Name, steps []string) bool {
	last := len(steps) - 1
	if FoldProject(p.Name) != steps[last] {
		return false
	}
	if last == 0 {
		return true
	}
	parent, ok := t[p.ParentID]
	return ok && t.hasPath(parent, steps[:last])
}

// compareDepth orders projects from the top of the tree down. The ID decides
// between equals, so that the same line always means the same project.
func (t projectTree) compareDepth(a, b Name) int {
	return cmp.Or(cmp.Compare(t.depth(a), t.depth(b)), cmp.Compare(a.ID, b.ID))
}

// depth counts the projects above p. A project whose parents form a loop is
// never at the top, so it counts as deeper than any other.
func (t projectTree) depth(p Name) int {
	for n := range len(t) {
		parent, ok := t[p.ParentID]
		if !ok {
			return n
		}
		p = parent
	}
	return len(t)
}
