package typolice_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func TestComparisonOffsets(t *testing.T) {
	dict := map[string][]string{"Coffee": {"Café"}}
	const text = "🍎\xffＧｉｔＨｕｂ、Cafe\u0301 ＡＷＳ Ｓ３ Github"
	for _, tc := range []struct {
		width, nfc bool
		want       []typolice.Finding
	}{
		{false, false, []typolice.Finding{
			{Start: 50, End: 56, Typo: "Github", Preferred: "GitHub"},
		}},
		{true, true, []typolice.Finding{
			{Start: 5, End: 23, Typo: "ＧｉｔＨｕｂ", Preferred: "GitHub"},
			{Start: 26, End: 32, Typo: "Cafe\u0301", Preferred: "Coffee"},
			{Start: 33, End: 49, Typo: "ＡＷＳ Ｓ３", Preferred: "Amazon S3"},
			{Start: 50, End: 56, Typo: "Github", Preferred: "GitHub"},
		}},
	} {
		p := typolice.Project{FoldWidth: tc.width, NFC: tc.nfc}
		c, err := p.NewChecker(true, dict)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Findings(text); !slices.Equal(got, tc.want) {
			t.Fatalf("got %+v, want %+v", got, tc.want)
		}
		ds := c.Diagnostics(text)
		if len(ds) != len(tc.want) {
			t.Fatalf("unexpected diagnostics %+v", ds)
		}
		for i, d := range ds {
			if d.Finding != tc.want[i] || d.SafeToFix != (d.Typo == "Github") {
				t.Errorf("unexpected diagnostic %+v", d)
			}
		}
	}
}

func TestComparisonScope(t *testing.T) {
	const text = "ＧｉｔＨｕｂ GitHub GitＨｕｂClient Ｇｉｔ＿Ｈｕｂ Git\xffHub ＧitＨｕｂ.md https://example.org/ＧｉｔＨｕｂ " +
		"`ＧｉｔＨｕｂ` [Cafe\u0301](Cafe\u0301) ｶﾅ ① １️⃣ 🍎 ＋ 𝐆𝐢𝐭𝐇𝐮𝐛 Ｎｅｘｔ．ｊｓ\n" +
		"aws s3 cp ＧｉｔＨｕｂ ./file\n```\nCafe\u0301\n```\n"
	dict := map[string][]string{"Coffee": {"Café"}, "Other": {"カナ", "1", "+", "apple"}}
	for _, tc := range []struct {
		p    typolice.Project
		want typolice.CheckResult
	}{
		{typolice.Project{FoldWidth: true}, typolice.CheckResult{Typo: "ＧｉｔＨｕｂ", Preferred: "GitHub"}},
		{typolice.Project{NFC: true}, typolice.CheckResult{Typo: "Cafe\u0301", Preferred: "Coffee"}},
	} {
		if _, err := tc.p.NewChecker(false, dict); err == nil {
			t.Fatal("accepted comparison in literal mode")
		}
		c, err := tc.p.NewChecker(true, dict)
		if err != nil {
			t.Fatal(err)
		}
		got := c.Check(text)
		if len(got) != 1 || got[0] != tc.want {
			t.Errorf("got %+v, want %+v", got, tc.want)
		}
	}
}

func TestComparisonRules(t *testing.T) {
	p := typolice.Project{
		FoldWidth: true, NFC: true,
		Allow:        map[string]string{"ＧｉｔＨｕｂ": "GitHub", "Cafe\u0301": "Coffee"},
		Rules:        map[typolice.RuleID]string{typolice.RuleCustom: "off", typolice.RuleSpelling: "high"},
		Dictionaries: []map[string][]string{{"Local": {"Café"}}},
	}
	c, err := p.NewChecker(true, map[string][]string{"Coffee": {"Cafe\u0301"}})
	if err != nil {
		t.Fatal(err)
	}
	const text = "ＧｉｔＨｕｂ GitＨｕｂ Cafe\u0301 ＧＣＰ Ｇoogle Cloud Platform ＡＷＳ S3"
	ds := c.Diagnostics(text)
	want := []typolice.RuleID{typolice.RuleSpelling, typolice.RuleCustom, typolice.RuleAbbreviation, typolice.RuleRename, typolice.RuleAWSPrefix}
	if len(ds) != len(want) {
		t.Fatalf("got %+v", ds)
	}
	for i, d := range ds {
		if d.SafeToFix || d.RuleID != want[i] {
			t.Errorf("unexpected diagnostic %+v", d)
		}
	}
	if ds[0].Typo != "GitＨｕｂ" || ds[0].Confidence != typolice.HighConfidence || ds[1].Preferred != "Coffee" {
		t.Errorf("unexpected project precedence %+v", ds)
	}
	if got := c.WithoutAbbreviations().Check("ＧＣＰ"); len(got) != 0 {
		t.Errorf("unexpected abbreviation %+v", got)
	}
	const suppressed = "🍎ＧｉｔＨｕｂ\n<!-- typolice:ignore-next-line custom -- café -->\r\nCafe\u0301\r\n<!-- typolice:ignore-next-line abbreviation -- reason -->\nＧＣＰ\n<!-- ｔypolice:ignore-next-line spelling -- reason -->\nGitＨｕｂ"
	got, issues := c.CheckDocument(suppressed)
	if len(issues) != 0 || len(got) != 1 || got[0].Start != strings.LastIndex(suppressed, "GitＨｕｂ") {
		t.Fatalf("got %+v issues %+v", got, issues)
	}
}

func TestComparisonDictionaryValidation(t *testing.T) {
	p := typolice.Project{NFC: true, FoldWidth: true}
	for _, dict := range []map[string][]string{
		{"First": {"Café"}, "Second": {"Cafe\u0301"}},
		{"ＧｉｔＨｕｂ": {"private"}},
		{"Cafe\u0301": {"private"}, "private": {"Café"}},
	} {
		if _, err := p.NewChecker(true, dict); err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("invalid dictionary error %v", err)
		}
	}
	c, err := p.NewChecker(true, map[string][]string{"Café": {"Cafe\u0301", "Cafe"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Check("Café Cafe\u0301 Cafｅ\u0301"); len(got) != 2 || got[0].Typo != "Cafe\u0301" || got[1].Typo != "Cafｅ\u0301" {
		t.Errorf("got %+v", got)
	}
}

func TestComparisonAllowedSpellingsInChain(t *testing.T) {
	for _, tc := range []struct{ key, raw string }{
		{"Café", "Cafe\u0301"},
		{"Coffee", "Ｃoffee"},
	} {
		p := typolice.Project{
			NFC: true, FoldWidth: true,
			Dictionaries: []map[string][]string{{tc.raw: {"term"}, "Drink": {tc.key}}},
			Allow:        map[string]string{tc.key: "Drink"},
		}
		if _, err := p.NewChecker(true); err == nil || !strings.Contains(err.Error(), "dictionary chain") {
			t.Errorf("allowing %q hid a chain through %q: %v", tc.key, tc.raw, err)
		}
		p.Allow = map[string]string{tc.raw: "Drink"}
		c, err := p.NewChecker(true)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Check("term " + tc.raw + " " + tc.key); len(got) != 2 || got[0].Preferred != tc.raw || got[1].Typo != tc.key {
			t.Errorf("wrong exemptions: %+v", got)
		}
	}
}

func TestNFCWholeSegments(t *testing.T) {
	// U+0344 expands to two combining marks. Neither mark alone has a source range.
	c, err := (typolice.Project{NFC: true}).NewChecker(true, map[string][]string{
		"Accent": {"\u0308", "\u0301"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := c.Findings("\u0344 Github")
	if len(got) != 1 || got[0].Typo != "Github" || got[0].Start != 3 {
		t.Errorf("unexpected matches %+v", got)
	}
}

func TestComparisonEmphasis(t *testing.T) {
	c, err := (typolice.Project{FoldWidth: true, NFC: true}).NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	got := c.Diagnostics(`x**Ｇｉｔｈｕｂ** Ｇｉｔｈｕｂ**Client** \*Ｇｉｔ*hub Ａ**ＷＳ** lambda`)
	if len(got) != 1 || got[0].Typo != "Ａ**ＷＳ** lambda" || got[0].RuleID != typolice.RuleSpelling || got[0].SafeToFix {
		t.Fatalf("unexpected emphasis matches %+v", got)
	}
}
