package typolice_test

import (
	"slices"
	"testing"

	"github.com/tetzng/typolice"
)

func versionChecker(t *testing.T, p typolice.Project) *typolice.Checker {
	t.Helper()
	base, err := p.NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	c, err := base.WithChecks(typolice.RuleProtocol, typolice.RuleReleaseVersion)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestVersionChecks(t *testing.T) {
	const text = "Ａか\u3099「HTTP 2」とOAuth2.0.\r\nRelease: v1..2\r\nVersion: v 10.20.30\n"
	if got := typolice.NewProseChecker().Check(text); len(got) != 0 {
		t.Fatalf("unexpected default findings: %+v", got)
	}
	c := versionChecker(t, typolice.Project{
		FoldWidth: true, NFC: true,
		Rules: map[typolice.RuleID]string{typolice.RuleProtocol: "high", typolice.RuleReleaseVersion: "high"},
	})
	got := c.Diagnostics(text)
	want := []typolice.CheckResult{
		{Typo: "HTTP 2", Preferred: "HTTP/2"}, {Typo: "OAuth2.0", Preferred: "OAuth 2.0"},
		{Typo: "v1..2", Preferred: "v1.2"}, {Typo: "v 10.20.30", Preferred: "v10.20.30"},
	}
	if len(got) != len(want) {
		t.Fatalf("findings: %+v", got)
	}
	for i, w := range want {
		d := got[i]
		id := typolice.RuleProtocol
		if i >= 2 {
			id = typolice.RuleReleaseVersion
		}
		if d.RuleID != id || d.Confidence != typolice.NeedsReview || d.SafeToFix ||
			d.Typo != w.Typo || d.Preferred != w.Preferred || text[d.Start:d.End] != w.Typo {
			t.Errorf("finding %d: %+v", i, d)
		}
	}
}

func TestVersionBoundaries(t *testing.T) {
	c := versionChecker(t, typolice.Project{})
	for _, text := range []string{
		"HTTP/2 OAuth 2.0 HTTP 200 HTTP 2.1 HTTP 2,000 OAuth2.01 OAuth2.0.1 2.0",
		"myHTTP 2 Foo-HTTP 2 HTTP 2xx HTTP 2-compatible OAuth2.0Client OAuth2.0_sdk",
		"Widget v1..2 v 1.2.3\nWidget version: v1..2\nVersion: 1.2\nRelease: v1.2.3",
		"Release: v1..2.3\nVersion: v 1.2.3-beta\nRelease: v 1.2.3+build",
		"`HTTP 2` [ok](OAuth2.0) https://example.org/OAuth2.0\n~~~\nRelease: v1..2\n~~~",
	} {
		if got := c.Diagnostics(text); len(got) > 0 {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

func TestVersionPolicy(t *testing.T) {
	const text = "HTTP 2\nRelease version: v1..2"
	for _, p := range []typolice.Project{
		{Allow: map[string]string{"HTTP 2": "HTTP/2", "v1..2": "v1.2"}},
		{Rules: map[typolice.RuleID]string{typolice.RuleProtocol: "off", typolice.RuleReleaseVersion: "off"}},
		{Dictionaries: []map[string][]string{{"Local": {"HTTP/2", "v1.2"}}}},
	} {
		if got := versionChecker(t, p).Check(text); len(got) > 0 {
			t.Errorf("project %+v: %+v", p, got)
		}
	}
	c := versionChecker(t, typolice.Project{Dictionaries: []map[string][]string{{"Local": {"HTTP 2", "v1..2"}}}})
	want := []typolice.CheckResult{{Typo: "HTTP 2", Preferred: "Local"}, {Typo: "v1..2", Preferred: "Local"}}
	if got := c.Check(text); !slices.Equal(got, want) {
		t.Errorf("dictionary precedence: %+v", got)
	}
	const suppressed = `<!-- typolice:ignore-next-line protocol -- example -->
HTTP 2
<!-- typolice:ignore-next-line release-version -- example -->
Release version: v1..2`
	if got, issues := versionChecker(t, typolice.Project{}).CheckDocument(suppressed); len(got)+len(issues) > 0 {
		t.Errorf("diagnostics %+v, issues %+v", got, issues)
	}
}

func TestReleaseNeedsCompleteLine(t *testing.T) {
	for _, tc := range []struct{ format, src string }{
		{"", "`cmd` Release: v1..2\r\nRelease: v1..2 https://example.org/\nVersion: v3..4"},
		{"go", "package p\n// `cmd` Version: v1..2\n// Release: v3..4"},
		{"html", "<p>Release: v1..2 &amp; more</p><p>Version: v3..4</p>"},
		{"json", `["{prefix} Release: v1..2", "Release: v1..2 {suffix}", "Version: v3..4"]`},
	} {
		c := versionChecker(t, typolice.Project{})
		if tc.format != "" {
			var err error
			c, err = c.WithFormat(tc.format)
			if err != nil {
				t.Fatal(err)
			}
		}
		if got := c.Check(tc.src); len(got) != 1 || got[0].Typo != "v3..4" {
			t.Errorf("%s: %+v", tc.format, got)
		}
	}
}

func TestHTMLVersionInlineContext(t *testing.T) {
	c, err := versionChecker(t, typolice.Project{}).WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{
		`<p>Version: v1..2 <em>for macOS</em></p><p><strong>Current</strong> Release: v1..2</p>`,
		`<p>HTTP 2<em>.1</em> and OAuth2.0<span>.1</span></p>`,
		`<p>HTTP 2.<em>1</em> and OAuth2.0<span>.</span>1</p>`,
		`<p>my<em>HTTP 2</em> and OAuth2.0<span>Client</span></p>`,
		`<p>HTTP 2<code>.1</code></p><p>Release: v1..2 <code>for macOS</code></p>`,
		`<p><code>Current</code> Release: v1..2</p><code>HTTP 2</code>`,
		`<p>HTTP 2&#46;1 and OAuth2.0&#46;1</p>`,
		`<img alt="HTTP 2&#46;1 and OAuth2.0&#46;1"><input type="image" alt="&#65;HTTP 2">`,
		`<svg><text><![CDATA[my]]>HTTP 2 and OAuth2.0<![CDATA[.1]]></text></svg>`,
		`<math><mtext>my<![CDATA[HTTP 2]]> and <![CDATA[OAuth2.0]]>Client</mtext></math>`,
	} {
		if got := c.Check(src); len(got) != 0 {
			t.Errorf("%s: %+v", src, got)
		}
	}
	const src = `<p> <span hidden>old</span><strong>Version: v3..4</strong> </p><div><b>HTTP 2</b> and <i>OAuth2.0</i>.</div>`
	got := c.Check(src)
	if len(got) != 3 || got[0].Typo != "v3..4" || got[1].Typo != "HTTP 2" || got[2].Typo != "OAuth2.0" {
		t.Errorf("%s: %+v", src, got)
	}
}

func TestVersionLabelAndCDATA(t *testing.T) {
	c, err := versionChecker(t, typolice.Project{}).WithFormat("html")
	if err != nil {
		t.Fatal(err)
	}
	const src = `<p>my<img alt="HTTP 2">HTTP 2</p><area alt="OAuth2.0"><svg><text><![CDATA[HTTP 2&#46;1]]></text></svg>`
	got := c.Diagnostics(src)
	if len(got) != 3 {
		t.Fatalf("findings: %+v", got)
	}
	for i, raw := range []string{"HTTP 2", "OAuth2.0", "HTTP 2"} {
		if d := got[i]; d.Typo != raw || src[d.Start:d.End] != raw {
			t.Errorf("finding %d: %+v", i, d)
		}
	}
}
