package main

import (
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
		got := captureCLI(args, source+" private")
		if got.status != 1 || got.stdout != "" || got.stderr == "" || strings.Contains(got.stderr, "private") {
			t.Errorf("%q: %+v", args, got)
		}
	}
}
