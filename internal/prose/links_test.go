package prose_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice/internal/prose"
)

func TestAddresses(t *testing.T) {
	m := matcher(t)
	for _, text := range []string{
		"Githubで https://github.com/ を開く、@github、github@example.test、.github/workflows",
		"「https://github.com/example?via=github#github」をGithubで見る。",
		"\xff(https://example.org/github)Github\xff",
		"www.github.com, Github! (@github)",
		"foo+github@example.test、github@github.test。@githubでGithubを開く",
		`".github/workflows/ci.yml" /opt/github/bin 'github.md' C:\github\doc Github`,
		"[Github](github) [home](docs/(github)/github) ![alt](github.png)",
		"[Github](<docs/Chat GPT>)",
		"前[Github](<docs/[Github]>)後",
		`[Github](<docs/a)b[github]> "Docs")`,
		"[Github `]`](github)",
		"Standalone ](Github) text",
		`A literal \[GitHub](Github)`,
		"`[`text](Github)",
		"[broken](Github",
		"[broken](<Github)",
		`[broken](Github "no end\")`,
		"Github [label](github \"use `github` here\")",
		"[broken](foo Github)",
		"[broken](<x> Github)",
		"[Github]( <docs/[github]> )",
		"Github!@team",
		"[broken](<docs/[Github]>",
		"Github,github@example.test",
		"doc.md,Github",
		"@team;Github",
		"docs/guide,Github",
		"Github:https://example.org/(github) @github",
		"Github:@github",
		"Github /opt/github/bin",
		"Github@",
		"Github。github.com",
	} {
		i := strings.Index(text, "Github")
		want := []prose.Match{{Start: i, End: i + 6, Preferred: "GitHub"}}
		if got := m.Scan(text); !slices.Equal(got, want) {
			t.Errorf("%q got %v want %v", text, got, want)
		}
	}
}

func TestAddressPunctuation(t *testing.T) {
	m := matcher(t)
	for _, text := range []string{
		`[Link](Github "Use \"Github\" now")`,
		`[Link](docs/[Github])`,
		`[Link](<docs/\>[Github]>)`,
		`[Link](Github (Use \(Github\) now))`,
		"[Link](Github \"Run `Github` now\")",
		"[Link](Github \"Run ` now\") `Github`",
		"Example https://example.org/search?q=foo,Github end",
		"Example https://example.org/notes;Github end",
		"Contact GitHub support at Github!team@example.org",
		"Contact Github'team@example.org",
	} {
		if got := m.Scan(text); len(got) != 0 {
			t.Errorf("%q got %v", text, got)
		}
	}
}

func TestAddressesWithOverlays(t *testing.T) {
	m := matcher(t).WithOverlays(map[string][]string{"Local": {"team", "see @team", "https://team.org", "next /team", "try [link](team)"}})
	text := "see @team https://team.org next /team try [link](team) team"
	i := strings.LastIndex(text, "team")
	want := []prose.Match{{Start: i, End: i + 4, Preferred: "Local"}}
	if got := m.Scan(text); !slices.Equal(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}
