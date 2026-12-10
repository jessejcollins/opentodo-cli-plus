// Package safetext makes text from elsewhere safe to show in a terminal.
//
// Task titles, notes and names come from the server, and in a shared project
// from other people. A terminal obeys the control characters in what it
// prints: an escape sequence in a title could rewrite the screen, set the
// window's title, or write to the clipboard (OSC 52). So otclip removes them
// from everything it reads before it is shown or printed.
package safetext

import "strings"

// Text returns s without the characters that steer a terminal: the C0
// controls other than newline and tab, DEL, the C1 controls, and the
// bidirectional overrides and isolates, which can make text read
// differently from what it is. A carriage return becomes a newline (and
// "\r\n" one newline).
func Text(s string) string { return clean(s, false) }

// Line is Text for a single line: newlines and tabs become spaces.
func Line(s string) string { return clean(s, true) }

func clean(s string, line bool) string {
	if !needsCleaning(s, line) {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r':
			if line {
				b.WriteByte(' ')
			} else {
				b.WriteByte('\n')
			}
		case r == '\t':
			if line {
				b.WriteByte(' ')
			} else {
				b.WriteByte('\t')
			}
		case unsafe(r):
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func needsCleaning(s string, line bool) bool {
	for _, r := range s {
		if unsafe(r) || r == '\r' || line && (r == '\n' || r == '\t') {
			return true
		}
	}
	return false
}

// unsafe reports whether r is a control character other than newline, tab
// and carriage return (which clean turns into a newline), or a bidi control.
func unsafe(r rune) bool {
	switch {
	case r == '\n' || r == '\t' || r == '\r':
		return false
	case r < 0x20, r == 0x7f, r >= 0x80 && r <= 0x9f:
		return true
	case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
		return true
	}
	return false
}
