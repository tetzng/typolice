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
		"[broken](Github",
		"Github,github@example.test",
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

func TestAddressesWithOverlays(t *testing.T) {
	m := matcher(t).WithOverlays(map[string][]string{"Local": {"team", "see @team", "https://team.org", "next /team", "try [link](team)"}})
	text := "see @team https://team.org next /team try [link](team) team"
	i := strings.LastIndex(text, "team")
	want := []prose.Match{{Start: i, End: i + 4, Preferred: "Local"}}
	if got := m.Scan(text); !slices.Equal(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}
