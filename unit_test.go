package typolice_test

import (
	"slices"
	"testing"

	"github.com/tetzng/typolice"
)

func TestUnitChecks(t *testing.T) {
	const text = "日 100ms. Limit 10 Mb (megabytes). Delay 20 MS (milliseconds)."
	base, err := (typolice.Project{Rules: map[typolice.RuleID]string{
		typolice.RuleUnitCase: "high", typolice.RuleUnitSpace: "high",
	}}).NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	c, err := base.WithChecks(typolice.RuleUnitCase, typolice.RuleUnitSpace)
	if err != nil {
		t.Fatal(err)
	}
	if got := base.Check(text); len(got) != 0 {
		t.Fatalf("default findings: %+v", got)
	}
	got := c.Diagnostics(text)
	want := []typolice.CheckResult{
		{Typo: "100ms", Preferred: "100 ms"},
		{Typo: "10 Mb", Preferred: "10 MB"},
		{Typo: "20 MS", Preferred: "20 ms"},
	}
	if len(got) != len(want) {
		t.Fatalf("findings: %+v", got)
	}
	for i, d := range got {
		id := typolice.RuleUnitCase
		if i == 0 {
			id = typolice.RuleUnitSpace
		}
		if d.RuleID != id || d.Confidence != typolice.NeedsReview || d.SafeToFix || d.Reason == "" ||
			d.Typo != want[i].Typo || d.Preferred != want[i].Preferred || text[d.Start:d.End] != d.Typo {
			t.Errorf("finding %d: %+v", i, d)
		}
	}
	if _, err := c.WithChecks(typolice.RuleUnitCompact); err == nil {
		t.Fatal("accepted conflicting spacing checks")
	}
}

func TestUnitCompact(t *testing.T) {
	c, err := typolice.NewProseChecker().WithChecks(typolice.RuleUnitCompact, typolice.RuleUnitCase)
	if err != nil {
		t.Fatal(err)
	}
	want := []typolice.CheckResult{
		{Typo: "100 ms", Preferred: "100ms"}, {Typo: "2 MB", Preferred: "2MB"},
		{Typo: "1 MB", Preferred: "1 Mb"}, {Typo: "5 ms", Preferred: "5 MS"},
	}
	if got := c.Check("100 ms and 2 MB. 1 MB (megabit). 5 ms (megasiemens)."); !slices.Equal(got, want) {
		t.Errorf("case takes precedence over spacing: %+v", got)
	}
}

func TestUnitBoundaries(t *testing.T) {
	c, err := typolice.NewProseChecker().WithChecks(typolice.RuleUnitCase, typolice.RuleUnitSpace)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		"10 MB (megabytes) 5 Mb (megabits) 10 ms (milliseconds) 5 MS (megasiemens)",
		"Open 5 MS Office files. 10 Mb and 10 MB. 10 ms vs 10 MS.",
		"﹣ 10 MS (milliseconds). Delay is ﹢ 20ms. ⁻ 2ms ₊ 5ms ➖ 3ms.",
		"− 10ms ± 20ms ∓ 30ms － 40ms ＋ 50ms",
		"sleep\t100ms\necho\t10ms\nprintf\t20ms",
		"1.5ms 1,000ms 1 000ms 1e2ms 002ms 5-10ms -5ms +10ms 0x10ms",
		"read100ms 10ms_key foo-10ms 10ms.log 10ms-long 10ms2 10Mb/s 100msExample",
		"$ wait 10ms\ntimeout: 10ms\nrun --timeout 10ms\nvar x = 10ms\necho 10ms\nsleep 100ms",
		"`100ms` [ok](10ms) https://example.org/10ms\n~~~\n10 Mb (megabytes)\n~~~",
	} {
		if got := c.Diagnostics(text); len(got) > 0 {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

func TestUnitBoundariesAcrossSpans(t *testing.T) {
	base, err := typolice.NewProseChecker().WithChecks(typolice.RuleUnitCase, typolice.RuleUnitSpace)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ format, src string }{
		{"html", `<p>1.<b>5ms</b></p><p>10ms<b>2</b></p><p>sleep <em>100ms</em></p><p>-<b>10ms</b></p><p>1&#46;5ms</p><p>Wait <i>20ms</i>.</p>`},
		{"json", `["{n}5ms","timeout: {n} 10ms","Wait 20ms."]`},
		{"", "timeout: `val` 10ms\nWait 20ms."},
	} {
		c := base
		if tc.format != "" {
			c, err = base.WithFormat(tc.format)
			if err != nil {
				t.Fatal(err)
			}
		}
		if got := c.Check(tc.src); len(got) != 1 || got[0].Typo != "20ms" {
			t.Errorf("%s: %+v", tc.format, got)
		}
	}
}
