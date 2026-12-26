package main

import "testing"

func TestJapaneseParticleCLI(t *testing.T) {
	args := []string{"--prose", "--check", "ja-particle", "--stdin"}
	const text = "設定をを変更する"
	const want = "[review ja-particle] byte 7\nTotal suggestions: 1\n"
	if got, code := executeCLI(t, append(args, "--redact", "--fail-on=review"), text); code != 2 || got != want {
		t.Fatalf("redact: exit %d, got %q", code, got)
	}
	if got, code := executeCLI(t, append(args, "--jsonl"), "<!-- typolice:ignore-next-line ja-particle -- example -->\n"+text); code != 0 || got != "" {
		t.Fatalf("suppression: exit %d, got %q", code, got)
	}
}
