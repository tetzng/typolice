package typolice

import (
	"fmt"
	"strings"
	"testing"
)

func TestValidateOverlays(t *testing.T) {
	for _, tc := range []struct {
		name     string
		overlays []map[string][]string
		want     string
	}{
		{"built-ins", nil, ""},
		{"duplicate alias", []map[string][]string{{"Z": {"private"}, "Y": {"private"}}}, "duplicate alias"},
		{"built-in chain", []map[string][]string{{"AWS S3": {"private"}}}, "dictionary chain"},
		{"built-in cycle", []map[string][]string{{"AWS S3": {"Amazon S3"}}}, "dictionary cycle"},
		{"cycle resolved by later file", []map[string][]string{
			{"X": {"Y"}, "Y": {"X"}}, {"Z": {"X", "Y"}},
		}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateOverlays(tc.overlays...)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.HasPrefix(err.Error(), tc.want) || strings.Contains(err.Error(), "private") {
				t.Fatalf("got %v, want %q without dictionary text", err, tc.want)
			}
		})
	}
}

func TestValidateOverlaysLongChain(t *testing.T) {
	dict := make(map[string][]string)
	for i := 0; i < 2048; i++ {
		dict[fmt.Sprintf("token%04d", i+1)] = []string{fmt.Sprintf("token%04d", i)}
	}
	const want = "dictionary chain: dictionary 1, sorted key 1, alias 1 -> dictionary 1, sorted key 2, alias 1"
	if err := ValidateOverlays(dict); err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
}

func TestRunWithOverlaysStillReportsSingleStep(t *testing.T) {
	overlay := map[string][]string{"Second": {"First"}, "Third": {"Second"}}
	got := RunWithOverlays("First", overlay)
	if len(got) != 1 || got[0] != (CheckResult{Typo: "First", Preferred: "Second"}) {
		t.Fatalf("expected a single step, got %v", got)
	}
}
