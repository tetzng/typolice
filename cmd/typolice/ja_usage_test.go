package main

import (
	"strings"
	"testing"
)

func TestJapaneseUsageCLI(t *testing.T) {
	cfg := projectFile(t, t.TempDir(), "team.json", `{"jaUsage":{"GitHub":["ギットハブ"]}}`)
	args := []string{"--config", cfg, "--prose"}
	const text = "ギットハブを使う。"
	if got, code := executeCLI(t, append(args, "--jsonl", text), ""); code != 0 || got != "" {
		t.Fatalf("disabled: exit %d, got %q", code, got)
	}
	args = append(args, "--check", "ja-usage")
	const hidden = "[review ja-usage] byte 1\nTotal suggestions: 1\n"
	if got, code := executeCLI(t, append(args, "--redact", "--fail-on=review", text), ""); code != 2 || got != hidden {
		t.Fatalf("redact: exit %d, got %q", code, got)
	}
	if got, code := executeCLI(t, append(args, "--jsonl", "<!-- typolice:ignore-next-line ja-usage -- example -->\n"+text), ""); code != 0 || got != "" {
		t.Fatalf("directive: exit %d, got %q", code, got)
	}
}

func TestRejectInvalidJapaneseUsage(t *testing.T) {
	for _, dict := range []string{
		`{"ください":["下さい"]}`, `{"下さい":["ください"]}`, `{"private":["plain"]}`,
		`{"private":["語"],"別":["語"]}`, `{"甲":["乙"],"乙":["甲"]}`, `{"甲":["乙"],"乙":["丙"]}`,
		`{"private":["` + strings.Repeat("語", 43) + `"]}`,
	} {
		cfg := projectFile(t, t.TempDir(), "team.json", `{"jaUsage":`+dict+`}`)
		if got, code := executeCLI(t, []string{"--config", cfg, "--prose", "--check", "ja-usage", "Github"}, ""); code != 1 || got != "" {
			t.Errorf("invalid config %q: exit %d, got %q", dict, code, got)
		}
	}
}
