package typolice_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func withAcronyms(t *testing.T, base *typolice.Checker) *typolice.Checker {
	t.Helper()
	c, err := base.WithChecks(typolice.RuleAcronym, typolice.RuleAcronym)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAcronyms(t *testing.T) {
	const text = "日 Amazon Simple Storage Service (S3). S3 and S3.\nAmazon Simple Storage Service (SQS) API interface. PIN number."
	base := typolice.NewProseChecker()
	c := withAcronyms(t, base)
	if got := base.Check(text); len(got) != 0 {
		t.Fatalf("changed default: %+v", got)
	}
	want := []typolice.CheckResult{
		{Typo: "SQS", Preferred: "S3"}, {Typo: "API interface", Preferred: "API"}, {Typo: "PIN number", Preferred: "PIN"},
	}
	checkFindings(t, c, text, want)
	got := c.Diagnostics(text)
	if len(got) != 3 || got[0].RuleID != typolice.RuleAcronym || !strings.Contains(got[0].Reason, "Amazon Simple Storage Service") ||
		got[1].RuleID != typolice.RuleAcronymRedundancy || got[2].RuleID != typolice.RuleAcronymRedundancy {
		t.Fatalf("unexpected reviews: %+v", got)
	}
	for _, d := range got {
		if d.SafeToFix || d.Confidence != typolice.NeedsReview || d.Reason == "" {
			t.Errorf("unexpected review: %+v", d)
		}
	}
}

func TestAcronymScope(t *testing.T) {
	c := withAcronyms(t, typolice.NewProseChecker())
	for _, text := range []string{
		"GCP. Google Cloud Platform (GCP)\n\nGCP and GCP.",
		"GCP. Google Cloud Platform (GCP). Google Cloud Platform (GCP). GCP.",
	} {
		t.Run(text, func(t *testing.T) {
			t.Parallel()
			got := c.Diagnostics(text)
			if len(got) != strings.Count(text, "Google Cloud Platform")+1 || got[0].RuleID != typolice.RuleAbbreviation || got[0].Start != 0 {
				t.Fatalf("first mention: %+v", got)
			}
			for _, d := range got[1:] {
				if d.RuleID != typolice.RuleRename {
					t.Errorf("historical name: %+v", d)
				}
			}
			if next := c.Diagnostics("GCP"); len(next) != 1 || next[0].RuleID != typolice.RuleAbbreviation {
				t.Errorf("definition leaked: %+v", next)
			}
		})
	}
}

func TestAcronymPrecedence(t *testing.T) {
	const text = "Google Cloud Platform (GCP). GCP. Amazon Simple Storage Service (SQS) API interface."
	custom := typolice.NewProseChecker(map[string][]string{"Local": {"GCP", "SQS", "interface"}})
	got := withAcronyms(t, custom).WithoutAbbreviations().Diagnostics(text)
	if !slices.Equal(got, custom.Diagnostics(text)) || len(got) != 5 {
		t.Fatalf("changed overrides: %+v", got)
	}
	c := withAcronyms(t, typolice.NewProseChecker())
	const mismatch = "Amazon Simple Storage Service (GCP)"
	for _, checker := range []*typolice.Checker{c, c.WithoutAbbreviations()} {
		if got := checker.Diagnostics(mismatch); len(got) != 1 || got[0].RuleID != typolice.RuleAcronym || got[0].Preferred != "S3" {
			t.Fatalf("wrong expansion: %+v", got)
		}
	}
}

func TestAcronymProtectedSpans(t *testing.T) {
	base, err := (typolice.Project{FoldWidth: true, NFC: true}).NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ format, text string }{
		{"", "Ａか\u3099 `API interface` https://example.org/API interface \n\n~~~\nPIN number\n~~~\nAPI `code` interface\nPIN number"},
		{"html", "<code>API interface</code><p>Ａか\u3099</p><img alt='PIN number'>"},
		{"go", "package p\nconst x = \"API interface\"\n// Ａか\u3099 PIN number\n"},
	} {
		c := withAcronyms(t, base)
		if tc.format != "" {
			c, err = c.WithFormat(tc.format)
			if err != nil {
				t.Fatal(err)
			}
		}
		text := tc.text
		got := c.Diagnostics(text)
		if len(got) != 1 || got[0].Start != strings.LastIndex(text, "PIN number") || text[got[0].Start:got[0].End] != "PIN number" {
			t.Errorf("%q: %+v", tc.format, got)
		}
	}
}

func TestAcronymSuppression(t *testing.T) {
	c := withAcronyms(t, typolice.NewProseChecker())
	const text = "<!-- typolice:ignore-next-line acronym -- private -->\nAmazon Simple Storage Service (SQS) API interface\n" +
		"<!-- typolice:ignore-next-line acronym-redundancy -- private -->\nPIN number Github"
	got, issues := c.CheckDocument(text)
	if len(issues) != 0 || len(got) != 2 || got[0].Typo != "API interface" || got[1].Typo != "Github" {
		t.Fatalf("unexpected diagnostics: %+v, %+v", got, issues)
	}
	p := typolice.Project{Allow: map[string]string{"SQS": "S3"}, Rules: map[typolice.RuleID]string{typolice.RuleAcronymRedundancy: "off"}}
	base, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	if got := withAcronyms(t, base).Check("Amazon Simple Storage Service (SQS) API interface"); len(got) > 0 {
		t.Errorf("ignored project: %+v", got)
	}
}

func TestAcronymTranslationStrings(t *testing.T) {
	c, err := withAcronyms(t, typolice.NewProseChecker()).WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	const text = `{"API interface":["{API interface} A\u0050I interfa\u0063e Google Cloud Platform (G\u0043P) GCP",` +
		`"GCP", "Amazon Simple Storage Service (S\u0051S)", "API", "interface", "{PIN number}"]}`
	want := []typolice.CheckResult{
		{Typo: `A\u0050I interfa\u0063e`, Preferred: "API"},
		{Typo: "Google Cloud Platform", Preferred: "Google Cloud"},
		{Typo: "GCP", Preferred: "Google Cloud"},
		{Typo: `S\u0051S`, Preferred: "S3"},
	}
	checkFindings(t, c, text, want)
	got := c.Diagnostics(text)
	if len(got) != 4 || got[0].RuleID != typolice.RuleAcronymRedundancy || got[2].Start != strings.LastIndex(text, "GCP") ||
		got[3].RuleID != typolice.RuleAcronym || got[3].SafeToFix {
		t.Fatalf("unexpected JSON diagnostics: %+v", got)
	}
}
