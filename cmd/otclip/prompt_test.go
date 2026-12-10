package main

import (
	"bufio"
	"strings"
	"testing"
)

// Answers piped in one after another all reach their question: the token
// after the server's address and the choice isn't lost to another reader.
func TestPipedAnswersReachEachQuestion(t *testing.T) {
	saved := stdin
	defer func() { stdin = saved }()
	stdin = bufio.NewReader(strings.NewReader("todo.example.com\n1\not_secret\n"))
	if got := prompt(stdin, "Server", "", ""); got != "todo.example.com" {
		t.Fatalf("server = %q", got)
	}
	if got := prompt(stdin, "Choose", "1", ""); got != "1" {
		t.Fatalf("choice = %q", got)
	}
	tok, err := readSecret("Token: ")
	if err != nil || tok != "ot_secret" {
		t.Fatalf("token = %q, %v", tok, err)
	}
}
