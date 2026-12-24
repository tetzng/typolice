package prose

import "strings"

func (m *Matcher) scanLinks(text string, start int, hits []Match, labels *int) []Match {
	for i := start; i < len(text); {
		n := strings.IndexAny(text[i:], "/\\@.[]\r\n")
		if n < 0 {
			break
		}
		i += n
		left, right := address(text, start, i, labels)
		if left == right {
			i++
			continue
		}
		hits = m.scanText(text[:left], start, hits)
		start, i = right, right
	}
	return m.scanText(text, start, hits)
}

func address(text string, start, i int, labels *int) (int, int) {
	left := i
	url, email := false, false
	switch text[i] {
	case '\r', '\n':
		*labels = 0
		return i, i
	case '[', ']':
		for left > 0 && text[left-1] == '\\' {
			left--
		}
		if (i-left)%2 != 0 {
			return i, i
		}
		if text[i] == '[' {
			*labels++
		} else if *labels > 0 {
			*labels--
			if strings.HasPrefix(text[i:], "](") {
				return i + 2, i + 2 + destination(text[i+2:])
			}
		}
		return i, i
	case '.':
		if i == start || !nameByte(text[i-1]) || !knownSuffix(text[i+1:]) {
			return i, i
		}
	case '/', '\\':
		if i > start && text[i-1] == ':' {
			left--
			url = strings.HasPrefix(text[i:], "//")
		}
	case '@':
		if i+1 == len(text) || !word(text[i+1]) {
			return i, i
		}
		domain := i + 1
		for domain < len(text) && (word(text[domain]) || text[domain] == '-') {
			domain++
		}
		email = domain+1 < len(text) && text[domain] == '.' && word(text[domain+1])
	}
	for left > start && (nameByte(text[left-1]) || email && strings.ContainsRune("!#$&'*=?^_{|}`", rune(text[left-1]))) {
		left--
	}
	return left, addressEnd(text, i+1, url)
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

func addressEnd(text string, i int, url bool) int {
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
		case '!', '$', '\'', '*', ',', ';':
			if !url {
				return i
			}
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
	start := len(s) - len(strings.TrimLeft(s, " \t"))
	if strings.HasPrefix(s[start:], "<") {
		end := start + 1 + strings.IndexAny(s[start+1:], "<>\r\n")
		if s[end] != '>' {
			return 0
		}
		return linkEnd(s, end+1)
	}
	depth := 0
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '\r', '\n', '[', ']':
			return 0
		case ' ', '\t':
			if depth != 0 {
				return 0
			}
			return linkEnd(s, i)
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

func linkEnd(s string, i int) int {
	tail := strings.TrimLeft(s[i:], " \t")
	if len(tail) > 0 && len(tail) < len(s)-i && strings.ContainsAny(tail[:1], "\"'(") {
		stop := tail[:1]
		if stop == "(" {
			stop = "()"
		}
		end := 1 + strings.IndexAny(tail[1:], "\r\n"+stop)
		if end == 0 || tail[end] != stop[len(stop)-1] {
			return 0
		}
		tail = strings.TrimLeft(tail[end+1:], " \t")
	}
	if strings.HasPrefix(tail, ")") {
		return len(s) - len(tail)
	}
	return 0
}
