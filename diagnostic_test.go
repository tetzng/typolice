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

func TestMarkdownDiagnostics(t *testing.T) {
	text := "# GITHUB AND GITLAB\r\nGITHUB\n   > Gitlab\n## Use GITHUB\n日本語Git**hub**。"
	want := []struct {
		typo string
		high bool
	}{
		{"GITHUB", false}, {"GITLAB", false}, {"GITHUB", true},
		{"Gitlab", false}, {"GITHUB", true}, {"Git**hub**", false},
	}
	checker := typolice.NewProseChecker()
	got := checker.Diagnostics(text)
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, d := range got {
		w := want[i]
		level := typolice.NeedsReview
		if w.high {
			level = typolice.HighConfidence
		}
		if d.Typo != w.typo || text[d.Start:d.End] != w.typo || d.SafeToFix != w.high ||
			d.Confidence != level || d.RuleID != typolice.RuleSpelling {
			t.Errorf("diagnostic %d: got %+v, want %+v", i, d, w)
		}
	}
}

func TestMarkdownFixSafety(t *testing.T) {
	p := typolice.Project{Rules: map[typolice.RuleID]string{typolice.RuleSpelling: "high"}}
	checker, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	got := checker.Diagnostics("# GITHUB\n>Gitlab\nGit*hub*")
	if len(got) != 3 {
		t.Fatalf("got %+v", got)
	}
	for _, d := range got {
		if d.Confidence != typolice.HighConfidence || d.SafeToFix {
			t.Errorf("overriding confidence should never enable a fix: %+v", d)
		}
	}
}

func TestProjectEmphasisOverlaps(t *testing.T) {
	p := typolice.Project{Rules: map[typolice.RuleID]string{typolice.RuleSpelling: "off"}}
	checker, err := p.NewChecker(true, map[string][]string{"Repo": {"Git"}})
	if err != nil {
		t.Fatal(err)
	}
	got := checker.Findings("Git**Hub** Git**hub**")
	want := typolice.Finding{Start: 11, End: 14, Typo: "Git", Preferred: "Repo"}
	if len(got) != 1 || got[0] != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestEmphasisRuleSelection(t *testing.T) {
	text := "日本語 Ama*zon* ec2 A**WS** lambda A*WS* EC2"
	for _, tc := range []struct {
		off, want typolice.RuleID
		typos     []string
	}{
		{typolice.RuleSpelling, typolice.RuleAWSPrefix, []string{"A*WS* EC2"}},
		{typolice.RuleAWSPrefix, typolice.RuleSpelling, []string{"Ama*zon* ec2", "A**WS** lambda"}},
	} {
		p := typolice.Project{Rules: map[typolice.RuleID]string{tc.off: "off"}}
		c, err := p.NewChecker(true)
		if err != nil {
			t.Fatal(err)
		}
		got := c.Diagnostics(text)
		if len(got) != len(tc.typos) {
			t.Errorf("%s off: got %+v, want %v", tc.off, got, tc.typos)
			continue
		}
		for i, d := range got {
			if d.RuleID != tc.want || d.Typo != tc.typos[i] || text[d.Start:d.End] != d.Typo ||
				d.Confidence != typolice.NeedsReview || d.SafeToFix {
				t.Errorf("%s off: got %+v, want %s for %q", tc.off, d, tc.want, tc.typos[i])
			}
		}
	}
}

func TestEmphasisExactAliases(t *testing.T) {
	p := typolice.Project{Allow: map[string]string{"Amazon ec2": "Amazon EC2", "Ama**zon** ec2": "Amazon EC2"}}
	c, err := p.NewChecker(true, map[string][]string{"Local": {"Amazon ec2", "Amaz*on* ec2"}})
	if err != nil {
		t.Fatal(err)
	}
	got := c.Diagnostics("Ama*zon* ec2 Ama**zon** ec2 Amaz*on* ec2")
	if len(got) != 2 || got[0].Typo != "Ama*zon* ec2" || got[0].RuleID != typolice.RuleSpelling ||
		got[1].Typo != "Amaz*on* ec2" || got[1].Preferred != "Local" || got[1].RuleID != typolice.RuleCustom {
		t.Errorf("got %+v", got)
	}
}
