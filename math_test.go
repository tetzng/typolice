package typolice_test

import (
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func TestMathRangesBelongToOneMessage(t *testing.T) {
	checker, err := typolice.NewProseChecker().WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	for _, ids := range [][]typolice.RuleID{
		{typolice.RuleBrackets, typolice.RuleJAParticle},
		{typolice.RuleJAParticle, typolice.RuleBrackets},
	} {
		c, err := checker.WithChecks(ids...)
		if err != nil {
			t.Fatal(err)
		}
		const text = `["$設定をを変更する（$","設定をを変更する（","$設定をを変更する（$"]`
		got := c.Diagnostics(text)
		if len(got) != 2 || got[0].Typo != "をを" || got[1].Typo != "（" || got[0].Start < strings.Index(text, ",") || got[1].End > strings.LastIndex(text, ",") {
			t.Errorf("%v: %+v", ids, got)
		}
	}
}

func BenchmarkCombinedProseChecks(b *testing.B) {
	c, err := typolice.NewProseChecker().WithChecks(typolice.RuleJAPunctuationStyle, typolice.RuleBrackets, typolice.RuleJAParticle)
	if err != nil {
		b.Fatal(err)
	}
	input := strings.Repeat("例、`code` と $設定をを変更する（．$ を確認。\n", 1024) + "設定をを変更する。"
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	for b.Loop() {
		got := c.Diagnostics(input)
		if len(got) != 1 || got[0].Typo != "をを" {
			b.Fatalf("unexpected results: %v", got)
		}
	}
}
