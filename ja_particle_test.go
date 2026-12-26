package typolice_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func TestJapaneseParticles(t *testing.T) {
	base := typolice.NewProseChecker()
	const text = "設定をを変更する。データをを保存します。ファイルをを開く。"
	if got := base.Diagnostics(text); len(got) > 0 {
		t.Fatalf("disabled check: %+v", got)
	}
	c, err := base.WithChecks(typolice.RuleJAParticle)
	if err != nil {
		t.Fatal(err)
	}
	want := []typolice.Finding{
		{Start: 6, End: 12, Typo: "をを"},
		{Start: 36, End: 42, Typo: "をを"},
		{Start: 72, End: 78, Typo: "をを"},
	}
	if got := c.Findings(text); !slices.Equal(got, want) {
		t.Fatalf("ranges: %+v", got)
	}
	for _, clean := range []string{
		"設定を変更する。母ははじめに話した。山田ははるかを呼んだ。佐々木ののかさん。",
		"みをを選択する。ををさん。設定ををを変更する。設定ををと読む。をを変更する。",
		"設定を を変更する。設定をを\n変更する。設定をを、変更する。",
		"「設定をを変更する」『例\n設定をを変更する』【設定をを変更する】",
		"「「例」設定をを変更する」 [設定をを変更する](doc.md)",
		"'don't 設定をを変更する' “設定をを変更する” \"設定をを変更する\"",
		"  > `code` 設定をを変更する\n> 設定をを変更する",
		"`設定をを変更する`\n~~~\n設定をを変更する\n~~~",
		"設定を`例`を変更する。$設定をを変更する$ $$\n設定をを変更する\n$$",
		`\(設定をを変更する\)と\[設定をを変更する\]`,
	} {
		if got := c.Diagnostics(clean); len(got) > 0 {
			t.Errorf("%q: %+v", clean, got)
		}
	}
	const quoted = "「例 `code` 設定をを変更する」設定をを変更する。"
	if got := c.Findings(quoted); len(got) != 1 || got[0].Start != strings.LastIndex(quoted, "をを") {
		t.Errorf("quote boundary: %+v", got)
	}
}

func TestJapaneseParticlePolicy(t *testing.T) {
	p := typolice.Project{
		Dictionaries: []map[string][]string{{"設定を": {"社内名"}, "手順": {"手順をを変更する"}}},
		Rules:        map[typolice.RuleID]string{typolice.RuleJAParticle: "high"},
	}
	base, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	c, err := base.WithChecks(typolice.RuleJAParticle)
	if err != nil {
		t.Fatal(err)
	}
	got := c.Diagnostics("設定をを変更する。手順をを変更する。項目をを変更する。")
	if len(got) != 2 || got[0].RuleID != typolice.RuleCustom || got[0].Preferred != "手順" {
		t.Fatalf("dictionary precedence: %+v", got)
	}
	d := got[1]
	if d.RuleID != typolice.RuleJAParticle || d.Confidence != typolice.NeedsReview || d.Preferred != "" || d.SafeToFix || d.Reason == "" {
		t.Errorf("unexpected review: %+v", d)
	}
}

func TestJapaneseParticleTranslations(t *testing.T) {
	base, err := typolice.NewProseChecker().WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := base.WithChecks(typolice.RuleJAParticle, typolice.RuleBrackets)
	if err != nil {
		t.Fatal(err)
	}
	const text = `{"設定をを変更する":["「{name}設定をを変更する」","設定を{n}を変更する","設定\u3092を変更する"]}`
	const raw = `\u3092を`
	start := strings.Index(text, raw)
	want := typolice.Finding{Start: start, End: start + len(raw), Typo: raw}
	if got := c.Findings(text); len(got) != 1 || got[0] != want {
		t.Fatalf("translation: %+v", got)
	}
}

func TestJapaneseParticlesMathBoundaries(t *testing.T) {
	c, err := typolice.NewProseChecker().WithChecks(typolice.RuleJAParticle)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		"価格は \\$5。設定をを変更する場合は \\$10。",
		"$\\text{a`b} 設定をを変更する$ の外では項目をを変更する。",
		"`code`と\\(設定をを変更する\\)。外では項目をを変更する。",
	} {
		got := c.Findings(text)
		if len(got) != 1 || got[0].Start != strings.LastIndex(text, "をを") {
			t.Errorf("%q: got %+v", text, got)
		}
	}
}

func TestJapaneseParticleQuoteScope(t *testing.T) {
	c, err := typolice.NewProseChecker().WithChecks(typolice.RuleJAParticle)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		"'90年代の設定をを変更する",
		"「例\n\n手順をを変更する。次の例」",
		"「例\n~~~\ncode\n~~~\n手順をを変更する。」",
		"「例『設定をを変更する』手順をを保存する",
		"注意（設定をを確認する) を参照。\n\n手順をを変更する。",
		"注意［設定をを確認する] を参照。\n\n手順をを変更する。",
		"注意（(設定をを確認する）説明をを更新する) を参照。\n\n手順をを変更する。",
	} {
		got := c.Findings(text)
		if len(got) != 1 || got[0].Start != strings.LastIndex(text, "をを") {
			t.Errorf("%q: got %+v", text, got)
		}
	}
}

func TestJapaneseParticleHTMLQuotes(t *testing.T) {
	base, err := typolice.NewProseChecker().WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	c, err := base.WithChecks(typolice.RuleJAParticle)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		"<p>&quot;設定をを変更する&quot;手順をを保存する</p>",
		`<p>「例<img alt="手順をを変更する">」</p>`,
		`<p><img alt="&#x300c;例">手順をを変更する」</p>`,
		"<p>「例</p><p>手順をを変更する」</p>",
	} {
		got := c.Findings(text)
		if len(got) != 1 || got[0].Start != strings.LastIndex(text, "をを") {
			t.Errorf("%q: got %+v", text, got)
		}
	}
}

func TestJapaneseParticleQuotationBlocks(t *testing.T) {
	c, err := typolice.NewProseChecker().WithChecks(typolice.RuleJAParticle)
	if err != nil {
		t.Fatal(err)
	}
	html, err := c.WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{
		"<p><q>設定をを変更する</q>項目をを保存する</p>",
		"<blockquote><p><q>設定をを変更する</q>手順をを保存する</p></blockquote>項目をを保存する",
		"<q><q>設定をを変更する</q>手順をを保存する</q>項目をを保存する",
		"<q hidden>設定をを変更する</q>項目をを保存する",
		"<q><span hidden>設定をを変更する</span>手順をを保存する</q>項目をを保存する",
		"<q>設定をを変更する</q><img alt='項目をを保存する'>",
	} {
		if got := html.Findings(src); len(got) != 1 || got[0].Start != strings.LastIndex(src, "をを") {
			t.Errorf("HTML %q: %+v", src, got)
		}
	}
	for _, end := range []string{"\n\n", "\r\n \r\n", "\n# ", "\n- ", "\n1. ", "\n~~~\ncode\n~~~\n"} {
		src := "> 操作例\n設定をを変更する\n手順をを保存する" + end + "項目をを保存する"
		if got := c.Findings(src); len(got) != 1 || got[0].Start != strings.LastIndex(src, "をを") {
			t.Errorf("Markdown %q: %+v", src, got)
		}
	}
}
