package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tetzng/typolice"
)

const (
	baselineVersion = "typolice-baseline-v1 "
	maxBaselineRows = 1 << 16
	maxBaselineHits = 1 << 20
	identitySize    = sha256.Size * 2
)

type baseline struct {
	emit      bool
	counts    map[string]int
	remaining map[string]int
	total     int
}

// Each path has one pool of counts, even when --file selects it twice.
func baselinePaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	unique := paths[:0]
	for _, path := range paths {
		key := filepath.ToSlash(path)
		if !seen[key] {
			seen[key] = true
			unique = append(unique, path)
		}
	}
	return unique
}

func (b *baseline) add(key string, n int) error {
	if n > maxBaselineHits-b.total {
		return errors.New("baseline exceeds 1048576 suggestions")
	}
	b.total += n
	b.counts[key] += n
	if len(b.counts) > maxBaselineRows {
		return errors.New("baseline exceeds 65536 distinct rows")
	}
	return nil
}

func (b *baseline) write(w io.Writer) error {
	if _, err := fmt.Fprintf(w, "%s%d\n", baselineVersion, len(b.counts)); err != nil {
		return err
	}
	for _, key := range slices.Sorted(maps.Keys(b.counts)) {
		if _, err := fmt.Fprintf(w, "%s %d\n", key, b.counts[key]); err != nil {
			return err
		}
	}
	return nil
}

func (b *baseline) load(path string) error {
	const limit = 9 << 20
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return errors.New("expected a regular baseline file up to 9 MiB")
	}
	f, err := os.Open(path) // #nosec G304 -- The caller selects this file with --baseline.
	if err != nil {
		return errors.New("cannot open baseline")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if errors.Join(err, f.Close()) != nil || len(data) > limit {
		return errors.New("cannot read baseline")
	}
	invalid := errors.New("invalid or unsupported baseline")
	header, rows, ok := strings.Cut(string(data), "\n")
	if !ok {
		return invalid
	}
	b.remaining = make(map[string]int)
	var previous string
	for line := range strings.Lines(rows) {
		key, value, ok := strings.Cut(line, " ")
		if !ok || len(key) != 2*identitySize || key <= previous || strings.Trim(key, "0123456789abcdef") != "" {
			return invalid
		}
		n, err := strconv.Atoi(strings.TrimSuffix(value, "\n"))
		if err != nil || n <= 0 || value != strconv.Itoa(n)+"\n" {
			return invalid
		}
		if err := b.add(key, n); err != nil {
			return err
		}
		b.remaining[key[:identitySize]] += n
		previous = key
	}
	if header != baselineVersion+strconv.Itoa(len(b.counts)) {
		return invalid
	}
	return nil
}

// Hash each starting line once, even on long lines with many suggestions.
func baselineKey(path string, data []byte) func(typolice.Diagnostic) string {
	path = filepath.ToSlash(path)
	var end int
	var line [sha256.Size]byte
	return func(d typolice.Diagnostic) string {
		if d.Start >= end {
			start := end + bytes.LastIndexByte(data[end:d.Start], '\n') + 1
			text, _, _ := bytes.Cut(data[start:], []byte{'\n'})
			end = start + len(text) + 1
			line = sha256.Sum256(bytes.TrimSuffix(text, []byte{'\r'}))
		}
		id := fmt.Sprintf("%q %q %q %q %q", path, d.RuleID, d.Confidence, d.Typo, d.Preferred)
		identity := sha256.Sum256([]byte(id))
		context := sha256.Sum256(append(identity[:], line[:]...))
		return fmt.Sprintf("%x%x", identity, context)
	}
}

func (b *baseline) scan(checker *typolice.Checker, path string, r io.Reader, visit func(typolice.Diagnostic, typolice.Position) error) (bool, []typolice.SuppressionIssue, error) {
	const limit = 32 << 20
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return false, nil, err
	}
	if len(data) > limit {
		return false, nil, errors.New("baseline input exceeds 32 MiB")
	}
	keyFor := baselineKey(path, data)
	if b.emit {
		return checker.Scan(bytes.NewReader(data), func(d typolice.Diagnostic) error {
			return b.add(keyFor(d), 1)
		})
	}

	// Reserve unchanged lines before spending any leftover counts on edits.
	// Otherwise an insertion could hide the new typo and report the old one.
	reserved := make(map[string]int)
	_, _, err = checker.Scan(bytes.NewReader(data), func(d typolice.Diagnostic) error {
		key := keyFor(d)
		if b.counts[key] > 0 && b.remaining[key[:identitySize]] > 0 {
			b.counts[key]--
			b.remaining[key[:identitySize]]--
			reserved[key]++
		}
		return nil
	})
	if err != nil {
		return false, nil, err
	}
	keyFor = baselineKey(path, data)
	return checker.ScanLocated(bytes.NewReader(data), func(d typolice.Diagnostic, pos typolice.Position) error {
		key := keyFor(d)
		id := key[:identitySize]
		switch {
		case reserved[key] > 0:
			reserved[key]--
		case b.remaining[id] > 0:
			b.remaining[id]--
		default:
			return visit(d, pos)
		}
		return nil
	})
}
