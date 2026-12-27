//go:build !linux && !darwin

package main

import (
	"io/fs"
	"os"
	"strings"
	"testing"
)

func TestFixUnsupported(t *testing.T) {
	t.Chdir(t.TempDir())
	const text = "private Chat GPT\r\n"
	path := projectFile(t, ".", "private.md", text)
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	got := captureCLI([]string{"--prose", "--fix", "--file", path}, "")
	if got.status != 1 || got.stdout != "" || !strings.Contains(got.stderr, "--diff") || strings.Contains(got.stderr, "private") {
		t.Fatalf("expected a private refusal with preview guidance, got %+v", got)
	}
	preview := captureCLI([]string{"--prose", "--diff", "--file", path}, "")
	if preview.status != 0 || !strings.Contains(preview.stdout, "+private ChatGPT") {
		t.Fatalf("preview unavailable: %+v", preview)
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("replaced or touched the original")
	}
	data, err := fs.ReadFile(os.DirFS("."), path)
	if err != nil || string(data) != text {
		t.Fatal("changed the original bytes")
	}
	if files, err := os.ReadDir("."); err != nil || len(files) != 1 {
		t.Fatal("left temporary files")
	}
}
