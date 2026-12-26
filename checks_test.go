package typolice_test

import (
	"slices"
	"testing"

	"github.com/tetzng/typolice"
)

func TestProseChecks(t *testing.T) {
	ids := typolice.ProseChecks()
	if len(ids) == 0 || !slices.IsSorted(ids) || len(slices.Compact(ids)) != len(ids) {
		t.Fatalf("expected unique check names in alphabetical order, got %v", ids)
	}
	for _, id := range ids {
		p := typolice.Project{Rules: map[typolice.RuleID]string{id: "review"}}
		base, err := p.NewChecker(true)
		if err != nil {
			t.Fatalf("project rule %q: %v", id, err)
		}
		if _, err := base.WithChecks(id, id); err != nil {
			t.Errorf("check %q: %v", id, err)
		}
	}
	ids[0] = "invalid"
	if typolice.ProseChecks()[0] == "invalid" {
		t.Error("caller changed the available checks")
	}
}

func TestDiagnosticOnlyRules(t *testing.T) {
	for _, id := range []typolice.RuleID{typolice.RuleSpelling, typolice.RuleGlyph, typolice.RuleAcronymRedundancy} {
		p := typolice.Project{Rules: map[typolice.RuleID]string{id: "off"}}
		base, err := p.NewChecker(true)
		if err != nil {
			t.Fatalf("project rule %q: %v", id, err)
		}
		if _, err := base.WithChecks(id); err == nil {
			t.Errorf("accepted %q as a standalone check", id)
		}
	}
}

func TestSuggestionRespectsNormalizedDictionaryTarget(t *testing.T) {
	base, err := (typolice.Project{FoldWidth: true}).NewChecker(true, map[string][]string{"Local": {"ＡＰＩ", "ＨＴＴＰ/２", "１００ ms"}})
	if err != nil {
		t.Fatal(err)
	}
	c, err := base.WithChecks(typolice.RuleAcronym, typolice.RuleProtocol, typolice.RuleUnitSpace)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Check("Application Programming Interface (AB). HTTP 2 and 100ms."); len(got) != 0 {
		t.Errorf("suggestion conflicts with a dictionary: %+v", got)
	}
}

func TestOptionalChecksRespectPreferredNames(t *testing.T) {
	p := typolice.Project{Dictionaries: []map[string][]string{{
		"サーバ": {"svr"}, "設定を": {"setting-id"}, "申込み": {"apply"},
		"TypeSript": {"tsr"}, "GtiHub": {"gth"},
	}}}
	const text = "サーバとサーバー。設定をを変更する。申込みの手続きと申し込みの手続き。TypeSript GtiHub"
	for _, normalized := range []bool{false, true} {
		if normalized {
			p.Normalize = map[string][]string{
				"サーバ": {"nfc"}, "設定を": {"fold-width"}, "申込み": {"nfc", "fold-width"}, "TypeSript": {"nfc"},
			}
		}
		base, err := p.NewChecker(true)
		if err != nil {
			t.Fatal(err)
		}
		c, err := base.WithChecks(typolice.RuleKatakana, typolice.RuleJAParticle, typolice.RuleJAUsage, typolice.RuleNearSpelling)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Diagnostics(text); len(got) != 0 {
			t.Errorf("normalized %t: unexpected suggestions: %+v", normalized, got)
		}
		checkFindings(t, c, "TypeScipt。項目をを変更する。", []typolice.CheckResult{
			{Typo: "TypeScipt", Preferred: "TypeScript"}, {Typo: "をを"},
		})
	}
}
