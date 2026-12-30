package quickadd

import (
	"regexp"
	"strings"

	"github.com/jessejcollins/opentodo-cli-plus/internal/agenda"
)

// estimateRe matches the words that are estimates. The plus marks one, so it
// allows short forms; without it, only words that can't mean anything else in
// a title count. +3d and +2w match nothing here: they are dates.
var estimateRe = regexp.MustCompile(`^(?:` + strings.Join([]string{
	`\+\d+(?:m|mins?|minutes)?`, // +30, +30m, +30min
	`\+\d+(?:[.,]\d+)?h`,        // +2h, +1.5h, +1,5h
	`\+\d+h[0-5]?\d(?:m|min)?`,  // +1h30, +1h30m
	`\d+(?:mins?|minutes)`,      // 45min
	`\d+(?:[.,]\d+)?h`,          // 2h, 1.5h, 1,5h
}, "|") + `)$`)

// parseEstimate reads an estimate and returns its minutes. It returns 0 for
// any other word, and for a time that OpenTodo doesn't take as an estimate.
func parseEstimate(word string) int {
	word = strings.ToLower(trimPunct(word))
	if !estimateRe.MatchString(word) {
		return 0
	}
	minutes, ok := agenda.ParseDuration(word)
	if !ok || minutes > agenda.MaxEstimate {
		return 0
	}
	return minutes
}
