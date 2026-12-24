package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunLastDictionaryWins(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.json")
	second := filepath.Join(dir, "second.json")
	if err := os.WriteFile(first, []byte(`{"First Storage":["AWS S3"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte(`{"Second Storage":["AWS S3"]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		args      []string
		preferred string
	}{
		{[]string{"--dictionary", first, "--dict", second, "--stdin"}, "Second Storage"},
		{[]string{"--dict", second, "--dictionary", first, "--stdin"}, "First Storage"},
	} {
		got, code := executeCLI(t, tc.args, "AWS S3\n")
		want := "Typo: AWS S3, Preferred: " + tc.preferred + "\nTotal typos found:  1\n"
		if code != 0 || got != want {
			t.Errorf("args %q: got exit %d, output %q, want exit 0, output %q", tc.args, code, got, want)
		}
	}
}
