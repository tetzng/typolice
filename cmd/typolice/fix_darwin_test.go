package main

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

func TestFixPreservesHiddenFile(t *testing.T) {
	t.Chdir(t.TempDir())
	const text = "Chat GPT"
	path := projectFile(t, ".", metadataFixture, text)
	if err := exec.Command("/usr/bin/chflags", "hidden", metadataFixture).Run(); err != nil {
		t.Fatal(err)
	}
	before := checkFile(t, path, text)
	flags := before.Sys().(*syscall.Stat_t).Flags
	got := captureCLI([]string{"--prose", "--fix", "--file", path}, "")
	after := checkFile(t, path, text)
	if got.status != 1 || flags == 0 || after.Sys().(*syscall.Stat_t).Flags != flags || !os.SameFile(before, after) {
		t.Fatal("expected refusal with the original file and flags intact")
	}
}

func addFixACL(t *testing.T) {
	t.Helper()
	if err := exec.Command("/bin/chmod", "+a", "everyone deny execute", metadataFixture).Run(); err != nil {
		t.Fatal(err)
	}
}

func addFixAttribute(t *testing.T) {
	t.Helper()
	if err := exec.Command("/usr/bin/xattr", "-w", "user.private", "private", metadataFixture).Run(); err != nil {
		t.Fatal(err)
	}
}

func addFixDefaultACL(t *testing.T) {
	t.Helper()
	if err := exec.Command("/bin/chmod", "+a", "everyone allow read,file_inherit,only_inherit", ".").Run(); err != nil {
		t.Fatal(err)
	}
}
