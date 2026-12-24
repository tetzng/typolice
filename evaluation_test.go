package typolice_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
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
	}
}

func TestProseExamples(t *testing.T) {
	ids := make(map[string]bool)
	texts := make(map[string]string)
	for _, name := range []string{"tuning.json", "held-out.json"} {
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
		if len(examples) == 0 {
			t.Fatalf("%s: no examples", name)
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

			previousEnd := 0
			for _, hit := range ex.Expected {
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
				previousEnd = end
			}
		}
	}
}
