package typolice_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func TestProseInterruptedNames(t *testing.T) {
	gap := strings.Repeat(" ", 65536)
	text := "Git" + gap + "\xffHub Cha" + gap + "tGPT Chat" + gap + "\nGPT [Github](url"
	start := strings.Index(text, "Github")
	want := typolice.Finding{Start: start, End: start + 6, Typo: "Github", Preferred: "GitHub"}
	if got := typolice.NewProseChecker().Findings(text); len(got) != 1 || got[0] != want {
		t.Fatalf("got %d findings, want only %+v", len(got), want)
	}
}

func FuzzProseDocument(f *testing.F) {
	dict := map[string][]string{"Team": {"TeamX", "Café"}}
	ordinary := typolice.NewProseChecker(dict)
	normalized, err := (typolice.Project{FoldWidth: true, NFC: true}).NewChecker(true, dict)
	if err != nil {
		f.Fatal(err)
	}
	html, err := normalized.WithFormat("html")
	if err != nil {
		f.Fatal(err)
	}
	goSource, err := normalized.WithFormat("go")
	if err != nil {
		f.Fatal(err)
	}
	goStrings, err := normalized.WithFormat("go-strings")
	if err != nil {
		f.Fatal(err)
	}
	lineComments, err := normalized.WithFormat("line-comments")
	if err != nil {
		f.Fatal(err)
	}
	translations, err := normalized.WithFormat("json")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(`{"Github":["{{Github}}","\ud83c\udf4e \"Git\u0068ub", "Cafe\u0301"]}`)
	f.Add("package p\r\n//line Github:70\r\nvar Github = \"Github\" /*🍎\r\nＧｉｔＨｕｂ*/")
	f.Add("package p\nvar x = `🍎\r\nTeamX` + " + `"\\ \xf0\x9f\x8d\x8e Git\u0068ub \103afe\u0301"`)
	f.Add(`<img alt="&amp; Github"><p>Chat GPT</p><code>TeamX`)
	f.Add("🍎\xffＧｉｔＨｕｂ Cafe\u0301 [TeamＸ](TeamＸ)")
	f.Add("Git\xffHub [TeamX](https://example.org/Github")
	f.Add("Chat" + strings.Repeat(" ", 2048) + "GPT\n```sh\nGithub")
	f.Add("<!-- typolice:ignore-next-line spelling -- example -->\r\nGithub AWS S3\nGit**hub**")
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 4096 {
			t.Skip()
		}
		for _, checker := range []*typolice.Checker{ordinary, normalized, html, goSource, goStrings, lineComments, translations} {
			doc, _ := checker.CheckDocument(text)
			findings, results := checker.Findings(text), checker.Check(text)
			if len(doc) != len(findings) || len(doc) != len(results) || !slices.Equal(doc, checker.Diagnostics(text)) {
				t.Fatal("inconsistent document results")
			}
			end := 0
			for i, d := range doc {
				if d.Start < end || d.Start >= d.End || d.End > len(text) || text[d.Start:d.End] != d.Typo {
					t.Fatalf("invalid range: %+v", d)
				}
				if d.Finding != findings[i] || d.Typo != results[i].Typo || d.Preferred != results[i].Preferred {
					t.Fatalf("suggestion %d: %+v, finding %+v, result %+v", i, d, findings[i], results[i])
				}
				end = d.End
			}
		}
	})
}
