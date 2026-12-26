package typolice

import (
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Preview returns the prose document with all SafeToFix corrections applied.
// It returns an empty string and an error if it cannot verify the result.
func (c *Checker) Preview(text string) (string, error) {
	return c.preview(text, nil)
}

func (c *Checker) preview(text string, only *Finding) (string, error) {
	if c.prose == nil || c.scanSource != nil {
		return "", errors.New("corrections require plain prose")
	}
	if !utf8.ValidString(text) {
		return "", errors.New("corrections require UTF-8 text")
	}
	for i, r := range text {
		if unicode.IsControl(r) && r != '\t' && r != '\n' && !strings.HasPrefix(text[i:], "\r\n") {
			return "", errors.New("unsupported control character in document")
		}
	}
	ds, issues := c.CheckDocument(text)
	if len(issues) > 0 {
		return "", errors.New("resolve suppression warnings before previewing corrections")
	}
	result, remaining, err := applyCorrections(text, ds, only)
	if err != nil {
		return "", err
	}
	if result == text {
		return text, nil
	}
	got, issues := c.CheckDocument(result)
	if len(issues) > 0 || !slices.Equal(got, remaining) {
		return "", errors.New("corrections would change other suggestions")
	}
	return result, nil
}

// Keep unedited diagnostics at their expected offsets for the second scan.
func applyCorrections(text string, ds []Diagnostic, only *Finding) (string, []Diagnostic, error) {
	var out strings.Builder
	remaining := ds[:0]
	cursor, end := 0, 0
	for _, d := range ds {
		if d.Start < end || d.Start >= d.End || d.End > len(text) || text[d.Start:d.End] != d.Typo {
			return "", nil, errors.New("overlapping or stale diagnostic")
		}
		end = d.End
		if !d.SafeToFix || only != nil && d.Finding != *only {
			delta := out.Len() - cursor
			d.Start += delta
			d.End += delta
			remaining = append(remaining, d)
			continue
		}
		if d.Preferred == "" || d.Preferred == d.Typo || strings.ContainsAny(d.Typo, "\r\n") || strings.ContainsAny(d.Preferred, "\r\n") {
			return "", nil, errors.New("expected a single-line correction")
		}
		out.WriteString(text[cursor:d.Start])
		out.WriteString(d.Preferred)
		cursor = d.End
	}
	if cursor == 0 {
		return text, remaining, nil
	}
	out.WriteString(text[cursor:])
	return out.String(), remaining, nil
}
