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

func TestNormalizeByPreferredName(t *testing.T) {
	p := typolice.Project{
		Normalize: map[string][]string{
			"Coffee": {"nfc"}, "Product": {"fold-width"}, "Drink": {"nfc", "fold-width"},
		},
		Dictionaries: []map[string][]string{{
			"Coffee": {"Café"}, "Product": {"V2"}, "Drink": {"Thé"}, "Other": {"Dé", "V3", "Cafe"},
		}},
		Rules: map[typolice.RuleID]string{typolice.RuleCustom: "high"},
	}
	c, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	clear(p.Normalize)
	clear(p.Dictionaries[0])
	const text = "🍎\xffＣafé ＧｉｔＨｕｂ Ｖ３ De\u0301 `Ｖ２` Cafe\u0301 Ｖ２ Ｔｈｅ\u0301 V3 Github"
	ds := c.Diagnostics(text)
	if len(ds) != 5 {
		t.Fatalf("got %+v", ds)
	}
	for i, want := range []typolice.CheckResult{
		{Typo: "Cafe\u0301", Preferred: "Coffee"}, {Typo: "Ｖ２", Preferred: "Product"},
		{Typo: "Ｔｈｅ\u0301", Preferred: "Drink"}, {Typo: "V3", Preferred: "Other"}, {Typo: "Github", Preferred: "GitHub"},
	} {
		d := ds[i]
		start := strings.LastIndex(text, want.Typo)
		if d.Finding != (typolice.Finding{Start: start, End: start + len(want.Typo), Typo: want.Typo, Preferred: want.Preferred}) ||
			d.SafeToFix != (want.Typo == "Github") || d.Confidence != typolice.HighConfidence {
			t.Errorf("unexpected diagnostic %+v for %+v", d, want)
		}
	}
	j, err := c.WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	const jsonText = `{"key":"Cafe\u0301"}`
	got := j.Diagnostics(jsonText)
	if len(got) != 1 || got[0].RuleID != typolice.RuleCustom || got[0].Typo != `Cafe\u0301` || got[0].Start != 8 || got[0].End != 18 || got[0].SafeToFix {
		t.Fatalf("unexpected JSON diagnostics %+v", got)
	}
}

func TestNormalizeAllowAndOverride(t *testing.T) {
	p := typolice.Project{
		Normalize:    map[string][]string{"Team": {"fold-width"}},
		Dictionaries: []map[string][]string{{"Team": {"Github", "GCP"}}},
		Allow:        map[string]string{"Github": "Team"},
	}
	c, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	got := c.WithoutAbbreviations().Check("Github Ｇithub ＧＣＰ")
	if !slices.Equal(got, []typolice.CheckResult{{Typo: "Ｇithub", Preferred: "Team"}, {Typo: "ＧＣＰ", Preferred: "Team"}}) {
		t.Errorf("unexpected project results %+v", got)
	}
	p.Normalize["Repo"] = []string{"fold-width"}
	p.Rules = map[typolice.RuleID]string{typolice.RuleCustom: "off"}
	c, err = p.NewChecker(true, map[string][]string{"Repo": {"Ｇithub"}})
	if err != nil {
		t.Fatal(err)
	}
	ds, issues := c.CheckDocument("<!-- typolice:ignore-next-line custom -- example -->\nＧithub\nGithub ＧＣＰ")
	if len(issues) != 0 || len(ds) != 1 || ds[0].Preferred != "Repo" || ds[0].Typo != "Github" || ds[0].SafeToFix {
		t.Fatalf("unexpected override %+v, issues %+v", ds, issues)
	}
}

func TestNormalizeValidation(t *testing.T) {
	for _, tc := range []struct {
		dict     map[string][]string
		settings map[string][]string
		want     string
	}{
		{map[string][]string{"Team": {"Café", "Cafe\u0301"}}, map[string][]string{"Team": {"nfc"}}, "duplicate alias"},
		{map[string][]string{"Team": {"Café"}, "private": {"Cafe\u0301"}}, map[string][]string{"Team": {"nfc"}}, "conflicting"},
		{map[string][]string{"Team": {"Ｃafé"}, "private": {"Cafe\u0301"}}, map[string][]string{"Team": {"nfc"}, "private": {"fold-width"}}, "conflicting"},
		{map[string][]string{"Team": {"Café"}, "Cafe\u0301": {"private"}}, map[string][]string{"Team": {"nfc"}}, "chain"},
		{map[string][]string{"Team": {"Café"}, "Cafe\u0301": {"Team"}}, map[string][]string{"Team": {"nfc"}}, "cycle"},
	} {
		p := typolice.Project{Normalize: tc.settings}
		if _, err := p.NewChecker(true, tc.dict); err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private") {
			t.Errorf("want %s, got %v", tc.want, err)
		}
	}
}

func TestNormalizeLeavesLiteralAllowancesAlone(t *testing.T) {
	p := typolice.Project{
		Normalize:    map[string][]string{"Team": {"nfc"}},
		Dictionaries: []map[string][]string{{"Team": {"Café"}, "middle": {"first"}, "last": {"middle"}}},
		Allow:        map[string]string{"first": "middle"},
	}
	c, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Check("first middle"); !slices.Equal(got, []typolice.CheckResult{{Typo: "middle", Preferred: "last"}}) {
		t.Errorf("unexpected literal results %+v", got)
	}
}
