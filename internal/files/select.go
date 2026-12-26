// Package files selects repository inputs relative to the working directory.
package files

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
)

type patterns map[string]bool

func compile(values []string) (patterns, error) {
	p := make(patterns)
	for _, value := range values {
		if !fs.ValidPath(value) || value == "." || strings.ContainsAny(value, "\\\x00:") {
			return nil, errors.New("expected a slash-separated glob relative to the working directory")
		}
		for part := range strings.SplitSeq(value, "/") {
			if _, err := path.Match(part, ""); err != nil {
				return nil, err
			}
		}
		p[value] = true
	}
	return p, nil
}

func (p patterns) match(name string, dir bool) (bool, patterns) {
	var next patterns
	if dir {
		next = make(patterns)
	}
	matched := false
	for pattern := range p {
		head, rest, more := strings.Cut(pattern, "/")
		// ** consumes zero directories here and can also recur in a child.
		if head == "**" && dir {
			next[pattern] = true
		}
		for head == "**" && more {
			head, rest, more = strings.Cut(rest, "/")
		}
		if ok, _ := path.Match(head, name); !ok {
			continue
		}
		if !more {
			matched = true
		} else if dir {
			next[rest] = true
		}
	}
	return matched, next
}

// Selection records matching files and their identities before any content reads.
type Selection struct {
	root     *os.Root
	selected map[string]fs.FileInfo
	Excluded int
}

// Select prunes unrelated directories and applies exact project exclusions via skip.
func Select(root *os.Root, include, exclude []string, skip func(string) bool) (*Selection, error) {
	want, err := compile(include)
	if err != nil {
		return nil, err
	}
	omit, err := compile(exclude)
	if err != nil {
		return nil, err
	}
	s := &Selection{root: root, selected: make(map[string]fs.FileInfo)}
	return s, s.walk(".", want, omit, skip)
}

func (s *Selection) walk(dir string, want, omit patterns, skip func(string) bool) error {
	if _, err := s.lstat(dir); err != nil {
		return err
	}
	entries, err := fs.ReadDir(s.root.FS(), dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		full := path.Join(dir, name)
		match, child := want.match(name, entry.IsDir())
		excluded, childOmit := omit.match(name, entry.IsDir())
		if entry.IsDir() {
			switch name {
			case ".git", "vendor", "node_modules", "generated":
				continue
			}
			if len(child) != 0 && !excluded {
				if err := s.walk(full, child, childOmit, skip); err != nil {
					return err
				}
			}
			continue
		}
		if !match {
			continue
		}
		if excluded || !entry.Type().IsRegular() || skip(full) || name == ".git" || strings.Contains(name, ".generated.") || strings.Contains(name, ".gen.") {
			s.Excluded++
			continue
		}
		info, err := s.lstat(full)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			s.Excluded++
			continue
		}
		s.selected[full] = info
	}
	return nil
}

// Paths returns unique candidate paths in lexical order.
func (s *Selection) Paths() []string {
	return slices.Sorted(maps.Keys(s.selected))
}

// Root.Lstat follows intermediate links. Check each path component in order.
func (s *Selection) lstat(name string) (fs.FileInfo, error) {
	for i, r := range name {
		if r != '/' {
			continue
		}
		parent, err := s.root.Lstat(name[:i])
		if err != nil {
			return nil, err
		}
		if !parent.IsDir() {
			return nil, errors.New("directory changed during selection")
		}
	}
	info, err := s.root.Lstat(name)
	if err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return nil, errors.New("path changed to a symbolic link")
	}
	return info, err
}

type document struct {
	io.Reader
	io.Closer
}

// Open returns a nil reader for binary or generated content.
func (s *Selection) Open(name string) (io.ReadCloser, error) {
	before, err := s.lstat(name)
	if err != nil {
		return nil, err
	}
	if !os.SameFile(before, s.selected[name]) {
		return nil, errors.New("file changed since selection")
	}
	f, err := s.root.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !os.SameFile(info, s.selected[name]) {
		err = errors.New("file changed since selection")
	}
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}

	const probe = 8192
	r := bufio.NewReaderSize(f, probe)
	head, err := r.Peek(probe)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, errors.Join(err, f.Close())
	}
	if bytes.IndexByte(head, 0) >= 0 || generated(head) {
		return nil, f.Close()
	}
	return document{r, f}, nil
}

func generated(head []byte) bool {
	for line := range bytes.Lines(head) {
		line = bytes.TrimSpace(line)
		if bytes.HasPrefix(line, []byte("// Code generated ")) && bytes.HasSuffix(line, []byte(" DO NOT EDIT.")) {
			return true
		}
	}
	return false
}
