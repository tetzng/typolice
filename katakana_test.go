package typolice_test

import (
	"testing"

	"github.com/tetzng/typolice"
)

func katakana(t *testing.T, c *typolice.Checker) *typolice.Checker {
	t.Helper()
	checker, err := c.WithChecks(typolice.RuleKatakana)
	if err != nil {
		t.Fatal(err)
	}
	return checker
}

func TestKatakana(t *testing.T) {
	c := katakana(t, typolice.NewProseChecker())
	for _, tc := range []struct{ first, second string }{
		{"サーバ", "サーバー"}, {"ユーザ", "ユーザー"},
		{"クラウドサービス", "クラウド・サービス"}, {"クラウド", "ｸﾗｳﾄﾞ"},
		{"パス", "ﾊﾟｽ"}, {"スヾキ", "スヾキー"}, {"サヽキ", "サヽキー"},
	} {
		text := "例「" + tc.first + "」と" + tc.second + "です。\n" + tc.first
		got := c.Diagnostics(text)
		if len(got) != 3 {
			t.Fatalf("%q: %+v", text, got)
		}
		for i, want := range []string{tc.first, tc.second, tc.first} {
			d := got[i]
			if d.Typo != want || text[d.Start:d.End] != want || d.RuleID != typolice.RuleKatakana ||
				d.Confidence != typolice.NeedsReview || d.Preferred != "" || d.SafeToFix ||
				d.Reason != "consider "+tc.first+" (2) or "+tc.second+" (1) for your dictionary" {
				t.Errorf("unexpected review: %+v", d)
			}
		}
	}
}

func TestKatakanaScope(t *testing.T) {
	base := typolice.NewProseChecker()
	c := katakana(t, base)
	if got := base.Check("サーバとサーバー"); len(got) != 0 {
		t.Fatalf("default changed: %+v", got)
	}
	for _, text := range []string{
		"スヾキとサヽキー", "サーバ", "サーバー", "ｸﾗｳﾄﾞとｸﾗｳﾄﾞ", "クラウドとクラウドサービス", "サーバとサーバールーム",
		"サーバと`サーバー`\n~~~\nサーバー\n~~~", "ビルとヒル。ユーザとユザ。パスとバス。",
	} {
		if got := c.Check(text); len(got) != 0 {
			t.Errorf("%q: %+v", text, got)
		}
	}
	c, err := c.WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	const text = `{"サーバ":["サーバー","サーバ","クラウド {ｸﾗｳﾄﾞ}", "ｸﾗｳﾄ\uff9e {x} クラウド"]}`
	got := c.Findings(text)
	if len(got) != 2 || got[0].Typo != `ｸﾗｳﾄ\uff9e` || got[1].Typo != "クラウド" {
		t.Fatalf("unexpected source ranges: %+v", got)
	}
}

func TestKatakanaPolicy(t *testing.T) {
	const text = "クラウド・サービスとクラウドサービス"
	for _, p := range []typolice.Project{
		{Rules: map[typolice.RuleID]string{typolice.RuleKatakana: "off"}},
		{Allow: map[string]string{"クラウドサービス": "クラウド・サービス"}},
		{Dictionaries: []map[string][]string{{"クラウド・サービス": {"別名"}}}},
	} {
		base, err := p.NewChecker(true)
		if err != nil {
			t.Fatal(err)
		}
		if got := katakana(t, base).Check(text); len(got) != 0 {
			t.Errorf("unexpected review: %+v", got)
		}
	}
	c := katakana(t, typolice.NewProseChecker(map[string][]string{"クラウド・サービス": {"クラウドサービス"}}))
	got, issues := c.CheckDocument("<!-- typolice:ignore-next-line katakana -- quoted -->\nサーバとサーバー\n" + text)
	if len(issues) != 0 || len(got) != 1 || got[0].RuleID != typolice.RuleCustom || got[0].Preferred != "クラウド・サービス" {
		t.Fatalf("unexpected precedence: %+v, %+v", got, issues)
	}
}

func TestKatakanaCombinedVariants(t *testing.T) {
	p := typolice.Project{Rules: map[typolice.RuleID]string{typolice.RuleKatakana: "high"}}
	base, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	c, err := katakana(t, base).WithChecks(typolice.RuleConsistency)
	if err != nil {
		t.Fatal(err)
	}
	got := c.Diagnostics("ｻｰﾊﾞｰとサーバとサーバー。FooBar Foo Bar")
	if len(got) != 5 || got[3].RuleID != typolice.RuleConsistency || got[4].RuleID != typolice.RuleConsistency {
		t.Fatalf("unexpected groups: %+v", got)
	}
	for i, want := range []string{"ｻｰﾊﾞｰ", "サーバ", "サーバー"} {
		d := got[i]
		if d.RuleID != typolice.RuleKatakana || d.Typo != want || d.Confidence != typolice.NeedsReview || d.Reason != want+" (1) is one of 3 spellings in this document" {
			t.Errorf("unexpected review: %+v", d)
		}
	}
}
