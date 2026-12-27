package typolice_test

import (
	"slices"
	"testing"

	"github.com/tetzng/typolice"
)

func TestAWSServiceNames(t *testing.T) {
	c := typolice.NewProseChecker()
	const names = "Amazon GameLift, Amazon GameLift Servers, Amazon GameLift Streams, Amazon WorkSpaces Secure Browser."
	if got := c.Check(names); len(got) != 0 {
		t.Errorf("reported correct service: %+v", got)
	}
	const input = "AWS GameLift, AWS gameliftservers, Amazon GameLift streams, aws workspacessecurebrowser."
	want := []typolice.CheckResult{
		{Typo: "AWS GameLift", Preferred: "Amazon GameLift"},
		{Typo: "AWS gameliftservers", Preferred: "Amazon GameLift Servers"},
		{Typo: "Amazon GameLift streams", Preferred: "Amazon GameLift Streams"},
		{Typo: "aws workspacessecurebrowser", Preferred: "Amazon WorkSpaces Secure Browser"},
	}
	if got := c.Check(input); !slices.Equal(got, want) {
		t.Errorf("service spellings: %+v", got)
	}
	if got, err := c.Preview(input); err != nil || got != names {
		t.Errorf("preview: %q, %v", got, err)
	}
	if got := c.Check("Amazon WorkSpaces Secure Browsers, `AWS GameLift Servers`"); len(got) != 0 {
		t.Errorf("boundaries: %+v", got)
	}
}

func TestAWSFormerSpelling(t *testing.T) {
	c, err := (typolice.Project{Rules: map[typolice.RuleID]string{typolice.RuleSpelling: "high", typolice.RuleAWSPrefix: "high"}}).NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	const old = "Amazon WorkSpaces Secure Browse"
	for _, raw := range []string{
		old, "AWS WorkSpaces Secure Browse", "amazonWorkSpacesSecureBrowse",
		"AWS WorkSpaces Secure **Browse**", "Amazon WorkSpaces Secure *BROWSE*",
	} {
		got := c.Diagnostics(raw)
		if len(got) != 1 || got[0].Typo != raw || got[0].Preferred != old+"r" || got[0].SafeToFix || got[0].Confidence != typolice.NeedsReview {
			t.Errorf("former name %q: %+v", raw, got)
		}
		if text, err := c.Preview(raw); err != nil || text != raw {
			t.Errorf("preview %q: %q, %v", raw, text, err)
		}
	}
	if got := typolice.Run("AWS WorkSpaces Secure Browse"); len(got) != 1 || got[0].Preferred != old {
		t.Errorf("literal compatibility: %+v", got)
	}
}
