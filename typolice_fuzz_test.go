package typolice

import (
	"slices"
	"strings"
	"testing"
)

func FuzzLiteralFindings(f *testing.F) {
	f.Add("", "", "x", "")
	f.Add("xy", "", "x", "")
	f.Add("Ω", "\xa9", "\xce", "Ω")
	f.Add("aaaa", "a", "aa", "aaa")
	f.Add("aaababa\r\n", "aab", "ab", "aba")
	f.Add("日本語AWS S3", "日本", "本語", "AWS S3")
	f.Add("\xff\x00\xff", "\xff", "\x00\xff", "\xff")
	prefix := strings.Repeat("a", 127)
	f.Add(prefix+"b", prefix+"b", "ab", "b")

	f.Fuzz(func(t *testing.T, text, first, second, last string) {
		if len(text) > 4096 || len(first) > 128 || len(second) > 128 || len(last) > 128 {
			t.Skip()
		}

		checker := compileChecker(nil, nil, []map[string][]string{
			{"early": {first, second}},
			{"late": {last}},
		})
		aliases := []string{first, second, last}
		slices.Sort(aliases)
		aliases = slices.Compact(aliases)
		var want []Finding
		for i := 0; i < len(text); i++ {
			for _, alias := range aliases {
				if alias == "" || !strings.HasPrefix(text[i:], alias) {
					continue
				}
				preferred := "early"
				if alias == last {
					preferred = "late"
				}
				want = append(want, Finding{Start: i, End: i + len(alias), Typo: alias, Preferred: preferred})
			}
		}
		if got := checker.Findings(text); !slices.Equal(got, want) {
			t.Fatalf("findings = %v, want %v", got, want)
		}
	})
}
