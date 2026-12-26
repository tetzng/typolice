package prose_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice/internal/prose"
)

func TestMarkdown(t *testing.T) {
	m := matcher(t)
	for _, text := range []string{
		"# [Github](https://github.com) と `Chat GPT`",
		"\xff`github`\xffGithub",
		"\r\n  ```sh\r\nChat GPT\r\n  ```` \t\r\nGithub",
		"~~~~\ngithub\n~~~\ngithub\n```\ngithub\n~~~~\nGithub",
		"```\ngithub\n``` still code\ngithub\n```\nGithub",
		"    github\n\tChat GPT\r\n  \tAWS S3\n   Github",
		"Github\n~~~example\nChat GPT",
		"前``github ` Chat GPT\r\n github``後Github",
		"unclosed `Github\n\n`github`",
		"unclosed ` Github ``github``",
		"`` Github ```",
		"\\`Github`",
		"\x80`Github",
	} {
		i := strings.Index(text, "Github")
		want := []prose.Match{{Start: i, End: i + 6, Preferred: "GitHub"}}
		if got := m.Scan(text); !slices.Equal(got, want) {
			t.Errorf("%q got %v want %v", text, got, want)
		}
	}
}

func TestListFenceBoundary(t *testing.T) {
	m := matcher(t)
	for _, text := range []string{
		"- ```html\n  Github\n- Gitlab",
		"- ```html\n  Github\n\nGitlab",
		"- ```html\n\n  Github\n\t```\n  Gitlab",
		"1.\t~~~\n\tGithub\n   Gitlab",
		"```html\n\n- Github\n\t```\nGithub\n```\nGitlab",
	} {
		i := strings.Index(text, "Gitlab")
		want := []prose.Match{{Start: i, End: i + 6, Preferred: "GitLab"}}
		if got := m.Scan(text); !slices.Equal(got, want) {
			t.Errorf("%q got %v want %v", text, got, want)
		}
	}
}

func TestMarkdownWithOverlays(t *testing.T) {
	m := matcher(t).WithOverlays(map[string][]string{"Local": {"team", "a`team`", "b\n    team"}})
	text := "a`team` b\n    team\n~~~\nteam\n~~~\nteam"
	i := strings.LastIndex(text, "team")
	want := []prose.Match{{Start: i, End: i + 4, Preferred: "Local"}}
	if got := m.Scan(text); !slices.Equal(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestSplitEmphasis(t *testing.T) {
	m := matcher(t)
	for _, word := range []string{"Git**hub**", "Git*h*ub", "**Git**hub"} {
		checkFull(t, m, word, "GitHub")
	}
	for _, text := range []string{
		"Git**Hub** **Git**Hub Git*H*ub", "Git**hub Git*hub** Git***hub***",
		"myGit**hub** Git**hub**Client", "Github**Client** my**Github** **Github**Client",
		`\*Git*hub \**Git**hub \\\*Git*hub`,
		"G**CP**", "Git** hub** Git**hu b**",
		"`Git**hub**` [link](Git**hub**) https://example.com/Git**hub**",
		"npm install git**hub**\n$ echo Git**hub**",
	} {
		if got := m.Scan(text); len(got) != 0 {
			t.Errorf("%q: got %v", text, got)
		}
	}
}

func TestEmphasisAfterEscapedBackslash(t *testing.T) {
	m := matcher(t)
	for _, text := range []string{`\\*Git*hub`, `\\**Git**hub`} {
		want := []prose.Match{{Start: 2, End: len(text), Preferred: "GitHub"}}
		if got := m.Scan(text); !slices.Equal(got, want) {
			t.Errorf("%q got %v want %v", text, got, want)
		}
	}
}

func TestLiteralStarsKeepWordBoundaries(t *testing.T) {
	m := matcher(t)
	for _, text := range []string{
		"Gitlab*1 2*GITHUB", "Gitlab**1 2**GITHUB", "Gitlab*1** 2*GITHUB",
		`\*Gitlab*Github`, `\**Gitlab**Github`, `\\\*Gitlab*Github`, `\*Gitlab**Github`,
	} {
		i := strings.Index(text, "Gitlab")
		want := []prose.Match{
			{Start: i, End: i + 6, Preferred: "GitLab"},
			{Start: len(text) - 6, End: len(text), Preferred: "GitHub"},
		}
		if got := m.Scan(text); !slices.Equal(got, want) {
			t.Errorf("%q got %v want %v", text, got, want)
		}
	}
}
