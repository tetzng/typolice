// Package prose matches the built-in ASCII names in plain text.
package prose

import (
	"fmt"
	"strings"
)

// Matcher holds a read-only index safe for concurrent scans.
type Matcher struct {
	root    node
	literal node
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
	breaks    []bool
}

var extraBreaks = map[string]string{
	"Cloudflare":       "Cloud flare",
	"Firestore":        "Fire store",
	"Elasticsearch":    "Elastic search",
	"Amazon Keyspaces": "Amazon Key spaces",
}

var aliases = map[string][]string{
	"Google Cloud":              {"Google Cloud Platform", "GCP"},
	"NestJS":                    {"Nest.js"},
	"Next.js":                   {"Next JS"},
	"Node.js":                   {"Node JS"},
	"Nuxt":                      {"Nuxt.js", "Nuxt JS"},
	"Vue.js":                    {"Vue JS"},
	"AWS X-Ray":                 {"AWS X Ray"},
	"AWS Well-Architected Tool": {"AWS WellArchitectedTool"},
}

// New compiles only the preferred spellings, ignoring the legacy typo lists.
func New(general, services map[string][]string) (*Matcher, error) {
	m := new(Matcher)
	for name := range general {
		for _, form := range forms(name) {
			if err := m.insert(form, name); err != nil {
				return nil, err
			}
		}
	}
	for name := range services {
		for _, form := range forms(name) {
			prefix, suffix, ok := strings.Cut(form, " ")
			if !ok || suffix == "" || (prefix != "AWS" && prefix != "Amazon") {
				return nil, fmt.Errorf("invalid service name %q", form)
			}
			for _, p := range []string{"AWS ", "Amazon "} {
				if err := m.insert(p+suffix, name); err != nil {
					return nil, err
				}
			}
		}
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

// WithOverlays snapshots the literal aliases and shares the built-in index.
func (m *Matcher) WithOverlays(overlays ...map[string][]string) *Matcher {
	out := &Matcher{root: m.root}
	for _, dict := range overlays {
		for name, variants := range dict {
			for _, variant := range variants {
				n := &out.literal
				for i := 0; i < len(variant); i++ {
					n = n.ensure(variant[i])
				}
				n.term = &term{preferred: name}
			}
		}
	}
	return out
}

func (m *Matcher) insert(form, name string) error {
	t := &term{preferred: name, breaks: make([]bool, len(form))}
	if name == "Google Cloud" && form != name {
		t.exact = form
	}
	n := &m.root
	depth := 0
	for i := 0; i < len(form); i++ {
		c := form[i]
		if c == ' ' {
			continue
		}
		if c >= 128 {
			return fmt.Errorf("invalid spelling %q", form)
		}
		if i > 0 {
			t.breaks[depth] = boundary(form[i-1], c)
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

func boundary(a, b byte) bool {
	upper := 'A' <= b && b <= 'Z'
	return a == ' ' || ('a' <= a && a <= 'z' && (upper || digit(b))) || (digit(a) && upper)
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
