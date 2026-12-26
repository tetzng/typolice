package typolice_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func ExampleChecker_CheckSource() {
	checker, err := typolice.NewProseChecker().WithFormat("json")
	if err != nil {
		fmt.Println(err)
		return
	}
	findings, issues, err := checker.CheckSource(`{"title": "Use Github"}`)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("suppression issues", len(issues))
	for _, d := range findings {
		fmt.Printf("%s -> %s (safe to fix: %t)\n", d.Typo, d.Preferred, d.SafeToFix)
	}
	// Output:
	// suppression issues 0
	// Github -> GitHub (safe to fix: false)
}

func ExampleChecker_ScanLocated() {
	input := strings.NewReader("Welcome\n🍎 Github")
	_, _, err := typolice.NewProseChecker().ScanLocated(input, func(d typolice.Diagnostic, at typolice.Position) error {
		fmt.Printf("%d:%d %s -> %s\n", at.Line, at.Column, d.Typo, d.Preferred)
		return nil
	})
	if err != nil {
		fmt.Println(err)
	}
	// Output:
	// 2:3 Github -> GitHub
}

func TestCheckSourceRejectsPartialResults(t *testing.T) {
	for _, tc := range []struct{ format, input string }{
		{"go", "// Github\npackage private\nfunc ("},
		{"go-strings", "package p\nvar s = \"Github\"\nvar x = \"private\\q\""},
		{"line-comments", "// Github\n/* private"},
		{"line-comments", "// Github\rvar private = 0"},
		{"line-comments", "// Github\n// private\xff"},
		{"json", `["Github", "private"`},
	} {
		checker, err := typolice.NewProseChecker().WithFormat(tc.format)
		if err != nil {
			t.Fatal(err)
		}
		got, issues, err := checker.CheckSource(tc.input)
		if err == nil || strings.Contains(err.Error(), "private") || len(got)+len(issues) != 0 {
			t.Errorf("%s: %v, %v, %v", tc.format, got, issues, err)
		}
	}
}
