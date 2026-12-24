package main

import (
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
