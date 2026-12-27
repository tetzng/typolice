package main

import "syscall"

// Linux exposes POSIX access ACLs through the extended attribute list.
func fixMetadata(fd uintptr) (string, bool) {
	size, _, errno := syscall.Syscall(syscall.SYS_FLISTXATTR, fd, 0, 0)
	return "", errno == 0 && size == 0
}

func sameChangeTime(a, b *syscall.Stat_t) bool {
	return a.Ctim == b.Ctim
}
