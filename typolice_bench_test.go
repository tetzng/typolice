package typolice

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const mixedLine = "Chat GPT follows AWS S3 and Gitlab in this text.\n"

func BenchmarkMatcher(b *testing.B) {
	mixed := []CheckResult{{"Chat GPT", "ChatGPT"}, {"AWS S3", "Amazon S3"}, {"Gitlab", "GitLab"}}
	b.Run("Build", func(b *testing.B) {
		var checker *Checker
		b.ReportAllocs()
		for b.Loop() {
			checker = compileChecker(baseAWSVariants, baseFormatVariants, nil)
		}
		if got := checker.Check(mixedLine); !slices.Equal(got, mixed) {
			b.Fatalf("got %v, want %v", got, mixed)
		}
	})

	b.Run("BuildOverlay", func(b *testing.B) {
		overlay := map[string][]string{"Storage": {"AWS S3"}}
		var checker *Checker
		b.ReportAllocs()
		for b.Loop() {
			checker = NewChecker(overlay)
		}
		if got := checker.Check("AWS S3"); len(got) != 1 || got[0].Preferred != "Storage" {
			b.Fatalf("expected overlay to override AWS S3, got %v", got)
		}
	})

	b.Run("Search", func(b *testing.B) {
		checker := compileChecker(baseAWSVariants, baseFormatVariants, nil)
		text := strings.Repeat(mixedLine, 1024)
		b.ReportAllocs()
		b.SetBytes(int64(len(text)))
		var got []occurrence
		for b.Loop() {
			got = checker.occurrences(text)
		}
		want := slices.Repeat(mixed, 1024)
		if len(got) != len(want) {
			b.Fatalf("got %d matches, want %d", len(got), len(want))
		}
		for i, h := range got {
			if *h.result != want[i] {
				b.Fatalf("match %d: got %v, want %v", i, *h.result, want[i])
			}
		}
	})
}

func BenchmarkRun(b *testing.B) {
	aws := CheckResult{"AWS S3", "Amazon S3"}
	mixed := []CheckResult{{"Chat GPT", "ChatGPT"}, aws, {"Gitlab", "GitLab"}}
	for _, tc := range []struct {
		name string
		text string
		want []CheckResult
	}{
		{"ShortClean", "This string is perfectly formatted.", nil},
		{"ShortMatch", "AWS S3 buckets store data.", []CheckResult{aws}},
		{"LongClean", strings.Repeat("This string is perfectly formatted.\n", 2048), nil},
		{"LongMixed", strings.Repeat(mixedLine, 1024), slices.Repeat(mixed, 1024)},
		{"Repeated", strings.Repeat("AWS S3 ", 4096), slices.Repeat([]CheckResult{aws}, 4096)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(tc.text)))
			for b.Loop() {
				if got := Run(tc.text); !slices.Equal(got, tc.want) {
					b.Fatalf("unexpected results, got %d matches, want %d", len(got), len(tc.want))
				}
			}
		})
	}
}

func BenchmarkRunWithOverlays(b *testing.B) {
	overlay := make(map[string][]string)
	for i := range 256 {
		overlay[fmt.Sprintf("Product %03d", i)] = []string{fmt.Sprintf("Product%03d", i)}
	}
	want := []CheckResult{{"Product255", "Product 255"}}
	b.ReportAllocs()
	for b.Loop() {
		if got := RunWithOverlays("Product255", overlay); !slices.Equal(got, want) {
			b.Fatalf("got %v, want %v", got, want)
		}
	}
}
