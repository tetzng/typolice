package typolice_test

import (
	"slices"
	"testing"

	"github.com/tetzng/typolice"
)

func TestDeveloperGlossary(t *testing.T) {
	const text = "Postgres95 PostgreSQL postgres95 Postgre SQL dockercompose mysql sqlite mySQLiteClient `mysql`"
	if got := typolice.NewProseChecker().Check(text); len(got) != 0 {
		t.Fatalf("default checker: %+v", got)
	}
	historical := typolice.CheckResult{Typo: "postgres95", Preferred: "Postgres95"}
	current := typolice.CheckResult{Typo: "Postgre SQL", Preferred: "PostgreSQL"}
	modern := []typolice.CheckResult{current,
		{Typo: "dockercompose", Preferred: "Docker Compose"},
		{Typo: "mysql", Preferred: "MySQL"},
		{Typo: "sqlite", Preferred: "SQLite"},
	}
	for _, tc := range []struct {
		date string
		want []typolice.CheckResult
	}{
		{"1994-12-31", nil},
		{"1995-01-01", []typolice.CheckResult{historical}},
		{"1995-12-31", []typolice.CheckResult{historical}},
		{"1996-01-01", nil},
		{"1996-12-31", nil},
		{"1997-01-01", []typolice.CheckResult{current}},
		{"2019-12-31", []typolice.CheckResult{current}},
		{"2020-01-01", modern},
		{"", modern},
	} {
		p := typolice.Project{Glossary: "developer", AsOf: tc.date}
		c, err := p.NewChecker(true)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Check(text); !slices.Equal(got, tc.want) {
			t.Errorf("date %q: got %+v, want %+v", tc.date, got, tc.want)
		}
	}
}

func TestGlossaryValidation(t *testing.T) {
	for _, p := range []typolice.Project{
		{Glossary: "unknown"}, {AsOf: "1995-01-01"},
		{Glossary: "developer", AsOf: "2023-02-29"},
		{Glossary: "developer", AsOf: "2020-1-01"},
		{Glossary: "developer", Dictionaries: []map[string][]string{{"dockercompose": {"compose"}}}},
	} {
		if _, err := p.NewChecker(true); err == nil {
			t.Errorf("accepted %+v", p)
		}
	}
	p := typolice.Project{Glossary: "developer"}
	if _, err := p.NewChecker(false); err == nil {
		t.Fatal("accepted glossary without prose mode")
	}
}

func TestGlossaryCommandNames(t *testing.T) {
	p := typolice.Project{Glossary: "developer"}
	c, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	ds := c.Diagnostics("run docker  compose up and mysql")
	if len(ds) != 2 {
		t.Fatalf("unexpected diagnostics: %+v", ds)
	}
	for _, d := range ds {
		if d.Confidence != typolice.NeedsReview || d.SafeToFix {
			t.Errorf("unsafe command suggestion: %+v", d)
		}
	}
}
