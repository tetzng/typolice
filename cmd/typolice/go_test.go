package main

import (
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
		args := append([]string{"--prose", "--format=go", "--stdin", "--jsonl"}, flags...)
		source := "package p\n// Github\n//line private:50\nfunc private( {"
		got := captureCLI(args, source)
		if got.status != 1 || got.stdout != "" || got.stderr == "" || strings.Contains(got.stderr, "private") {
			t.Errorf("%q: %+v", args, got)
		}
	}
}

func TestGoStringsCLI(t *testing.T) {
	const source = "package p\r\n//line private:200\r\nvar x = `private\r\n🍎 Gitlab` // Github\r\n"
	for _, tc := range []struct {
		extra []string
		want  string
	}{
		{nil, `{"source":"stdin","start_byte":54,"end_byte":60,"line":4,"column":3,"typo":"Gitlab","preferred":"GitLab","rule":"spelling","severity":"high"}`},
		{[]string{"--redact"}, `{"source":"stdin","start_byte":54,"rule":"spelling","severity":"high"}`},
	} {
		args := append([]string{"--prose", "--format=go-strings", "--jsonl", "--stdin", "--fail-on=high"}, tc.extra...)
		out, code := executeCLI(t, args, source)
		if code != 2 || out != tc.want+"\n" {
			t.Fatalf("exit %d, got %q", code, out)
		}
		got := captureCLI(args, source+"func private( {")
		if got.status != 1 || got.stdout != "" || got.stderr == "" || strings.Contains(got.stderr, "private") {
			t.Errorf("%q: %+v", args, got)
		}
	}
}

func TestLineCommentsCLI(t *testing.T) {
	const source = "    \"ExampleConfiguration\", // Edit: Typescript\r\n"
	args := []string{"--prose", "--stdin", "--jsonl", "--fail-on=high"}
	if out, code := executeCLI(t, args, source); code != 0 || out != "" {
		t.Fatalf("Markdown: exit %d, got %q", code, out)
	}
	args = append(args, "--format", "line-comments")
	const want = `{"source":"stdin","start_byte":37,"end_byte":47,"line":1,"column":38,"typo":"Typescript","preferred":"TypeScript","rule":"spelling","severity":"high"}` + "\n"
	if out, code := executeCLI(t, args, source); code != 2 || out != want {
		t.Fatalf("line comments: exit %d, got %q", code, out)
	}
	got := captureCLI(args, source+"\"private")
	if got.status != 1 || got.stdout != "" || got.stderr == "" || strings.Contains(got.stderr, "private") {
		t.Fatalf("invalid fragment: %+v", got)
	}
}
