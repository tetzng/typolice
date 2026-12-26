package typolice_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/tetzng/typolice"
)

type proseExample struct {
	ID       string
	Language string
	Format   string
	Text     string
	Expected []struct {
		Range     []*int
		Typo      string
		Preferred string
		Rule      typolice.RuleID
	}
}

func TestProseExamples(t *testing.T) {
	checker := typolice.NewProseChecker()
	ids := make(map[string]bool)
	texts := make(map[string]string)
	for _, corpus := range []struct {
		name    string
		minDocs int
	}{{"tuning.json", 14}, {"held-out.json", 18}} {
		name := corpus.name
		data, err := fs.ReadFile(os.DirFS("testdata/prose"), name)
		if err != nil {
			t.Fatal(err)
		}
		if !utf8.Valid(data) {
			t.Fatalf("%s: invalid UTF-8", name)
		}
		var examples []proseExample
		if err := json.Unmarshal(data, &examples); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(examples) < corpus.minDocs {
			t.Fatalf("%s: got %d documents, want at least %d", name, len(examples), corpus.minDocs)
		}
		for i, ex := range examples {
			if strings.TrimSpace(ex.ID) == "" || ids[ex.ID] {
				t.Fatalf("%s example %d: missing or duplicate id %q", name, i, ex.ID)
			}
			ids[ex.ID] = true
			if ex.Language != "en" && ex.Language != "ja" {
				t.Errorf("%s: invalid language %q", ex.ID, ex.Language)
			}
			if ex.Format != "plain" && ex.Format != "markdown" {
				t.Errorf("%s: invalid format %q", ex.ID, ex.Format)
			}
			text := strings.TrimSpace(ex.Text)
			if text == "" || ex.Expected == nil {
				t.Fatalf("%s: missing text or expected labels", ex.ID)
			}
			if previous, found := texts[text]; found {
				t.Errorf("%s: duplicates input from %s", ex.ID, previous)
			}
			texts[text] = ex.ID

			got, issues := checker.CheckDocument(ex.Text)
			if len(issues) != 0 || len(got) != len(ex.Expected) {
				t.Errorf("%s: got %+v, issues %v, want %d suggestions", ex.ID, got, issues, len(ex.Expected))
				continue
			}
			previousEnd := 0
			for j, hit := range ex.Expected {
				if len(hit.Range) != 2 || hit.Range[0] == nil || hit.Range[1] == nil {
					t.Fatalf("%s: expected two byte offsets for %q", ex.ID, hit.Typo)
				}
				start, end := *hit.Range[0], *hit.Range[1]
				if start < previousEnd || end <= start || end > len(ex.Text) || ex.Text[start:end] != hit.Typo {
					t.Fatalf("%s: invalid range [%d, %d) for %q", ex.ID, start, end, hit.Typo)
				}
				if strings.TrimSpace(hit.Typo) == "" || strings.TrimSpace(hit.Preferred) == "" || hit.Preferred == hit.Typo {
					t.Errorf("%s: invalid correction %q to %q", ex.ID, hit.Typo, hit.Preferred)
				}
				want := typolice.Finding{Start: start, End: end, Typo: hit.Typo, Preferred: hit.Preferred}
				if got[j].Finding != want || got[j].RuleID != hit.Rule {
					t.Errorf("%s suggestion %d: got %+v, want %s %+v", ex.ID, j, got[j], hit.Rule, want)
				}
				previousEnd = end
			}
		}
	}
}
