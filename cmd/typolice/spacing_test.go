package main

import "testing"

func TestJapaneseSpacingCLI(t *testing.T) {
	const source = `{"private":["Git\u0048ubを", "3\u4ef6", "「 GitHub 」","{{GitHubを}}"]}`
	args := []string{"--prose", "--check", "ja-space", "--check", "counter-space", "--check", "ja-punctuation", "--format=json", "--jsonl", "--stdin", "--fail-on=review"}
	const want = `{"source":"stdin","start_byte":13,"rule":"ja-space","severity":"review"}
{"source":"stdin","start_byte":31,"rule":"counter-space","severity":"review"}
{"source":"stdin","start_byte":42,"rule":"ja-punctuation","severity":"review"}
{"source":"stdin","start_byte":52,"rule":"ja-punctuation","severity":"review"}
`
	if got, code := executeCLI(t, append(args, "--redact"), source); code != 2 || got != want {
		t.Fatalf("exit %d, got %q", code, got)
	}
}
