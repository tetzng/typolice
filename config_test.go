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
