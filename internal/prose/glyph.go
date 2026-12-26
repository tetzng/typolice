package prose

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Only try these alternatives when the built-in trie has no exact edge.
// An empty replacement drops an invisible character between name bytes.
func glyphOptions(r rune) (kind, letters string) {
	switch r {
	case '\u200b', '\u200c', '\u200d', '\u2060', '\ufeff', '\u00ad':
		return "invisible character", ""
	case '‐', '‑', '‒', '–', '—', '−', '－':
		return "hyphen lookalike", "-"
	case '0':
		return "digit/letter lookalike", "o"
	case '1':
		return "digit/letter lookalike", "il"
	case 'O', 'o':
		return "digit/letter lookalike", "0"
	}
	return "", ""
}

func (n *node) glyph(text string) (*node, int) {
	r, size := utf8.DecodeRuneInString(text)
	kind, letters := glyphOptions(r)
	if kind != "" && letters == "" {
		return n, size
	}
	var next *node
	for i := range len(letters) {
		if child := n.next(letters[i]); child != nil {
			if next != nil {
				return nil, 0 // Ambiguous digit.
			}
			next = child
		}
	}
	return next, size
}

// Glyph requires a preferred name with only ASCII case and glyph changes.
// It returns the first changed glyph's byte offset in the comparison spelling.
func Glyph(key, preferred string) (int, string) {
	first, kind := 0, ""
	j := 0
	for i, r := range key {
		if j == len(preferred) {
			return 0, ""
		}
		want := fold(preferred[j])
		if r < utf8.RuneSelf && fold(key[i]) == want {
			j++
			continue
		}
		category, letters := glyphOptions(r)
		if category == "" || letters != "" && !strings.ContainsRune(letters, rune(want)) {
			return 0, ""
		}
		if kind == "" {
			first, kind = i, category
		}
		if letters != "" {
			j++
		}
	}
	if j != len(preferred) {
		return 0, ""
	}
	return first, kind
}

// GlyphReason locates the changed character in the original spelling.
func (c Comparison) GlyphReason(raw, source, preferred string) string {
	key, edits := c.transform(raw, true)
	i, kind := Glyph(key, preferred)
	pos := edits.original(i)
	r, _ := utf8.DecodeRuneInString(raw[pos:])
	if raw != source {
		cursor := messageCursor{raw: source, value: raw}
		pos = cursor.original(pos)
	}
	return fmt.Sprintf("%s %U at byte %d of match", kind, r, pos)
}
