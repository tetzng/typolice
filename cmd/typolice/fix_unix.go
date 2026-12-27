//go:build linux || darwin

package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

var (
	errChanged  = errors.New("input changed during correction")
	errMetadata = errors.New("cannot verify or preserve file metadata. Use --diff to preview corrections")
)

type fixTarget struct {
	dir    *os.Root
	name   string
	file   *os.File
	info   os.FileInfo
	before string
}

func fixFile(path string, expected []byte, preview func(string) (string, error)) error {
	if err := checkParents(path); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil || !editable(info) {
		return errors.New("expected one owned, writable regular file up to 32 MiB without links or special mode bits")
	}
	parent, name := filepath.Split(path)
	if parent == "" {
		parent = "."
	}
	dir, err := os.OpenRoot(parent)
	if err != nil {
		return errors.New("cannot open input directory")
	}
	defer func() { _ = dir.Close() }()
	t := fixTarget{dir: dir, name: name, info: info}
	if err := t.open(); err != nil {
		return err
	}
	defer func() { _ = t.file.Close() }()
	if expected != nil {
		sum := sha256.Sum256([]byte(t.before))
		if !bytes.Equal(expected, sum[:]) {
			return errors.New("input differs from the expected SHA-256 digest")
		}
	}
	after, err := preview(t.before)
	if err != nil {
		return err
	}
	if len(after) > correctionLimit {
		return errors.New("corrected file exceeds 32 MiB")
	}
	if after == t.before {
		return t.verify()
	}
	return t.replace(strings.NewReader(after), dir.Rename)
}

func editable(info os.FileInfo) bool {
	if info == nil || info.Mode() != info.Mode().Perm() || info.Mode()&0o600 != 0o600 || info.Size() > correctionLimit {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1 && int64(stat.Uid) == int64(os.Geteuid())
}

func sameOwnership(a, b os.FileInfo) bool {
	return editable(b) && a.Sys().(*syscall.Stat_t).Gid == b.Sys().(*syscall.Stat_t).Gid
}

func sameVersion(a, b os.FileInfo) bool {
	return sameOwnership(a, b) && os.SameFile(a, b) && a.Mode() == b.Mode() &&
		a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) &&
		sameChangeTime(a.Sys().(*syscall.Stat_t), b.Sys().(*syscall.Stat_t))
}

func (t *fixTarget) open() error {
	if err := t.verifyPath(); err != nil {
		return err
	}
	f, err := t.dir.OpenFile(t.name, os.O_RDWR|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if err != nil {
		return errors.New("cannot open input for correction")
	}
	opened, err := f.Stat()
	if err != nil || !sameVersion(t.info, opened) {
		_ = f.Close()
		return errChanged
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return errors.New("cannot lock input for correction")
	}
	data, err := io.ReadAll(io.LimitReader(f, correctionLimit+1))
	if err != nil || int64(len(data)) != t.info.Size() {
		_ = f.Close()
		return errors.New("cannot read full input for correction")
	}
	t.file, t.before = f, string(data)
	return nil
}

func (t *fixTarget) verify() error {
	data, err := io.ReadAll(io.NewSectionReader(t.file, 0, correctionLimit+1))
	if err != nil || string(data) != t.before {
		return errChanged
	}
	return t.verifyPath()
}

func (t *fixTarget) verifyPath() error {
	parent := t.dir.Name()
	if err := checkParents(parent); err != nil {
		return err
	}
	current, err := os.Lstat(parent)
	pinned, statErr := t.dir.Stat(".")
	if err != nil || statErr != nil || !os.SameFile(current, pinned) {
		return errChanged
	}
	info, err := t.dir.Lstat(t.name)
	if err != nil || !sameVersion(t.info, info) {
		return errChanged
	}
	return nil
}

func (t *fixTarget) replace(src io.Reader, rename func(string, string) error) error {
	metadata, ok := fixMetadata(t.file.Fd())
	if !ok {
		return errMetadata
	}
	name := ".typolice-" + rand.Text()
	f, err := t.dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return errors.New("cannot create temporary file")
	}
	initial, err := f.Stat()
	if err != nil {
		_ = f.Close()
		// Without an identity, cleanup could remove another writer's file.
		return errors.New("cannot inspect temporary file")
	}
	defer func() {
		if info, err := t.dir.Lstat(name); err == nil && os.SameFile(info, initial) {
			_ = t.dir.Remove(name)
		}
	}()
	if !sameOwnership(t.info, initial) {
		_ = f.Close()
		return errors.New("cannot preserve file ownership")
	}
	if got, ok := fixMetadata(f.Fd()); !ok || got != metadata {
		_ = f.Close()
		return errMetadata
	}
	expected := sha256.New()
	n, err := io.Copy(f, io.TeeReader(src, expected))
	if err == nil {
		err = f.Chmod(t.info.Mode().Perm())
	}
	if err == nil {
		err = f.Sync()
	}
	staged, statErr := f.Stat()
	if got, ok := fixMetadata(f.Fd()); !ok || got != metadata {
		_ = f.Close()
		return errMetadata
	}
	actual := sha256.New()
	if err == nil {
		_, err = io.Copy(actual, io.NewSectionReader(f, 0, correctionLimit+1))
	}
	if errors.Join(err, statErr, f.Close()) != nil || !sameOwnership(t.info, staged) ||
		staged.Size() != n || staged.Mode() != t.info.Mode() || !bytes.Equal(expected.Sum(nil), actual.Sum(nil)) {
		return errors.New("cannot write temporary file")
	}
	if got, ok := fixMetadata(t.file.Fd()); !ok || got != metadata {
		return errMetadata
	}
	if err := t.verify(); err != nil {
		return err
	}
	info, err := t.dir.Lstat(name)
	if err != nil || !sameVersion(staged, info) {
		return errors.New("temporary file changed during correction")
	}
	if err := rename(name, t.name); err != nil {
		return errors.New("cannot replace input file")
	}
	return nil
}
