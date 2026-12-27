package main

import (
	"os/exec"
	"testing"
)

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
