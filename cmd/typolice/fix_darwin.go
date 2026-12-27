package main

import (
	"syscall"
	"unsafe"
)

func fixMetadata(fd uintptr) (string, bool) {
	var stat syscall.Stat_t
	if err := syscall.Fstat(int(fd), &stat); err != nil || stat.Flags != 0 {
		return "", false
	}
	// macOS stores ACLs separately from the extended attribute list. Request
	// ATTR_CMN_EXTENDED_SECURITY and accept only an empty attrreference_t.
	const extendedSecurity = 0x00400000
	attrs := struct {
		Count, Reserved                       uint16
		Common, Volume, Directory, File, Fork uint32
	}{Count: 5, Common: extendedSecurity}
	var acl struct{ Size, Offset, Length uint32 }
	_, _, errno := syscall.Syscall6(syscall.SYS_FGETATTRLIST, fd,
		uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&acl)), unsafe.Sizeof(acl), 0, 0) // #nosec G103 -- Fixed Darwin attrlist and bounded result buffer.
	if errno != 0 || uintptr(acl.Size) != unsafe.Sizeof(acl) || acl.Length != 0 {
		return "", false
	}

	// macOS may attach provenance to every new file. Allow only an exact
	// match between the original and the temporary file, including the value.
	const provenance = "com.apple.provenance\x00"
	var name [len(provenance)]byte
	n, _, errno := syscall.Syscall6(syscall.SYS_FLISTXATTR, fd,
		uintptr(unsafe.Pointer(&name)), uintptr(len(name)), 0, 0, 0) // #nosec G103 -- The kernel receives the exact array length.
	if errno != 0 || n == 0 {
		return "", errno == 0
	}
	if n != uintptr(len(name)) || string(name[:]) != provenance {
		return "", false
	}
	var value [256]byte
	n, _, errno = syscall.Syscall6(syscall.SYS_FGETXATTR, fd,
		uintptr(unsafe.Pointer(&name)), uintptr(unsafe.Pointer(&value)), uintptr(len(value)), 0, 0) // #nosec G103 -- Verified NUL-terminated name and bounded value.
	if errno != 0 || n == 0 || n > uintptr(len(value)) {
		return "", false
	}
	return string(value[:n]), true
}

func sameChangeTime(a, b *syscall.Stat_t) bool {
	return a.Ctimespec == b.Ctimespec
}
