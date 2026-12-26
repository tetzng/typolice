package typolice_test

import (
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func markChecker(t *testing.T) *typolice.Checker {
	t.Helper()
	p := typolice.Project{Rules: map[typolice.RuleID]string{typolice.RuleBrackets: "high", typolice.RuleJAPunctuationStyle: "high"}}
	base, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	c, err := base.WithChecks(typolice.RuleBrackets, typolice.RuleJAPunctuationStyle)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestParagraphPunctuation(t *testing.T) {
	c := markChecker(t)
	const text = "例、\n`code`次．例，終。\r\n \t\r\n例，次。次、"
	checkFindings(t, c, text, []typolice.CheckResult{{Typo: "．"}, {Typo: "。"}})
	for _, clean := range []string{
		"Node.js、3.14 と ３．１４、1，000。Ｎｏｄｅ．ｊｓ",
		"例、次。\n　\n例，次．",
		"例、\n~~~\n（例．\n~~~\n次，",
		"1) 例、次。\n  2) 例。",
		"例、（`）．`と[使い方](https://example.com/doc)）を見る。",
		"例、「保存，『次へ．』」と【開く，閉じる】。",
		"例、$x_{i}=(．$ と $$\ny=）．\n$$ です。",
		`例、\( x=）． \) と \[ y=（． \] です。`,
	} {
		if got := c.Diagnostics(clean); len(got) > 0 {
			t.Errorf("%q: %+v", clean, got)
		}
	}
}

func TestNestedBrackets(t *testing.T) {
	c := markChecker(t)
	const text = "「（GitHub)」と(［説明]）\n\n（例\n\n続き）\n\n（「例）"
	got := c.Diagnostics(text)
	want := []struct{ raw, reason string }{
		{")", "brackets differ in width"},
		{"]", "brackets differ in width"},
		{"）", "brackets differ in width"},
		{"（", "unclosed bracket"},
		{"）", "unmatched closing bracket"},
		{"「", "unclosed bracket"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, d := range got {
		if d.RuleID != typolice.RuleBrackets || d.Typo != want[i].raw || d.Reason != want[i].reason || d.SafeToFix || d.Preferred != "" || d.Confidence != typolice.NeedsReview {
			t.Errorf("diagnostic %d: %+v", i, d)
		}
	}
}

func TestMarkOffsetsAcrossPlaceholders(t *testing.T) {
	c, err := markChecker(t).WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	const text = `{"（":["\uff08例、","次\uff09．","（{name}）","\u3001{foo}\uff0e","\uff08{x}GitHub\u0029","{（．}"]}`
	got := c.Diagnostics(text)
	want := []string{`\uff08`, `\uff09`, `\uff0e`, `\u0029`}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, d := range got {
		if text[d.Start:d.End] != want[i] || d.Typo != want[i] || d.SafeToFix || d.Confidence != typolice.NeedsReview || d.Reason == "" {
			t.Errorf("diagnostic %d: %+v", i, d)
		}
	}
}

func TestMarksWithOtherChecks(t *testing.T) {
	c, err := markChecker(t).WithChecks(typolice.RuleJASpace)
	if err != nil {
		t.Fatal(err)
	}
	c, err = c.WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	const fragment = `\uff08GitHubを\uff09{x}`
	input := "\"" + strings.Repeat(fragment, 1000) + "\""
	got := c.Diagnostics(input)
	if len(got) != 1000 || got[999].Start != 1+999*len(fragment)+len(`\uff08`) {
		t.Fatalf("unexpected findings: %d", len(got))
	}
}

func TestInlineBackticksKeepParagraph(t *testing.T) {
	c := markChecker(t)
	text := "説明（例、\n" + "```command```" + " のあと）次．"
	got := c.Diagnostics(text)
	if len(got) != 1 || got[0].RuleID != typolice.RuleJAPunctuationStyle || got[0].Typo != "．" {
		t.Fatalf("got %+v", got)
	}
}

func TestMarkdownFencesResetParagraph(t *testing.T) {
	c := markChecker(t)
	for _, text := range []string{
		"説明、\n```sh\n（コード。\n```\n次．",
		"説明、\n- ```sh\n  （コード。\n  ```\n次．",
	} {
		if got := c.Diagnostics(text); len(got) != 0 {
			t.Errorf("%q: got %+v", text, got)
		}
	}
}

func TestMathWithBackticksAndEscapedDollars(t *testing.T) {
	c := markChecker(t)
	for _, text := range []string{
		"例、注記（$\\text{a`b} + )．$を参照）。",
		"例、`$例（．$` の後に $x+（．$。",
		"例、`$例$` と $$x+（．\n+ ）$$。",
		"例、`code`と\\( ． ］ \\)、\\[ ． ） \\]。",
	} {
		if got := c.Diagnostics(text); len(got) != 0 {
			t.Errorf("%q: got %+v", text, got)
		}
	}
	for _, text := range []string{
		"費用、\\$5。次．\\$10。",
		"例 $$\n```sh\ncode\n```\n本文、次．$$",
	} {
		got := c.Diagnostics(text)
		if len(got) != 1 || got[0].RuleID != typolice.RuleJAPunctuationStyle || got[0].Typo != "．" {
			t.Errorf("%q: got %+v", text, got)
		}
	}
}

func TestMathDelimitersInCode(t *testing.T) {
	c := markChecker(t)
	for _, s := range []string{
		"例、`\\(` の後．閉じ） `\\)`",
		"例、`\\[` の後．閉じ） `\\]`",
		"例、`$` の後．閉じ） `$`",
	} {
		checkFindings(t, c, s, []typolice.CheckResult{{Typo: "．"}, {Typo: "）"}})
	}
}

func TestUnpairedMathAfterCode(t *testing.T) {
	c := markChecker(t)
	checkFindings(t, c, "~~~\n\\(\n~~~\n例、次．閉じ） \\)", []typolice.CheckResult{{Typo: "．"}, {Typo: "）"}, {Typo: ")"}})
}

func TestHTMLCodeDoesNotOpenMath(t *testing.T) {
	c, err := markChecker(t).WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		`<p>例、<code>\(</code>本文．終）<code>\)</code></p>`,
		`<p>例、<code>$</code>本文．終）<code>$</code></p>`,
		`<p>$例、</p><p>例、本文．終）$</p>`,
	} {
		checkFindings(t, c, s, []typolice.CheckResult{{Typo: "．"}, {Typo: "）"}})
	}
}

func TestMarksInHTMLParagraphs(t *testing.T) {
	c, err := markChecker(t).WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		"<p>例（、次。</p><p>例，次．）</p>",
		"<p>例（、次。<p>例，次．）",
		"<div>例（、次。</div><div>例，次．）</div>",
	} {
		checkFindings(t, c, s, []typolice.CheckResult{{Typo: "（"}, {Typo: "）"}})
	}
	for _, s := range []string{
		"<p>例、（<i>文</i>）次。</p>",
		"<p>例、（<img alt='画像．'>）次。</p>",
	} {
		checkFindings(t, c, s, nil)
	}
}

func TestJSONVariablesDoNotDelimitMath(t *testing.T) {
	c, err := markChecker(t).WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	checkFindings(t, c, `["例、$x=（．$","例、$x_{i}=（．$","$設定をを変更する（$","例、\\(x=）．\\)"]`, nil)
	for _, s := range []string{
		`{"msg":"$nameさん、本文．閉じ） $other"}`,
		`{"msg":"${name}さん、本文．閉じ） ${other}"}`,
		`{"msg":"\u0024nameさん、本文．閉じ） \u0024other"}`,
		`{"msg":"{var$}さん、本文．閉じ） {other$}"}`,
	} {
		checkFindings(t, c, s, []typolice.CheckResult{{Typo: "．"}, {Typo: "）"}})
	}
}

func TestUsageBeforeEscapedJSONMarks(t *testing.T) {
	for _, ids := range [][]typolice.RuleID{
		{typolice.RuleJAUsage, typolice.RuleBrackets},
		{typolice.RuleBrackets, typolice.RuleJAUsage},
	} {
		c, err := typolice.NewProseChecker().WithFormat("json")
		if err != nil {
			t.Fatal(err)
		}
		c, err = c.WithChecks(ids...)
		if err != nil {
			t.Fatal(err)
		}
		const text = `{"a":"申込\u307fと申し込み {name}（ A {x}）"}`
		checkFindings(t, c, text, []typolice.CheckResult{{Typo: `申込\u307f`}, {Typo: "申し込み"}})
	}
}

func TestMathDelimitersInLinks(t *testing.T) {
	c := markChecker(t)
	for _, s := range []string{
		"例、[最初](https://example.com/$first) 本文．閉じ） [次](https://example.com/$second)",
		"例、https://example.com/$first 本文．閉じ） https://example.com/$second",
		"例、[最初](a/$first) 本文．閉じ） [次](b/$second)",
	} {
		for _, end := range []string{"", "\n", "\r\n"} {
			checkFindings(t, c, s+end, []typolice.CheckResult{{Typo: "．"}, {Typo: "）"}})
		}
	}
}

func TestJSONDisplayMath(t *testing.T) {
	c, err := markChecker(t).WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		`{"msg":"例、$name $$x=（．\ny=次．$$。"}`,
		`{"msg":"例、$$x=（．\ny=次．$$。"}`,
		`{"msg":"例、$$x_{i}=（．\r\ny=次．$$を使う。"}`,
		`{"msg":"例、$name $$x=（．\ny=次．$$。"}`,
		`{"msg":"例、$$x=（．\n$other\n次．$$。"}`,
		`{"msg":"例、\u0024\u0024x=（．\ny=次．\u0024\u0024。"}`,
		`{"msg":"例、${name} です。$$x=（．\ny=次．$$。 $other"}`,
	} {
		checkFindings(t, c, s, nil)
	}
}

func TestMarksHTMLReferences(t *testing.T) {
	c, err := markChecker(t).WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		"<p>Check (GitHub&rpar;</p>",
		"<p>&lpar;GitHub)</p>",
		"<p>例、&#49;&#65294;&#50; と ３．&#52;。</p>",
		"<img alt='&#12289;A&#65294;B'>",
		"<p>例、&#12300;説明．&#12301;。</p>",
		"<p>&lpar;<img alt='&#65288;説明）'>&rpar;</p>",
	} {
		if got := c.Diagnostics(text); len(got) != 0 {
			t.Errorf("%q: %+v", text, got)
		}
	}
	text := "<p>例&#12289;次．（説明&#65289;</p><p>例、次&#xff0e;（例&rpar;</p><img alt='&lsqb;'>"
	got := c.Diagnostics(text)
	want := []string{"．", "&#xff0e;", "&rpar;", "&lsqb;"}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, d := range got {
		if d.Typo != want[i] || text[d.Start:d.End] != want[i] || d.SafeToFix {
			t.Errorf("diagnostic %d: %+v", i, d)
		}
	}
}

func TestMathAndPrices(t *testing.T) {
	c := markChecker(t)
	for _, text := range []string{
		"現在は$5（税別です、次．来月は$10です。",
		"現在は$５（税別です、次．来月は$１０です。",
		"現在は$5（税別です、次．来月は$10 と $x=）$。",
		"現在は$5（税別です、次．来月は$10 と $$x=）$$。",
	} {
		checkFindings(t, c, text, []typolice.CheckResult{{Typo: "（"}, {Typo: "．"}})
	}
	html, err := c.WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		"<p>例、&#36;x=（．&#36;。</p>",
		"<p>例、<code>$</code> &#36;x=（．&#36;。</p>",
		"<p>例、$x=（．&dollar;。</p>",
		"<p>例、&#36;$x=（．\ny=&#65289;$$。</p>",
		"<img alt='例、&#36;&#36;x=（．\ny=&#65289;&#36;&#36;。'>",
		"<p>例、&#92;&lpar;x=（．&#92;&rpar;。</p>",
		"<p>例、\\&#40;x=（．&#92;)。</p>",
		"<p>例、\\&#91;x=（．&#92;]。</p>",
		"<p>例、&#36;x=（．&#36;。</p><p>別、$y=（．$。</p>",
	} {
		checkFindings(t, html, text, nil)
	}
	checkFindings(t, html, "<p>現在は&#36;5（税別です、次．来月は&#36;&#xff11;0です。</p>",
		[]typolice.CheckResult{{Typo: "（"}, {Typo: "．"}})
}

func TestHTMLParagraphsFollowElements(t *testing.T) {
	c, err := markChecker(t).WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	for _, middle := range []string{
		"<span\n\nclass=\"label\">処理</span>",
		"<code>read\n\nwrite</code>",
		"<!-- note\n\n note -->",
		"<span hidden>a\n\nb</span>",
		"<img alt='a\n\nb'>",
		"\n\n",
	} {
		checkFindings(t, c, "<p>例、（"+middle+"）。</p>", nil)
		checkFindings(t, c, "<p>例、"+middle+"次．</p>", []typolice.CheckResult{{Typo: "．"}})
	}
}

func TestHiddenHTMLBlocksDoNotSplitParagraphs(t *testing.T) {
	c, err := markChecker(t).WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{
		"<section hidden>処理</section>",
		"<div HIDDEN><p>次．）</p></div>",
		"<p hidden>次．）</p>",
		"<pre hidden>次．）</pre>",
		"<ul hidden><li>次．）</li></ul>",
	} {
		checkFindings(t, c, "<div>例、（"+hidden+"）次．</div>", []typolice.CheckResult{{Typo: "．"}})
	}
	checkFindings(t, c, "<div>例、（<section>処理</section>）次．</div>", []typolice.CheckResult{{Typo: "（"}, {Typo: "）"}})
}
