package typolice_test

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"

	"github.com/tetzng/typolice"
)

func TestScanStreamBeforeEOF(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r, w := io.Pipe()
		defer func() {
			if err := errors.Join(w.Close(), r.Close()); err != nil {
				t.Error(err)
			}
		}()
		stop := errors.New("stop")
		var got []typolice.Position
		var scanErr error
		go func() {
			_, _, scanErr = typolice.NewProseChecker().ScanStream(r, func(_ typolice.Diagnostic, at typolice.Position) error {
				got = append(got, at)
				return stop
			})
		}()
		if _, err := io.WriteString(w, "🍎 Github Chat GPT\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if !errors.Is(scanErr, stop) || !slices.Equal(got, []typolice.Position{{Line: 1, Column: 3}}) {
			t.Fatalf("before EOF got positions %v, error %v", got, scanErr)
		}
	})
}

func TestScanStreamReadError(t *testing.T) {
	r := io.MultiReader(strings.NewReader("Github\n\nChat GPT"), iotest.ErrReader(io.ErrUnexpectedEOF))
	var got []string
	_, _, err := typolice.NewProseChecker().ScanStream(r, func(d typolice.Diagnostic, _ typolice.Position) error {
		got = append(got, d.Typo)
		return nil
	})
	if !errors.Is(err, io.ErrUnexpectedEOF) || !slices.Equal(got, []string{"Github"}) {
		t.Fatalf("got %v, error %v", got, err)
	}
}

func TestScanStreamRejectsWholeDocumentModes(t *testing.T) {
	prose := typolice.NewProseChecker()
	reject := func(c *typolice.Checker, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		r := strings.NewReader("Github")
		if _, _, err := c.ScanStream(r, nil); err == nil || r.Len() != len("Github") {
			t.Fatalf("expected rejection before reading, got %v, %d bytes left", err, r.Len())
		}
	}
	for _, format := range []string{"html", "go", "json"} {
		reject(prose.WithFormat(format))
	}
	reject(prose.WithChecks(typolice.RuleConsistency))
}

func TestScanStreamMatchesScanLocated(t *testing.T) {
	project, err := (typolice.Project{NFC: true, FoldWidth: true, AllowTabs: true}).NewChecker(true, map[string][]string{"Coffee": {"Café"}})
	if err != nil {
		t.Fatal(err)
	}
	prose := typolice.NewProseChecker(map[string][]string{"Local": {"a\r\nb", "\x9f", "\xff"}})
	for _, tc := range []struct {
		name    string
		checker *typolice.Checker
		text    string
	}{
		{"empty", prose, ""},
		{"blank", prose, " \r\n\t\n\u3000"},
		{"invalid byte", prose, "\n\n\x80"},
		{"long line", prose, strings.Repeat(".", 128<<10) + " Github\n\nChat GPT"},
		{"literal", typolice.NewChecker(), "AWS S3\n\nGithub"},
		{"offsets", prose, "\ufeff> Github\r\n\r\na\r\nb 🍎\xffGithub\n\n\ufeff> Github\n\n# GITHUB"},
		{"inline code", prose, "Github `example\n" + begin + "\nGithub` [Chat GPT](Github)\n\nGithub"},
		{"fences", prose, "\ufeff```md\nGithub\n\n" + begin + "\n```\nGithub\n\n- ~~~\n  Github\n\nChat GPT\n\tGithub\nGithub"},
		{"directives", prose, "\ufeff" + next + "\r\nGithub\r\n\r\n" + next + "\n\nGithub\n\n" + end},
		{"range", prose, begin + "\n\nGithub\n\n~~~\n" + end + "\n~~~\nChat GPT\n\n" + end + "\nGithub"},
		{"malformed", prose, "Github\n\n" + begin + "\n\n" + begin + "\nChat GPT\n" + end + "\n\n" + end + "\n\n" + begin + "\n\nGithub"},
		{"comparisons", project.WithoutAbbreviations(), "１. ~~~\n   Github\n\n   ~~~\n\nＧＣＰ ＧｉｔＨｕｂ Cafe\u0301 Chat\tGPT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			type located struct {
				typolice.Diagnostic
				typolice.Position
			}
			var want, got []located
			nonBlank, issues, err := tc.checker.ScanLocated(strings.NewReader(tc.text), func(d typolice.Diagnostic, p typolice.Position) error {
				want = append(want, located{d, p})
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			r := iotest.OneByteReader(strings.NewReader(tc.text))
			actual, problems, err := tc.checker.ScanStream(r, func(d typolice.Diagnostic, p typolice.Position) error {
				got = append(got, located{d, p})
				return nil
			})
			if err != nil || actual != nonBlank || !slices.Equal(problems, issues) || !slices.Equal(got, want) {
				t.Fatalf("got %v %v %+v %v, want %v %v %+v", actual, problems, got, err, nonBlank, issues, want)
			}
		})
	}
}
