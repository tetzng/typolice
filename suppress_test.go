package typolice_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

const (
	next  = "<!-- typolice:ignore-next-line spelling -- preserve Chat GPT -->"
	begin = "<!-- typolice:ignore-start spelling -- textbook examples -->"
	end   = "<!-- typolice:ignore-end spelling -->"
)

func TestSuppressionScopes(t *testing.T) {
	checker := typolice.NewProseChecker()
	text := "Chat GPT\n" + next + "\r\nChat GPT Github GCP\r\n\nChat GPT\n" +
		begin + "\nGithub\nChat GPT GCP\n" + end + "\n\nGithub"
	want := []typolice.CheckResult{
		{Typo: "Chat GPT", Preferred: "ChatGPT"}, {Typo: "GCP", Preferred: "Google Cloud"},
		{Typo: "Chat GPT", Preferred: "ChatGPT"}, {Typo: "GCP", Preferred: "Google Cloud"},
		{Typo: "Github", Preferred: "GitHub"},
	}
	got, issues := checker.CheckDocument(text)
	if len(issues) != 0 || len(got) != len(want) || !slices.Equal(got, checker.Diagnostics(text)) ||
		!slices.Equal(checker.Check(text), want) {
		t.Fatalf("got %+v, issues %+v", got, issues)
	}
	checkFindings(t, checker, text, want)
	if got[2].Start != strings.Index(text, "Chat GPT\n"+begin) || got[4].Start != strings.LastIndex(text, "Github") {
		t.Fatal("suppression escaped its scope")
	}
	if n := len(typolice.Run(next + "\nChat GPT")); n != 2 {
		t.Errorf("literal mode returned %d findings", n)
	}
}

func TestInvalidSuppressions(t *testing.T) {
	for _, lines := range [][]string{
		{begin, "Chat GPT"},
		{begin, begin, "Chat GPT", end, end},
		{begin, next, "Chat GPT", end},
		{begin, "Chat GPT", strings.Replace(end, "spelling", "custom", 1)},
		{end, "Chat GPT"},
		{"<!-- typolice:ignore-next-line spelling -->", "Chat GPT"},
		{"<!-- typolice:ignore-next-line spelling -- \t -->", "Chat GPT"},
		{"<!-- typolice:ignore-next-line spelling -- Github", "Chat GPT"},
		{strings.Replace(next, "spelling", "all", 1), "Chat GPT"},
		{next + " Chat GPT"},
	} {
		text := strings.Join(lines, "\n")
		got, issues := typolice.NewProseChecker().CheckDocument(text)
		if len(got) != 1 || got[0].Start != strings.LastIndex(text, "Chat GPT") ||
			len(issues) != 1 || issues[0].Line != 1 || issues[0].Message == "unused suppression" {
			t.Errorf("%q: got %+v, issues %+v", text, got, issues)
		}
	}
}

func TestBackticksInSuppressionReason(t *testing.T) {
	const reason = "<!-- typolice:ignore-next-line spelling -- preserve `private Github` -->"
	for _, text := range []string{
		"Use a literal ` here.\n" + reason + "\nChat GPT",
		"`example\n  " + reason + "\nChat GPT\n`",
	} {
		got, issues := typolice.NewProseChecker().CheckDocument(text + "\nGitlab")
		if len(got) != 1 || got[0].Start != len(text)+1 || len(issues) > 0 {
			t.Errorf("%q: got %+v, issues %+v", text, got, issues)
		}
	}
}

func TestDirectiveExamples(t *testing.T) {
	for _, example := range []string{
		"```html\n" + next + "\n```", "~~~\n" + next + "\n~~~",
		"- ```html\n  " + next + "\n  GitHub\n  ```",
		"1) ~~~html\n   " + next + "\n   GitHub\n   ~~~",
		"10. ~~~html\n    " + next + "\n    GitHub\n    ~~~",
		"    " + next, "\t" + next, "`" + next + "`", "`example\n" + next + "\n`",
	} {
		got, issues := typolice.NewProseChecker().CheckDocument(example + "\nChat GPT")
		if len(got) != 1 || got[0].Start != len(example)+1 || len(issues) > 0 {
			t.Errorf("%q: got %+v, issues %+v", example, got, issues)
		}
	}
}

func TestUnusedSuppressions(t *testing.T) {
	checker := typolice.NewProseChecker(map[string][]string{"Team": {"Chat GPT"}}).WithoutAbbreviations()
	custom := strings.Replace(next, "spelling", "custom", 1)
	abbr := strings.Replace(next, "spelling", "abbreviation", 1)
	text := custom + "\nChat GPT\n" + next + "\nChat GPT\n" + abbr + "\nGCP\n" + next + "\n\nGithub\n" + begin + "\nGitHub\n" + end
	got, issues := checker.CheckDocument(text)
	if len(got) != 2 || got[0].RuleID != typolice.RuleCustom || got[1].Typo != "Github" || len(issues) != 4 {
		t.Fatalf("got %+v, issues %+v", got, issues)
	}
	for i, line := range []int{3, 5, 7, 10} {
		if issues[i].Line != line || issues[i].Message != "unused suppression" {
			t.Errorf("issues %+v", issues)
		}
	}
}
