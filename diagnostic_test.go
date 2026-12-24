package typolice_test

import (
	"testing"

	"github.com/tetzng/typolice"
)

func TestDiagnostics(t *testing.T) {
	checker := typolice.NewProseChecker()
	for _, tc := range []struct {
		input, typo, preferred string
		rule                   typolice.RuleID
		confidence             typolice.Confidence
		safe                   bool
	}{
		{"🍎 gIt hUb", "gIt hUb", "GitHub", typolice.RuleSpelling, typolice.HighConfidence, true},
		{"AWS Q", "AWS Q", "Amazon Q", typolice.RuleAWSPrefix, typolice.HighConfidence, true},
		{"Amazon Lambda", "Amazon Lambda", "AWS Lambda", typolice.RuleAWSPrefix, typolice.HighConfidence, true},
		{"aws lambda", "aws lambda", "AWS Lambda", typolice.RuleSpelling, typolice.HighConfidence, true},
		{"an open AI model", "open AI", "OpenAI", typolice.RuleAmbiguous, typolice.NeedsReview, false},
		{"Open　AI", "Open　AI", "OpenAI", typolice.RuleAmbiguous, typolice.NeedsReview, false},
		{"GCP", "GCP", "Google Cloud", typolice.RuleAbbreviation, typolice.NeedsReview, false},
		{"Google Cloud Platform", "Google Cloud Platform", "Google Cloud", typolice.RuleRename, typolice.NeedsReview, false},
	} {
		got := checker.Diagnostics(tc.input)
		if len(got) != 1 {
			t.Fatalf("%q: expected one suggestion, got %+v", tc.input, got)
		}
		d := got[0]
		if d.Typo != tc.typo || d.Preferred != tc.preferred || tc.input[d.Start:d.End] != tc.typo ||
			d.RuleID != tc.rule || d.Confidence != tc.confidence || d.SafeToFix != tc.safe || d.Reason == "" {
			t.Errorf("%q: got %+v, want %+v", tc.input, d, tc)
		}
	}
}

func TestLiteralDiagnosticsKeepOverlapsForReview(t *testing.T) {
	got := new(typolice.Checker).Diagnostics("AWS EC2 Auto Scaling")
	if len(got) != 2 || got[0].Typo != "AWS EC2" || got[1].Typo != "AWS EC2 Auto Scaling" ||
		got[0].SafeToFix || got[1].SafeToFix {
		t.Fatalf("got %+v", got)
	}
}

func TestWithoutAbbreviations(t *testing.T) {
	for _, newChecker := range []func(...map[string][]string) *typolice.Checker{typolice.NewChecker, typolice.NewProseChecker} {
		c := newChecker()
		without := c.WithoutAbbreviations()
		if len(c.Check("GCP")) != 1 || len(without.Check("GCP")) != 0 || len(without.Findings("GCP")) != 0 {
			t.Error("only the derived checker should allow GCP")
		}
		if got := without.Diagnostics("GCP Google Cloud Platform"); len(got) != 1 || got[0].RuleID != typolice.RuleRename {
			t.Errorf("got %+v, want only the historical name", got)
		}
		custom := map[string][]string{"Google Cloud": {"GCP"}}
		override := newChecker(custom).WithoutAbbreviations()
		custom["Google Cloud"][0] = "other"
		got := override.Diagnostics("GCP")
		if len(got) != 1 || got[0].RuleID != typolice.RuleCustom || got[0].SafeToFix || got[0].Confidence != typolice.NeedsReview {
			t.Errorf("explicit override with identical replacement: got %+v", got)
		}
	}
}

func TestWithoutAbbreviationsKeepsWholeProseMatch(t *testing.T) {
	prefix := map[string][]string{"Container": {"GC"}}
	c := typolice.NewProseChecker(prefix).WithoutAbbreviations()
	if got := c.Findings("GCP GC"); len(got) != 1 || got[0].Start != 4 || got[0].Preferred != "Container" {
		t.Errorf("expected only the standalone GC, got %v", got)
	}
	c = typolice.NewProseChecker(prefix, map[string][]string{"Exact": {"GCP"}}).WithoutAbbreviations()
	if got := c.Check("GCP"); len(got) != 1 || got[0].Preferred != "Exact" {
		t.Errorf("expected the explicit GCP alias, got %v", got)
	}
}
