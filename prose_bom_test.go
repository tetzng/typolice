package typolice_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func TestProseDocumentBOM(t *testing.T) {
	checker := typolice.NewProseChecker()
	const directive = "<!-- typolice:ignore-next-line spelling -- example -->"

	for _, tc := range []struct {
		name, body, wantBody string
		typo, preferred      string
		wantLine             int
		wantSafe             bool
	}{
		{"fence", "```\r\nChat GPT\r\n```\r\n🍎 Github", "```\r\nChat GPT\r\n```\r\n🍎 GitHub", "Github", "GitHub", 3, true},
		{"suppression", directive + "\r\nGithub\r\nChat GPT", directive + "\r\nGithub\r\nChatGPT", "Chat GPT", "ChatGPT", 2, true},
		{"quote", "> Github", "> Github", "Github", "GitHub", 0, false},
		{"heading", "## CHATGPT", "## CHATGPT", "CHATGPT", "ChatGPT", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const bom = "\ufeff"
			text := bom + tc.body
			start := strings.Index(text, tc.typo)
			wantFinding := typolice.Finding{
				Start: start, End: start + len(tc.typo), Typo: tc.typo, Preferred: tc.preferred,
			}
			if got := checker.Findings(text); !slices.Equal(got, []typolice.Finding{wantFinding}) {
				t.Errorf("Findings(%q) = %+v, want %+v", text, got, wantFinding)
			}
			diagnostics, issues := checker.CheckDocument(text)
			if len(issues) != 0 || len(diagnostics) != 1 {
				t.Fatalf("CheckDocument(%q) = %+v, %+v", text, diagnostics, issues)
			}
			d := diagnostics[0]
			if d.Finding != wantFinding || d.SafeToFix != tc.wantSafe {
				t.Errorf("diagnostic = %+v, want finding %+v with SafeToFix %v", d, wantFinding, tc.wantSafe)
			}
			if got, err := checker.Preview(text); err != nil || got != bom+tc.wantBody {
				t.Errorf("Preview(%q) = %q, %v, want %q", text, got, err, bom+tc.wantBody)
			}
			selection := typolice.EditorSelection{Version: 12, Finding: d.Finding}
			if edit, err := checker.EditorEdit(text, 12, selection); tc.wantSafe {
				if err != nil || edit.Line != tc.wantLine || edit.NewText != tc.preferred {
					t.Errorf("EditorEdit(%q) = %+v, %v", text, edit, err)
				}
			} else if err == nil {
				t.Errorf("EditorEdit(%q) accepted a review-only correction", text)
			}
		})
	}
}
