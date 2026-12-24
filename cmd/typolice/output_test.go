package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunExplain(t *testing.T) {
	text := "gIt hUb, Chat GPT, AWS S3, an open AI model, GCP, Google Cloud Platform"
	got, code := executeCLI(t, []string{"--prose", "--explain", text}, "")
	want := `[high spelling] "gIt hUb" -> "GitHub" (letter case and extra space)
[high spelling] "Chat GPT" -> "ChatGPT" (extra space)
[high aws-prefix] "AWS S3" -> "Amazon S3" (S3 uses the Amazon prefix)
[review ambiguous] "open AI" -> "OpenAI" (check whether this refers to the company)
[review abbreviation] "GCP" -> "Google Cloud" (expand the abbreviation if your style guide requires it)
[review rename] "Google Cloud Platform" -> "Google Cloud" (keep the former name in historical references)
Total suggestions: 6
`
	if code != 0 || got != want {
		t.Fatalf("exit %d, got %q want %q", code, got, want)
	}
}

func TestRunExplainCustom(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.json")
	if err := os.WriteFile(path, []byte(`{"Team\nCloud":["GCP"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, code := executeCLI(t, []string{"--dict", path, "--explain", "--abbreviations=false", "GCP"}, "")
	want := `[review custom] "GCP" -> "Team\nCloud" (custom dictionary entry)
Total suggestions: 1
`
	if code != 0 || got != want {
		t.Fatalf("exit %d, got %q want %q", code, got, want)
	}
}

func TestRunAcceptAbbreviations(t *testing.T) {
	got, code := executeCLI(t, []string{"--abbreviations=false", "GCP"}, "")
	if code != 0 || got != "No typos found.\n" {
		t.Fatalf("exit %d, got %q", code, got)
	}
}
