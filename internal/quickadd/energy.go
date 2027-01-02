package quickadd

import "strings"

// parseEnergy reads "~deep", "~medium", "~low" or "~minimal", or the start of
// one, and returns the whole level: "~m" is medium, as in OpenTodo. It returns
// "" for any other word.
func parseEnergy(word string) string {
	typed, ok := strings.CutPrefix(strings.ToLower(trimPunct(word)), "~")
	if !ok || typed == "" {
		return ""
	}
	for _, level := range []string{"deep", "medium", "low", "minimal"} {
		if strings.HasPrefix(level, typed) {
			return level
		}
	}
	return ""
}
