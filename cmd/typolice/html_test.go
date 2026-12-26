package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestHTMLRedaction(t *testing.T) {
	const text = `<a href="private/Github">Github</a><img alt=Github>`
	out, code := executeCLI(t, []string{"--prose", "--format", "html", "--jsonl", "--redact", "--text", text, "--fail-on", "high"}, "")
	want := `{"source":"text[1]","start_byte":25,"rule":"spelling","severity":"high"}` + "\n" +
		`{"source":"text[1]","start_byte":44,"rule":"spelling","severity":"high"}` + "\n"
	if code != 2 || out != want {
		t.Fatalf("exit %d, got %q", code, out)
	}
}

func TestHTMLSeverityIgnoresTagLayout(t *testing.T) {
	for _, text := range []string{"<p>Github</p>", "<p\n>Github</p>", "<p\r\n  >Github</p>", "<img alt=\"\n>Github\">"} {
		out, code := executeCLI(t, []string{"--prose", "--format", "html", "--jsonl", "--fail-on", "high", "--text", text}, "")
		if code != 2 || !strings.Contains(out, `"severity":"high"`) {
			t.Errorf("%q: exit %d, got %q", text, code, out)
		}
	}
}

func TestInvalidFormat(t *testing.T) {
	for _, args := range [][]string{
		{"--format", "html"},
		{"--prose", "--format", "private"},
		{"--prose", "--format="},
		{"--prose", "--format=html", "--format=html"},
		{"--prose", "--format=html", "--inspect", "Github"},
	} {
		var out, stderr bytes.Buffer
		code := run(append(args, "--redact"), nil, &out, &stderr)
		if code != 1 || out.Len() > 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "private") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, &out, &stderr)
		}
	}
}
