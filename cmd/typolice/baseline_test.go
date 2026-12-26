package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func saveBaseline(t *testing.T, args ...string) string {
	t.Helper()
	data, code := executeCLI(t, append([]string{"--emit-baseline"}, args...), "")
	if code != 0 || data == "" {
		t.Fatalf("emit: %d %q", code, data)
	}
	return projectFile(t, ".", "known", data)
}

func TestBaselineRepeatedPath(t *testing.T) {
	t.Chdir(t.TempDir())
	projectFile(t, ".", "a.md", "old Github\n")
	projectFile(t, ".", "b.md", "no findings\n")
	paths := []string{"--file", "a.md", "--file", "b.md", "--file", "a.md"}
	once, code := executeCLI(t, append([]string{"--emit-baseline"}, paths[:4]...), "")
	repeated, status := executeCLI(t, append([]string{"--emit-baseline"}, paths...), "")
	if code != 0 || status != 0 || once != repeated {
		t.Errorf("single %d %q, repeated %d %q", code, once, status, repeated)
	}
	base := projectFile(t, ".", "known", repeated)
	projectFile(t, ".", "a.md", "new Github\nold Github\n")
	for _, extra := range []string{"--summary", "--locations", "--stop-after=1"} {
		args := []string{"--baseline", base, "--fail-on=high", extra}
		want, code := executeCLI(t, append(args, paths[:4]...), "")
		got, status := executeCLI(t, append(args, paths...), "")
		if code != 2 || status != 2 || got != want || (extra == "--locations" && !strings.Contains(got, "a.md:1:5:")) {
			t.Errorf("%s: single %d %q, repeated %d %q", extra, code, want, status, got)
		}
	}
}

func TestBaselineEdits(t *testing.T) {
	t.Chdir(t.TempDir())
	projectFile(t, ".", "a.md", "old Github\nold Github\n")
	base := saveBaseline(t, "--glob", "*.md", "--prose", "--redact")
	args := []string{"--baseline", base, "--file", "a.md", "--fail-on=high", "--locations", "--prose"}
	for _, tc := range []struct {
		text  string
		where string
	}{
		{"title\nold Github\nold Github\n", ""},
		{"old Github\n", ""},
		{"clean\n", ""},
		{"new Github\nold Github\nold Github\n", "1:5"},
		{"old Github\nold Github\nnew Github\n", "3:5"},
		{"old Github Github\nold Github\n", "1:12"},
		{"old Github\nold Github\nold Github\n", "3:5"},
	} {
		projectFile(t, ".", "a.md", tc.text)
		got, code := executeCLI(t, args, "")
		want, status := "Total suggestions: 0\n", 0
		if tc.where != "" {
			want = "a.md:" + tc.where + ": [high spelling] \"Github\" -> \"GitHub\" (letter case)\nTotal suggestions: 1\n"
			status = 2
		}
		if code != status || got != want {
			t.Errorf("%q: %d %q", tc.text, code, got)
		}
	}
}

func TestBaselineIdentity(t *testing.T) {
	t.Chdir(t.TempDir())
	projectFile(t, ".", "a.md", "Github")
	projectFile(t, ".", "b.md", "Github")
	projectFile(t, ".", "config", `{"rules":{"spelling":"review"}}`)
	projectFile(t, ".", "dict", `{"Custom":["Github"]}`)
	projectFile(t, ".", "dict2", `{"Updated":["Github"]}`)
	base := saveBaseline(t, "--file", "a.md")
	for _, args := range [][]string{
		{"--file", "b.md"},
		{"--file", "a.md", "--config", "config"},
		{"--file", "a.md", "--dict", "dict"},
	} {
		got, code := executeCLI(t, append(args, "--baseline", base, "--fail-on=review"), "")
		if code != 2 || !strings.Contains(got, "Total typos found:  1") {
			t.Errorf("%v: %d %q", args, code, got)
		}
	}
	base = saveBaseline(t, "--file", "a.md", "--dict", "dict")
	got, code := executeCLI(t, []string{"--file", "a.md", "--dict", "dict2", "--baseline", base, "--fail-on=review"}, "")
	if code != 2 || !strings.Contains(got, "Preferred: Updated") {
		t.Errorf("replacement: %d %q", code, got)
	}
}

func TestBaselineBeforeLimits(t *testing.T) {
	t.Chdir(t.TempDir())
	projectFile(t, ".", "private.md", "Github\n")
	base := saveBaseline(t, "--file", "private.md")
	args := []string{"--baseline", base, "--glob", "*.md", "--redact", "--fail-on=high"}
	projectFile(t, ".", "private.md", "Github\nGCP\nGitlab\n")
	got, code := executeCLI(t, append(args, "--summary", "--max-results=1"), "")
	want := "file[1]: 2\n1x file[1]: [review abbreviation] byte 8\nTotal suggestions: 2 (groups shown: 1)\nInputs: 1 checked (files: 1), 0 excluded, 0 failed, 0 incomplete\n"
	if code != 2 || got != want {
		t.Fatalf("summary: %d %q", code, got)
	}
	got, code = executeCLI(t, append(args, "--jsonl", "--stop-after=1"), "")
	if code != 0 || got != `{"source":"file[1]","start_byte":7,"rule":"abbreviation","severity":"review"}`+"\n" {
		t.Fatalf("stop: %d %q", code, got)
	}
}

func TestBaselineOrderAndPrivacy(t *testing.T) {
	t.Chdir(t.TempDir())
	projectFile(t, ".", "private.md", "privateContext privateAlias\n")
	projectFile(t, ".", "second.md", "Github\n")
	projectFile(t, ".", "dict", `{"privateReplacement":["privateAlias"]}`)
	a, code := executeCLI(t, []string{"--dict", "dict", "--emit-baseline", "--glob", "*.md"}, "")
	b, status := executeCLI(t, []string{"--dict", "dict", "--emit-baseline", "--redact", "--file", "second.md", "--file", "private.md"}, "")
	if code != 0 || status != 0 || a != b || strings.Contains(a, "private") || strings.Contains(a, "Github") || !strings.HasPrefix(a, "typolice-baseline-v1 2\n") {
		t.Fatalf("%d %q vs %d %q", code, a, status, b)
	}
}

func TestInvalidBaseline(t *testing.T) {
	t.Chdir(t.TempDir())
	projectFile(t, ".", "a.md", "Github\n")
	const header = "typolice-baseline-v1 "
	key := strings.Repeat("a", 128)
	for _, data := range []string{
		"", "private", header + "0", "typolice-baseline-v2 0\n", header + "0\nprivate\n",
		header + "1\n", header + "1\nprivate 1\n", header + "1\n" + key + " 0\n",
		header + "1\n" + key + " 01\n", header + "1\n" + key + " 1",
		header + "1\n" + key + " 1048577\n", header + "2\n" + strings.Repeat(key+" 1\n", 2),
		header + "1\n" + strings.Repeat("z", 128) + " 1\n", strings.Repeat("x", 9<<20+1),
	} {
		projectFile(t, ".", "private", data)
		var out, stderr bytes.Buffer
		code := run([]string{"--file", "a.md", "--baseline", "private", "--redact"}, nil, &out, &stderr)
		if code != 1 || out.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "private") {
			t.Errorf("length %d: %d %q %q", len(data), code, &out, &stderr)
		}
	}
}

func TestBaselineOptions(t *testing.T) {
	t.Chdir(t.TempDir())
	projectFile(t, ".", "a.md", "clean")
	base := saveBaseline(t, "--file", "a.md")
	args := []string{"--baseline", base, "--file", "a.md"}
	if got, code := executeCLI(t, args, ""); code != 0 || got != "No typos found.\n" {
		t.Fatalf("empty: %d %q", code, got)
	}
	for _, extra := range [][]string{
		{"--stdin"}, {"--text", "private"}, {"private"}, {"--inspect", "Github"}, {"--baseline", base}, {"--emit-baseline"},
	} {
		if got, code := executeCLI(t, append(args, extra...), ""); code != 1 || got != "" {
			t.Errorf("%q: %d %q", extra, code, got)
		}
	}
	for _, flag := range []string{"--max-results=1", "--stop-after=1", "--jsonl", "--locations", "--explain", "--summary", "--fail-on=review", "--changed-lines", "--baseline="} {
		if got, code := executeCLI(t, []string{"--emit-baseline", "--glob", "*.md", flag}, ""); code != 1 || got != "" {
			t.Errorf("%s: %d %q", flag, code, got)
		}
	}
	reader, writer := io.Pipe()
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"--emit-baseline", "--file", "a.md"}, nil, writer, io.Discard); code != 1 {
		t.Errorf("write error: %d", code)
	}
}

func TestBaselineSuppressionWarnings(t *testing.T) {
	t.Chdir(t.TempDir())
	projectFile(t, ".", "private.md", "<!-- typolice:ignore-next-line spelling -- private -->\nclean\nGithub\n")
	var out, stderr bytes.Buffer
	code := run([]string{"--prose", "--redact", "--file", "private.md", "--emit-baseline"}, nil, &out, &stderr)
	if code != 0 || stderr.String() != "Line 1: unused suppression\n" || strings.Contains(out.String(), "private") {
		t.Fatalf("emit: %d %q %q", code, &out, &stderr)
	}
	base := projectFile(t, ".", "known", out.String())
	got, code := executeCLI(t, []string{"--prose", "--file", "private.md", "--baseline", base}, "")
	if code != 0 || got != "Line 1: unused suppression\nNo typos found.\n" {
		t.Fatalf("compare: %d %q", code, got)
	}
}
