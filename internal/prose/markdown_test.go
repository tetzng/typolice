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

func TestMarkdownWithOverlays(t *testing.T) {
	m := matcher(t).WithOverlays(map[string][]string{"Local": {"team", "a`team`", "b\n    team"}})
	text := "a`team` b\n    team\n~~~\nteam\n~~~\nteam"
	i := strings.LastIndex(text, "team")
	want := []prose.Match{{Start: i, End: i + 4, Preferred: "Local"}}
	if got := m.Scan(text); !slices.Equal(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}
