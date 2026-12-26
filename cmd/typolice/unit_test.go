package main

import "testing"

func TestUnitChecksCLI(t *testing.T) {
	args := []string{"--prose", "--check", "unit-space", "--check", "unit-case", "--fail-on", "review", "--redact", "100ms and 5 Mb (megabytes)"}
	const want = "[review unit-space] byte 1\n[review unit-case] byte 11\nTotal suggestions: 2\n"
	if got, code := executeCLI(t, args, ""); code != 2 || got != want {
		t.Fatalf("exit %d, got %q", code, got)
	}
}
