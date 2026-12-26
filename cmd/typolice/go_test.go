package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestGoCommentsCLI(t *testing.T) {
	const source = "package p\r\n//line private:200\r\nvar Gitlab = \"Gitlab\" // Gitlab\r\n"
	out, code := executeCLI(t, []string{"--prose", "--format=go", "--jsonl", "--stdin", "--fail-on=high"}, source)
	const want = `{"source":"stdin","start_byte":56,"end_byte":62,"line":3,"column":26,"typo":"Gitlab","preferred":"GitLab","rule":"spelling","severity":"high"}` + "\n"
	if code != 2 || out != want {
		t.Fatalf("exit %d, got %q", code, out)
	}
}

func TestGoSyntaxErrorCLI(t *testing.T) {
	for _, flags := range [][]string{nil, {"--redact"}} {
		var stdout, stderr bytes.Buffer
		args := append([]string{"--prose", "--format=go", "--stdin", "--jsonl"}, flags...)
		source := "package p\n// Github\n//line private:50\nfunc private( {"
		code := run(args, strings.NewReader(source), &stdout, &stderr)
		if code != 1 || stdout.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "private") {
			t.Errorf("exit %d, stdout %q, stderr %q", code, &stdout, &stderr)
		}
	}
}
