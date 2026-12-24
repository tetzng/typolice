package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func projectFile(t *testing.T, dir, name, data string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestProjectScope(t *testing.T) {
	t.Chdir(filepath.Join("..", "..", "testdata", "config"))
	const input = "AWS S3 VSCode GCP Github"
	for _, prose := range []string{"--prose=false", "--prose"} {
		got, code := executeCLI(t, []string{prose, "--config", ".typolice.json", "--explain", input}, "")
		if code != 0 || got != "[review spelling] \"Github\" -> \"GitHub\" (letter case)\nTotal suggestions: 1\n" {
			t.Errorf("%s: %d %q", prose, code, got)
		}
		got, code = executeCLI(t, []string{prose, "--config", ".typolice.json", "--abbreviations=true", "GCP"}, "")
		if code != 0 || got != "Typo: GCP, Preferred: Google Cloud\nTotal typos found:  1\n" {
			t.Errorf("%s: %d %q", prose, code, got)
		}
		got, code = executeCLI(t, []string{prose, input}, "")
		if code != 0 || !strings.HasSuffix(got, "Total typos found:  4\n") {
			t.Errorf("implicit project: %d %q", code, got)
		}
	}
}

func TestProjectPrecedence(t *testing.T) {
	dir := t.TempDir()
	cfg := projectFile(t, dir, "project.json", `{"dictionaries":["team.json","last.json"],"allow":{"VS Code":["VSCode"],"Team":["Github"]},"rules":{"abbreviation":"off"}}`)
	projectFile(t, dir, "team.json", `{"Team":["Github","VSCode","TeamX"]}`)
	projectFile(t, dir, "last.json", `{"Last":["Github"]}`)
	override := projectFile(t, t.TempDir(), "local.json", `{"Local":["Github","GCP","VSCode"]}`)
	for _, prose := range []string{"--prose=false", "--prose"} {
		got, code := executeCLI(t, []string{prose, "--config", cfg, "Github VSCode TeamX GCP"}, "")
		want := "Typo: Github, Preferred: Last\nTypo: VSCode, Preferred: Team\nTypo: TeamX, Preferred: Team\nTotal typos found:  3\n"
		if code != 0 || got != want {
			t.Errorf("project %s: %d %q", prose, code, got)
		}
		got, code = executeCLI(t, []string{prose, "--dict", override, "--config", cfg, "--abbreviations=false", "Github VSCode TeamX GCP"}, "")
		want = "Typo: Github, Preferred: Local\nTypo: VSCode, Preferred: Local\nTypo: TeamX, Preferred: Team\nTypo: GCP, Preferred: Local\nTotal typos found:  4\n"
		if code != 0 || got != want {
			t.Errorf("explicit %s: %d %q", prose, code, got)
		}
	}
}

func TestProjectCustomOnly(t *testing.T) {
	dir := t.TempDir()
	cfg := projectFile(t, dir, "project.json", `{"builtins":[],"dictionaries":["team.json"]}`)
	projectFile(t, dir, "team.json", `{"Github":["TeamX"]}`)
	for _, prose := range []string{"--prose=false", "--prose"} {
		got, code := executeCLI(t, []string{prose, "--config", cfg, "Github AWS S3 TeamX"}, "")
		if code != 0 || got != "Typo: TeamX, Preferred: Github\nTotal typos found:  1\n" {
			t.Errorf("%s: %d %q", prose, code, got)
		}
	}
}

func TestProjectExclusions(t *testing.T) {
	dir := t.TempDir()
	cfg := projectFile(t, dir, "project.json", `{"exclude":["skip.md"]}`)
	path := filepath.Join(dir, "skip.md")
	for _, other := range [][]string{nil, {"--text", "Github"}} {
		var out, stderr bytes.Buffer
		args := append([]string{"--config", cfg, "--file", path, "--stdin-filename", path}, other...)
		code := run(args, iotest.ErrReader(errors.New("unexpected read")), &out, &stderr)
		want := ""
		if other != nil {
			want = "Typo: Github, Preferred: GitHub\nTotal typos found:  1\n"
		}
		if code != 0 || out.String() != want || stderr.Len() != 0 {
			t.Errorf("%d %q %q", code, out.String(), stderr.String())
		}
	}
	got, code := executeCLI(t, []string{"--config", cfg, "--stdin-filename", filepath.Join(t.TempDir(), "skip.md")}, "Github")
	if code != 0 || !strings.Contains(got, "Preferred: GitHub") {
		t.Errorf("same basename: %d %q", code, got)
	}
}

func TestRejectInvalidProject(t *testing.T) {
	dir := t.TempDir()
	projectFile(t, dir, "bad.json", `{"private":["x"],"other":["x"]}`)
	projectFile(t, dir, "cycle.json", `{"private":["x"],"x":["private"]}`)
	for _, data := range []string{
		`{"private":true}`, `{"Rules":{}}`, `{"rules":{},"rul\u0065s":{}}`, `{"rules":{"custom":"high","custom":"off"}}`,
		`{"rules":{"private":"review"}}`, `{"rules":{"abbreviation":"private"}}`, `{"rules":{"spelling":null}}`,
		`{"allow":{"private":["shared"],"other":["shared"]}}`, `{"allow":null}`, `{"builtins":null}`,
		`{"builtins":["aws","aws"]}`, `{"builtins":["private"]}`, `{"exclude":["../private"]}`,
		`{"dictionaries":["/private"]}`, `{"dictionaries":["private.json"]}`, `{"dictionaries":["bad.json"]}`,
		`{"dictionaries":["cycle.json"]}`, `{} {}`, `null`, "\xff", `{}` + strings.Repeat(" ", 64<<10),
	} {
		cfg := projectFile(t, dir, "private-config.json", data)
		var out, stderr bytes.Buffer
		code := run([]string{"--config", cfg, "--abbreviations=false", "--text", "Github"}, nil, &out, &stderr)
		if code != 1 || out.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "private") {
			t.Errorf("invalid config %.100q: %d %q %q", data, code, out.String(), stderr.String())
		}
	}
}

func TestProjectSharesDictionaryBudget(t *testing.T) {
	dir := t.TempDir()
	cfg := projectFile(t, dir, "project.json", `{"dictionaries":["team.json"]}`)
	path := projectFile(t, dir, "team.json", `{}`+strings.Repeat(" ", 128<<10))
	var out, stderr bytes.Buffer
	code := run([]string{"--config", cfg, "--dict", path, "Github"}, nil, &out, &stderr)
	if code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "combined dictionary size") {
		t.Fatalf("%d %q %q", code, out.String(), stderr.String())
	}
}

func TestProjectExplicitAliasOverridesExemptions(t *testing.T) {
	dir := t.TempDir()
	cfg := projectFile(t, dir, "project.json", `{"builtins":["aws"],"allow":{"Amazon S3":["AWS S3"]},"rules":{"custom":"off"}}`)
	override := projectFile(t, dir, "local.json", `{"Amazon S3":["AWS S3"]}`)
	for _, prose := range []string{"--prose=false", "--prose"} {
		got, code := executeCLI(t, []string{prose, "--config", cfg, "--dict", override, "--explain", "Github AWS S3"}, "")
		if code != 0 || got != "[review custom] \"AWS S3\" -> \"Amazon S3\" (custom dictionary entry)\nTotal suggestions: 1\n" {
			t.Errorf("%s: %d %q", prose, code, got)
		}
	}
}

func TestProjectRejectsEscapingSymlink(t *testing.T) {
	dir := t.TempDir()
	cfg := projectFile(t, dir, "project.json", `{"dictionaries":["private.json"]}`)
	outside := projectFile(t, t.TempDir(), "outside.json", `{"Team":["Github"]}`)
	if err := os.Symlink(outside, filepath.Join(dir, "private.json")); err != nil {
		t.Skip(err)
	}
	var out, stderr bytes.Buffer
	code := run([]string{"--config", cfg, "Github"}, nil, &out, &stderr)
	if code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "dictionary 1") || strings.Contains(stderr.String(), "private") {
		t.Errorf("%d %q %q", code, out.String(), stderr.String())
	}
}

func TestProseAbbreviationOverlap(t *testing.T) {
	dir := t.TempDir()
	dict := projectFile(t, dir, "dict.json", `{"Container":["GC"]}`)
	empty := projectFile(t, dir, "empty.json", `{}`)
	off := projectFile(t, dir, "off.json", `{"rules":{"abbreviation":"off"}}`)
	for _, args := range [][]string{nil, {"--config", empty}, {"--config", off}} {
		args = append(args, "--prose", "--explain", "--abbreviations=false", "--dict", dict, "GCP")
		if got, code := executeCLI(t, args, ""); code != 0 || got != "Total suggestions: 0\n" {
			t.Errorf("%v: exit %d, got %q", args, code, got)
		}
	}
	got, code := executeCLI(t, []string{"--config", off, "--prose", "--dict", dict, "GCP"}, "")
	if code != 0 || got != "Typo: GC, Preferred: Container\nTotal typos found:  1\n" {
		t.Errorf("project rule off: exit %d, got %q", code, got)
	}
}
