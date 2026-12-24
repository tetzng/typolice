package prose_test

import (
	"os"
	"slices"
	"testing"

	"github.com/tetzng/typolice/internal/prose"
)

func TestTuning(t *testing.T) {
	evaluate(t, "tuning.json", true)
}

func TestHeldOut(t *testing.T) {
	if os.Getenv("PROSE_EVAL") == "" {
		t.Skip("set PROSE_EVAL=1 for the reserved evaluation")
	}
	evaluate(t, "held-out.json", false)
}

type scores struct{ docs, correct, extra, missed int }

func evaluate(t *testing.T, file string, checkPlain bool) {
	t.Helper()
	var examples []struct {
		ID, Format, Text string
		Expected         []struct {
			Range           [2]int
			Typo, Preferred string
		}
	}
	fixture(t, "testdata/prose/"+file, &examples)
	m := matcher(t)
	counts := map[string]*scores{"plain": {}, "markdown": {}}
	for _, ex := range examples {
		score := counts[ex.Format]
		score.docs++
		var want []prose.Match
		for _, label := range ex.Expected {
			start, end := label.Range[0], label.Range[1]
			if ex.Text[start:end] != label.Typo {
				t.Fatalf("%s: wrong label %q", ex.ID, label.Typo)
			}
			want = append(want, prose.Match{Start: start, End: end, Preferred: label.Preferred})
		}
		got := m.Scan(ex.Text)
		if !slices.Equal(got, want) {
			t.Logf("%s (%s) got %v want %v", ex.ID, ex.Format, got, want)
			if checkPlain && ex.Format == "plain" {
				t.Fail()
			}
		}
		for _, hit := range got {
			if slices.Contains(want, hit) {
				score.correct++
			} else {
				score.extra++
			}
		}
		for _, hit := range want {
			if !slices.Contains(got, hit) {
				score.missed++
			}
		}
	}
	for _, format := range []string{"plain", "markdown"} {
		score := counts[format]
		t.Logf("%s %s documents=%d tp=%d fp=%d fn=%d", file, format, score.docs, score.correct, score.extra, score.missed)
	}
}
