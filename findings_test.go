package typolice_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/tetzng/typolice"
)

func ExampleChecker_Findings() {
	text := "🍎 GithubでChat GPT、Github"
	for _, f := range typolice.NewChecker().Findings(text) {
		fmt.Printf("[%d,%d) %s → %s\n", f.Start, f.End, text[f.Start:f.End], f.Preferred)
	}
	// Output:
	// [5,11) Github → GitHub
	// [14,22) Chat GPT → ChatGPT
	// [25,31) Github → GitHub
}

func TestCheckerFindingsOverlap(t *testing.T) {
	checker := typolice.NewChecker(map[string][]string{
		"pair":    {"猫猫"},
		"triple":  {"猫猫猫"},
		"invalid": {"\xff"},
	})
	text := "\xff猫猫猫\xff"
	want := []typolice.Finding{
		{Start: 0, End: 1, Typo: "\xff", Preferred: "invalid"},
		{Start: 1, End: 7, Typo: "猫猫", Preferred: "pair"},
		{Start: 1, End: 10, Typo: "猫猫猫", Preferred: "triple"},
		{Start: 4, End: 10, Typo: "猫猫", Preferred: "pair"},
		{Start: 10, End: 11, Typo: "\xff", Preferred: "invalid"},
	}
	got := checker.Findings(text)
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	got[0].Typo = "changed"
	if again := checker.Findings(text); !slices.Equal(again, want) {
		t.Fatalf("after editing findings, got %+v, want %+v", again, want)
	}
}

func checkFindings(t *testing.T, checker *typolice.Checker, text string, want []typolice.CheckResult) {
	t.Helper()
	got := checker.Findings(text)
	if len(got) != len(want) {
		t.Errorf("got %d findings, want %d", len(got), len(want))
		return
	}
	for i, expected := range want {
		f := got[i]
		if text[f.Start:f.End] != f.Typo || f.Typo != expected.Typo || f.Preferred != expected.Preferred {
			t.Errorf("finding %d: got %+v, want %+v", i, f, expected)
		}
	}
}
