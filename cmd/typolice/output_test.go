package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

func TestRunManyAliasesInOccurrenceOrder(t *testing.T) {
	aliases := make([]string, 140)
	for i := range aliases {
		aliases[i] = fmt.Sprintf("alias%03d", i)
	}
	dict, err := json.Marshal(map[string][]string{"Team": aliases})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "team.json")
	if err := os.WriteFile(path, dict, 0o600); err != nil {
		t.Fatal(err)
	}

	order := aliases
	order = append(order, "alias139", "alias000", "alias127", "alias128", "alias000", "alias139")
	var plain, explained strings.Builder
	for _, alias := range order {
		fmt.Fprintf(&plain, "Typo: %s, Preferred: Team\n", alias)
		fmt.Fprintf(&explained, "[review custom] %q -> \"Team\" (custom dictionary entry)\n", alias)
	}
	fmt.Fprintf(&plain, "Total typos found:  %d\n", len(order))
	fmt.Fprintf(&explained, "Total suggestions: %d\n", len(order))
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--dict", path, "--stdin"}, plain.String()},
		{[]string{"--dict", path, "--stdin", "--explain"}, explained.String()},
		{[]string{"--dict", path, "--stdin", "--prose"}, plain.String()},
		{[]string{"--dict", path, "--stdin", "--prose", "--explain"}, explained.String()},
	} {
		got, code := executeCLI(t, tc.args, strings.Join(order, " "))
		if code != 0 || got != tc.want {
			t.Fatalf("%q: exit %d, got %q want %q", tc.args, code, got, tc.want)
		}
	}
}
