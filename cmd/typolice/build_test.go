package main

import (
	"io"
	"strings"
	"testing"
)

func TestInstalledVersion(t *testing.T) {
	got := captureCLI([]string{"--version"}, "Github")
	if got.status != 0 || got.stderr != "" || got.stdout != "typolice "+installedVersion()+"\n" || installedVersion() == "" {
		t.Fatalf("version: %+v", got)
	}
	for _, args := range [][]string{
		{"--version", "private"}, {"--file", "missing", "--version"}, {"--version", "--stdin"}, {"--version", "--prose=false"},
	} {
		if v := captureCLI(args, ""); v.status != 1 || v.stdout != "" || v.stderr != "use --version alone\n" {
			t.Errorf("%q: %+v", args, v)
		}
	}
	if v := captureCLI([]string{"--", "--version"}, ""); v != captureCLI([]string{"--text", "--version"}, "") || v.status != 0 || v == got {
		t.Errorf("literal: %+v", v)
	}
}

func TestVersionWriteFailure(t *testing.T) {
	r, w := io.Pipe()
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	if code := run([]string{"--version"}, nil, w, &stderr); code != 1 || stderr.String() != "error writing output\n" {
		t.Errorf("exit %d stderr %q", code, stderr.String())
	}
}
