package typolice_test

import (
	"slices"
	"testing"

	"github.com/tetzng/typolice"
)

func TestJapaneseSpacing(t *testing.T) {
	const text = "「 GitHubを使う 」なら3件。Go 1.25"
	base, err := (typolice.Project{Rules: map[typolice.RuleID]string{
		typolice.RuleJASpace: "high", typolice.RuleJAPunctuation: "high", typolice.RuleCounterSpace: "high",
	}}).NewChecker(true)
	if err != nil {
		t.Fatal(err)
	}
	c, err := base.WithChecks(typolice.RuleJASpace, typolice.RuleJAPunctuation, typolice.RuleCounterSpace)
	if err != nil {
		t.Fatal(err)
	}
	if got := base.Check(text); len(got) > 0 {
		t.Fatalf("enabled by default: %+v", got)
	}
	want := []struct {
		id             typolice.RuleID
		raw, preferred string
	}{
		{typolice.RuleJAPunctuation, "「 ", "「"},
		{typolice.RuleJASpace, "GitHub", "GitHub "},
		{typolice.RuleJAPunctuation, " 」", "」"},
		{typolice.RuleCounterSpace, "3件", "3 件"},
	}
	got := c.Diagnostics(text)
	if len(got) != len(want) {
		t.Fatalf("findings: %+v", got)
	}
	for i, d := range got {
		if d.RuleID != want[i].id || d.Confidence != typolice.NeedsReview || d.SafeToFix || d.Reason == "" ||
			d.Typo != want[i].raw || d.Preferred != want[i].preferred || text[d.Start:d.End] != d.Typo {
			t.Errorf("finding %d: %+v", i, d)
		}
	}
	for _, id := range []typolice.RuleID{typolice.RuleJACompact, typolice.RuleCounterCompact} {
		if _, err := c.WithChecks(id); err == nil {
			t.Errorf("accepted conflicting %s policy", id)
		}
	}
}

func TestJapaneseSpacingPolicies(t *testing.T) {
	for _, tc := range []struct {
		id   typolice.RuleID
		text string
		want []typolice.CheckResult
	}{
		{typolice.RuleJASpace, "例GitHubをGoで使う。3件、「 GitHub 」", []typolice.CheckResult{
			{Typo: "GitHub", Preferred: " GitHub "}, {Typo: "Go", Preferred: " Go "},
		}},
		{typolice.RuleJACompact, "例 GitHub を Go で使う。3 件、「 GitHub 」", []typolice.CheckResult{
			{Typo: " GitHub ", Preferred: "GitHub"}, {Typo: " Go ", Preferred: "Go"},
		}},
		{typolice.RuleJAPunctuation, "GitHubを使う 、（ 3件 ） 。", []typolice.CheckResult{
			{Typo: " 、", Preferred: "、"}, {Typo: "（ ", Preferred: "（"}, {Typo: " ）", Preferred: "）"}, {Typo: " 。", Preferred: "。"},
		}},
		{typolice.RuleCounterSpace, "受付：3件、担当者:2人。1.2件 v1.3回 − 4台 ± 2件 4:2件 ﹣ 10個 ₊ 4人", []typolice.CheckResult{
			{Typo: "3件", Preferred: "3 件"}, {Typo: "2人", Preferred: "2 人"},
		}},
		{typolice.RuleCounterCompact, "［3 件］[2 本]", []typolice.CheckResult{
			{Typo: "3 件", Preferred: "3件"}, {Typo: "2 本", Preferred: "2本"},
		}},
		{typolice.RuleCounterSpace, "GitHubを使う。「 3件中10個 」と2 人", []typolice.CheckResult{
			{Typo: "3件", Preferred: "3 件"}, {Typo: "10個", Preferred: "10 個"},
		}},
		{typolice.RuleCounterCompact, "GitHub を使う。「 3 件中10 個 」と2人", []typolice.CheckResult{
			{Typo: "3 件", Preferred: "3件"}, {Typo: "10 個", Preferred: "10個"},
		}},
	} {
		c, err := typolice.NewProseChecker().WithChecks(tc.id)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Check(tc.text); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %+v", tc.id, got)
		}
	}
}

func TestJapaneseSpacingTechnicalNames(t *testing.T) {
	base := typolice.NewProseChecker()
	for _, id := range []typolice.RuleID{typolice.RuleJASpace, typolice.RuleJACompact} {
		c, err := base.WithChecks(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"HTML5", "CSS3", "IPv4", "IPv6", "S3", "EC2", "Node.js", "Next.js", "Vue.js"} {
			raw, preferred := name, " "+name+" "
			if id == typolice.RuleJACompact {
				raw, preferred = preferred, raw
			}
			text := "例" + raw + "を使う。"
			got := c.Diagnostics(text)
			if len(got) != 1 || got[0].RuleID != id || got[0].Typo != raw || got[0].Preferred != preferred ||
				got[0].SafeToFix || got[0].Confidence != typolice.NeedsReview || text[got[0].Start:got[0].End] != raw {
				t.Errorf("%s %q: %+v", id, text, got)
			}
			if got := c.Diagnostics("例" + preferred + "を使う。"); len(got) != 0 {
				t.Errorf("%s already correct %q: %+v", id, preferred, got)
			}
		}
	}
}

func TestJapaneseSpacingBesidePunctuation(t *testing.T) {
	for _, id := range []typolice.RuleID{typolice.RuleJASpace, typolice.RuleJACompact} {
		c, err := typolice.NewProseChecker().WithChecks(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, pair := range [][2]string{
			{"例Node.js. 次", "例 Node.js. 次"},
			{"例HTML5.", "例 HTML5."},
			{"例Node.js「設定」", "例 Node.js「設定」"},
			{"「設定」IPv6を", "「設定」IPv6 を"},
			{"設定はIPv4?", "設定は IPv4?"},
			{"例Node.js…次", "例 Node.js…次"},
			{"例Next.js［設定］", "例 Next.js［設定］"},
			{"例Next.js・Vue.js", "例 Next.js・Vue.js"},
			{"Next.js・Vue.jsを", "Next.js・Vue.js を"},
		} {
			text, want := pair[0], pair[1]
			if id == typolice.RuleJACompact {
				text, want = want, text
			}
			got := c.Diagnostics(text)
			if len(got) != 1 || got[0].RuleID != id || got[0].SafeToFix ||
				text[:got[0].Start]+got[0].Preferred+text[got[0].End:] != want {
				t.Errorf("%s %q: %+v, want %q", id, text, got, want)
			}
		}
	}
}

func TestJapaneseSpacingBoundaries(t *testing.T) {
	base := typolice.NewProseChecker()
	for _, ids := range [][]typolice.RuleID{
		{typolice.RuleJASpace, typolice.RuleCounterSpace, typolice.RuleJAPunctuation},
		{typolice.RuleJACompact, typolice.RuleCounterCompact, typolice.RuleJAPunctuation},
	} {
		c, err := base.WithChecks(ids...)
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range []string{
			"Go 1.25で v1.25件 1.25 件 1,234件 1 234件 1 234 件 02件 3.0 1.2.3 3  件 0x2件",
			"HTTP2で foo_barを foo-barを A3件 3ms 3MB",
			"例HTML5.1を 例IPv60を v2で 例S3_BUCKETと aS3を S3-APIで 10MBを",
			"例S3?region=tokyo", "例S3./foo", "例 S3?region=tokyo", "例 S3./foo",
			"例S3;region=tokyo", "例 S3;region=tokyo", "例S3[0]", "例 S3[0]", "例S3(key)",
			"例Node.js.mapで 例 Vue.jsx を 例foo.jsで foo.Node.jsを 例Node.js_fooを",
			"--S3を、$S3を、env=IPv6で、./Node.jsを、path/S3で `HTML5を` [例](IPv6で) https://example.org/Node.jsを",
			"$ echo S3を使う",
			"AWS S3を使う。AWS S3 を使う。",
			"「GitHub」『  』【Go】 「\nGitHub\n」 GitHub\tを。GitHub\nを",
			"Git Hubを使う。Git Hub を使う。Githubを使う。Github を使う。",
			"`GitHubを 3件 「 GitHub 」` 「 `GitHub` 」 [例](GitHubを) https://example.org/GitHubを",
			"~~~\n「 GitHubを GitHub を 」3件 3 件\n~~~",
		} {
			if got, want := c.Diagnostics(text), base.Diagnostics(text); !slices.Equal(got, want) {
				t.Errorf("%s %q: got %+v, want %+v", ids, text, got, want)
			}
		}
	}
}

func TestSpacingAvoidsDictionaryAliases(t *testing.T) {
	for _, tc := range []struct {
		id          typolice.RuleID
		text, alias string
	}{
		{typolice.RuleCounterSpace, "受付3件", "3 件"},
		{typolice.RuleCounterCompact, "受付3 件", "3件"},
		{typolice.RuleJAPunctuation, "例、 確認 。", "。"},
		{typolice.RuleCounterSpace, "受付3件", "３ 件"},
	} {
		base, err := (typolice.Project{FoldWidth: true}).NewChecker(true, map[string][]string{"Local": {tc.alias}})
		if err != nil {
			t.Fatal(err)
		}
		c, err := base.WithChecks(tc.id)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Diagnostics(tc.text); !slices.Equal(got, base.Diagnostics(tc.text)) {
			t.Errorf("%s: %+v", tc.text, got)
		}
	}
}

func TestSpacingInsideLongerDictionaryAlias(t *testing.T) {
	for _, tc := range []struct {
		id               typolice.RuleID
		preferred, alias string
	}{
		{typolice.RuleJASpace, "GitHub版", "GitHub 版"},
		{typolice.RuleJASpace, "S3版", "S3 版"},
		{typolice.RuleJACompact, "Node.js 版", "Node.js版"},
		{typolice.RuleJACompact, "GitHub 版", "GitHub版"},
		{typolice.RuleCounterSpace, "受付3件", "受付3 件"},
		{typolice.RuleCounterCompact, "受付3 件", "受付3件"},
		{typolice.RuleJAPunctuation, "受付 。", "受付。"},
	} {
		base := typolice.NewProseChecker(map[string][]string{tc.preferred: {tc.alias}})
		c, err := base.WithChecks(tc.id)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Check(tc.preferred); len(got) != 0 {
			t.Errorf("%s: %+v", tc.preferred, got)
		}
		if got := c.Check(tc.alias); len(got) != 1 || got[0].Preferred != tc.preferred {
			t.Errorf("%s: %+v", tc.alias, got)
		}
	}
}
