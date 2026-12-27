// Package prose matches the built-in ASCII names in plain text.
package prose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Matcher holds a read-only index safe for concurrent scans.
type Matcher struct {
	mathDelimiters bool
	skippedOnly    bool

	observeHTML func(string, int, htmlContext)
	visit       func(string, int, *Message, Field)
	enterField  func(int) func()
	resetHead   func()
	reference   func(string, int, Field)
	comparison  Comparison
	root        node
	literal     node
	maxLiteral  int
	localTools  map[string]bool
	normalized  map[Comparison]*Matcher
	skip        func(alias, key, preferred string, literal bool) bool
}

type node struct {
	edges []edge
	term  *term
}

type edge struct {
	key   byte
	child *node
}

type term struct {
	preferred string
	exact     string
	breaks    []spacePolicy
	required  int
}

type spacePolicy uint8

const (
	noSpace spacePolicy = iota
	optionalSpace
	requiredSpace
)

var extraBreaks = map[string]string{
	"WebPageTest":      "webpagetest", // Keep the ordinary phrase "web page test" intact.
	"Cloudflare":       "Cloud flare",
	"Firestore":        "Fire store",
	"Elasticsearch":    "Elastic search",
	"Amazon Keyspaces": "Amazon Key spaces",
}

var aliases = map[string][]string{
	"Amazon WorkSpaces Secure Browser": {"Amazon WorkSpaces Secure Browse"},
	"Google Cloud":                     {"Google Cloud Platform", "GCP"},
	"NestJS":                           {"Nest.js"},
	"Next.js":                          {"Next JS"},
	"Node.js":                          {"Node JS"},
	"Nuxt":                             {"Nuxt.js", "Nuxt JS"},
	"Vue.js":                           {"Vue JS"},
	"AWS X-Ray":                        {"AWS X Ray"},
	"AWS Well-Architected Tool":        {"AWS WellArchitected Tool"},
}

// Names separates ordinary spellings from services that accept both prefixes.
type Names struct {
	General  []string `json:"general"`
	Services []string `json:"services"`
}

// DecodeNames validates preferred names and sorts them for stable collision reports.
func DecodeNames(data []byte) (Names, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return Names{}, errors.New("expected a JSON object")
	}
	var names Names
	remaining := map[string]*[]string{"general": &names.General, "services": &names.Services}
	for len(remaining) > 0 {
		token, err := dec.Token()
		key, _ := token.(string)
		group := remaining[key]
		if err != nil || group == nil {
			return Names{}, errors.New("expected general and services exactly once each")
		}
		delete(remaining, key)
		if err := dec.Decode(group); err != nil || *group == nil {
			return Names{}, fmt.Errorf("%s: expected an array of strings", key)
		}
		for i, name := range *group {
			if name == "" || strings.Trim(name, " ") != name || strings.Contains(name, "  ") {
				return Names{}, fmt.Errorf("%s[%d]: expected a nonempty name with single spaces between words", key, i)
			}
			for _, c := range name {
				if c < ' ' || c > '~' {
					return Names{}, fmt.Errorf("%s[%d]: expected printable ASCII", key, i)
				}
			}
		}
		slices.Sort(*group)
	}
	if token, err := dec.Token(); err != nil || token != json.Delim('}') {
		return Names{}, errors.New("expected end of preferred names object")
	}
	if len(bytes.TrimLeft(data[dec.InputOffset():], " \r\n\t")) != 0 {
		return Names{}, errors.New("trailing data after preferred names")
	}
	return names, nil
}

// New compiles preferred spellings and reports conflicting rules.
func New(names Names) (*Matcher, error) {
	return NewWithRequiredSpaces(names, nil)
}

// NewWithRequiredSpaces compiles selected word boundaries into each spelling.
func NewWithRequiredSpaces(names Names, required map[string][]int) (*Matcher, error) {
	for name, positions := range required {
		if !slices.Contains(names.General, name) && !slices.Contains(names.Services, name) {
			return nil, errors.New("requiredSpaces expects an active preferred name")
		}
		count := strings.Count(name, " ")
		if len(positions) == 0 || len(positions) > count {
			return nil, errors.New("requiredSpaces expects a nonempty subset of the spaces in a name")
		}
		for i, pos := range positions {
			if pos < 1 || pos > count || slices.Contains(positions[:i], pos) {
				return nil, errors.New("requiredSpaces expects unique one-based space positions")
			}
		}
	}
	m := new(Matcher)
	var problems []error
	add := func(form, name string) {
		if err := m.insert(form, name, required[name]); err != nil {
			problems = append(problems, err)
		}
	}
	for _, name := range names.General {
		for _, form := range forms(name) {
			add(form, name)
		}
	}
	for _, name := range names.Services {
		for _, form := range forms(name) {
			prefix, suffix, ok := strings.Cut(form, " ")
			if !ok || suffix == "" || (prefix != "AWS" && prefix != "Amazon") {
				return nil, fmt.Errorf("invalid service name %q", form)
			}
			for _, p := range []string{"AWS ", "Amazon "} {
				add(p+suffix, name)
			}
		}
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	return m, nil
}

func forms(name string) []string {
	base := name
	if marked, ok := extraBreaks[name]; ok {
		base = marked
	}
	return append([]string{base}, aliases[name]...)
}

func (n *node) next(key byte) *node {
	for _, e := range n.edges {
		if e.key == key {
			return e.child
		}
	}
	return nil
}

func (n *node) ensure(key byte) *node {
	if child := n.next(key); child != nil {
		return child
	}
	child := new(node)
	n.edges = append(n.edges, edge{key, child})
	return child
}

// Field bounds the original prose, comment, HTML token or decoded string.
// An inline exclusion splits a span without creating a new field.
type Field struct {
	Start, End int
	// FenceBoundary is the offset after the last opening fence line.
	FenceBoundary int
	// Quoted reports an HTML q or blockquote ancestor.
	Quoted bool
	html   htmlContext
}

// IsHTML reports whether HTML elements supply the paragraph boundaries.
func (f Field) IsHTML() bool { return f.html != 0 }

func (m *document) field() Field {
	return Field{Start: m.offset, End: m.offset + len(m.source), FenceBoundary: m.fenceBoundary, Quoted: m.quoted, html: m.html}
}

// WithSpan visits unprotected text and its offset. Message offsets refer to the decoded string.
// enterField isolates an HTML label or Go comment and returns a function to restore its surroundings.
// resetHead discards checks performed before an explicit closing head tag.
// reference supplies decoded HTML references and block breaks to context checks.
func (m Matcher) WithSpan(visit func(string, int, *Message, Field), enterField func(int) func(), resetHead func(), reference func(string, int, Field)) *Matcher {
	m.visit = visit
	m.enterField = enterField
	m.resetHead = resetHead
	m.reference = reference
	return &m
}

// WithFilter excludes corrections before choosing the longest match.
func (m Matcher) WithFilter(skip func(alias, key, preferred string, literal bool) bool) *Matcher {
	m.skip = skip
	return &m
}

// WithOverlays snapshots the literal aliases and shares the built-in index.
func (m *Matcher) WithOverlays(overlays ...map[string][]string) *Matcher {
	return m.WithNormalizedOverlays(nil, overlays...)
}

// WithNormalizedOverlays indexes comparison keys by the preferred name's policy.
func (m *Matcher) WithNormalizedOverlays(policies map[string]Comparison, overlays ...map[string][]string) *Matcher {
	out := &Matcher{root: m.root, skip: m.skip, comparison: m.comparison}
	if len(policies) > 0 {
		out.normalized = make(map[Comparison]*Matcher)
	}
	for _, dict := range overlays {
		for name, variants := range dict {
			group := out
			if c, ok := policies[name]; ok {
				if out.normalized[c] == nil {
					out.normalized[c] = &Matcher{comparison: c}
				}
				group = out.normalized[c]
			}
			for _, variant := range variants {
				if _, ok := toolCues[variant]; ok {
					out.reserveTool(variant)
				}
				group.maxLiteral = max(group.maxLiteral, len(variant))
				n := &group.literal
				for i := 0; i < len(variant); i++ {
					n = n.ensure(variant[i])
				}
				n.term = &term{preferred: name}
			}
		}
	}
	// Only active aliases can reserve a different capitalization of a tool.
	for name := range out.CustomNames() {
		for tool := range toolCues {
			if name != tool && strings.EqualFold(name, tool) {
				out.reserveTool(tool)
			}
		}
	}
	return out
}

func (m *Matcher) reserveTool(name string) {
	if m.localTools == nil {
		m.localTools = make(map[string]bool)
	}
	m.localTools[name] = true
}

func (m *Matcher) insert(form, name string, required []int) error {
	t := &term{preferred: name, breaks: make([]spacePolicy, len(form))}
	if name == "Google Cloud" && form != name {
		t.exact = form
	}
	n := &m.root
	depth, ordinal := 0, 0
	for i := 0; i < len(form); i++ {
		c := form[i]
		if c == ' ' {
			ordinal++
			t.breaks[depth] = optionalSpace
			if slices.Contains(required, ordinal) {
				t.breaks[depth] = requiredSpace
				t.required++
			}
			continue
		}
		if c >= 128 {
			return fmt.Errorf("invalid spelling %q", form)
		}
		if i > 0 && implicitBreak(form[i-1], c) {
			t.breaks[depth] = optionalSpace
		}
		n = n.ensure(fold(c))
		depth++
	}
	if depth == 0 {
		return fmt.Errorf("empty spelling")
	}
	if n.term != nil {
		return fmt.Errorf("ambiguous spelling %q for %q and %q", form, name, n.term.preferred)
	}
	n.term = t
	return nil
}

func implicitBreak(a, b byte) bool {
	upper := 'A' <= b && b <= 'Z'
	return ('a' <= a && a <= 'z' && (upper || digit(b))) || (digit(a) && upper)
}

func digit(c byte) bool {
	return '0' <= c && c <= '9'
}

func word(c byte) bool {
	c = fold(c)
	return c == '_' || digit(c) || 'a' <= c && c <= 'z'
}

func fold(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}
