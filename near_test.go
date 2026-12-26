package typolice_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func nearChecker(t *testing.T, project typolice.Project) *typolice.Checker {
	t.Helper()
	base, err := project.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	c, err := base.WithChecks(typolice.RuleNearSpelling)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNearSpelling(t *testing.T) {
	const text = "Ａか\u3099「GtiHub」でTypeScipt、GitHubb! TypeSript"
	if got := typolice.NewProseChecker().Check(text); len(got) != 0 {
		t.Fatalf("default suggestions: %+v", got)
	}
	c := nearChecker(t, typolice.Project{
		FoldWidth: true, NFC: true,
		Rules: map[typolice.RuleID]string{typolice.RuleNearSpelling: "high"},
	})
	got := c.Diagnostics(text)
	want := []typolice.Diagnostic{
		{
			Finding: typolice.Finding{Start: 12, End: 18, Typo: "GtiHub", Preferred: "GitHub"},
			RuleID:  typolice.RuleNearSpelling, Confidence: typolice.NeedsReview, Reason: "adjacent letters swapped",
		},
		{
			Finding: typolice.Finding{Start: 24, End: 33, Typo: "TypeScipt", Preferred: "TypeScript"},
			RuleID:  typolice.RuleNearSpelling, Confidence: typolice.NeedsReview, Reason: "missing letter",
		},
		{
			Finding: typolice.Finding{Start: 36, End: 43, Typo: "GitHubb", Preferred: "GitHub"},
			RuleID:  typolice.RuleNearSpelling, Confidence: typolice.NeedsReview, Reason: "doubled letter",
		},
		{
			Finding: typolice.Finding{Start: 45, End: 54, Typo: "TypeSript", Preferred: "TypeScript"},
			RuleID:  typolice.RuleNearSpelling, Confidence: typolice.NeedsReview, Reason: "missing letter",
		},
	}
	if !slices.Equal(got, want) {
		t.Errorf("unexpected diagnostics: %+v", got)
	}
}

func TestNearSpellingBoundaries(t *testing.T) {
	c := nearChecker(t, typolice.Project{})
	for _, text := range []string{
		"GitHub GitLab TypeScript S33 GPC APPI Nuxxt",
		"GitHob GtiHubb GitHubs githubb Gitub Jackson Cloudy open guide",
		"myGtiHub GtiHubClient GtiHub_1 _GtiHub 3GtiHub GtiHub１ ＡGtiHub GtiHub＿",
		"éGtiHub GtiHubé e\u0301GtiHub GtiHub\u0301",
		"`GtiHub` [ok](GitHubb) https://example.org/TypeScipt\n~~~\nGtiHub\n~~~",
		strings.Repeat("GtiHub", 10000),
	} {
		if got := c.Diagnostics(text); len(got) != 0 {
			t.Errorf("unexpected suggestions: %+v", got)
		}
	}
}

func TestNearSpellingProject(t *testing.T) {
	const text = "GtiHub PostgreSQQL"
	c := nearChecker(t, typolice.Project{SkipGeneral: true, Glossary: "developer"})
	if got := c.Check(text); !slices.Equal(got, []typolice.CheckResult{{Typo: "PostgreSQQL", Preferred: "PostgreSQL"}}) {
		t.Errorf("disabled general names: %+v", got)
	}
	c = nearChecker(t, typolice.Project{Glossary: "developer", AsOf: "1995-12-01"})
	if got := c.Check(text); !slices.Equal(got, []typolice.CheckResult{{Typo: "GtiHub", Preferred: "GitHub"}}) {
		t.Errorf("historical glossary: %+v", got)
	}
	for _, project := range []typolice.Project{
		{SkipGeneral: true},
		{Allow: map[string]string{"GtiHub": "GitHub"}},
		{Rules: map[typolice.RuleID]string{typolice.RuleNearSpelling: "off"}},
		{Dictionaries: []map[string][]string{{"GtiHub": {"Local"}}}},
		{Dictionaries: []map[string][]string{{"Local": {"GtiHub"}}}, Rules: map[typolice.RuleID]string{typolice.RuleCustom: "off"}},
	} {
		if got := nearChecker(t, project).Check(text); len(got) != 0 {
			t.Errorf("project %+v: %+v", project, got)
		}
	}
	override, err := typolice.NewProseChecker(map[string][]string{"Local": {"GitHub"}}).WithChecks(typolice.RuleNearSpelling)
	if err != nil {
		t.Fatal(err)
	}
	if got := override.Check("GtiHub"); len(got) > 0 {
		t.Errorf("suggested an overridden target: %+v", got)
	}
	c = nearChecker(t, typolice.Project{Dictionaries: []map[string][]string{{"Local": {"GtiHub", "Scipt"}}}})
	want := []typolice.CheckResult{
		{Typo: "GtiHub", Preferred: "Local"}, {Typo: "Scipt", Preferred: "Local"}, {Typo: "Github", Preferred: "GitHub"},
	}
	if got := c.Check("GtiHub TypeScipt Github"); !slices.Equal(got, want) {
		t.Errorf("changed existing matches: %+v", got)
	}
}

func TestNearSpellingAtInternalCapital(t *testing.T) {
	const text = "JavasScript GithHub"
	if got := typolice.NewProseChecker().Check(text); len(got) != 0 {
		t.Fatalf("disabled: %+v", got)
	}
	c := nearChecker(t, typolice.Project{})
	got := c.Diagnostics(text)
	if len(got) != 2 || got[0].Preferred != "JavaScript" || got[1].Preferred != "GitHub" {
		t.Fatalf("repeated letters: %+v", got)
	}
	for _, d := range got {
		if d.Reason != "doubled letter" || d.Confidence != typolice.NeedsReview || d.SafeToFix {
			t.Errorf("unexpected suggestion: %+v", d)
		}
	}
	if got := c.Check("JavaScript javascriptx JAVAsScript JavasScript2 xGithHub `JavasScript`"); len(got) != 0 {
		t.Fatalf("unexpected suggestion: %+v", got)
	}
}
