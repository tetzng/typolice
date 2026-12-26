package typolice_test

import (
	"bufio"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/tetzng/typolice"
)

func TestScanMatchesWholeInput(t *testing.T) {
	prefix := strings.Repeat("x", 127)
	custom := map[string][]string{"Local": {"🗼\r\nAWS", "AWS", "AWS S3", "S3", "\xff", prefix + "y"}}
	literal := typolice.NewChecker(custom, map[string][]string{"Late": {"AWS"}}).WithoutAbbreviations()
	prose := typolice.NewProseChecker(custom)
	const boundary = 32 << 10
	padding := strings.Repeat(".", boundary)
	for _, tc := range []struct {
		name    string
		checker *typolice.Checker
		text    string
	}{
		{"overlap", literal, padding[1:] + "AWS S3\r\nGCP\xffAWS" + padding},
		{"split rune", literal, padding[2:] + "🗼\r\nAWS S3" + padding},
		{"exact window", literal, padding[1:] + prefix + "y"},
		{"split CRLF", literal, padding[5:] + "🗼\r\nAWS S3" + padding},
		{"overlap start", literal, padding + prefix + "y"},
		{"long line", literal, "AWS S3" + strings.Repeat(".", 8*boundary) + "\r\nAWS S3"},
		{"context", prose, "> Github\nGithub\n<!-- typolice:ignore-next-line spelling -- example -->\nclean"},
		{"fence", prose, "Github\n```\n" + strings.Repeat("x", 2*boundary) + "\nGithub\n```\r\nGithub"},
		{"blank", new(typolice.Checker), strings.Repeat("\u3000", boundary)},
		{"invalid", new(typolice.Checker), strings.Repeat(" ", boundary) + strings.Repeat("\x80", boundary)},
		{"empty", new(typolice.Checker), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want, wantIssues := tc.checker.CheckDocument(tc.text)
			var got []typolice.Diagnostic
			nonBlank, issues, err := tc.checker.Scan(iotest.OneByteReader(strings.NewReader(tc.text)), func(f typolice.Diagnostic) error {
				got = append(got, f)
				return nil
			})
			if err != nil || nonBlank != (strings.TrimSpace(tc.text) != "") || !slices.Equal(got, want) || !slices.Equal(issues, wantIssues) {
				t.Fatalf("nonBlank %t, err %v, got %v %v, want %v %v", nonBlank, err, got, issues, want, wantIssues)
			}
		})
	}
}

func TestScanConsumesBufferedInput(t *testing.T) {
	r := bufio.NewReaderSize(strings.NewReader("AWS S3"), 64<<10)
	_, _, err := typolice.NewChecker().Scan(r, func(typolice.Diagnostic) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.ReadByte(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF after scan, got %v", err)
	}
}

func TestScanPropagatesErrors(t *testing.T) {
	reader := func() io.Reader {
		return io.MultiReader(strings.NewReader("AWS S3"+strings.Repeat(".", 64<<10)), iotest.ErrReader(io.ErrUnexpectedEOF))
	}
	checker := typolice.NewChecker()
	for _, stop := range []error{nil, errors.New("stop")} {
		var hits int
		_, _, err := checker.Scan(reader(), func(typolice.Diagnostic) error {
			hits++
			return stop
		})
		want := stop
		if want == nil {
			want = io.ErrUnexpectedEOF
		}
		if !errors.Is(err, want) || hits != 1 {
			t.Fatalf("got %v after %d hits, want %v after one hit", err, hits, want)
		}
	}
}

func BenchmarkScan(b *testing.B) {
	checker := typolice.NewChecker()
	for _, tc := range []struct {
		name, text string
		hits       int
	}{
		{"LongLine", strings.Repeat(".", 1<<20) + "AWS S3", 1},
		{"Dense", strings.Repeat("AWS S3\n", 1<<17), 1 << 17},
	} {
		b.Run(tc.name, func(b *testing.B) {
			if n := len(checker.Check(tc.text)); n != tc.hits {
				b.Fatalf("whole document has %d hits, want %d", n, tc.hits)
			}
			b.ReportAllocs()
			b.SetBytes(int64(len(tc.text)))
			for b.Loop() {
				n := 0
				_, _, err := checker.Scan(strings.NewReader(tc.text), func(f typolice.Diagnostic) error {
					if tc.text[f.Start:f.End] != "AWS S3" || f.Preferred != "Amazon S3" {
						b.Fatalf("unexpected finding: %+v", f)
					}
					n++
					return nil
				})
				if err != nil || n != tc.hits {
					b.Fatalf("got %d hits, want %d, err %v", n, tc.hits, err)
				}
			}
		})
	}
}
