package typolice_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func TestHTMLSourceRanges(t *testing.T) {
	base := typolice.NewProseChecker()
	checker, err := base.WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	const source = "<a href=\"Github\">Github</a><img alt=\"Github\"><script>Github</script>"
	want := []typolice.Finding{
		{Start: 17, End: 23, Typo: "Github", Preferred: "GitHub"},
		{Start: 37, End: 43, Typo: "Github", Preferred: "GitHub"},
	}
	if got := checker.Findings(source); !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for _, d := range checker.Diagnostics(source) {
		if d.SafeToFix || d.Confidence != typolice.HighConfidence {
			t.Errorf("unexpected HTML diagnostic %+v", d)
		}
	}
	if !base.Diagnostics("Github")[0].SafeToFix {
		t.Fatal("format changed the original checker")
	}
}

func TestHTMLLabelsAndText(t *testing.T) {
	base, err := (typolice.Project{FoldWidth: true, NFC: true, CheckGlyphs: true}).NewChecker(true, map[string][]string{
		"Team": {"Café", "amp", "Git&#104;ub", "Git<b>hub", "&amp; Github"},
	})
	if err != nil {
		t.Fatal(err)
	}
	checker, err := base.WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ prefix, typo, suffix string }{
		{`<IMG data-alt=Github src="Github" title="alt='Github'" ALT = '`, "Github", `' alt=Github />`},
		{`<a href="0penAI"><img alt="`, "0penAI", `"></a><script>0penAI</script>`},
		{`<img src=https://example.org/?v=2 alt=`, "Github", `>`},
		{`<p>&amp; `, "Github", `</p>`},
		{`<head>Github</head><body>`, "Github", `</body>`},
		{`<head><meta charset=utf-8><body>`, "Github", `</body>`},
		{`<!doctype html><html><head><title>Github</title><p>`, "Github", `</p></html>`},
		{`<head><title>Github</title><script>Github</script>`, "Github", `</html>`},
		{`<head><template><p>Github</p></template><img alt="`, "Github", `">`},
		{`<svg hidden/><math hidden/><p>`, "Github", `</p>`},
		{`<svg xmlns="http://www.w3.org/2000/svg"><title /></svg><p>`, "Github", `</p>`},
		{`<svg><svg><script /></svg><g hidden="" /><text>`, "Github", `</text></svg>`},
		{`<math><mrow hidden /></math><p>`, "Github", `</p>`},
		{`<svg hidden><title /><text>Github</text></svg><p>`, "Github", `</p><script/>Github`},
		{`<svg><foreignObject><img alt="`, "Github", `" /></foreignObject></svg>`},
		{`<area shape=rect alt=`, "Github", `>`},
		{`<input type=hidden alt=Github><input ALT="`, "Github", `" type=IMAGE>`},
		{"<img alt=\"🍎\r\n&amp; ", "ＧｉｔＨｕｂ", " &amp;\" src=Github>"},
		{"<p>\n    あ&amp; &amp; ", "Cafe\u0301", "</p>"},
		{"<p>\xff Git<b>hub</b> Git&#104;ub &amp; &Github; ", "Github", "</p>"},
		{`<p>https://example.com/?a=1&amp;b=Github /Github @Github myGithubClient `, "Github", "</p>"},
		{`<div hidden><div>Github</div><img alt=Github></div><br hidden>`, "Github", "<img alt='Github"},
		{`<!-- Github --><code>Github<code>Github</code>Github</code><pre><img alt=Github></pre>`, "Github", "<code>Github"},
		{`<title>Github</title><style>Github</style><SCRIPT>'<img alt=Github>'</SCRIPT><template>Github</template>`, "Github", "<script>Github"},
		{"<!-- typolice:ignore-next-line spelling -- example -->\r\n<p>Github</p>\r\n", "Github", "<!-- Github"},
	} {
		text := tc.prefix + tc.typo + tc.suffix
		got, issues := checker.CheckDocument(text)
		if len(issues) > 0 || len(got) != 1 || got[0].Start != len(tc.prefix) || got[0].End != len(tc.prefix)+len(tc.typo) || got[0].Typo != tc.typo || got[0].SafeToFix {
			t.Errorf("%q: got %+v, issues %+v", text, got, issues)
		}
	}
}

func TestHTMLOmittedEndTags(t *testing.T) {
	checker, err := typolice.NewProseChecker().WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ prefix, suffix string }{
		{`<ul><li hidden>Github<li>`, `</ul>`},
		{`<ol><li hidden><ol><li>Github<li>Github</ol>Github</ol><p>`, `</p>`},
		{`<div hidden><ul><li hidden>Github<li>Github</ul>Github</div>`, ""},
		{`<ul><li hidden><template><li>Github</li></template>Github<li>`, `</ul>`},
		{`<ul><li><p hidden>Github<li>`, `</ul>`},
		{`<section><p hidden>Github<strong>Github</strong>Github<p>`, `</section>`},
		{`<div><p hidden><img alt=Github>Github</div><img alt="`, `">`},
		{`<p hidden>Github<section>`, `</section>`},
		{`<dl><dt hidden>Github<dd>`, `</dl>`},
		{`<dl><dt>A<dd hidden><div>Github</div>Github</dl>`, ""},
		{`<ruby>A<rt hidden>Github<rp>`, `</ruby>`},
		{`<select><option hidden>Github<option>`, `</select>`},
		{`<select><optgroup hidden label="A"><option>Github<optgroup label="B"><option>`, `</select>`},
		{`<table><tr><td hidden>Github<th>`, `</table>`},
		{`<table><tr hidden><td>Github<tr><td>`, `</table>`},
		{`<table><thead hidden><tr><th>Github<tbody><tr><td>`, `</table>`},
		{`<table><tr><td hidden><table><tr><td>Github</table>Github</table>`, ""},
		{`<table><colgroup hidden><col><tr><td>`, `</table>`},
		{"<title>Github</title>\n<!-- typolice:ignore-next-line spelling -- head -->\n<body>", "</body>"},
		{"<head><title>Github</title>\n<!-- typolice:ignore-next-line spelling -- head -->\n<body>", "</body>"},
		{"<head><title>Github</title>\n<!-- typolice:ignore-next-line spelling -- head -->\n<p>", "</p>"},
		{"<head>\n<!-- typolice:ignore-next-line spelling -- head -->\n</head><body>", "</body>"},
		{"<head><title>Github</title><body>\n<!-- typolice:ignore-next-line spelling -- body -->\nGithub\n", "</body>"},
	} {
		text := tc.prefix + "Github" + tc.suffix
		got, issues := checker.CheckDocument(text)
		if len(issues) > 0 || len(got) != 1 || got[0].Start != len(tc.prefix) || got[0].End != len(tc.prefix)+6 {
			t.Errorf("%q: got %+v, issues %+v", text, got, issues)
		}
	}
}

func TestHTMLCharacterData(t *testing.T) {
	c, err := typolice.NewProseChecker(map[string][]string{"Copyright": {"copy"}}).WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ prefix, typo, suffix string }{
		{`<svg><text><![CDATA[`, "Github", `]]></text></svg>`},
		{`<svg><style><![CDATA[</style>Github]]></style><text>`, "Github", `</text></svg>`},
		{`<svg><title><![CDATA[</title>Github]]></title><text>`, "Github", `</text></svg>`},
		{`<svg><script><![CDATA[</script>Github]]></script><text>`, "Github", `</text></svg>`},
		{`<svg><text><![CDATA[&`, "copy", `;]]></text></svg><p>&copy</p>`},
		{`<math><mi><![CDATA[`, "Github", `]]></mi></math><![CDATA[Github]]>`},
		{`<svg><foreignObject><![CDATA[Github]]><p>`, "Github", `</p></foreignObject></svg>`},
		{`<p>&copy &copy; &#169 &#xa9</p><img alt="&copy `, "Github", `">`},
		{`<p>&copy`, "Github", `</p>`},
		{`<img alt="&`, "copy", `=value">`},
	} {
		got := c.Diagnostics(tc.prefix + tc.typo + tc.suffix)
		if len(got) != 1 || got[0].Typo != tc.typo || got[0].Start != len(tc.prefix) || got[0].End != len(tc.prefix)+len(tc.typo) || got[0].SafeToFix {
			t.Errorf("%q: got %+v", tc.prefix, got)
		}
	}
}

func TestFormatErrors(t *testing.T) {
	if _, err := typolice.NewChecker().WithFormat("html"); err == nil {
		t.Error("literal checker accepted HTML")
	}
	if _, err := typolice.NewProseChecker().WithFormat("private"); err == nil || strings.Contains(err.Error(), "private") {
		t.Errorf("unexpected error for unknown input format: %v", err)
	}
}
