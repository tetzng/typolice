package diff_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/tetzng/typolice/internal/diff"
)

func TestAddedLines(t *testing.T) {
	const name = "語.md"
	patch := "diff --git a/old.md b/new.md\n--- a/old.md\n+++ \"b/\\350\\252\\236.md\"\n" +
		"@@ -1,3 +1,5 @@ section\n existing\n+++" + strings.Repeat("x", 1<<20) + "\n+egg\n same\n end\n" +
		"@@ -9 +11 @@\n-old\n\\ No newline at end of file\n+new\n\\ No newline at end of file\n"
	changes, err := diff.Read(strings.NewReader(patch), []string{name})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		line  int
		match string
		want  bool
	}{
		{1, "existing", false}, {1, "existing\n", false}, {1, "existing\n++", true},
		{2, "++", true}, {3, "egg", true}, {4, "same", false}, {10, "a\nb", true}, {11, "new", true}, {12, "new", false},
	} {
		if changes[name].Overlaps(tc.line, tc.match) != tc.want {
			t.Errorf("line %d match %q: want %t", tc.line, tc.match, tc.want)
		}
	}
}

func TestRejectMalformedPatch(t *testing.T) {
	const old = "diff --git a/a.md b/a.md\n--- a/a.md\n"
	const header = old + "+++ b/a.md\n"
	const addition = "@@ -1 +1 @@\n-a\n+b\n"
	for _, patch := range []string{
		"private\n", old, header,
		old + "+++ /dev/null\n" + addition,
		old + "+++ b/../private\n" + addition,
		old + "+++ \"b/..\\057private\"\n" + addition,
		old + "+++ /private\n" + addition,
		old + "+++ \"b/name\\000private\"\n" + addition,
		old + "+++ b/dir\\private\n" + addition,
		header + "@@ -1 +1,999999999999999999999 @@\n",
		header + "@@ -1 +1,99999999 @@\n-a\n+b\n",
		header + "@@ -1 +0 @@\n-a\n+b\n",
		header + "@@ -1 +1 @@\n-a\n",
		header + addition + addition,
		header + addition + "+unexpected\n",
		header + addition + header + addition,
	} {
		if _, err := diff.Read(strings.NewReader(patch), []string{"a.md"}); err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("input %q: %v", patch, err)
		}
	}
}

func TestGitFilenames(t *testing.T) {
	for name, path := range map[string]string{
		"log:entry.md":      "b/log:entry.md",
		`docs/name\part.md`: `"b/docs/name\\part.md"`,
	} {
		patch := "diff --git a/old.md " + path + "\n--- a/old.md\n+++ " + path + "\n@@ -1 +1 @@\n-old\n+Github\n"
		for _, selected := range []string{name, "other.md"} {
			changes, err := diff.Read(strings.NewReader(patch), []string{selected})
			if err != nil || len(changes) != 1 || changes[selected].Overlaps(1, "Github") != (selected == name) {
				t.Errorf("path %q, selection %q: %v, %v", name, selected, changes, err)
			}
		}
	}
}

func TestPrecomposedGitPath(t *testing.T) {
	const name = "docs/cafe\u0301.md"
	const composed = "docs/café.md"
	const patch = "diff --git a/old.md b/docs/café.md\n--- a/old.md\n+++ b/docs/café.md\n@@ -1 +1 @@\n-old\n+Github\n"
	got, err := diff.Read(strings.NewReader(patch), []string{name})
	if err != nil || got[name].Overlaps(1, "Github") != (runtime.GOOS == "darwin") {
		t.Errorf("decomposed filename: %v, %v", got, err)
	}
	got, err = diff.Read(strings.NewReader(patch), []string{name, composed})
	if runtime.GOOS == "darwin" {
		if err == nil {
			t.Error("expected ambiguous paths to be rejected")
		}
	} else if err != nil || !got[composed].Overlaps(1, "Github") || got[name].Overlaps(1, "Github") {
		t.Errorf("distinct filenames: %v, %v", got, err)
	}
}
