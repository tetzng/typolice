package typolice_test

import (
	"slices"
	"testing"

	"github.com/tetzng/typolice"
)

func TestInspectPartialOverlaps(t *testing.T) {
	c := typolice.NewProseChecker(map[string][]string{
		"First": {"A B"}, "Second": {"B C"}, "Third": {"C D"}, "Fourth": {"D E"},
		"Short": {"A", "B", "D"}, "Last": {"B C D"},
	})
	const text = "A B C D E"
	first := typolice.Finding{Start: 0, End: 3, Typo: "A B", Preferred: "First"}
	third := typolice.Finding{Start: 4, End: 7, Typo: "C D", Preferred: "Third"}
	want := []typolice.Overlap{
		{Selected: first, Skipped: typolice.Finding{Start: 2, End: 7, Typo: "B C D", Preferred: "Last"}},
		{Selected: third, Skipped: typolice.Finding{Start: 6, End: 9, Typo: "D E", Preferred: "Fourth"}},
	}
	if got := c.InspectOverlaps(text); !slices.Equal(got, want) {
		t.Errorf("overlaps: %+v", got)
	}
	if got := c.Findings(text); !slices.Equal(got, []typolice.Finding{first, third}) {
		t.Errorf("corrections: %+v", got)
	}
	for _, input := range []string{"A B", "A B `C`", "`A B C`", "https://example.org/A B C", "<!-- typolice:ignore-next-line custom -- example -->\nA B C"} {
		if got := c.InspectOverlaps(input); len(got) != 0 {
			t.Errorf("%q: %+v", input, got)
		}
	}
}

func TestInspectOverlapsInsideOneSelection(t *testing.T) {
	c := typolice.NewProseChecker(map[string][]string{
		"First": {"ABCD"}, "Second": {"BCDEF"}, "Third": {"CDE"}, "Last": {"DEFG"},
	})
	got := c.InspectOverlaps("ABCDEFG")
	if len(got) != 3 || got[0].Skipped.Typo != "BCDEF" || got[1].Skipped.Typo != "CDE" || got[2].Skipped.Typo != "DEFG" {
		t.Fatalf("skipped: %+v", got)
	}
	for _, pair := range got {
		if pair.Selected.Typo != "ABCD" {
			t.Errorf("selected: %+v", pair)
		}
	}
}

func TestInspectOverlapsOriginalBytes(t *testing.T) {
	p := typolice.Project{Normalize: map[string][]string{"First": {"nfc"}, "Second": {"fold-width"}}}
	c, err := p.NewChecker(true, map[string][]string{"First": {"Café B"}, "Second": {"B C"}})
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "\ufeff🍎\r\n"
	const text = prefix + "Cafe\u0301 B Ｃ"
	want := typolice.Overlap{
		Selected: typolice.Finding{Start: len(prefix), End: len(prefix) + 8, Typo: "Cafe\u0301 B", Preferred: "First"},
		Skipped:  typolice.Finding{Start: len(prefix) + 7, End: len(text), Typo: "B Ｃ", Preferred: "Second"},
	}
	if got := c.InspectOverlaps(text); len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestInspectOverlapsSuppression(t *testing.T) {
	aliases := map[string][]string{"Team": {"hub app"}}
	c := typolice.NewProseChecker(aliases)
	const text = "Github app"
	if got := c.InspectOverlaps(text); len(got) != 1 || got[0].Selected.Preferred != "GitHub" || got[0].Skipped.Typo != "hub app" {
		t.Fatalf("overlaps: %+v", got)
	}
	for _, id := range []string{"custom", "spelling"} {
		input := "<!-- typolice:ignore-next-line " + id + " -- example -->\n" + text
		if got := c.InspectOverlaps(input); len(got) != 0 {
			t.Errorf("suppressed %s: %+v", id, got)
		}
	}
	project := typolice.Project{Dictionaries: []map[string][]string{aliases}, Allow: map[string]string{"hub app": "Team"}}
	allowed, err := project.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	json, err := c.WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	for _, checker := range []*typolice.Checker{allowed, json, typolice.NewChecker(aliases)} {
		if got := checker.InspectOverlaps(text); len(got) != 0 {
			t.Errorf("unexpected overlap: %+v", got)
		}
	}
}
