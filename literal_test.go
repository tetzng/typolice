package typolice

import (
	"slices"
	"strings"
	"testing"
)

func TestLiteralByteColumns(t *testing.T) {
	var text strings.Builder
	var aliases []string
	var want []Finding
	for i := range 256 {
		alias := string([]byte{byte(i)})
		text.WriteString(alias)
		aliases = append(aliases, alias)
		want = append(want, Finding{Start: i, End: i + 1, Typo: alias, Preferred: "byte"})
	}
	want[255].Preferred = "override"
	for range 2 {
		checker := compileChecker(nil, nil, []map[string][]string{
			{"byte": aliases}, {"override": {"", "\xff"}},
		})
		if got := checker.Findings(text.String()); !slices.Equal(got, want) {
			t.Fatalf("byte matches = %v, want %v", got, want)
		}
		slices.Reverse(aliases)
	}
}

func TestLiteralLargeIndex(t *testing.T) {
	alias := strings.Repeat("a", 1<<16)
	checker := compileChecker(nil, nil, []map[string][]string{{"long": {alias}}})
	got := checker.Findings(alias[1:] + "!" + alias)
	want := Finding{Start: len(alias), End: 2 * len(alias), Typo: alias, Preferred: "long"}
	if len(got) != 1 || got[0] != want {
		t.Fatal("expected one match after the byte outside the dictionary")
	}
}
