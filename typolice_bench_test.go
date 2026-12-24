package typolice

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/cloudflare/ahocorasick"
)

const mixedLine = "Chat GPT follows AWS S3 and Gitlab in this text.\n"

func BenchmarkMatcher(b *testing.B) {
	var aliases []string
	for _, dict := range []map[string][]string{baseAWSVariants, baseFormatVariants} {
		for _, variants := range dict {
			aliases = append(aliases, variants...)
		}
	}
	slices.Sort(aliases)
	aliases = slices.Compact(aliases)

	b.Run("Build", func(b *testing.B) {
		var matcher *ahocorasick.Matcher
		b.ReportAllocs()
		for b.Loop() {
			matcher = ahocorasick.NewStringMatcher(aliases)
		}
		if got := matcher.Match([]byte(strings.Join(aliases, "\n"))); len(got) != len(aliases) {
			b.Fatalf("matched %d of %d aliases", len(got), len(aliases))
		}
	})

	b.Run("Search", func(b *testing.B) {
		matcher := ahocorasick.NewStringMatcher(aliases)
		text := []byte(strings.Repeat(mixedLine, 1024))
		b.ReportAllocs()
		b.SetBytes(int64(len(text)))
		var got []int
		for b.Loop() {
			got = matcher.Match(text)
		}
		want := []int{slices.Index(aliases, "Chat GPT"), slices.Index(aliases, "AWS S3"), slices.Index(aliases, "Gitlab")}
		if !slices.Equal(got, want) {
			b.Fatalf("matched alias indexes %v, want %v", got, want)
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
