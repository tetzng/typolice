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

func TestDeveloperTools(t *testing.T) {
	const tools = "Eslint Webpagetest NPM BitBucket jupyter Mongo DB MonoDB"
	for _, p := range []typolice.Project{{}, {Glossary: "developer", AsOf: "2026-12-25"}} {
		if got := nearChecker(t, p).Check(tools); len(got) != 0 {
			t.Errorf("unexpected suggestions for %+v: %+v", p, got)
		}
	}

	c := nearChecker(t, typolice.Project{
		Glossary: "developer", AsOf: "2026-12-26",
		Rules: map[typolice.RuleID]string{typolice.RuleSpelling: "high", typolice.RuleNearSpelling: "high"},
	})
	want := []string{"ESLint", "WebPageTest", "npm", "Bitbucket", "Jupyter", "MongoDB", "MongoDB"}
	ds := c.Diagnostics(tools)
	if len(ds) != len(want) {
		t.Fatalf("unexpected tools: %+v", ds)
	}
	for i, d := range ds {
		if d.Preferred != want[i] || d.Confidence != typolice.NeedsReview || d.SafeToFix {
			t.Errorf("expected review for %s, got %+v", want[i], d)
		}
	}
	if got, err := c.Preview("Github " + tools); err != nil || got != "GitHub "+tools {
		t.Errorf("preview: %q, %v", got, err)
	}

	for _, text := range []string{
		"ESLint WebPageTest npm Bitbucket Jupyter MongoDB",
		"Run a web page test. A python can react to slack. The prettier tower of babel.",
		"myMongoDB EslintConfig my_jupyter npm install eslint",
		"`jupyter` [docs](https://example.org/bitbucket)\n~~~\nNPM Eslint MonoDB\n~~~",
	} {
		if got := c.Check(text); len(got) != 0 {
			t.Errorf("%q: unexpected suggestions: %+v", text, got)
		}
	}
}

func TestDeveloperToolContext(t *testing.T) {
	const text = "Webpack と vite。pythonでbabelを使い prettier を設定。react components. RaectとBaelの違い。"
	for _, p := range []typolice.Project{{}, {Glossary: "developer", AsOf: "2026-12-26"}} {
		if got := nearChecker(t, p).Check(text); len(got) != 0 {
			t.Errorf("unexpected suggestions for %+v: %+v", p, got)
		}
	}
	p := typolice.Project{Glossary: "developer", AsOf: "2026-12-27",
		Rules: map[typolice.RuleID]string{typolice.RuleSpelling: "high", typolice.RuleNearSpelling: "high"}}
	base, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	if got := base.Check("RaectとBaelの違い。"); len(got) != 0 {
		t.Errorf("near-spelling disabled: %+v", got)
	}
	c := nearChecker(t, p)
	want := []typolice.CheckResult{
		{Typo: "Webpack", Preferred: "webpack"}, {Typo: "vite", Preferred: "Vite"},
		{Typo: "python", Preferred: "Python"}, {Typo: "babel", Preferred: "Babel"},
		{Typo: "prettier", Preferred: "Prettier"}, {Typo: "react", Preferred: "React"},
		{Typo: "Raect", Preferred: "React"}, {Typo: "Bael", Preferred: "Babel"},
	}
	if got := c.Check(text); !slices.Equal(got, want) {
		t.Errorf("suggestions: %+v", got)
	}
	for _, d := range c.Diagnostics(text) {
		if d.SafeToFix || d.Confidence != typolice.NeedsReview || text[d.Start:d.End] != d.Typo {
			t.Errorf("unsafe review: %+v", d)
		}
	}
	if got, err := c.Preview(text); err != nil || got != text {
		t.Errorf("preview: %q, %v", got, err)
	}
}

func TestDeveloperToolBoundaries(t *testing.T) {
	c := nearChecker(t, typolice.Project{Glossary: "developer"})
	for _, text := range []string{
		"A python can react to a tower of babel. I want prettier components. Bael fruit. Rectを描く。",
		"webpack Vite PythonとBabelとReactとPrettier。React Native",
		"react-nativeとvite.config.tsやbabel-loader。myRaect BaelList vite_2 Python3",
		"`Webpack` [docs](https://example.org/vite)\n~~~\npythonでRaectとBaelを試す。\n~~~",
	} {
		if got := c.Check(text); len(got) != 0 {
			t.Errorf("%q: unexpected suggestions: %+v", text, got)
		}
	}
	for _, p := range []typolice.Project{
		{Allow: map[string]string{"python": "Python", "Raect": "React"}},
		{Rules: map[typolice.RuleID]string{typolice.RuleNearSpelling: "off", typolice.RuleSpelling: "off"}},
		{Dictionaries: []map[string][]string{{"python": {"LocalTool"}, "Raect": {"LocalLib"}}}},
		{Dictionaries: []map[string][]string{{"Local": {"Python", "React"}}}},
	} {
		p.Glossary = "developer"
		if got := nearChecker(t, p).Check("pythonとRaectを使う。"); len(got) != 0 {
			t.Errorf("project %+v: %+v", p, got)
		}
	}
}

func TestDeveloperToolProjectNames(t *testing.T) {
	p := typolice.Project{
		Glossary: "developer",
		Dictionaries: []map[string][]string{{
			"Raect": {"Raeect"}, "python": {"Pyython"},
		}},
	}
	want := []typolice.CheckResult{{Typo: "Pyython", Preferred: "python"}, {Typo: "Raeect", Preferred: "Raect"}}
	text := "pythonとPYTHONとPyhtonを使う。RaectとPyythonとRaeectを使う。"
	if got := nearChecker(t, p).Check(text); !slices.Equal(got, want) {
		t.Errorf("project names: %+v", got)
	}
}
