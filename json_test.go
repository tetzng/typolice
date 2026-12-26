package typolice_test

import (
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func TestTranslationValues(t *testing.T) {
	checker, err := typolice.NewProseChecker().WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ prefix, typo, suffix string }{
		{`{"Github" : "`, "Github", ` {{Github}}"}`},
		{`[{},1e999,true,null,{"Github":["Git","hub",{"\u0047ithub": "`, "Github", `"}]}]`},
		{`{"a":"{Github} ${Github} %{Github} %(Github)s %<Github>s $Github `, "Github", `"}`},
		{`["https:\/\/example.com\/Github","\u0060Github\u0060","\u007bGithub}", "`, "Github", `"]`},
		{`"\ud83c\udf4e\n日本語 \"\uFFFD `, `G\u0069th\u0075b`, `\""`},
		{`{"x":"\\ \b \f \r \t `, `\u0047ithu\u0062`, `"}`},
	} {
		source := tc.prefix + tc.typo + tc.suffix
		start := len(tc.prefix)
		got, issues := checker.CheckDocument(source)
		want := typolice.Finding{Start: start, End: start + len(tc.typo), Typo: tc.typo, Preferred: "GitHub"}
		if len(issues) > 0 || len(got) != 1 || got[0].Finding != want || got[0].SafeToFix || got[0].Confidence != typolice.HighConfidence {
			t.Errorf("%q: got %+v, issues %+v", source, got, issues)
		}
	}
}

func TestTranslationRulesUseDecodedSpellings(t *testing.T) {
	p := typolice.Project{NFC: true, FoldWidth: true, CheckGlyphs: true, Allow: map[string]string{"Github": "GitHub"}}
	base, err := p.NewChecker(true, map[string][]string{"Team": {"Café"}})
	if err != nil {
		t.Fatal(err)
	}
	checker, err := base.WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	const source = `["\u0047ithub", "G\u0043P", "Cafe\u0301", "\uFF27ｉｔＨｕｂ", "\u0047it\u200bHub"]`
	ds := checker.WithoutAbbreviations().Diagnostics(source)
	if len(ds) != 3 || ds[0].RuleID != typolice.RuleCustom || ds[0].Preferred != "Team" ||
		ds[1].Preferred != "GitHub" || ds[1].Confidence != typolice.NeedsReview ||
		ds[2].RuleID != typolice.RuleGlyph || ds[2].Reason != "invisible character U+200B at byte 8 of match" {
		t.Fatalf("got %+v", ds)
	}
}

func TestInvalidTranslationJSON(t *testing.T) {
	checker, err := typolice.NewProseChecker().WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"", `["Github",]`, `"Github" "private"`, `{"private":"Github","x":"\q"}`, "[\"Github\",\"\xff\"]", `["Github","\ud800"]`, `{"\udc00":"Github"}`} {
		if len(checker.Check(source))+len(checker.Findings(source))+len(checker.Diagnostics(source)) != 0 {
			t.Errorf("partial results for %q", source)
		}
		_, issues, err := checker.Scan(strings.NewReader(source), func(typolice.Diagnostic) error {
			t.Fatal("unexpected diagnostic")
			return nil
		})
		if err == nil || strings.Contains(err.Error(), "private") || len(issues) != 0 {
			t.Errorf("%q: unexpected error %v or issues %v", source, err, issues)
		}
	}
}
