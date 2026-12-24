package prose

import "strings"

func (m *Matcher) scanLinks(text string, start int, hits []Match) []Match {
	for i := start; i < len(text); {
		n := strings.IndexAny(text[i:], "/\\@.]")
		if n < 0 {
			break
		}
		i += n
		left, right := address(text, start, i)
		if left == right {
			i++
			continue
		}
		hits = m.scanText(text[:left], start, hits)
		start, i = right, right
	}
	return m.scanText(text, start, hits)
}

func address(text string, start, i int) (int, int) {
	left := i
	switch text[i] {
	case ']':
		if strings.HasPrefix(text[i:], "](") {
			return i + 2, i + 2 + destination(text[i+2:])
		}
		return i, i
	case '.':
		if i == start || !nameByte(text[i-1]) || !knownSuffix(text[i+1:]) {
			return i, i
		}
	case '/', '\\':
		if i > start && text[i-1] == ':' {
			left--
		}
	case '@':
		if i+1 == len(text) || !word(text[i+1]) {
			return i, i
		}
	}
	for left > start && nameByte(text[left-1]) {
		left--
	}
	return left, addressEnd(text, i+1)
}

func nameByte(c byte) bool {
	return word(c) || c == '.' || c == '-' || c == '+' || c == '%' || c == '~'
}

func knownSuffix(s string) bool {
	n := 0
	for n < len(s) && word(s[n]) {
		n++
	}
	switch strings.ToLower(s[:n]) {
	case "com", "net", "org", "dev", "io", "test", "go", "md", "txt", "json", "yaml", "yml", "html", "png":
		return true
	}
	return false
}

func addressEnd(text string, i int) int {
	depth := 0
	for ; i < len(text); i++ {
		switch text[i] {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return i
			}
			depth--
		case '/', '\\', '@', ':', '?', '=', '#', '&':
		default:
			if !nameByte(text[i]) {
				return i
			}
		}
	}
	return i
}

func destination(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\r', '\n', '[', ']':
			return 0
		case '\\':
			if i+1 < len(s) && (s[i+1] == '(' || s[i+1] == ')') {
				i++
			}
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return 0
}
