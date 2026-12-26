package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectPrecedence(t *testing.T) {
	dir := t.TempDir()
	config := projectFile(t, dir, "private.json", `{"dictionaries":["one.json","two.json"],"rules":{"custom":"high"},"allow":{"Local":["AWS S3"]}}`)
	first := projectFile(t, dir, "one.json", `{"private":["AWS S3"]}`)
	projectFile(t, dir, "two.json", `{"Team":["AWS S3"]}`)
	last := projectFile(t, dir, "last.json", `{"Local":["AWS S3"],"private":["other"]}`)

	for _, tc := range []struct {
		extra               []string
		sources, diagnostic string
	}{
		{nil, "aws < project 1 < project 2", `[high custom] "AWS S3" -> "Team" (custom dictionary entry)`},
		{[]string{"--dict", first, "--dictionary", last}, "aws < project 1 < project 2 < --dictionary 1 < --dictionary 2", `[review custom] "AWS S3" -> "Local" (custom dictionary entry)`},
	} {
		for _, mode := range []string{"literal", "prose"} {
			flags := append([]string{"--config", config}, tc.extra...)
			if mode == "prose" {
				flags = append(flags, "--prose")
			}
			got, code := executeCLI(t, append(flags, "--inspect", "AWS S3"), "")
			want := mode + " (last wins): " + tc.sources + "\n" + tc.diagnostic + "\n"
			if code != 0 || got != want {
				t.Errorf("inspect: exit %d, got %q, want %q", code, got, want)
			}
			got, code = executeCLI(t, append(flags, "--explain", "AWS S3"), "")
			if code != 0 || got != tc.diagnostic+"\nTotal suggestions: 1\n" {
				t.Errorf("explain: exit %d, got %q", code, got)
			}
		}
	}
}

func TestInspectWholeAlias(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join("..", "..", "testdata", "config", ".typolice.json")
	projectFile(t, dir, "dict.json", `{"private":["AWS S3","hidden"]}`)
	off := projectFile(t, dir, "config.json", `{"dictionaries":["dict.json"],"rules":{"custom":"off"}}`)
	for _, tc := range []struct {
		flags       []string
		alias, want string
	}{
		{nil, "AWS S3", "literal: aws\n" + `[high aws-prefix] "AWS S3" -> "Amazon S3" (S3 uses the Amazon prefix)`},
		{[]string{"--config", cfg}, "AWS S3", "literal: aws dictionary disabled"},
		{[]string{"--config", cfg}, "GCP", "literal: general\n" + `[suppressed abbreviation] "GCP" (rule off)`},
		{[]string{"--abbreviations=false"}, "GCP", "literal: general\n" + `[suppressed abbreviation] "GCP" (--abbreviations=false)`},
		{[]string{"--config", cfg, "--prose"}, "VSCode", "prose: general\n" + `[suppressed spelling] "VSCode" (project allow)`},
		{[]string{"--config", off}, "AWS S3", "literal (last wins): aws < project 1\n" + `[suppressed custom] "AWS S3" (rule off)`},
		{[]string{"--prose", "--config", cfg}, "gIt hUb", "prose: general\n" + `[review spelling] "gIt hUb" -> "GitHub" (letter case and extra space)`},
		{nil, "gIt hUb", "literal: no whole-alias match"},
		{[]string{"--config", off}, "private hidden", "literal: no whole-alias match"},
		{[]string{"--prose"}, "`Github`", "prose: no whole-alias match"},
	} {
		got, code := executeCLI(t, append(tc.flags, "--inspect", tc.alias), "")
		if code != 0 || got != tc.want+"\n" {
			t.Errorf("%q: exit %d, got %q, want %q", tc.alias, code, got, tc.want)
		}
	}
}

func TestInspectRejectsInvalidUsage(t *testing.T) {
	path := projectFile(t, t.TempDir(), "private.json", `{"private":["x"],"other":["x"]}`)
	for _, extra := range [][]string{
		{"--dict", path}, {"--dict", path + ".missing"},
		{"--text", "private"}, {"--file", "private"}, {"--stdin"}, {"--stdin-filename", "private"},
		{"private"}, {"--inspect", "private"}, {"--inspect="},
	} {
		var out, stderr bytes.Buffer
		code := run(append([]string{"--inspect", "Github"}, extra...), nil, &out, &stderr)
		if code != 1 || out.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "private") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", extra, code, out.String(), stderr.String())
		}
	}
}

func TestInspectProtectedAlias(t *testing.T) {
	dir := t.TempDir()
	projectFile(t, dir, "dict.json", `{"Coffee":["foo/bar","Café","ｆｏｏ.com","Ｃoffee"]}`)
	cfg := projectFile(t, dir, "config.json", `{"dictionaries":["dict.json"],"allow":{"Coffee":["foo/bar","Cafe\u0301"]}}`)
	for _, tc := range []struct {
		alias, want string
		flags       []string
	}{
		{"foo/bar", "No whole-alias match.", nil},
		{"foo/bar", "No whole-alias match.", []string{"--nfc"}},
		{"Cafe\u0301", "[suppressed custom] \"Cafe\u0301\" (project allow)", []string{"--nfc"}},
	} {
		got, code := executeCLI(t, append(tc.flags, "--prose", "--config", cfg, "--inspect", tc.alias), "")
		if code != 0 || got != "prose: project 1\n"+tc.want+"\n" {
			t.Errorf("inspect %q with %v: exit %d, got %q", tc.alias, tc.flags, code, got)
		}
	}
	off := projectFile(t, dir, "off.json", `{"dictionaries":["dict.json"],"rules":{"custom":"off"}}`)
	for _, tc := range []struct{ alias, want string }{
		{"ｆｏｏ.com", "No whole-alias match."},
		{"Ｃoffee", "[suppressed custom] \"Ｃoffee\" (rule off)"},
	} {
		got, code := executeCLI(t, []string{"--prose", "--fold-width", "--config", off, "--inspect", tc.alias}, "")
		if code != 0 || got != "prose: project 1\n"+tc.want+"\n" {
			t.Errorf("inspect %q: exit %d, got %q", tc.alias, code, got)
		}
	}
}

func TestInspectAbbreviationOverride(t *testing.T) {
	cfg := projectFile(t, t.TempDir(), "config.json", `{"rules":{"abbreviation":"off"}}`)
	for _, tc := range []struct {
		flag, want string
	}{
		{"", "[suppressed abbreviation] (rule off)"},
		{"--abbreviations=true", "[review abbreviation] byte 1"},
		{"--abbreviations=false", "[suppressed abbreviation] (--abbreviations=false)"},
	} {
		flags := []string{"--prose", "--redact", "--fold-width", "--config", cfg}
		if tc.flag != "" {
			flags = append(flags, tc.flag)
		}
		got, code := executeCLI(t, append(flags, "--inspect", "ＧＣＰ"), "")
		if code != 0 || got != "prose: general\n"+tc.want+"\n" {
			t.Errorf("inspect %q: exit %d, got %q", tc.flag, code, got)
		}
	}
}
