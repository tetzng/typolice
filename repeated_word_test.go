package typolice_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func withRepeatedWords(t *testing.T, base *typolice.Checker) *typolice.Checker {
	t.Helper()
	c, err := base.WithChecks(typolice.RuleRepeatedWord)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRepeatedWords(t *testing.T) {
	const text = "日 the the the the. GitHub\tGitHub."
	base := typolice.NewProseChecker()
	if got := base.Check(text); len(got) > 0 {
		t.Fatalf("changed default: %+v", got)
	}
	c := withRepeatedWords(t, base)
	want := []typolice.Finding{
		{Start: 4, End: 11, Typo: "the the", Preferred: "the"},
		{Start: 21, End: 34, Typo: "GitHub\tGitHub", Preferred: "GitHub"},
	}
	if got := c.Findings(text); !slices.Equal(got, want) {
		t.Fatalf("unexpected ranges: %+v", got)
	}
	for _, d := range c.Diagnostics(text) {
		if d.RuleID != typolice.RuleRepeatedWord || d.SafeToFix || d.Confidence != typolice.NeedsReview || d.Reason == "" {
			t.Errorf("unexpected review: %+v", d)
		}
	}
}

func TestRepeatedWordBoundaries(t *testing.T) {
	c := withRepeatedWords(t, typolice.NewProseChecker())
	for _, text := range []string{
		"the, the. the\nthe. The the. had had. that that. very very.",
		"| the | the |\nfoo_bar bar. two two2. caféthe the. the theé.",
		"> the the\n  > `code` the the\n> https://example.org the the",
		"\"the the\" and 'don't say the the' and “the the” and 「the the」",
		"[the the](https://example.org) and the `code` the. `the the`",
		"the https://example.org the\n~~~\nthe the\n~~~",
	} {
		if got := c.Check(text); len(got) != 0 {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

func TestRepeatedWordPrecedence(t *testing.T) {
	p := typolice.Project{
		Allow: map[string]string{"the the": "the"},
		Rules: map[typolice.RuleID]string{typolice.RuleRepeatedWord: "high"},
	}
	base, err := p.NewChecker(true, map[string][]string{"Local": {"word word"}})
	if err != nil {
		t.Fatal(err)
	}
	const text = "<!-- typolice:ignore-next-line repeated-word -- private -->\nwe we\nthe the. word word. Github Github. it it"
	got, issues := withRepeatedWords(t, base).CheckDocument(text)
	if len(issues) != 0 || len(got) != 4 || got[0].RuleID != typolice.RuleCustom ||
		got[1].RuleID != typolice.RuleSpelling || got[2].RuleID != typolice.RuleSpelling ||
		got[3].Typo != "it it" || got[3].Confidence != typolice.NeedsReview || got[3].SafeToFix {
		t.Fatalf("unexpected diagnostics: %+v, %+v", got, issues)
	}
}

func TestRepeatedWordQuoteScope(t *testing.T) {
	const text = "‘don’t say the the’ we we and \"the `code` the the\" it it"
	c := withRepeatedWords(t, typolice.NewProseChecker())
	checkFindings(t, c, text, []typolice.CheckResult{
		{Typo: "we we", Preferred: "we"}, {Typo: "it it", Preferred: "it"},
	})
}

func TestRepeatedWordTranslations(t *testing.T) {
	base, err := typolice.NewProseChecker().WithFormat("json")
	if err != nil {
		t.Fatal(err)
	}
	const text = `{"the the":["> {x} the the","we we","\"the {name} the the\" it it","\u003e test test\nthe\u0020the","the {name} the"]}`
	got := withRepeatedWords(t, base).Diagnostics(text)
	want := []string{"we we", "it it", `the\u0020the`}
	if len(got) != len(want) {
		t.Fatalf("unexpected diagnostics: %+v", got)
	}
	for i, d := range got {
		if d.Typo != want[i] || text[d.Start:d.End] != want[i] || d.RuleID != typolice.RuleRepeatedWord {
			t.Errorf("wrong translation: %+v", d)
		}
	}
}

func TestRepeatedWordAndNearSpelling(t *testing.T) {
	const text = `["GtiHub GtiHub. the the. Git\u0048ub GitHub"]`
	for _, ids := range [][]typolice.RuleID{
		{typolice.RuleRepeatedWord, typolice.RuleNearSpelling},
		{typolice.RuleNearSpelling, typolice.RuleRepeatedWord},
	} {
		base, err := typolice.NewProseChecker().WithFormat("json")
		if err != nil {
			t.Fatal(err)
		}
		c, err := base.WithChecks(ids...)
		if err != nil {
			t.Fatal(err)
		}
		got := c.Diagnostics(text)
		if len(got) != 4 || got[0].RuleID != typolice.RuleNearSpelling || got[1].RuleID != typolice.RuleNearSpelling ||
			got[2].Typo != "the the" || got[3].Typo != `Git\u0048ub GitHub` {
			t.Errorf("%v: unexpected diagnostics: %+v", ids, got)
		}
	}
}

func TestRepeatedWordsAcrossProtectedText(t *testing.T) {
	for _, tc := range []struct{ format, text, want string }{
		{"", "Run `cmd` > the the file.", "the the"},
		{"", "\"Read `\"` the the guide\" now now.", "now now"},
		{"", "\"Read `multi\nline` the the guide.", "the the"},
		{"", "> `cmd` the the file.\r\nnow now.", "now now"},
		{"html", `<p>"Read <a href="/guide">the the guide</a>" now now.</p>`, "now now"},
		{"json", `["\"Read {a\"b} the the guide\" now now."]`, "now now"},
	} {
		base := typolice.NewProseChecker()
		if tc.format != "" {
			var err error
			base, err = base.WithFormat(tc.format)
			if err != nil {
				t.Fatal(err)
			}
		}
		got := withRepeatedWords(t, base).Findings(tc.text)
		if len(got) != 1 || got[0].Typo != tc.want || got[0].Start != strings.Index(tc.text, tc.want) {
			t.Errorf("%s %q: want %q, got %+v", tc.format, tc.text, tc.want, got)
		}
	}
}

func TestRepeatedWordFieldScopes(t *testing.T) {
	for _, tc := range []struct {
		format, text string
		want         []string
	}{
		{"html", `<p>"Read <img alt='4" icon'> the the guide" now now.</p>`, []string{"now now"}},
		{"html", `<p>"Read <img alt="a a"> the the guide" now now.</p>`, []string{"a a", "now now"}},
		{"html", `<img alt='"A'><img alt="word word"> say say`, []string{"word word", "say say"}},
		{"go", "package p\n/* \"one */ /* two two */ // > the the", []string{"two two"}},
	} {
		base, err := typolice.NewProseChecker().WithFormat(tc.format)
		if err != nil {
			t.Fatal(err)
		}
		var words []string
		for _, f := range withRepeatedWords(t, base).Findings(tc.text) {
			words = append(words, tc.text[f.Start:f.End])
		}
		if !slices.Equal(words, tc.want) {
			t.Errorf("%q: want %q, got %q", tc.text, tc.want, words)
		}
	}
}

func TestRepeatedWordQuoteMarks(t *testing.T) {
	base := typolice.NewProseChecker()
	const inches = `Drive 2" screws into the the base.`
	if got := withRepeatedWords(t, base).Check(inches); len(got) != 1 || got[0].Typo != "the the" {
		t.Fatalf("measurement: %+v", got)
	}

	h, err := base.WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	c := withRepeatedWords(t, h)
	for _, src := range []string{
		`<p>&quot;the the&quot; now now.</p>`,
		`<p>&#34;the the&#x22; now now.</p>`,
		`<p>&ldquo;the the&rdquo; now now.</p>`,
		`<p>&apos;don&apos;t the the&apos; now now.</p>`,
		`<p>Drive 2&quot; screws into now now.</p>`,
		`<p>Don't &amp; don&rsquo;t now now.</p>`,
		`<img alt="&quot;the the&quot; now now.">`,
	} {
		got := c.Findings(src)
		if len(got) != 1 || got[0].Typo != "now now" || got[0].Start != strings.Index(src, "now now") {
			t.Errorf("%q: %+v", src, got)
		}
	}
}

func TestUnpairedQuotesKeepRepeatedWords(t *testing.T) {
	for _, tc := range []struct{ format, text string }{
		{"", "In the '90s, the the web grew."},
		{"", "A stray \" and the the next words."},
		{"", "before ' the the\n\"no no report\""},
		{"html", `<p>Drive &#50;&quot; screws into the the base.</p>`},
		{"html", `<img alt='open " the the'>`},
		{"json", `["\"open the the", "\"word word\""]`},
	} {
		base := typolice.NewProseChecker()
		if tc.format != "" {
			var err error
			base, err = base.WithFormat(tc.format)
			if err != nil {
				t.Fatal(err)
			}
		}
		got := withRepeatedWords(t, base).Findings(tc.text)
		if len(got) != 1 || got[0].Typo != "the the" || got[0].Start != strings.Index(tc.text, "the the") {
			t.Errorf("%s %q: %+v", tc.format, tc.text, got)
		}
	}
}

func TestRepeatedWordsAfterUnpairedMark(t *testing.T) {
	for _, tc := range []struct{ format, text string }{
		{"", `In the '90s, "the the" was quoted. now now`},
		{"", `In the '90s, 'the the' was quoted. now now`},
		{"", `A stray [ before “the the” now now`},
		{"html", `<p>A &#50;&quot; part says &quot;the the&quot;. now now</p>`},
		{"html", `<p>A &#x32;" part says "the the". now now</p>`},
	} {
		base := typolice.NewProseChecker()
		if tc.format != "" {
			var err error
			base, err = base.WithFormat(tc.format)
			if err != nil {
				t.Fatal(err)
			}
		}
		got := withRepeatedWords(t, base).Findings(tc.text)
		if len(got) != 1 || got[0].Typo != "now now" || got[0].Start != strings.Index(tc.text, "now now") {
			t.Errorf("%s %q: %+v", tc.format, tc.text, got)
		}
	}
}

func TestHTMLRepeatAndHeadIsolation(t *testing.T) {
	base, err := typolice.NewProseChecker().WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	c, err := base.WithChecks(typolice.RuleRepeatedWord, typolice.RuleNearSpelling)
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{
		`<p>Drive &#50;&quot; then first first part says &quot;...second second&quot;. now now</p>`,
		`<p>Drive &#x32;" then first first part says "...second second". now now</p>`,
		`<head>GtiHub secret secret</head><body>first first now now</body>`,
		`<head>GtiHub "inside</head><body>first first" now now</body>`,
		`<head><title>Heading</title><body>first first now now</body>`,
	} {
		got := c.Findings(src)
		if len(got) != 2 || got[0].Start != strings.Index(src, "first first") || got[1].Start != strings.Index(src, "now now") {
			t.Errorf("%q: %+v", src, got)
		}
	}
}

func TestRepeatedWordsAfterAbbreviatedYear(t *testing.T) {
	base, err := typolice.NewProseChecker().WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	c := withRepeatedWords(t, base)
	for _, mark := range []string{"'", "&apos;", "&#39;"} {
		for _, wrap := range [][2]string{{" ", ""}, {"&nbsp;", ""}, {" <b>", "</b>"}} {
			for _, start := range []string{"", "...", "(", "「", "&hellip;"} {
				src := "<p>In the " + mark + "90s, first first say" + wrap[0] + mark + start + "second second" + mark + wrap[1] + " now now.</p>"
				got := c.Findings(src)
				if len(got) != 2 || got[0].Typo != "first first" || got[1].Typo != "now now" {
					t.Errorf("%q: %+v", src, got)
				}
			}
		}
	}
}

func TestNestedRepeatedWordScopes(t *testing.T) {
	c := withRepeatedWords(t, typolice.NewProseChecker())
	for _, pair := range [][2]string{{"[", "]"}, {"「", "」"}, {"『", "』"}, {"“", "”"}, {"‘", "’"}} {
		a, b := pair[0], pair[1]
		for _, depth := range []int{2, 4, 64} {
			src := "before before " + strings.Repeat(a+"one one ", depth) + "go go" + strings.Repeat(b+" then then ", depth-1) + b + " now now."
			got := c.Findings(src)
			if len(got) != 2 || got[0].Typo != "before before" || got[1].Typo != "now now" {
				t.Errorf("pair %s%s depth %d: %d suggestions", a, b, depth, len(got))
			}
		}
	}
}

func TestHTMLQuoteAfterWhitespace(t *testing.T) {
	base, err := typolice.NewProseChecker().WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	c := withRepeatedWords(t, base)
	for _, space := range []string{" ", "&nbsp;", "&#160;", "&#x20;", "　", "&emsp;"} {
		for _, wrap := range [][2]string{{"", ""}, {"<em>", "</em>"}, {"<b><i>", "</i></b>"}} {
			for _, quote := range []string{"\"", "&quot;", "&#34;", "'", "&apos;"} {
				src := "<p>A stray " + quote + " first first says" + space + wrap[0] + quote + "...second second" + quote + wrap[1] + ". now now.</p>"
				if got := c.Check(src); len(got) != 2 || got[0].Typo != "first first" || got[1].Typo != "now now" {
					t.Fatalf("%s: %+v", src, got)
				}
			}
		}
	}
}

func TestRepeatedWordQuotedPunctuation(t *testing.T) {
	plain := withRepeatedWords(t, typolice.NewProseChecker())
	for _, suffix := range []string{".", ",", "!", "?", "。", "、"} {
		text := `He said " second second "` + suffix + " now now."
		if got := plain.Check(text); len(got) != 1 || got[0].Typo != "now now" {
			t.Errorf("%s: %+v", text, got)
		}
	}
	base, err := typolice.NewProseChecker().WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	c := withRepeatedWords(t, base)
	for _, dots := range []string{"...", "…", "&hellip;", "&#8230;", "&#x2026;"} {
		src := "<p>A stray &quot; first first says&nbsp;&quot;" + dots + " second second&quot;. now now.</p>"
		got := c.Check(src)
		if len(got) != 2 || got[0].Typo != "first first" || got[1].Typo != "now now" {
			t.Errorf("%q: %+v", src, got)
		}
	}
}

func TestRepeatedWordsInsideAndOutsideBrackets(t *testing.T) {
	c := withRepeatedWords(t, typolice.NewProseChecker())
	text := `He typed the '[' key and and then the ']' key.`
	if got := c.Check(text); len(got) != 1 || got[0].Typo != "and and" {
		t.Fatalf("%q: %+v", text, got)
	}
}

func TestHTMLRepeatedWordBoundaries(t *testing.T) {
	base, err := typolice.NewProseChecker().WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	c := withRepeatedWords(t, base)
	for _, src := range []string{
		`<table><tr><td>A stray &quot;</td><td>now now</td><td>A stray &quot;</td></tr></table>`,
		`<table><tr><th>"In<th>now now<th>out"</table>`,
		`<p>A stray " before</p><p>now now</p><p>after"</p>`,
		`<p>See the the&#109;e now now.</p>`,
		`<p>See &#109;the the now now.</p>`,
		`<p>See the the<em>me</em> now now.</p>`,
		`<p>See <em>m</em>the the now now.</p>`,
	} {
		if got := c.Check(src); len(got) != 1 || got[0].Typo != "now now" {
			t.Errorf("%q: %+v", src, got)
		}
	}
}
