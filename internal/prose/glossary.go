package prose

import (
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type glossaryEntry struct {
	name, source, checked string
	from, until           string // Coverage includes from and excludes until. Empty until means open-ended.
}

const (
	toolsChecked      = "2026-12-26"
	webToolsChecked   = "2026-12-27"
	developerSnapshot = webToolsChecked
)

// These sources establish current usage only. Coverage starts on the check date.
var developerTools = []glossaryEntry{
	{"Bitbucket", "https://www.atlassian.com/software/bitbucket", toolsChecked, toolsChecked, ""},
	{"ESLint", "https://eslint.org/", toolsChecked, toolsChecked, ""},
	{"Jupyter", "https://jupyter.org/", toolsChecked, toolsChecked, ""},
	{"MongoDB", "https://www.mongodb.com/docs/", toolsChecked, toolsChecked, ""},
	{"npm", "https://docs.npmjs.com/about-npm/", toolsChecked, toolsChecked, ""},
	{"WebPageTest", "https://github.com/catchpoint/WebPageTest", toolsChecked, toolsChecked, ""},
	{"Babel", "https://babeljs.io/docs/", webToolsChecked, webToolsChecked, ""},
	{"Prettier", "https://prettier.io/docs/", webToolsChecked, webToolsChecked, ""},
	{"Python", "https://www.python.org/", webToolsChecked, webToolsChecked, ""},
	{"React", "https://react.dev/", webToolsChecked, webToolsChecked, ""},
	{"Vite", "https://vite.dev/guide/", webToolsChecked, webToolsChecked, ""},
	{"webpack", "https://webpack.js.org/concepts/", webToolsChecked, webToolsChecked, ""},
}

// ReviewToolName identifies tool names that may also be commands or package names.
func ReviewToolName(name string) bool {
	for _, tool := range developerTools {
		if tool.name == name {
			return true
		}
	}
	return false
}

// Names that also occur in everyday English require context.
var toolCues = map[string][]string{
	"Babel":    {" compiler", " plugin"},
	"Prettier": {" plugin"},
	"Python":   {" interpreter", " script", " runtime"},
	"React":    {" component", " components", " hooks"},
	"Vite":     nil,
	"webpack":  nil,
}

// ToolContext applies the same compound and language boundaries to spelling and near-spelling.
func ToolContext(name, before, after string) bool {
	cues, ok := toolCues[name]
	if !ok {
		return true
	}
	if len(before) > 0 && strings.IndexByte(".-@/", before[len(before)-1]) >= 0 ||
		len(after) > 0 && strings.IndexByte("-@/", after[0]) >= 0 ||
		len(after) > 1 && after[0] == '.' && word(after[1]) {
		return false
	}
	if cues == nil {
		return true
	}
	left, _ := utf8.DecodeLastRuneInString(strings.TrimSuffix(before, " "))
	right, _ := utf8.DecodeRuneInString(strings.TrimPrefix(after, " "))
	if unicode.In(left, unicode.Han, unicode.Hiragana, unicode.Katakana) ||
		unicode.In(right, unicode.Han, unicode.Hiragana, unicode.Katakana) {
		return true
	}
	for _, cue := range cues {
		if strings.HasPrefix(after, cue) && WordEnd(after, len(cue)) {
			return true
		}
	}
	return false
}

// Coverage is a project policy. Leave the 1996 transition year unclassified.
var developer = append([]glossaryEntry{
	{"Postgres95", "https://www.postgresql.org/docs/current/history.html", toolsChecked, "1995-01-01", "1996-01-01"},
	{"PostgreSQL", "https://www.postgresql.org/docs/current/history.html", toolsChecked, "1997-01-01", ""},
	{"MySQL", "https://www.mysql.com/", toolsChecked, "2020-01-01", ""},
	{"SQLite", "https://sqlite.org/about.html", toolsChecked, "2020-01-01", ""},
	{"Docker Compose", "https://docs.docker.com/compose/", toolsChecked, "2020-01-01", ""},
}, developerTools...)

func validDate(s string) bool {
	d, err := time.Parse(time.DateOnly, s)
	return err == nil && d.Year() > 0
}

func (e glossaryEntry) valid() bool {
	for _, c := range e.name {
		if c < ' ' || c > '~' {
			return false
		}
	}
	u, err := url.Parse(e.source)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" &&
		e.name != "" && strings.TrimSpace(e.name) == e.name && !strings.Contains(e.name, "  ") &&
		validDate(e.checked) && validDate(e.from) && e.from <= e.checked &&
		(e.until == "" || validDate(e.until) && e.from < e.until)
}

// DeveloperNames selects spellings for a document date, defaulting to the bundled snapshot.
func DeveloperNames(asOf string) ([]string, error) {
	if asOf == "" {
		asOf = developerSnapshot
	}
	if !validDate(asOf) {
		return nil, errors.New("expected a document date in YYYY-MM-DD format")
	}
	var names []string
	for _, e := range developer {
		if !e.valid() {
			return nil, errors.New("invalid developer glossary entry")
		}
		if e.from <= asOf && (e.until == "" || asOf < e.until) {
			names = append(names, e.name)
		}
	}
	return names, nil
}
