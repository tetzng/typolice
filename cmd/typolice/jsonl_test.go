package main

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestJSONLines(t *testing.T) {
	const text = "Title\r\n🍎 Chat　GPT Chat　GPT"
	const path = "draft\nfile.md"
	args := []string{"--prose", "--jsonl", "--locations", "--text", "clean", "--stdin-filename", path, "GCP"}
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(text), &stdout, &stderr)
	lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
	if code != 0 || stderr.Len() != 0 || len(lines) != 3 || !strings.HasSuffix(stdout.String(), "\n") {
		t.Fatalf("exit %d, output %q, stderr %q", code, &stdout, &stderr)
	}
	for i, line := range lines {
		var d struct {
			Source, Typo, Preferred, Rule, Severity string
			Line, Column                            int
			Start                                   int `json:"start_byte"`
			End                                     int `json:"end_byte"`
		}
		if err := json.Unmarshal([]byte(line), &d); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if d.Source != "arg[1]" || d.Typo != "GCP" || d.Rule != "abbreviation" || d.Severity != "review" || d.Start != 0 || d.End != 3 {
				t.Errorf("unexpected record %s", line)
			}
			continue
		}
		if d.Source != path || d.Line != 2 || d.Column != 3+(i-1)*9 || d.Start != 12+(i-1)*11 || d.End != d.Start+10 ||
			d.Typo != text[d.Start:d.End] || d.Preferred != "ChatGPT" || d.Rule != "spelling" || d.Severity != "high" {
			t.Errorf("unexpected record %s", line)
		}
	}
}

func TestJSONLinesRedact(t *testing.T) {
	path := projectFile(t, t.TempDir(), "private.txt", "private Github")
	args := []string{"--jsonl", "--redact", "--locations", "--explain", "--file"}
	record := `{"source":"file[1]","start_byte":8,"rule":"spelling","severity":"high"}` + "\n"
	for _, tc := range []struct {
		args []string
		want cliResult
	}{
		{append(args, path), cliResult{stdout: record}},
		{append(args, path, "--fail-on=high"), cliResult{stdout: record, status: 2}},
		{append(args, path+"missing"), cliResult{stderr: "error reading file[1]\n", status: 1}},
	} {
		if got := captureCLI(tc.args, ""); got != tc.want {
			t.Errorf("%q: %+v, want %+v", tc.args, got, tc.want)
		}
	}
}

func TestJSONLinesDiagnosticsOnly(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		status  int
		message string
	}{
		{[]string{"--jsonl"}, 1, "Usage:"},
		{[]string{"--jsonl", "--inspect", "Github"}, 1, "--inspect"},
		{[]string{"--jsonl", "--prose", "<!-- typolice:ignore-next-line spelling -- example -->\nclean"}, 0, "unused suppression"},
	} {
		var out, stderr bytes.Buffer
		code := run(tc.args, nil, &out, &stderr)
		if out.Len() != 0 || !strings.Contains(stderr.String(), tc.message) || code != tc.status {
			t.Errorf("%q: exit %d, output %q, stderr %q", tc.args, code, &out, &stderr)
		}
	}
}

func TestJSONLinesLimits(t *testing.T) {
	for _, tc := range []struct {
		limit  string
		status int
		notice string
	}{
		{"--max-results=1", 2, "showing 1"},
		{"--stop-after=1", 0, "incomplete"},
	} {
		var out, stderr bytes.Buffer
		code := run([]string{"--jsonl", "--fail-on=high", tc.limit, "GCP Github"}, nil, &out, &stderr)
		if code != tc.status || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), `"typo":"GCP"`) || !strings.Contains(stderr.String(), tc.notice) {
			t.Errorf("%q: exit %d, output %q, stderr %q", tc.limit, code, &out, &stderr)
		}
	}
}

func TestJSONLinesWriteError(t *testing.T) {
	reader, writer := io.Pipe()
	if err := reader.CloseWithError(io.ErrUnexpectedEOF); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	code := run([]string{"--jsonl", "--redact", "--fail-on=high", "Github"}, nil, writer, &stderr)
	if code != 1 || stderr.String() != "error writing output\n" {
		t.Errorf("exit %d, stderr %q", code, &stderr)
	}
}

func TestFailOn(t *testing.T) {
	dir := t.TempDir()
	cfg := projectFile(t, dir, "project.json", `{"rules":{"spelling":"review"}}`)
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"Github"}, 0},
		{[]string{"--fail-on", "high", "GitHub"}, 0},
		{[]string{"--fail-on", "high", "GCP"}, 0},
		{[]string{"--fail-on=review", "GCP"}, 2},
		{[]string{"--fail-on=review", "Github"}, 2},
		{[]string{"--fail-on=high", "--redact", "Github"}, 2},
		{[]string{"--fail-on=high", "--config", cfg, "Github"}, 0},
		{[]string{"--fail-on=high", "--jsonl", "Github", "clean"}, 2},
		{[]string{"--fail-on=high", "--file", cfg + "missing", "Github"}, 1},
		{[]string{"--fail-on=review", "--dict", cfg, "Github"}, 1},
		{[]string{"--fail-on=invalid", "Github"}, 1},
		{[]string{"--fail-on=", "Github"}, 1},
	} {
		if got := run(tc.args, nil, io.Discard, io.Discard); got != tc.want {
			t.Errorf("%q: exit %d, want %d", tc.args, got, tc.want)
		}
	}
}
