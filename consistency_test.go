package typolice_test

import (
	"slices"
	"testing"

	"github.com/tetzng/typolice"
)

func withConsistency(t *testing.T, base *typolice.Checker) *typolice.Checker {
	t.Helper()
	c, err := base.WithChecks(typolice.RuleConsistency, typolice.RuleConsistency)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestConsistency(t *testing.T) {
	const text = "日 Foo Bar.\nFooBar, FooBar."
	base := typolice.NewProseChecker()
	c := withConsistency(t, base)
	if got := base.Check(text); len(got) != 0 {
		t.Fatalf("default changed: %+v", got)
	}
	want := []typolice.Finding{
		{Start: 4, End: 11, Typo: "Foo Bar"},
		{Start: 13, End: 19, Typo: "FooBar"},
		{Start: 21, End: 27, Typo: "FooBar"},
	}
	if got := c.Findings(text); !slices.Equal(got, want) {
		t.Fatalf("unexpected candidates: %+v", got)
	}
	got := c.Diagnostics(text)
	if len(got) != len(want) {
		t.Fatalf("unexpected diagnostics: %+v", got)
	}
	for i, d := range got {
		if d.Finding != want[i] || d.RuleID != typolice.RuleConsistency || d.Confidence != typolice.NeedsReview ||
			d.SafeToFix || d.Reason != "consider FooBar (2) or Foo Bar (1) for your dictionary" {
			t.Errorf("unexpected review: %+v", d)
		}
	}
}

func TestConsistencyScope(t *testing.T) {
	p := typolice.Project{SkipAWS: true, SkipGeneral: true, Rules: map[typolice.RuleID]string{typolice.RuleConsistency: "high"}}
	base, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	c := withConsistency(t, base)
	for _, text := range []string{
		"OpenAI OpenAI", "Open AI Open AI", "FooBar FooBar", "Foo Bar Foo Bar",
		"Notebook Note book. Sometimes Some times. Into In to.",
		"éFooBar Foo Bar. FooBar2 Foo Bar. FooBar_tail Foo Bar. FooBaré Foo Bar.",
		"Foo Bar `FooBar` https://example.org/FooBar\n~~~\nFooBar\n~~~",
		"FooBar Foo\nBar. Foo `code` Bar. Foo bar. Foo  Bar.",
	} {
		if got := c.Check(text); len(got) != 0 {
			t.Errorf("%q: %+v", text, got)
		}
	}
	got := c.Diagnostics("OpenAI `OpenAI` Open AI")
	if len(got) != 2 || got[0].Typo != "OpenAI" || got[1].Typo != "Open AI" || got[0].Confidence != typolice.NeedsReview ||
		got[0].Reason != "consider OpenAI (1) or Open AI (1) for your dictionary" || got[1].Reason != got[0].Reason {
		t.Fatalf("unexpected tie: %+v", got)
	}
}

func TestConsistencyMessages(t *testing.T) {
	base, err := typolice.NewProseChecker().WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	const text = `{"FooBar":["Foo Bar","FooBar","Foo Bar {FooBar}","Foo\u0042ar {x} Foo\u0020Bar","Zip Zap ZipZap"]}`
	got := withConsistency(t, base).Diagnostics(text)
	want := []string{`Foo\u0042ar`, `Foo\u0020Bar`, "Zip Zap", "ZipZap"}
	if len(got) != len(want) {
		t.Fatalf("unexpected messages: %+v", got)
	}
	for i, d := range got {
		if d.Typo != want[i] || text[d.Start:d.End] != want[i] || d.RuleID != typolice.RuleConsistency {
			t.Errorf("unexpected occurrence: %+v", d)
		}
	}
}

func TestConsistencyRules(t *testing.T) {
	const text = "FooBar Foo Bar"
	for _, p := range []typolice.Project{
		{Rules: map[typolice.RuleID]string{typolice.RuleConsistency: "off"}},
		{Allow: map[string]string{"Foo Bar": "FooBar"}},
	} {
		base, err := p.NewChecker(true)
		if err != nil {
			t.Fatal(err)
		}
		if got := withConsistency(t, base).Check(text); len(got) != 0 {
			t.Errorf("unexpected review: %+v", got)
		}
	}
	c := withConsistency(t, typolice.NewProseChecker(map[string][]string{"Local": {"Foo Bar"}}))
	got, issues := c.CheckDocument("<!-- typolice:ignore-next-line consistency -- existing spelling -->\n" + text)
	if len(issues) != 0 || len(got) != 1 || got[0].RuleID != typolice.RuleCustom || got[0].Preferred != "Local" {
		t.Fatalf("unexpected precedence: %+v, %+v", got, issues)
	}
}

func TestConsistencyRequiresWholeNames(t *testing.T) {
	c, err := withConsistency(t, typolice.NewProseChecker()).WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		`<p>my<em>FooBar</em> and Foo Bar.</p>`,
		`<p>FooBar and <b>Foo Bar</b>red.</p>`,
		`<img alt="FooBar and &#65;Foo Bar.">`,
	} {
		if got := c.Check(text); len(got) != 0 {
			t.Errorf("%q: %+v", text, got)
		}
	}
	if got := c.Check(`<p>FooBar and <b>Foo Bar</b>.</p>`); len(got) != 2 {
		t.Errorf("complete names: %+v", got)
	}
}

func TestConsistencyCountsNonOverlappingPairs(t *testing.T) {
	c := withConsistency(t, typolice.NewProseChecker())
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"FooBar and BarBaz occur next to Foo Bar Baz.", []string{"FooBar", "Foo Bar"}},
		{"Foo Bar Baz and BarBaz.", []string{"Bar Baz", "BarBaz"}},
		{"Foo Bar Baz then Bar Baz, BarBaz, FooBar.", []string{"Foo Bar", "Bar Baz", "BarBaz", "FooBar"}},
	} {
		got := c.Diagnostics(tc.text)
		if len(got) != len(tc.want) {
			t.Errorf("%s: %+v", tc.text, got)
			continue
		}
		for i, d := range got {
			if d.Typo != tc.want[i] || i > 0 && got[i-1].End > d.Start ||
				d.Reason != "consider FooBar (1) or Foo Bar (1) for your dictionary" && d.Reason != "consider BarBaz (1) or Bar Baz (1) for your dictionary" {
				t.Errorf("%q: %+v", tc.text, d)
			}
		}
	}
}
