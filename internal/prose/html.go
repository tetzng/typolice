package prose

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// ScanHTML visits source ranges before the tokenizer decodes references or
// normalizes newlines. An unclosed protected element hides its remaining text.
func (m *Matcher) ScanHTML(source string) ([]Match, []Directive) {
	z := html.NewTokenizer(strings.NewReader(source))
	var hits []Match
	var directives []Directive
	var blocked string
	headHits, headDirectives := -1, 0
	depth, offset := 0, 0
	for {
		kind := z.Next()
		start := offset
		offset += len(z.Raw())
		switch kind {
		case html.ErrorToken:
			return hits, directives
		case html.TextToken:
			if depth == 0 {
				hits = m.scanHTMLText(source[start:offset], start, hits)
			}
		case html.CommentToken:
			if depth == 0 {
				if d, ok := directive(source, start); ok {
					directives = append(directives, d)
				}
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			if depth > 0 && string(name) == blocked {
				depth--
			} else if depth == 0 && string(name) == "head" && headHits >= 0 {
				hits = hits[:headHits]
				directives = directives[:headDirectives]
				headHits = -1
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, more := z.TagName()
			tag := string(name)
			if kind == html.SelfClosingTagToken && (tag == "svg" || tag == "math") {
				continue
			}
			if depth > 0 {
				if tag == blocked {
					depth++
				}
				continue
			}
			hidden, image := false, tag == "img" || tag == "area"
			for more {
				key, value, next := z.TagAttr()
				more = next
				switch string(key) {
				case "hidden":
					hidden = true
				case "type":
					image = image || tag == "input" && strings.EqualFold(string(value), "image")
				}
			}
			switch tag {
			case "head":
				// Both </head> and <body> can be omitted. Protect metadata
				// elements individually and discard the rest on explicit close.
				headHits, headDirectives = len(hits), len(directives)
			case "code", "pre", "script", "style", "template", "noscript", "iframe", "noembed", "noframes", "title", "textarea", "xmp", "plaintext":
				blocked, depth = tag, 1
			case "img", "area", "input":
				if image && !hidden {
					if left, right := altRange(source[start:offset], len(tag)+1); left < right {
						hits = m.scanHTMLText(source[start+left:start+right], start+left, hits)
					}
				}
			case "base", "br", "col", "embed", "hr", "link", "meta", "param", "source", "track", "wbr":
				// Void elements have no children to hide.
			default:
				if hidden {
					blocked, depth = tag, 1
				}
			}
		}
	}
}

// TagAttr returns a decoded value without its location. Walk complete
// attributes in order so an identical src or a quoted "alt=" cannot win.
var attribute = regexp.MustCompile(`^\s*([^\s=/>]+)(?:\s*=\s*("[^"]*"|'[^']*'|[^\s>]+))?`)

func altRange(raw string, start int) (int, int) {
	for start < len(raw) {
		loc := attribute.FindStringSubmatchIndex(raw[start:])
		if loc == nil {
			break
		}
		if strings.EqualFold(raw[start+loc[2]:start+loc[3]], "alt") {
			if loc[4] < 0 {
				break
			}
			left, right := start+loc[4], start+loc[5]
			if raw[left] == '"' || raw[left] == '\'' {
				return left + 1, right - 1
			}
			return left, right
		}
		start += loc[1]
	}
	return 0, 0
}

var reference = regexp.MustCompile(`^&(?:[A-Za-z][A-Za-z0-9]*;|#(?:[xX][0-9A-Fa-f]+|[0-9]+);?)`)

func (m *Matcher) scanHTMLText(raw string, start int, hits []Match) []Match {
	text, edits := m.comparison.transform(raw, true)
	doc := document{Matcher: m, source: raw, edits: edits, html: true}
	first := len(hits)
	hits = doc.scanInline(text, 0, hits, nil)
	for i := first; i < len(hits); i++ {
		hits[i].Start = start + edits.original(hits[i].Start)
		hits[i].End = start + edits.original(hits[i].End)
	}
	return hits
}
