package prose

import (
	"errors"
	"net/url"
	"strings"
	"time"
)

type glossaryEntry struct {
	name, source, checked string
	from, until           string // Coverage includes from and excludes until. Empty until means open-ended.
}

const developerSnapshot = "2026-12-26"

// Coverage is a project policy. Leave the 1996 transition year unclassified.
var developer = []glossaryEntry{
	{"Postgres95", "https://www.postgresql.org/docs/current/history.html", developerSnapshot, "1995-01-01", "1996-01-01"},
	{"PostgreSQL", "https://www.postgresql.org/docs/current/history.html", developerSnapshot, "1997-01-01", ""},
	{"MySQL", "https://www.mysql.com/", developerSnapshot, "2020-01-01", ""},
	{"SQLite", "https://sqlite.org/about.html", developerSnapshot, "2020-01-01", ""},
	{"Docker Compose", "https://docs.docker.com/compose/", developerSnapshot, "2020-01-01", ""},
}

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
