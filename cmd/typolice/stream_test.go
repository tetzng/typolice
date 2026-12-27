package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestStreamMatchesBufferedJSON(t *testing.T) {
	const input = "GCP\r\n\r\n🍎 Github\n\n~~~\nGithub\n\n~~~\nChat GPT"
	for _, flags := range [][]string{
		nil, {"--prose"}, {"--prose=auto", "--redact"},
		{"--prose", "--max-results=1"}, {"--prose", "--stop-after=1"},
	} {
		args := append([]string{"--jsonl", "--fail-on=high", "--stdin-filename", "example.md"}, flags...)
		want := captureCLI(args, input)
		got := captureCLI(append(args, "--stream"), input)
		if want.status == 1 || want.stdout == "" || got != want {
			t.Errorf("%q: %+v, want %+v", args, got, want)
		}
	}
}

func TestStreamKeepsEarlierJSONOnLateReadError(t *testing.T) {
	args := []string{"--prose", "--jsonl", "--redact", "--stdin-filename", "private.md", "--stop-after=2"}
	const first = "Github\n\n"
	want := captureCLI(args, first).stdout
	for _, stream := range []bool{false, true} {
		var out, stderr bytes.Buffer
		in := io.MultiReader(strings.NewReader(first), iotest.ErrReader(errors.New("private")))
		if stream {
			args = append(args, "--stream")
		}
		code := run(args, in, &out, &stderr)
		if code != 1 || stderr.String() != "error reading stdin\n" ||
			(!stream && out.Len() != 0) || (stream && (want == "" || out.String() != want)) {
			t.Errorf("stream=%t: exit %d, output %q, stderr %q", stream, code, out.String(), stderr.String())
		}
	}
}

func TestStreamRejectsInvalidInputsAndWriteErrors(t *testing.T) {
	for _, extra := range [][]string{
		{"--stdin"}, {"--jsonl"}, {"--jsonl", "--stdin", "--file=private"},
		{"--jsonl", "--stdin", "extra"}, {"--jsonl", "--stdin", "--prose", "--format=go"},
		{"--jsonl", "--stdin", "--prose", "--check=acronym"},
	} {
		got := captureCLI(append([]string{"--stream"}, extra...), "Github")
		if got.status != 1 || got.stdout != "" || !strings.Contains(got.stderr, "--stream") {
			t.Errorf("%q: %+v", extra, got)
		}
	}
	var stderr bytes.Buffer
	r, w := io.Pipe()
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	code := run([]string{"--stream", "--jsonl", "--stdin", "--redact"},
		strings.NewReader("Github"), w, &stderr)
	if code != 1 || stderr.String() != "error writing output\n" {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
}

func TestStreamPendingBytes(t *testing.T) {
	const block = "Github\n\n"
	args := []string{"--prose=auto", "--stream", "--jsonl", "--stdin-filename=private.md", "--redact"}
	want := captureCLI(args, block)
	args = append(args, "--max-pending-bytes=8")
	if got := captureCLI(args, block); got != want || got.stdout == "" {
		t.Fatalf("at limit: %+v, want %+v", got, want)
	}
	got := captureCLI(args, block+"private text")
	if got.status != 1 || got.stdout != want.stdout || got.stderr != "unfinished prose block exceeds --max-pending-bytes\n" {
		t.Errorf("over limit: %+v", got)
	}
}

func TestStreamRejectsInvalidPendingBytes(t *testing.T) {
	for _, extra := range [][]string{
		{"--prose", "--max-pending-bytes=5"},
		{"--stream", "--max-pending-bytes=5"},
		{"--prose", "--stream", "--max-pending-bytes=0"},
		{"--prose", "--stream", "--max-pending-bytes=-1"},
	} {
		got := captureCLI(append([]string{"--stdin", "--jsonl"}, extra...), "Github")
		if got.status != 1 || got.stdout != "" || got.stderr == "" {
			t.Errorf("%q: %+v", extra, got)
		}
	}
}
