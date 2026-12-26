package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRunProse(t *testing.T) {
	tests := []struct{ input, want string }{
		{"myGithubClient、Githubで、Github's、AWS S3bucket", "Typo: Github, Preferred: GitHub\nTypo: Github, Preferred: GitHub\nTotal typos found:  2\n"},
		{"Git\xffHub Chat\r\nGPT gcp ChatGPT Amazon EC2 Auto Scaling AWS Example Service C hatG PT S3", "No typos found.\n"},
		{
			"aws  s3 buckets、Amazon Lambda、AWS EC2 Auto Scaling",
			"Typo: aws  s3, Preferred: Amazon S3\n" +
				"Typo: Amazon Lambda, Preferred: AWS Lambda\n" +
				"Typo: AWS EC2 Auto Scaling, Preferred: Amazon EC2 Auto Scaling\nTotal typos found:  3\n",
		},
	}
	for _, tc := range tests {
		if got, code := executeCLI(t, []string{"--prose", "--stdin"}, tc.input); code != 0 || got != tc.want {
			t.Errorf("%q: exit %d, got %q want %q", tc.input, code, got, tc.want)
		}
	}
}

func TestRunProseDictionary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.json")
	if err := os.WriteFile(path, []byte(`{"Team":["Github","gIt hUb","MyService"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, code := executeCLI(t, []string{"--prose", "--dict", path, "--text", "myGithubClient gIt hUb myservice CHATGPT"}, "")
	want := "Typo: Github, Preferred: Team\nTypo: gIt hUb, Preferred: Team\nTypo: CHATGPT, Preferred: ChatGPT\nTotal typos found:  3\n"
	if code != 0 || got != want {
		t.Fatalf("exit %d, got %q want %q", code, got, want)
	}
}

func TestRunProseOverlayValidation(t *testing.T) {
	dict := func(data string) string {
		path := filepath.Join(t.TempDir(), "custom.json")
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	chain := dict(`{"chAt   gPt":["prod-forge"]}`)
	cycle := dict(`{"chAt   gPt":["ChatGPT"]}`)
	override := dict(`{"Forge":["prod-forge"]}`)
	partial := dict(`{"chAt   gPt Team":["prod-forge"]}`)
	const rule = "dictionary 1, sorted key 1, alias 1"
	for _, tc := range []struct {
		args             []string
		wantOut, wantErr string
	}{
		{[]string{"--prose", "--dict", chain}, "", "dictionary chain: " + rule + " -> built-in prose rule\n"},
		{[]string{"--prose", "--dict", cycle}, "", "dictionary cycle: " + rule + " -> built-in prose rule -> " + rule + "\n"},
		{[]string{"--prose", "--dict", chain, "--dict", override}, "Typo: prod-forge, Preferred: Forge\nTotal typos found:  1\n", ""},
		{[]string{"--prose", "--dict", partial}, "Typo: prod-forge, Preferred: chAt   gPt Team\nTotal typos found:  1\n", ""},
		{[]string{"--dict", chain}, "Typo: prod-forge, Preferred: chAt   gPt\nTotal typos found:  1\n", ""},
	} {
		var out, stderr bytes.Buffer
		code := run(append(tc.args, "prod-forge"), nil, &out, &stderr)
		wantCode := 0
		if tc.wantErr != "" {
			wantCode = 1
		}
		if code != wantCode || out.String() != tc.wantOut || stderr.String() != tc.wantErr {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", tc.args, code, out.String(), stderr.String())
		}
	}
}

func TestProseSuppressionOutput(t *testing.T) {
	const note = "<!-- typolice:ignore-next-line spelling -- private Github -->\n"
	for _, tc := range []struct{ input, want string }{
		{"Chat GPT\n\nChat GPT", "Typo: Chat GPT, Preferred: ChatGPT\nTotal typos found:  1\n"},
		{"ChatGPT", "Line 1: unused suppression\nNo typos found.\n"},
	} {
		if got, code := executeCLI(t, []string{"--prose", "--stdin"}, note+tc.input); code != 0 || got != tc.want {
			t.Errorf("exit %d, output %q", code, got)
		}
	}
	got, code := executeCLI(t, []string{"--prose", "--explain", "--stdin"}, note+"ChatGPT")
	if code != 0 || got != "Line 1: unused suppression\nTotal suggestions: 0\n" {
		t.Errorf("exit %d, output %q", code, got)
	}
}

func TestProseProjectDocuments(t *testing.T) {
	t.Chdir(t.TempDir())
	projectFile(t, ".", "project.json", `{"allow":{"VS Code":["VSCode"]},"rules":{"spelling":"review"}}`)
	projectFile(t, ".", "guide.md", "$ echo Github\naws s3 cp local s3://bucket/\n"+
		"[Gitlab](https://github.com/Github) `Github` VSCode\n"+
		"<!-- typolice:ignore-next-line spelling -- example -->\nGithub AWS S3\n")
	args := []string{"--prose", "--config", "project.json", "--explain", "--file", "guide.md", "--stdin-filename", "draft.md"}
	got, code := executeCLI(t, args, "Github\n```\nGithub")
	const want = `== file[1]: guide.md ==
[review spelling] "Gitlab" -> "GitLab" (letter case)
[high aws-prefix] "AWS S3" -> "Amazon S3" (S3 uses the Amazon prefix)
Total suggestions: 2

== stdin: draft.md ==
[review spelling] "Github" -> "GitHub" (letter case)
Total suggestions: 1
`
	if code != 0 || got != want {
		t.Fatalf("exit %d, got %q want %q", code, got, want)
	}
}
