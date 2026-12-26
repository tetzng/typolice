package main

import "testing"

func TestMarksCLI(t *testing.T) {
	const text = "例、次．（GitHub)"
	args := []string{"--prose", "--jsonl"}
	if got, code := executeCLI(t, append(args, text), ""); code != 0 || got != "" {
		t.Fatalf("default: exit %d, got %q", code, got)
	}
	args = append(args, "--check", "ja-punctuation-style", "--check", "brackets", "--redact")
	const want = `{"source":"stdin","start_byte":9,"rule":"ja-punctuation-style","severity":"review"}
{"source":"stdin","start_byte":21,"rule":"brackets","severity":"review"}
`
	if got, code := executeCLI(t, append(args, "--stdin", "--fail-on=review"), text); code != 2 || got != want {
		t.Fatalf("exit %d, got %q", code, got)
	}
	const suppressed = "<!-- typolice:ignore-next-line brackets -- private -->\n（GitHub)\n<!-- typolice:ignore-next-line ja-punctuation-style -- sample -->\n例、次．"
	if got, code := executeCLI(t, append(args, suppressed), ""); code != 0 || got != "" {
		t.Fatalf("suppression: exit %d, got %q", code, got)
	}
}
