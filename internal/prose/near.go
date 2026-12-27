package prose

import (
	"iter"
	"strings"
	"unicode"
)

// NearSpellings indexes one-edit mistakes in active, single-word names.
// An empty value marks a tie and never becomes a suggestion.
func (m *Matcher) NearSpellings() map[string]string {
	index := make(map[string]string)
	add := func(raw, name string) {
		if old, seen := index[raw]; seen && old != name {
			index[raw] = ""
			return
		}
		index[raw] = name
	}
	for name := range m.root.names() {
		if m.localTools[name] {
			continue
		}
		if toolCues[name] != nil {
			// Keep the first and last letters. Vowel omissions can form words such as Rect.
			for i := 1; i < len(name)-1; i++ {
				if strings.IndexByte("aeiou", name[i]) < 0 {
					add(name[:i]+name[i+1:], name)
				}
				if i > 1 && name[i-1] != name[i] {
					add(name[:i-1]+name[i:i+1]+name[i-1:i]+name[i+1:], name)
				}
			}
			continue
		}
		if len(name) < 6 || len(name) > 32 || !lettersOnly(name) {
			continue
		}
		for i := range len(name) {
			add(name[:i]+name[i+1:], name)
			add(name[:i+1]+name[i:], name)
			// A repeated letter can precede the shift to uppercase.
			if i > 0 && name[i-1] >= 'a' && name[i] <= 'Z' {
				add(name[:i]+string(fold(name[i]))+name[i:], name)
			}
			if i > 0 && name[i-1] != name[i] {
				add(name[:i-1]+name[i:i+1]+name[i-1:i]+name[i+1:], name)
			}
		}
	}
	for raw, name := range index {
		if toolCues[name] != nil {
			continue
		}
		// Keep a distinctive capital inside the word to avoid ordinary prose.
		if !strings.ContainsFunc(raw[1:], unicode.IsUpper) || !strings.ContainsFunc(raw, unicode.IsLower) {
			delete(index, raw)
		}
	}
	for name := range m.root.names() {
		delete(index, name)
	}
	for name := range m.CustomNames() {
		delete(index, name)
	}
	return index
}

func lettersOnly(name string) bool {
	for i := range len(name) {
		if c := fold(name[i]); c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}

// CustomNames returns the preferred names of active overlay aliases.
func (m *Matcher) CustomNames() iter.Seq[string] {
	return func(yield func(string) bool) {
		for name := range m.literal.names() {
			if !yield(name) {
				return
			}
		}
		for _, group := range m.normalized {
			for name := range group.literal.names() {
				if !yield(name) {
					return
				}
			}
		}
	}
}

func (n *node) names() iter.Seq[string] {
	return func(yield func(string) bool) {
		stack := []*node{n}
		for len(stack) > 0 {
			last := len(stack) - 1
			current := stack[last]
			stack = stack[:last]
			if current.term != nil && !yield(current.term.preferred) {
				return
			}
			for _, e := range current.edges {
				stack = append(stack, e.child)
			}
		}
	}
}
