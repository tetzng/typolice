package main

import "testing"

func TestRepeatedWordCLI(t *testing.T) {
	args := []string{"--prose", "--check", "repeated-word", "--redact", "--fail-on", "review", "日 private private"}
	const want = "[review repeated-word] byte 5\nTotal suggestions: 1\n"
	if got, code := executeCLI(t, args, ""); code != 2 || got != want {
		t.Fatalf("exit %d, got %q", code, got)
	}
}
