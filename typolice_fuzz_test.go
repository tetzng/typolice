package typolice

import (
	"slices"
	"testing"
)

func FuzzFindAllOccurrences(f *testing.F) {
	f.Add("", "x")
	f.Add("text", "")
	f.Add("aaaa", "aa")
	f.Add("日本語AWS S3", "AWS S3")
	f.Add("\xff\x00\xff", "\xff")

	f.Fuzz(func(t *testing.T, text, typo string) {
		if len(text) > 4096 || len(typo) > 128 {
			t.Skip()
		}

		var want []int
		if typo != "" {
			for i := 0; i+len(typo) <= len(text); i++ {
				if text[i:i+len(typo)] == typo {
					want = append(want, i)
				}
			}
		}
		if got := findAllOccurrences(text, typo); !slices.Equal(got, want) {
			t.Fatalf("byte offsets = %v, want %v", got, want)
		}
	})
}
