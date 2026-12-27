package main

import (
	"encoding/binary"
	"syscall"
	"testing"
)

func addFixACL(t *testing.T) {
	t.Helper()
	setFixACL(t, metadataFixture, "system.posix_acl_access")
}

func addFixDefaultACL(t *testing.T) {
	t.Helper()
	setFixACL(t, ".", "system.posix_acl_default")
}

func setFixACL(t *testing.T, path, name string) {
	t.Helper()
	// Linux POSIX ACL v2. A named user with an empty mask keeps mode 0600.
	const undefined = 0xffffffff
	acl := binary.LittleEndian.AppendUint32(nil, 2)
	for _, entry := range []struct {
		tag, perm uint16
		id        uint32
	}{
		{1, 6, undefined},
		{2, 4, 65534},
		{4, 0, undefined},
		{16, 0, undefined},
		{32, 0, undefined},
	} {
		acl = binary.LittleEndian.AppendUint16(acl, entry.tag)
		acl = binary.LittleEndian.AppendUint16(acl, entry.perm)
		acl = binary.LittleEndian.AppendUint32(acl, entry.id)
	}
	if err := syscall.Setxattr(path, name, acl, 0); err != nil {
		t.Fatal(err)
	}
}

func addFixAttribute(t *testing.T) {
	t.Helper()
	if err := syscall.Setxattr(metadataFixture, "user.private", []byte("private"), 0); err != nil {
		t.Fatal(err)
	}
}
