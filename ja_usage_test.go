package typolice_test

import (
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func usageProject() typolice.Project {
	return typolice.Project{JAUsage: map[string][]string{
		"確認してください": {"確認して下さい"},
		"GitHub":   {"ギットハブ"},
	}}
}

func withUsage(t *testing.T, base *typolice.Checker) *typolice.Checker {
	t.Helper()
	c, err := base.WithChecks(typolice.RuleJAUsage)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestJapaneseUsageExamples(t *testing.T) {
	p := usageProject()
	p.Rules = map[typolice.RuleID]string{typolice.RuleJAUsage: "high"}
	base, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	p.JAUsage["GitHub"][0] = "別名"
	const text = "ギットハブで確認して下さい。申し込みと申込み。"
	if got := base.Diagnostics(text); len(got) > 0 {
		t.Fatalf("disabled check: %+v", got)
	}
	c := withUsage(t, base)
	checkFindings(t, c, text, []typolice.CheckResult{
		{Typo: "ギットハブ", Preferred: "GitHub"},
		{Typo: "確認して下さい", Preferred: "確認してください"},
		{Typo: "申し込み"}, {Typo: "申込み"},
	})
	for _, d := range c.Diagnostics(text) {
		if d.RuleID != typolice.RuleJAUsage || d.SafeToFix || d.Confidence != typolice.NeedsReview || d.Reason == "" {
			t.Errorf("unexpected review: %+v", d)
		}
	}
	if got := withUsage(t, typolice.NewProseChecker()).Diagnostics("ギットハブで確認して下さい。"); len(got) > 0 {
		t.Fatalf("unconfigured examples: %+v", got)
	}
	for _, s := range []string{
		"下さい。水を下さい。確認してください。送って下さい。別名。",
		"社内の読み方はギットハブです。",
		"GitHub（ギットハブ）とギットハブ (GitHub)、ギットハブ【GitHub】、ギットハブ（`GitHub`）",
		"ギットハブ / GitHub、GitHub：ギットハブ。ギットハブとGitHub",
		"GitHubはギットハブと読みます。読み方はギットハブ。発音：ギットハブ。",
		"マイギットハブとギットハブアプリ",
		"申し込みのみ。申し込み。", "申込み",
		"申し込みは「申込み」ボタン、[申込み](help.md)、【申込み】、申込みボタン。",
		"『確認して下さい』、\"ギットハブ\"、「例 `code` 申込み」と申し込み。",
		"申し込みと`申込み`\n~~~\nギットハブで確認して下さい\n~~~",
	} {
		if got := c.Diagnostics(s); len(got) > 0 {
			t.Errorf("%q: %+v", s, got)
		}
	}
}

func TestJapaneseUsagePolicy(t *testing.T) {
	p := usageProject()
	p.Dictionaries = []map[string][]string{{"ギットハブ": {"社内名"}}}
	p.Allow = map[string]string{"申込み": "申し込み"}
	c, err := p.NewChecker(true, map[string][]string{"確認願います": {"確認して下さい"}})
	if err != nil {
		t.Fatal(err)
	}
	got, issues := withUsage(t, c).CheckDocument("ギットハブで確認して下さい。申し込みと申込み。")
	if len(issues) != 0 || len(got) != 1 || got[0].RuleID != typolice.RuleCustom || got[0].Preferred != "確認願います" {
		t.Fatalf("unexpected precedence: %+v, %+v", got, issues)
	}
	base := typolice.NewProseChecker(map[string][]string{"申し込み": {"申込み"}})
	got = withUsage(t, base).Diagnostics("申込みと申し込み")
	if len(got) != 1 || got[0].RuleID != typolice.RuleCustom || got[0].Preferred != "申し込み" {
		t.Fatalf("mixed form precedence: %+v", got)
	}
}

func TestJapaneseUsageJSON(t *testing.T) {
	base, err := usageProject().NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	c, err := withUsage(t, base).WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	const text = `{"ギットハブ":["申し込み","申込み","「{x}申込み」と申し込み","ギット\u30cfブで確認して\u4e0bさい。{ギットハブ}","申込\u307fと申し込み"]}`
	checkFindings(t, c, text, []typolice.CheckResult{
		{Typo: `ギット\u30cfブ`, Preferred: "GitHub"},
		{Typo: `確認して\u4e0bさい`, Preferred: "確認してください"},
		{Typo: `申込\u307f`}, {Typo: "申し込み"},
	})
}

func TestJapaneseUsageNestedLabels(t *testing.T) {
	base, err := usageProject().NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	c := withUsage(t, base)
	for _, text := range []string{
		"操作例（画面（英語版）のギットハブで確認して下さい）。外ではギットハブを使う。",
		"操作例【画面【英語版】のギットハブで確認して下さい】。外ではギットハブを使う。",
		"操作例「画面「" + "`example`" + "」のギットハブで確認して下さい」。外ではギットハブを使う。",
	} {
		got := c.Diagnostics(text)
		if len(got) != 1 || got[0].Start != strings.LastIndex(text, "ギットハブ") || got[0].Preferred != "GitHub" {
			t.Errorf("%q: got %+v", text, got)
		}
	}
}

func TestUsageQuoteBoundaries(t *testing.T) {
	base, err := usageProject().NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	c := withUsage(t, base)
	for _, prefix := range []string{"'90年代の", "'90s の", "未完の（", "説明「", "'90年代の「申込み」", "「別の行\n"} {
		checkFindings(t, c, prefix+"申し込みと申込み。", []typolice.CheckResult{{Typo: "申し込み"}, {Typo: "申込み"}})
	}
	html, err := c.WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		"<p>&quot;ギットハブ&quot;とギットハブで確認して下さい。</p>",
		"<p>&#x300c;<b>ギットハブ</b>&#x300d;とギットハブで確認して下さい。</p>",
	} {
		got := html.Check(text)
		if len(got) != 2 || got[0].Typo != "ギットハブ" || got[1].Typo != "確認して下さい" {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

func TestUsageLongVowelPolicy(t *testing.T) {
	const text = "HTTP サーバの設定。HTTP サーバーの設定。"
	if got := withUsage(t, typolice.NewProseChecker()).Check(text); len(got) != 0 {
		t.Fatalf("no house style: %+v", got)
	}
	for _, forms := range [][2]string{{"サーバー", "サーバ"}, {"サーバ", "サーバー"}} {
		preferred, alias := forms[0], forms[1]
		p := typolice.Project{JAUsage: map[string][]string{preferred: {alias}}}
		base, err := p.NewChecker(true)
		if err != nil {
			t.Fatal(err)
		}
		if got := base.Check(text); len(got) != 0 {
			t.Fatalf("disabled: %+v", got)
		}
		c := withUsage(t, base)
		got := c.Diagnostics(text + "ファイルサーバ。サーバルーム。サーバールーム。ファイルサーバー。`" + alias + "`")
		if len(got) != 1 || got[0].Typo != alias || got[0].Preferred != preferred ||
			got[0].Confidence != typolice.NeedsReview || got[0].SafeToFix {
			t.Errorf("preferred %q: %+v", preferred, got)
		}
	}
}
