package prose_test

import (
	"strings"
	"testing"

	"github.com/tetzng/typolice/internal/prose"
)

func BenchmarkCompile(b *testing.B) {
	general, services := dictionaries(b)
	b.ReportAllocs()
	var m *prose.Matcher
	var err error
	for b.Loop() {
		m, err = prose.New(general, services)
		if err != nil {
			b.Fatal(err)
		}
	}
	checkFull(b, m, "CHATGPT", "ChatGPT")
	checkFull(b, m, "AWS S3", "Amazon S3")
}

func BenchmarkScan(b *testing.B) {
	m := matcher(b)
	for _, tc := range []struct{ name, line string }{
		{"English", "This guide uses GitHub and AWS Lambda. Open Chat GPT to read it.\n"},
		{"Japanese", "この手順でGitHubとAWS Lambdaを使います。次にChat GPTを開きます。\n"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			const lines = 256
			text := strings.Repeat(tc.line, lines)
			pos := strings.Index(tc.line, "Chat GPT")
			got := m.Scan(text)
			if len(got) != lines {
				b.Fatalf("got %d findings, want %d", len(got), lines)
			}
			for i, h := range got {
				if h.Start != i*len(tc.line)+pos || text[h.Start:h.End] != "Chat GPT" || h.Preferred != "ChatGPT" {
					b.Fatalf("unexpected hit %v", h)
				}
			}
			b.SetBytes(int64(len(text)))
			b.ReportAllocs()
			for b.Loop() {
				if hits := m.Scan(text); len(hits) != lines {
					b.Fatal(len(hits))
				}
			}
		})
	}
}
