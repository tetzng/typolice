package matchbench

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice"
	"github.com/tetzng/typolice/internal/dictionary"
)

func read(tb testing.TB, path string) string {
	tb.Helper()
	data, err := os.ReadFile(path) // #nosec G304 -- Fixed repository fixtures only.
	if err != nil {
		tb.Fatal(err)
	}
	return string(data)
}

func aliases(tb testing.TB, overlays ...map[string][]string) []typolice.CheckResult {
	owners := make(map[string]string)
	add := func(dict map[string][]string) {
		for preferred, variants := range dict {
			for _, alias := range variants {
				owners[alias] = preferred
			}
		}
	}
	for _, path := range []string{"../../data/aws_service_names.json", "../../data/format_variants.json"} {
		dict, err := dictionary.Decode([]byte(read(tb, path)))
		if err != nil {
			tb.Fatal(err)
		}
		add(dict)
	}
	for _, dict := range overlays {
		add(dict)
	}
	var rules []typolice.CheckResult
	for _, alias := range slices.Sorted(maps.Keys(owners)) {
		rules = append(rules, typolice.CheckResult{Typo: alias, Preferred: owners[alias]})
	}
	return rules
}

type method struct {
	name string
	find scan
}

func searches(rules []typolice.CheckResult, overlays ...map[string][]string) []method {
	return []method{
		{"Checker", typolice.NewChecker(overlays...).Findings},
		{"Trie", trie(rules)},
		{"ReverseAC", positional(rules)},
		{"Words", words(rules)},
		{"RegexTrie", limitedRegex(rules)},
	}
}

func TestLiteral(t *testing.T) {
	prefix := strings.Repeat("a", 120)
	overlays := []map[string][]string{
		{"First": {"aa", "aaa", "aab", "ba", "ab", prefix + "b", "Chat GPT", "日", "日本", "本"}},
		{"Last": {"ab", "Chat GPT"}},
	}
	rules := aliases(t, overlays...)
	methods := searches(rules, overlays...)
	check := func(text string) {
		var want []typolice.Finding
		for i := 0; i < len(text); i++ {
			for _, r := range rules {
				if strings.HasPrefix(text[i:], r.Typo) {
					want = append(want, typolice.Finding{Start: i, End: i + len(r.Typo), Typo: r.Typo, Preferred: r.Preferred})
				}
			}
		}
		for _, m := range methods {
			if got := m.find(text); !slices.Equal(got, want) {
				t.Fatalf("%s on %q: got %v, want %v", m.name, text, got, want)
			}
		}
	}
	for _, text := range []string{"", "日本Chat GPT\r\nChatGPT NestXjs Nest.js AWS S3", "\xffaa日本\x00", prefix + "ab"} {
		check(text)
	}
	for _, r := range rules {
		check(r.Typo)
		check(r.Preferred)
	}
	for bits := range 64 {
		var text strings.Builder
		for i := range 6 {
			text.WriteByte("ab"[(bits>>i)&1])
		}
		check(text.String())
	}
}

func BenchmarkLiteral(b *testing.B) {
	rules := aliases(b)
	methods := searches(rules)
	var names []string
	for _, r := range rules {
		names = append(names, r.Typo)
	}
	mib := func(line string) string { return strings.Repeat(line, (1<<20)/len(line)+1)[:1<<20] }
	for _, tc := range []struct{ name, text string }{
		{"Readme", read(b, "../../README.md")},
		{"SharedPrefix", mib("AWS Elastic Kubernetes ServicX\n")},
		{"Repeated", mib("AWS S3\n")},
		{"Distinct", mib(strings.Join(names, "\n") + "\n")},
	} {
		b.Run(tc.name, func(b *testing.B) {
			want := methods[0].find(tc.text)
			for _, m := range methods {
				b.Run(m.name, func(b *testing.B) {
					b.SetBytes(int64(len(tc.text)))
					b.ReportAllocs()
					var got []typolice.Finding
					for b.Loop() {
						got = m.find(tc.text)
					}
					if !slices.Equal(got, want) {
						b.Fatalf("%s differs from Checker, got %d, want %d", m.name, len(got), len(want))
					}
					b.ReportMetric(float64(len(got)), "hits/op")
				})
			}
		})
	}
}
