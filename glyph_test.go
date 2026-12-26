package typolice_test

import (
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func TestGlyphReview(t *testing.T) {
	const text = "👩‍💻 O 0 I 1 x − y = 0 A123-004 0penAI42 x0penAI Git\u200bHub、0penAI。"
	if got := typolice.NewProseChecker().Diagnostics(text); len(got) != 0 {
		t.Fatalf("default prose reported %+v", got)
	}
	p := typolice.Project{CheckGlyphs: true, Rules: map[typolice.RuleID]string{typolice.RuleGlyph: "high"}}
	if _, err := p.NewChecker(false); err == nil {
		t.Fatal("accepted glyph checks without prose")
	}
	c, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	ds := c.Diagnostics(text)
	if len(ds) != 2 {
		t.Fatalf("got %+v", ds)
	}
	for i, want := range []struct{ typo, preferred, reason string }{
		{"Git\u200bHub", "GitHub", "invisible character U+200B at byte 3 of match"},
		{"0penAI", "OpenAI", "digit/letter lookalike U+0030 at byte 0 of match"},
	} {
		d := ds[i]
		if d.RuleID != typolice.RuleGlyph || d.Confidence != typolice.NeedsReview || d.SafeToFix ||
			d.Start != strings.LastIndex(text, want.typo) || text[d.Start:d.End] != want.typo ||
			d.Typo != want.typo || d.Preferred != want.preferred || d.Reason != want.reason {
			t.Errorf("got %+v, want %+v", d, want)
		}
	}
}

func TestGlyphComparison(t *testing.T) {
	c, err := (typolice.Project{CheckGlyphs: true, FoldWidth: true, NFC: true}).NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, preferred, detail string }{
		{"ＡＷＳ X‑Ray", "AWS X-Ray", "hyphen lookalike U+2011 at byte 11"},
		{"AWS\u200b X-Ray", "AWS X-Ray", "invisible character U+200B at byte 3"},
		{"AWS \u200bX-Ray", "AWS X-Ray", "invisible character U+200B at byte 4"},
		{"Google\u2060 Cloud", "Google Cloud", "invisible character U+2060 at byte 6"},
		{"Google \u2060Cloud", "Google Cloud", "invisible character U+2060 at byte 7"},
		{"Git\u200dLab", "GitLab", "invisible character U+200D at byte 3"},
		{"Ｇit\u2060Hub", "GitHub", "invisible character U+2060 at byte 5"},
		{"G1tHub", "GitHub", "digit/letter lookalike U+0031 at byte 1"},
		{"０penAI", "OpenAI", "digit/letter lookalike U+FF10 at byte 0"},
	} {
		got := c.Diagnostics(tc.input)
		if len(got) != 1 || got[0].Preferred != tc.preferred || got[0].Typo != tc.input || got[0].SafeToFix ||
			got[0].RuleID != typolice.RuleGlyph || !strings.Contains(got[0].Reason, tc.detail) {
			t.Errorf("%q: got %+v", tc.input, got)
		}
	}
	const skip = "Amazon Linux 2023 Amazon AppStream 2.0 Gin\u200bHub Git\xffHub 0penAI.md [link](0penAI) " +
		"https://example.com/Git\u200bHub `0penAI`\n```\nAWS X‑Ray\n```\naws s3 cp 0penAI ./local\n"
	if got := c.Diagnostics(skip); len(got) > 0 {
		t.Errorf("unexpected matches %+v", got)
	}
}

func TestGlyphPolicy(t *testing.T) {
	p := typolice.Project{CheckGlyphs: true, Allow: map[string]string{"0penAI": "OpenAI"}}
	c, err := p.NewChecker(true, map[string][]string{"Local": {"G1tHub"}})
	if err != nil {
		t.Fatal(err)
	}
	ds, issues := c.CheckDocument("0penAI\n<!-- typolice:ignore-next-line glyph -- sample -->\nGit\u200bHub Github G1tHub")
	if len(issues) > 0 || len(ds) != 2 || ds[0].RuleID != typolice.RuleSpelling || !ds[0].SafeToFix ||
		ds[1].RuleID != typolice.RuleCustom || ds[1].Preferred != "Local" {
		t.Fatalf("got %+v, issues %+v", ds, issues)
	}
	for _, project := range []typolice.Project{
		{CheckGlyphs: true, SkipGeneral: true},
		{CheckGlyphs: true, Rules: map[typolice.RuleID]string{typolice.RuleGlyph: "off"}},
	} {
		checker, err := project.NewChecker(true)
		if err != nil {
			t.Fatal(err)
		}
		if got := checker.Check("0penAI Git\u200bHub"); len(got) > 0 {
			t.Errorf("got %+v", got)
		}
	}
}
