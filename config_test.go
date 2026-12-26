package typolice_test

import (
	"slices"
	"testing"

	"github.com/tetzng/typolice"
)

func TestProjectConfidenceAndSnapshot(t *testing.T) {
	p := typolice.Project{
		Rules: map[typolice.RuleID]string{
			typolice.RuleSpelling:     "review",
			typolice.RuleAbbreviation: "high",
			typolice.RuleCustom:       "high",
		},
		Allow:        map[string]string{"VSCode": "VS Code"},
		Dictionaries: []map[string][]string{{"Team": {"TeamX"}}},
	}
	c, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	clear(p.Rules)
	clear(p.Allow)
	p.Dictionaries[0]["Team"][0] = "other"
	got := c.Diagnostics("Github GCP TeamX VSCode AWS S3")
	if len(got) != 4 {
		t.Fatalf("unexpected suggestions %v", got)
	}
	for i, want := range []struct {
		alias      string
		confidence typolice.Confidence
		safe       bool
	}{{"Github", typolice.NeedsReview, false}, {"GCP", typolice.HighConfidence, false}, {"TeamX", typolice.HighConfidence, false}, {"AWS S3", typolice.HighConfidence, true}} {
		d := got[i]
		if d.Typo != want.alias || d.Confidence != want.confidence || d.SafeToFix != want.safe {
			t.Errorf("got %+v, want %+v", d, want)
		}
	}
}

func TestProjectValidatesActiveRules(t *testing.T) {
	for _, tc := range []struct {
		p     typolice.Project
		alias string
	}{
		{typolice.Project{SkipGeneral: true}, "Github"},
		{typolice.Project{SkipAWS: true}, "AWS S3"},
		{typolice.Project{Rules: map[typolice.RuleID]string{typolice.RuleAbbreviation: "off"}}, "GCP"},
		{typolice.Project{Allow: map[string]string{"VSCode": "VS Code"}}, "VSCode"},
		{typolice.Project{Rules: map[typolice.RuleID]string{typolice.RuleSpelling: "off"}}, "gIt hUb"},
	} {
		dict := map[string][]string{tc.alias: {"TeamX"}}
		if _, err := (typolice.Project{}).NewChecker(true, dict); err == nil {
			t.Errorf("missing chain for %q", tc.alias)
		}
		checker, err := tc.p.NewChecker(true, dict)
		if err != nil {
			t.Fatalf("%q: %v", tc.alias, err)
		}
		got := checker.Check("TeamX " + tc.alias)
		if len(got) != 1 || got[0].Preferred != tc.alias {
			t.Errorf("%q: %v", tc.alias, got)
		}
	}
}

func TestProjectProseOverlaps(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		project    typolice.Project
		explicit   map[string][]string
		want       []typolice.CheckResult
	}{
		{
			"disabled longer alias", "Github Team",
			typolice.Project{Rules: map[typolice.RuleID]string{typolice.RuleCustom: "off"}},
			map[string][]string{"Repo": {"Github"}},
			[]typolice.CheckResult{{Typo: "Github", Preferred: "Repo"}},
		},
		{
			"allowed longer alias", "Github Team",
			typolice.Project{Allow: map[string]string{"Github Team": "House Style"}},
			nil,
			[]typolice.CheckResult{{Typo: "Github", Preferred: "GitHub"}},
		},
		{
			"later start", "Github Team",
			typolice.Project{Rules: map[typolice.RuleID]string{typolice.RuleCustom: "off", typolice.RuleSpelling: "off"}},
			map[string][]string{"Group": {"Team"}},
			[]typolice.CheckResult{{Typo: "Team", Preferred: "Group"}},
		},
		{
			"allowed override", "Gitlab",
			typolice.Project{Allow: map[string]string{"Gitlab": "House Style"}},
			nil, nil,
		},
		{
			"shorter built-in", "AWS EC2 Auto Scaling",
			typolice.Project{Allow: map[string]string{"AWS EC2 Auto Scaling": "Amazon EC2 Auto Scaling"}},
			nil,
			[]typolice.CheckResult{{Typo: "AWS EC2", Preferred: "Amazon EC2"}},
		},
		{
			"canonical protection", "GitHub",
			typolice.Project{Rules: map[typolice.RuleID]string{typolice.RuleSpelling: "off"}},
			map[string][]string{"Repo": {"Git"}},
			nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.project.Dictionaries = []map[string][]string{{"House Style": {"Github Team", "Gitlab"}}}
			checker, err := tc.project.NewChecker(true, tc.explicit)
			if err != nil {
				t.Fatal(err)
			}
			if got := checker.Check(tc.text); !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestInspectAlias(t *testing.T) {
	project := typolice.Project{
		SkipAWS: true, NFC: true,
		Dictionaries: []map[string][]string{{"Team": {"Café", "foo/bar"}}},
		Allow:        map[string]string{"Cafe\u0301": "Team"},
		Rules:        map[typolice.RuleID]string{typolice.RuleCustom: "off", typolice.RuleSpelling: "review"},
	}
	c, err := project.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	for _, alias := range []string{"", "AWS S3", "Github Team", "foo/bar"} {
		if d, reason := c.InspectAlias(alias); d != (typolice.Diagnostic{}) || reason != "" {
			t.Errorf("unexpected match for %q: %+v %q", alias, d, reason)
		}
	}
	for alias, want := range map[string]string{"Cafe\u0301": "project allow", "Café": "rule off"} {
		d, reason := c.InspectAlias(alias)
		if reason != want || d.RuleID != typolice.RuleCustom || d.Typo != alias || d.Preferred != "Team" || d.SafeToFix {
			t.Errorf("suppressed %q: %+v %q", alias, d, reason)
		}
	}
	explicit, err := project.NewChecker(true, map[string][]string{"Team": {"Café"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		checker *typolice.Checker
		alias   string
	}{{c, "Github"}, {explicit, "Cafe\u0301"}} {
		d, reason := tc.checker.InspectAlias(tc.alias)
		got := tc.checker.Diagnostics(tc.alias)
		if reason != "" || d.Confidence != typolice.NeedsReview || len(got) != 1 || got[0] != d {
			t.Errorf("active %q: %+v %q, diagnostics %v", tc.alias, d, reason, got)
		}
	}
}
