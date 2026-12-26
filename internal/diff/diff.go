// Package diff indexes added lines in a Git patch.
package diff

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"math"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

type span struct{ first, last int }

// Lines holds ordered, disjoint ranges in the new file.
type Lines []span

// Overlaps checks the lines occupied by a match starting at line.
// A final LF belongs to the line it terminates.
func (l Lines) Overlaps(line int, match string) bool {
	i := sort.Search(len(l), func(i int) bool { return l[i].last >= line })
	return i < len(l) && l[i].first <= line+strings.Count(strings.TrimSuffix(match, "\n"), "\n")
}

var errPatch = errors.New("expected a Git patch with a/ and b/ paths")

// Read returns the added lines for each selected path. Patch paths are
// lookup keys only. Never use them to open files.
func Read(r io.Reader, paths []string) (map[string]Lines, error) {
	changes := make(map[string]Lines, len(paths))
	// On macOS, Git can precompose a filename returned decomposed by ReadDir.
	// Match the two spellings without changing the selected path we report.
	var names map[string]string
	if runtime.GOOS == "darwin" {
		names = make(map[string]string, len(paths))
	}
	for _, path := range paths {
		changes[path] = nil
		if names != nil {
			key := norm.NFC.String(path)
			if previous, found := names[key]; found && previous != path {
				return nil, errors.New("ambiguous canonically equivalent paths in selection")
			}
			names[key] = path
		}
	}
	var file section
	reader := bufio.NewReaderSize(r, 64<<10)
	ranges := 0
	for {
		prefix, err := reader.ReadSlice('\n')
		if err == io.EOF && len(prefix) == 0 && file.complete() {
			return changes, nil
		}
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) || len(prefix) == 0 {
			return nil, errPatch
		}
		if file.old > 0 || file.new > 0 {
			if lines, ok := changes[file.path]; ok && prefix[0] == '+' {
				if n := len(lines); n > 0 && lines[n-1].last+1 == file.line {
					lines[n-1].last++
				} else {
					ranges++
					if ranges > 1<<20 {
						return nil, errors.New("too many changed line ranges")
					}
					changes[file.path] = append(lines, span{file.line, file.line})
				}
			}
			if !file.consume(prefix[0]) {
				return nil, errPatch
			}
		} else {
			if err != nil && prefix[0] != '@' || !file.header(strings.TrimSuffix(string(prefix), "\n")) {
				return nil, errPatch
			}
			if file.state == newPath && names != nil {
				if path, ok := names[norm.NFC.String(file.path)]; ok {
					file.path = path
				}
			}
			if file.state == newPath && len(changes[file.path]) > 0 {
				return nil, errPatch
			}
		}
		// Skip the rest of a long source line without buffering it.
		for errors.Is(err, bufio.ErrBufferFull) {
			_, err = reader.ReadSlice('\n')
		}
		if err != nil {
			return nil, errPatch
		}
	}
}

type state int

const (
	empty state = iota
	metadata
	noContent
	oldPath
	newPath
	body
)

type section struct {
	state          state
	path           string
	old, new, line int
}

func (s *section) complete() bool {
	return s.state == empty || s.state == noContent || s.state == body && s.old == 0 && s.new == 0
}

func (s *section) consume(marker byte) bool {
	switch marker {
	case '+':
		s.new--
		s.line++
	case '-':
		s.old--
	case ' ':
		s.old--
		s.new--
		s.line++
	case '\\':
		// Git marks a missing final newline after the affected line.
	default:
		return false
	}
	return s.old >= 0 && s.new >= 0
}

func (s *section) header(line string) bool {
	if strings.HasPrefix(line, "diff --git ") && s.complete() {
		*s = section{state: metadata}
		return true
	}
	switch s.state {
	case metadata, noContent:
		switch {
		case strings.HasPrefix(line, "--- "):
			s.state = oldPath
			_, ok := parsePath(line[4:], "a/")
			return ok
		case strings.HasPrefix(line, "new mode "), strings.HasPrefix(line, "deleted file mode "), strings.HasPrefix(line, "new file mode "),
			strings.HasPrefix(line, "rename to "), strings.HasPrefix(line, "copy to "), strings.HasPrefix(line, "Binary files "):
			s.state = noContent
			return true
		}
		return strings.HasPrefix(line, "index ") || strings.HasPrefix(line, "old mode ") ||
			strings.HasPrefix(line, "similarity index ") || strings.HasPrefix(line, "dissimilarity index ") ||
			strings.HasPrefix(line, "rename from ") || strings.HasPrefix(line, "copy from ")
	case oldPath:
		if path, ok := strings.CutPrefix(line, "+++ "); ok {
			s.state = newPath
			s.path, ok = parsePath(path, "b/")
			return ok
		}
	case newPath, body:
		if s.state == body && strings.HasPrefix(line, "\\ ") {
			return true
		}
		fields := strings.SplitN(line, " ", 5)
		if len(fields) < 4 || fields[0] != "@@" || fields[3] != "@@" {
			return false
		}
		_, old, ok := parseRange(fields[1], '-')
		first, count, valid := parseRange(fields[2], '+')
		if !ok || !valid || first < s.line || count > 0 && s.path == "" || old == 0 && count == 0 {
			return false
		}
		s.old, s.new, s.line, s.state = old, count, first, body
		return true
	}
	return false
}

func parsePath(path, prefix string) (string, bool) {
	path = strings.TrimSuffix(path, "\t")
	if path == "/dev/null" {
		return "", true
	}
	if strings.HasPrefix(path, `"`) {
		value, err := strconv.Unquote(path)
		if err != nil {
			return "", false
		}
		path = value
	} else if strings.ContainsRune(path, '\\') {
		// Git quotes paths containing literal backslashes.
		return "", false
	}
	name, ok := strings.CutPrefix(path, prefix)
	return name, ok && name != "." && fs.ValidPath(name) && !strings.ContainsRune(name, '\x00')
}

func parseRange(field string, sign byte) (int, int, bool) {
	if len(field) < 2 || field[0] != sign || strings.ContainsAny(field[1:], "+-") {
		return 0, 0, false
	}
	a, b, hasCount := strings.Cut(field[1:], ",")
	first, err := strconv.Atoi(a)
	if err != nil || first < 0 {
		return 0, 0, false
	}
	count := 1
	if hasCount {
		count, err = strconv.Atoi(b)
	}
	return first, count, err == nil && count >= 0 && first <= math.MaxInt-count && (first != 0 || count == 0)
}
