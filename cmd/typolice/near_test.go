package main

import "testing"

func TestNearSpellingCLI(t *testing.T) {
	args := []string{"--prose", "--check", "near-spelling", "--explain", "--fail-on", "high", "GtiHub, TypeScipt, and GitHubb."}
	want := "[review near-spelling] \"GtiHub\" -> \"GitHub\" (adjacent letters swapped)\n" +
		"[review near-spelling] \"TypeScipt\" -> \"TypeScript\" (missing letter)\n" +
		"[review near-spelling] \"GitHubb\" -> \"GitHub\" (doubled letter)\n" +
		"Total suggestions: 3\n"
	if got, code := executeCLI(t, args, ""); code != 0 || got != want {
		t.Fatalf("exit %d, got %q", code, got)
	}
}
