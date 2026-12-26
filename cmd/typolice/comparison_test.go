package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestComparisonCLI(t *testing.T) {
	for _, flag := range []string{"--fold-width", "--nfc", "--check-glyphs"} {
		var out, stderr bytes.Buffer
		if code := run([]string{flag, "private"}, nil, &out, &stderr); code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "--prose") {
			t.Fatalf("%s: exit %d, out %q, err %q", flag, code, out.String(), stderr.String())
		}
	}
	dict := projectFile(t, t.TempDir(), "dict.json", `{"Coffee":["Café"]}`)
	flags := []string{"--prose", "--fold-width", "--nfc", "--dict", dict}
	got, code := executeCLI(t, append(flags, "--jsonl", "--stdin", "--fail-on=high"), "🍎\r\nＧｉｔＨｕｂ Cafe\u0301")
	const want = `{"source":"stdin","start_byte":6,"end_byte":24,"line":2,"column":1,"typo":"ＧｉｔＨｕｂ","preferred":"GitHub","rule":"spelling","severity":"review"}
{"source":"stdin","start_byte":25,"end_byte":31,"line":2,"column":8,"typo":"Café","preferred":"Coffee","rule":"custom","severity":"review"}
`
	if code != 0 || got != want {
		t.Fatalf("exit %d, got %q", code, got)
	}
	got, code = executeCLI(t, append(flags, "--inspect", "Cafe\u0301"), "")
	if code != 0 || got != "prose: --dictionary 1\n[review custom] \"Cafe\u0301\" -> \"Coffee\" (Unicode spelling)\n" {
		t.Fatalf("exit %d, got %q", code, got)
	}
	got, code = executeCLI(t, append(flags, "--redact", "--fail-on=review", "ＧｉｔＨｕｂ Cafe\u0301"), "")
	if code != 2 || strings.Contains(got, "Ｇ") || strings.Contains(got, "Caf") || strings.Contains(got, "Coffee") {
		t.Fatalf("exit %d, got %q", code, got)
	}
}

func TestGlyphCLI(t *testing.T) {
	flags := []string{"--prose", "--check-glyphs"}
	got, code := executeCLI(t, append(flags, "--inspect", "Git\u200bHub"), "")
	if code != 0 || got != "prose: general\n[review glyph] \"Git\\u200bHub\" -> \"GitHub\" (invisible character U+200B at byte 3 of match)\n" {
		t.Fatalf("exit %d, got %q", code, got)
	}
	const text = "👩‍💻 0penAI"
	got, code = executeCLI(t, append(flags, "--fail-on=high", "--redact", text), "")
	if code != 0 || got != "[review glyph] byte 13\nTotal suggestions: 1\n" {
		t.Fatalf("exit %d, got %q", code, got)
	}
	cfg := projectFile(t, t.TempDir(), "config.json", `{"rules":{"glyph":"off"}}`)
	got, code = executeCLI(t, append(flags, "--config", cfg, "--jsonl", text), "")
	if code != 0 || got != "" {
		t.Fatalf("exit %d, got %q", code, got)
	}
}

func TestNormalizeConfig(t *testing.T) {
	dir := t.TempDir()
	projectFile(t, dir, "team.json", `{"Team":["Café"],"Other":["V2"]}`)
	cfg := projectFile(t, dir, "config.json", `{"dictionaries":["team.json"],"normalize":{"Team":["nfc"]},"allow":{"Team":["Café"]}}`)
	flags := []string{"--config", cfg, "--prose", "--inspect"}
	for alias, want := range map[string]string{
		"Cafe\u0301": "prose: project 1\n[review custom] \"Cafe\u0301\" -> \"Team\" (Unicode spelling)\n",
		"Café":       "prose: project 1\n[suppressed custom] \"Café\" (project allow)\n",
		"Ｖ２":         "prose: no whole-alias match\n",
	} {
		if got, code := executeCLI(t, append(flags, alias), ""); code != 0 || got != want {
			t.Errorf("inspect %q: %d %q", alias, code, got)
		}
	}
	override := projectFile(t, dir, "override.json", `{"Team":["Cafe\u0301"]}`)
	got, code := executeCLI(t, []string{"--prose", "--config", cfg, "--dict", override, "--redact", "--inspect", "Café"}, "")
	if code != 0 || got != "prose (last wins): project 1 < --dictionary 1\n[review custom] byte 1\n" {
		t.Errorf("redacted override: %d %q", code, got)
	}
	for _, flag := range []string{"--prose=false", "--nfc", "--fold-width"} {
		var out, stderr bytes.Buffer
		if code := run([]string{"--config", cfg, "--prose", flag, "private"}, nil, &out, &stderr); code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "normalize") || strings.Contains(stderr.String(), "private") {
			t.Errorf("flag %s: %d %q %q", flag, code, out.String(), stderr.String())
		}
	}
	for _, raw := range []string{`null`, `{"Team":[]}`, `{"Team":["private"]}`, `{"private":["nfc"]}`, `{"Team":["nfc","nfc"]}`, `{"Team":["nfc"],"Team":["fold-width"]}`, `{"Team":"nfc"}`} {
		path := projectFile(t, dir, "invalid.json", `{"dictionaries":["team.json"],"normalize":`+raw+`}`)
		var out, stderr bytes.Buffer
		if code := run([]string{"--config", path, "--prose", "private"}, nil, &out, &stderr); code != 1 || out.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "private") {
			t.Errorf("normalize %s: %d %q %q", raw, code, out.String(), stderr.String())
		}
	}
}
