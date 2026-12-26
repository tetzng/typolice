package typolice_test

import (
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func TestEditorEdit(t *testing.T) {
	c := typolice.NewProseChecker()
	for _, tc := range []struct {
		text string
		want typolice.EditorEdit
	}{
		{"Intro\r\n🍎 e\u0301 Github Github\r\n", typolice.EditorEdit{Version: 4, Line: 1, Start: 13, End: 19, NewText: "GitHub"}},
		{"\ufeffGithub Chat GPT Github", typolice.EditorEdit{Version: 4, Line: 0, Start: 8, End: 16, NewText: "ChatGPT"}},
	} {
		f := c.Findings(tc.text)[1]
		s := typolice.EditorSelection{Version: 4, Finding: f}
		got, err := c.EditorEdit(tc.text, 4, s)
		if err != nil || got != tc.want {
			t.Errorf("got %+v, %v, want %+v", got, err, tc.want)
		}
		if stale, err := c.EditorEdit(tc.text+"!", 5, s); err == nil || stale != (typolice.EditorEdit{}) {
			t.Errorf("accepted a stale selection: %+v, %v", stale, err)
		}
	}
}

func TestEditorEditRejectsUnsafeSelections(t *testing.T) {
	c := typolice.NewProseChecker(map[string][]string{"Team": {"ChatGPT app"}, "GitHub": {"githb"}})
	for _, tc := range []struct {
		text, typo, preferred string
	}{
		{"Github", "Gith", "GitHub"},
		{"Github", "Github", "forged"},
		{"Github", "github", "GitHub"},
		{"Github", "missing", "GitHub"},
		{"githb", "githb", "GitHub"},
		{"open AI", "open AI", "OpenAI"},
		{"```\nGithub\n```", "Github", "GitHub"},
		{"https://example.org/Github", "Github", "GitHub"},
		{"<!-- typolice:ignore-next-line spelling -- example -->\nGithub", "Github", "GitHub"},
		{"Chat GPT app", "Chat GPT", "ChatGPT"},
		{"Github\xff", "Github", "GitHub"},
	} {
		start := strings.Index(strings.ToLower(tc.text), strings.ToLower(tc.typo))
		f := typolice.Finding{Start: start, End: start + len(tc.typo), Typo: tc.typo, Preferred: tc.preferred}
		got, err := c.EditorEdit(tc.text, 1, typolice.EditorSelection{Version: 1, Finding: f})
		if err == nil || got != (typolice.EditorEdit{}) {
			t.Errorf("%q: got %+v, %v", tc.text, got, err)
		}
	}
}
