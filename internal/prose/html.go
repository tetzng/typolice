package prose

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// ScanHTML visits source ranges before the tokenizer decodes references or
// normalizes newlines. An unclosed protected element hides its remaining text.
func (m *Matcher) ScanHTML(source string) ([]Match, []Directive, error) {
	z := html.NewTokenizer(strings.NewReader(source))
	var hits []Match
	var directives []Directive
	var blocked, optional string
	beforeBody := true
	headHits, headDirectives := -1, 0
	depth, foreignDepth, offset := 0, 0, 0
	objects := 0
	quotes, blockquotes := 0, 0
	for {
		foreign := foreignDepth > objects
		z.AllowCDATA(foreign)
		kind := z.Next()
		start := offset
		offset += len(z.Raw())
		switch kind {
		case html.ErrorToken:
			return hits, directives, nil
		case html.TextToken:
			if depth == 0 && optional == "" {
				if beforeBody && strings.Trim(source[start:offset], " \t\r\n\f") != "" {
					beforeBody = false
				}
				raw, context := source[start:offset], htmlText
				if foreign && strings.HasPrefix(raw, "<![CDATA[") {
					start += len("<![CDATA[")
					raw = strings.TrimSuffix(source[start:offset], "]]>")
					context = htmlCDATA
				}
				hits = m.scanHTMLText(raw, start, context, quotes+blockquotes > 0, hits)
			}
		case html.CommentToken:
			if depth == 0 && optional == "" && (!beforeBody || headHits < 0) {
				if d, ok := directive(source, start); ok {
					directives = append(directives, d)
				}
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if foreignDepth > 0 && (tag == "svg" || tag == "math") {
				foreignDepth--
			} else if tag == "foreignobject" && objects > 0 {
				objects--
			}
			if depth > 0 {
				if tag == blocked {
					depth--
				}
				continue
			}
			if optional != "" {
				if tag == optional {
					optional = ""
					continue
				}
				if optional != "p" && !slices.Contains(optionalEnds[optional].parents, tag) {
					continue
				}
				optional = ""
			}
			if tag == "q" && quotes > 0 {
				quotes--
			}
			if tag == "blockquote" && blockquotes > 0 {
				blockquotes--
			}
			if m.reference != nil {
				m.htmlBreak(tag, start)
			}
			if tag == "head" && headHits >= 0 {
				// An explicit close discards stray text inside the head.
				beforeBody = false
				quotes, blockquotes = 0, 0
				hits = hits[:headHits]
				if m.resetHead != nil {
					m.resetHead()
				}
				directives = directives[:headDirectives]
				headHits = -1
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, more := z.TagName()
			tag := string(name)
			foreignRoot := tag == "svg" || tag == "math"
			if foreign {
				// SVG and MathML use CDATA, even in script, style and title.
				// A closing tag inside that text must not end the element.
				z.NextIsNotRawText()
			}
			if kind == html.SelfClosingTagToken && (foreignRoot || foreign) && !voidElement(tag) {
				continue
			}
			if foreignRoot {
				foreignDepth++
			} else if foreign && tag == "foreignobject" {
				objects++
			}
			if depth > 0 {
				if tag == blocked {
					depth++
				}
				continue
			}
			if optional != "" && slices.Contains(optionalEnds[optional].siblings, tag) {
				optional = ""
			}
			if optional != "" {
				// A nested list or table owns its own optional end tags.
				// Skip each explicitly closed child as a single unit.
				if _, ok := optionalEnds[tag]; !ok && !voidElement(tag) {
					blocked, depth = tag, 1
				}
				continue
			}
			if beforeBody && tag != "html" {
				switch tag {
				case "head", "base", "link", "meta", "title", "noscript", "noframes", "script", "style", "template":
					// Metadata can start the head even without a <head> tag.
					if headHits < 0 {
						headHits, headDirectives = len(hits), len(directives)
					}
				default:
					beforeBody = false
				}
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
			if !hidden {
				switch tag {
				case "q":
					quotes++
				case "blockquote":
					blockquotes++
				}
				if m.reference != nil {
					m.htmlBreak(tag, start)
				}
			}
			switch tag {
			case "code":
				// Visible inline code affects word boundaries but never generates findings.
				if m.observeHTML == nil || hidden {
					blocked, depth = tag, 1
				}
			case "pre", "script", "style", "template", "noscript", "iframe", "noembed", "noframes", "title", "textarea", "xmp", "plaintext":
				blocked, depth = tag, 1
			case "img", "area", "input":
				if image && !hidden {
					if left, right := altRange(source[start:offset], len(tag)+1); left < right {
						hits = m.scanHTMLText(source[start+left:start+right], start+left, htmlAttribute, false, hits)
					}
				}
			default:
				if hidden && tag != "head" && !voidElement(tag) {
					if _, ok := optionalEnds[tag]; ok {
						optional = tag
					} else {
						blocked, depth = tag, 1
					}
				}
			}
		}
	}
}

// A following sibling or an enclosing end tag can close a hidden element.
// A paragraph can end at the end of its parent regardless of the parent's tag.
var optionalEnds = map[string]struct{ siblings, parents []string }{
	"p":        {strings.Fields("address article aside blockquote dd details dialog div dl dt fieldset figcaption figure footer form h1 h2 h3 h4 h5 h6 header hgroup hr li main menu nav ol p pre search section table tbody td tfoot th tr ul"), nil},
	"li":       {strings.Fields("li"), strings.Fields("ul ol menu")},
	"dt":       {strings.Fields("dt dd"), strings.Fields("dl div")},
	"dd":       {strings.Fields("dt dd"), strings.Fields("dl div")},
	"rt":       {strings.Fields("rt rp"), strings.Fields("ruby")},
	"rp":       {strings.Fields("rt rp"), strings.Fields("ruby")},
	"option":   {strings.Fields("option optgroup hr"), strings.Fields("select optgroup datalist")},
	"optgroup": {strings.Fields("optgroup hr"), strings.Fields("select")},
	"colgroup": {strings.Fields("colgroup thead tbody tfoot tr"), strings.Fields("table")},
	"thead":    {strings.Fields("tbody tfoot"), strings.Fields("table")},
	"tbody":    {strings.Fields("tbody tfoot"), strings.Fields("table")},
	"tfoot":    {nil, strings.Fields("table")},
	"tr":       {strings.Fields("tr tbody tfoot"), strings.Fields("thead tbody tfoot table")},
	"td":       {strings.Fields("td th tr tbody tfoot"), strings.Fields("tr thead tbody tfoot table")},
	"th":       {strings.Fields("td th tr tbody tfoot"), strings.Fields("tr thead tbody tfoot table")},
}

func voidElement(tag string) bool {
	switch tag {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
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

type htmlContext uint8

const (
	htmlText htmlContext = iota + 1
	htmlAttribute
	htmlCDATA
)

var reference = regexp.MustCompile(`^&(?:[A-Za-z][A-Za-z0-9]*|#(?:[xX][0-9A-Fa-f]+|[0-9]+));?`)

func (context htmlContext) referenceLength(text string) int {
	if context == htmlCDATA {
		return 0
	}
	name := reference.FindString(text)
	if name == "" || strings.HasSuffix(name, ";") || name[1] == '#' {
		return len(name)
	}
	// Legacy names without a semicolon contain up to six letters or
	// digits and decode to one rune. Attributes disallow partial names.
	for n := min(len(name), 1+6); n >= 3; n-- {
		if context == htmlAttribute && (n < len(name) || n < len(text) && text[n] == '=') {
			break
		}
		if utf8.RuneCountInString(html.UnescapeString(name[:n])) == 1 {
			return n
		}
	}
	return 0
}

func (m *Matcher) htmlBreak(tag string, start int) {
	if tag == "br" {
		m.reference("\n", start, Field{})
	} else if slices.Contains(optionalEnds["p"].siblings, tag) {
		m.reference("\n\n", start, Field{})
	}
}

// References give quote checks their visible neighbors. Keep them out of
// spelling matches and never use decoded text as a source range.
func (m *document) visitHTMLContext(text string, left, right int) {
	decoded := html.UnescapeString(text[left:right])
	if decoded != text[left:right] {
		m.reference(decoded, m.offset+m.edits.original(left), m.field())
	}
}

func (m *Matcher) scanHTMLText(raw string, start int, context htmlContext, quoted bool, hits []Match) []Match {
	if m.observeHTML != nil {
		if context != htmlAttribute {
			m.observeHTML(raw, start, context)
		}
		return hits
	}
	if context == htmlAttribute && m.enterField != nil {
		defer m.enterField(start)()
	}
	text, edits := m.comparison.transform(raw, true)
	doc := document{Matcher: m, source: raw, edits: edits, offset: start, html: context, quoted: quoted}
	first := len(hits)
	hits = doc.scanInline(text, 0, hits, nil)
	for i := first; i < len(hits); i++ {
		hits[i].Start = start + edits.original(hits[i].Start)
		hits[i].End = start + edits.original(hits[i].End)
	}
	return hits
}

// MarkEnd returns the source end of a visited punctuation mark. The HTML
// visitor passes a decoded mark even when its source was a reference.
func MarkEnd(source string, start, size int) int {
	if source[start] == '&' {
		return start + htmlText.referenceLength(source[start:])
	}
	return start + size
}
