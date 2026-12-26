package typolice

import (
	"errors"
	"strings"
	"unicode/utf16"
)

// EditorSelection pairs a finding with the buffer version that produced it.
type EditorSelection struct {
	Version int64
	Finding Finding
}

// EditorEdit replaces one range on a single line. Line is zero-based.
// Start and End count UTF-16 code units from the line start. End is exclusive.
type EditorEdit struct {
	Version          int64
	Line, Start, End int
	NewText          string
}

// EditorEdit rechecks the selected finding against the current UTF-8 buffer.
// Apply the edit only while the same buffer still has the returned version.
func (c *Checker) EditorEdit(text string, version int64, selected EditorSelection) (EditorEdit, error) {
	if version != selected.Version {
		return EditorEdit{}, errors.New("buffer version changed")
	}
	f := selected.Finding
	result, err := c.preview(text, &f)
	if err != nil {
		return EditorEdit{}, err
	}
	if result == text {
		return EditorEdit{}, errors.New("selection does not match a safe correction")
	}
	prefix := text[:f.Start]
	start := utf16Len(prefix[strings.LastIndexByte(prefix, '\n')+1:])
	return EditorEdit{
		Version: version,
		Line:    strings.Count(prefix, "\n"),
		Start:   start,
		End:     start + utf16Len(f.Typo),
		NewText: f.Preferred,
	}, nil
}

func utf16Len(text string) int {
	n := 0
	for _, r := range text {
		n += utf16.RuneLen(r)
	}
	return n
}
