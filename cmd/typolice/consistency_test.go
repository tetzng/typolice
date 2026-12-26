package main

import "testing"

func TestConsistencyCLI(t *testing.T) {
	cfg := projectFile(t, t.TempDir(), "local.json", `{"builtins":[]}`)
	args := []string{"--config", cfg, "--prose", "--check", "consistency", "--fail-on", "high"}
	if got, code := executeCLI(t, append(args, "--jsonl", "Open AI Github", "OpenAI"), ""); code != 0 || got != "" {
		t.Fatalf("separate documents: exit %d, got %q", code, got)
	}
	const text = "OpenAI and Open AI"
	const want = "arg[1]:1:1: [review consistency] \"OpenAI\" (consider OpenAI (1) or Open AI (1) for your dictionary)\n" +
		"arg[1]:1:12: [review consistency] \"Open⟨space⟩AI\" (consider OpenAI (1) or Open AI (1) for your dictionary)\nTotal suggestions: 2\n"
	if got, code := executeCLI(t, append(args, "--locations", text), ""); code != 0 || got != want {
		t.Fatalf("locations: exit %d, got %q", code, got)
	}
	const hidden = "[review consistency] byte 1\n[review consistency] byte 12\nTotal suggestions: 2\n"
	if got, code := executeCLI(t, append(args, "--redact", "--fail-on", "review", text), ""); code != 2 || got != hidden {
		t.Fatalf("redaction: exit %d, got %q", code, got)
	}
}

func TestKatakanaCLI(t *testing.T) {
	args := []string{"--prose", "--check", "katakana"}
	if got, code := executeCLI(t, append(args, "--jsonl", "サーバ", "サーバー"), ""); code != 0 || got != "" {
		t.Fatalf("separate documents: exit %d, got %q", code, got)
	}
	const text = "ｸﾗｳﾄﾞとクラウド"
	const hidden = "[review katakana] byte 1\n[review katakana] byte 19\nTotal suggestions: 2\n"
	if got, code := executeCLI(t, append(args, "--redact", "--fail-on", "review", text), ""); code != 2 || got != hidden {
		t.Fatalf("redaction: exit %d, got %q", code, got)
	}
}
