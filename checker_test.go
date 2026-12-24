package typolice_test

import (
	"slices"
	"sync"
	"testing"

	"github.com/tetzng/typolice"
)

func TestCheckerSnapshotsOverlays(t *testing.T) {
	overlay := map[string][]string{"Storage": {"AWS S3"}}
	checker := typolice.NewChecker(overlay)
	overlay["Storage"][0] = "Gitlab"
	overlay["Other"] = []string{"AWS S3"}

	want := []typolice.CheckResult{{Typo: "AWS S3", Preferred: "Storage"}, {Typo: "Gitlab", Preferred: "GitLab"}}
	got := checker.Check("AWS S3 and Gitlab")
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	got[0].Preferred = "Changed"
	if got := checker.Check("AWS S3 and Gitlab"); !slices.Equal(got, want) {
		t.Fatalf("after editing results, got %v, want %v", got, want)
	}
}

func TestCheckerConcurrent(t *testing.T) {
	checker := typolice.NewChecker()
	aws := typolice.CheckResult{Typo: "AWS S3", Preferred: "Amazon S3"}
	cases := []struct {
		text string
		want []typolice.CheckResult
	}{
		{"AWS S3 and AWS S3", []typolice.CheckResult{aws, aws}},
		{"Amazon S3", nil},
		{"Chat GPT", []typolice.CheckResult{{Typo: "Chat GPT", Preferred: "ChatGPT"}}},
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for _, tc := range cases {
				if got := checker.Check(tc.text); !slices.Equal(got, tc.want) {
					t.Errorf("Check(%q) = %v, want %v", tc.text, got, tc.want)
				}
				checkFindings(t, checker, tc.text, tc.want)
			}
		})
	}
	wg.Wait()
}
