package main

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

func TestServiceSources(t *testing.T) {
	if _, err := load(os.DirFS("../..")); err != nil {
		t.Fatal(err)
	}
}

func TestSourceValidation(t *testing.T) {
	const header = "preferred,checked,source,key,observed,status\n"
	const first = "AWS A,2026-02-28,iam.md,list_a.md,AWS A,match\n"
	const second = "Amazon B,2026-02-28,shutdown.md,,Amazon B,historical\n"
	for _, bad := range []string{
		"", first, first + first, first + second + second,
		strings.Replace(first, "02-28", "02-29", 1) + second,
		strings.Replace(first, "list_a.md", "", 1) + second,
		strings.Replace(first, "iam.md", "index.md", 1) + second,
		strings.Replace(first, "match", "different", 1) + second,
		first + strings.Replace(second, "shutdown.md", "unknown", 1),
		first + strings.Replace(second, "historical", "match", 1),
		first + strings.Replace(second, "Amazon B,historical", ",different", 1),
	} {
		root := fstest.MapFS{
			"data/preferred.json":  {Data: []byte(`{"general":[],"services":["AWS A","Amazon B"]}`)},
			"data/aws_sources.csv": {Data: []byte(header + bad)},
		}
		if _, err := load(root); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestGameLiftFamily(t *testing.T) {
	const name = "Amazon GameLift"
	rows := []entry{{name, "gamelift.html", "", name}}
	for _, title := range []string{name, name + " Servers", name + " Streams"} {
		files := fstest.MapFS{"gamelift.html": {Data: []byte("<h1 class=\"hero\">" + title + "</h1>")}}
		got, err := compare(rows, files)
		if err != nil || (got == "") != (title == name) {
			t.Errorf("title %q: %q, %v", title, got, err)
		}
	}
}

func TestCandidateDiff(t *testing.T) {
	reviewed := []entry{
		{"AWS A", "iam.md", "list_a.md", "AWS A"},
		{"AWS B", "index.md", "/b/", "AWS B"},
		{"AWS C", "index.md", "/c/", "AWS C"},
		{"AWS D", "iam.md", "list_d.md", "AWS New"},
		{"AWS E", "iam.md", "list_e.md", "AWS E"},
		{"Amazon F", "shutdown.md", "", "Amazon F"},
		{"Amazon G", "shutdown.md", "", "Amazon G"},
	}
	snapshots := fstest.MapFS{
		"iam.md": {Data: []byte(`+ [AWS New (d)](list_d.md)
+ [AWS A (a)](list_a.md)
+ [AWS Renamed (e)](list_e.md)
`)},
		"index.md":    {Data: []byte("- [AWS C](/c/)\n- [AWS Other](/c/)\n")},
		"shutdown.md": {Data: []byte("| Amazon F | Amazon Go |")},
	}
	const want = `review "AWS B" in index.md: 0 labels for "/b/"
review "AWS C" in index.md: 2 labels for "/c/"
known "AWS D" in iam.md: "AWS New"
changed "AWS E" in iam.md: "AWS E" -> "AWS Renamed"
missing "Amazon G" in shutdown.md
`
	got, err := compare(reviewed, snapshots)
	if err != nil || got != want {
		t.Fatalf("got %q, %v, want %q", got, err, want)
	}
	delete(snapshots, "shutdown.md")
	if partial, err := compare(reviewed, snapshots); partial != "" || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("incomplete snapshot: got %q, %v", partial, err)
	}
}
