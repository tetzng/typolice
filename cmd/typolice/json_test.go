package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestTranslationCLI(t *testing.T) {
	const source = "{\"private\": [\n" + `  "🍎 Git\u0068ub {{Github}}"]}`
	for _, tc := range []struct {
		extra []string
		want  string
	}{
		{nil, `{"source":"stdin","start_byte":22,"end_byte":33,"line":2,"column":6,"typo":"Git\\u0068ub","preferred":"GitHub","rule":"spelling","severity":"high"}`},
		{[]string{"--redact"}, `{"source":"stdin","start_byte":22,"rule":"spelling","severity":"high"}`},
	} {
		args := append([]string{"--prose", "--format=json", "--stdin", "--jsonl", "--fail-on=high"}, tc.extra...)
		out, code := executeCLI(t, args, source)
		if code != 2 || out != tc.want+"\n" {
			t.Fatalf("exit %d, got %q", code, out)
		}
		var stdout, stderr bytes.Buffer
		code = run(args, strings.NewReader(source+" private"), &stdout, &stderr)
		if code != 1 || stdout.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "private") {
			t.Errorf("exit %d, stdout %q, stderr %q", code, &stdout, &stderr)
		}
	}
}
