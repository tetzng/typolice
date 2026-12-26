package main

import (
	"strings"
	"testing"
)

func TestGlossaryCLI(t *testing.T) {
	dir := t.TempDir()
	cfg := projectFile(t, dir, "config.json", `{"builtins":[],"allow":{"PostgreSQL":["postgresql"]},"dictionaries":["project.json"]}`)
	projectFile(t, dir, "project.json", `{"Team":["dockercompose"]}`)
	dict := projectFile(t, dir, "explicit.json", `{"Local":["postgresql","dockercompose"]}`)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--as-of", "1995-12-31", "postgres95 postgresql dockercompose"}, "Typo: postgres95, Preferred: Postgres95\nTotal typos found:  1\n"},
		{[]string{"--inspect", "dockercompose"}, "prose: developer\n[high spelling] \"dockercompose\" -> \"Docker Compose\" (letter case and missing space)\n"},
		{[]string{"--config", cfg, "postgresql dockercompose mysql Github"}, "Typo: dockercompose, Preferred: Team\nTypo: mysql, Preferred: MySQL\nTotal typos found:  2\n"},
		{[]string{"--config", cfg, "--dict", dict, "--inspect", "dockercompose"}, "prose (last wins): developer < project 1 < --dictionary 1\n[review custom] \"dockercompose\" -> \"Local\" (custom dictionary entry)\n"},
		{[]string{"--config", cfg, "--dict", dict, "postgresql"}, "Typo: postgresql, Preferred: Local\nTotal typos found:  1\n"},
		{[]string{"--redact", "--inspect", "postgresql"}, "prose: developer\n[high spelling] byte 1\n"},
	} {
		got, code := executeCLI(t, append([]string{"--prose", "--glossary", "developer"}, tc.args...), "")
		if code != 0 || got != tc.want {
			t.Errorf("%q: exit %d, got %q, want %q", tc.args, code, got, tc.want)
		}
	}
}

func TestInvalidGlossaryCLI(t *testing.T) {
	for _, args := range [][]string{
		{"--glossary", "developer"}, {"--prose", "--as-of", "2020-01-01"},
		{"--prose", "--glossary=private"}, {"--prose", "--glossary="},
		{"--prose", "--glossary=developer", "--as-of=private"},
		{"--prose", "--glossary=developer", "--as-of="},
		{"--prose", "--glossary=developer", "--glossary=developer"},
		{"--prose", "--glossary=developer", "--as-of=1995-01-01", "--as-of=2020-01-01"},
	} {
		got := captureCLI(append(args, "--redact", "private"), "")
		if got.status != 1 || got.stdout != "" || got.stderr == "" || strings.Contains(got.stderr, "private") {
			t.Errorf("%q: %+v", args, got)
		}
	}
}

func TestDeveloperToolsCLI(t *testing.T) {
	const input = "Try Eslint and MonoDB. Run `eslint`."
	const spelling = "[review spelling] \"Eslint\" -> \"ESLint\" (check the tool name in context)\n"
	const near = "[review near-spelling] \"MonoDB\" -> \"MongoDB\" (missing letter)\n"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{input}, spelling + "Total suggestions: 1\n"},
		{[]string{"--check", "near-spelling", input}, spelling + near + "Total suggestions: 2\n"},
	} {
		got, code := executeCLI(t, append([]string{"--prose", "--glossary", "developer", "--explain", "--fail-on", "high"}, tc.args...), "")
		if code != 0 || got != tc.want {
			t.Errorf("%q: exit %d, got %q, want %q", tc.args, code, got, tc.want)
		}
	}
}
