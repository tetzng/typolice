package typolice_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/tetzng/typolice"
)

func TestScanLocated(t *testing.T) {
	const text = "🍎 Github\t日 Github\r\n\xffGithub"
	want := []typolice.Position{{Line: 1, Column: 3}, {Line: 1, Column: 12}, {Line: 2, Column: 2}}
	for _, checker := range []*typolice.Checker{typolice.NewChecker(), typolice.NewProseChecker()} {
		var got []typolice.Position
		stop := errors.New("stop")
		_, _, err := checker.ScanLocated(iotest.OneByteReader(strings.NewReader(text)), func(d typolice.Diagnostic, pos typolice.Position) error {
			if text[d.Start:d.End] != "Github" || d.Typo != "Github" {
				t.Fatalf("unexpected match %+v", d)
			}
			got = append(got, pos)
			if len(got) == len(want) {
				return stop
			}
			return nil
		})
		if !errors.Is(err, stop) || !slices.Equal(got, want) {
			t.Errorf("positions %v, error %v", got, err)
		}
	}
}

func TestScanLocatedStrayContinuation(t *testing.T) {
	text := strings.Repeat(".", (32<<10)-4) + "🍎\x80Github" + strings.Repeat(".", 128)
	var positions []int
	checker := typolice.NewChecker(map[string][]string{"Local": {"\x9f"}})
	_, _, err := checker.ScanLocated(strings.NewReader(text), func(_ typolice.Diagnostic, pos typolice.Position) error {
		positions = append(positions, pos.Column)
		return nil
	})
	if err != nil || !slices.Equal(positions, []int{32765, 32767}) {
		t.Errorf("columns %v, error %v", positions, err)
	}
}
