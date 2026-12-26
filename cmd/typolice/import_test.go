package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func TestImportGlossary(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	const csv = "preferred,alias,id\r\nZulu,Zuluu,private-z\r\n\r\n\"A, B\",えいびい,private-ab\r\nZulu,Zull,private-z\r\n"
	path := projectFile(t, dir, "private.csv", csv)
	const want = `{"A, B":["えいびい"],"Zulu":["Zuluu","Zull"]}` + "\n"
	const origins = "glossary line 4: sorted key 1, alias 1\nglossary line 2: sorted key 2, alias 1\nglossary line 5: sorted key 2, alias 2\n"
	var out, stderr bytes.Buffer
	for range 2 {
		out.Reset()
		stderr.Reset()
		code := run([]string{"--import-glossary", path}, nil, &out, &stderr)
		if code != 0 || out.String() != want || stderr.String() != origins {
			t.Fatalf("exit %d, stdout %q, stderr %q", code, &out, &stderr)
		}
	}
	if data, err := os.ReadFile("private.csv"); err != nil || string(data) != csv {
		t.Fatalf("source changed: %q, %v", data, err)
	}
	dict := projectFile(t, dir, "candidate.json", out.String())
	got, code := executeCLI(t, []string{"--dict", dict, "Zull private-z"}, "")
	if code != 0 || got != "Typo: Zull, Preferred: Zulu\nTotal typos found:  1\n" {
		t.Errorf("exit %d, output %q", code, got)
	}
}

func TestImportGlossaryErrors(t *testing.T) {
	const header = "preferred,alias\n"
	dir := t.TempDir()
	for _, tc := range []struct{ csv, want string }{
		{"preferred,id\nprivate,key", "expected header"},
		{header, "at least one"},
		{header + "private", "wrong number"},
		{header + "private,key,id", "wrong number"},
		{header + "private,\"key", "parse error"},
		{header + "private,\xff", "UTF-8"},
		{header + "private, ", "line 2"},
		{header + "private,\x00", "line 2"},
		{header + "private,private", "matches its preferred form"},
		{header + "private,key\nprivate,key", "line 3: duplicate alias"},
		{header + "private,key\nOther,key", "conflicts with line 2"},
		{header + "private,AWS S3", "conflicts with a built-in"},
		{header + "Amazon S3,AWS S3", "duplicates a built-in"},
		{header + "private,key\nOther,private", "dictionary chain"},
		{header + "private,key\nkey,private", "dictionary cycle"},
		{header + "AWS S3,private", "dictionary chain"},
		{header + "private," + strings.Repeat("x", 129), "alias exceeds 128 bytes"},
		{header + strings.Repeat("&", 50_000) + ",private", "combined dictionary size"},
		{header + strings.Repeat("x", 256<<10) + ",private", "256 KiB"},
	} {
		path := projectFile(t, dir, "private.csv", tc.csv)
		var out, stderr bytes.Buffer
		code := run([]string{"--import-glossary", path}, nil, &out, &stderr)
		if code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), tc.want) || strings.Contains(stderr.String(), "private") {
			t.Errorf("want %q, exit %d, stdout %q, stderr %q", tc.want, code, &out, &stderr)
		}
	}
}

func TestImportGlossaryAlone(t *testing.T) {
	path := projectFile(t, t.TempDir(), "private.csv", "preferred,alias\nName,Mispelt")
	for _, extra := range [][]string{
		{"--dict", "private"}, {"--config", "private"}, {"--inspect", "private"},
		{"--stdin"}, {"--file", "private"}, {"--jsonl"}, {"--redact"}, {"--prose=false"},
		{"--import-glossary", path}, {"private"},
	} {
		var out, stderr bytes.Buffer
		code := run(append([]string{"--import-glossary", path}, extra...), nil, &out, &stderr)
		if code != 1 || out.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "private") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", extra, code, &out, &stderr)
		}
	}
}

func TestImportGlossaryWriteErrors(t *testing.T) {
	path := projectFile(t, t.TempDir(), "private.csv", "preferred,alias\nName,Mispelt")
	reader, writer := io.Pipe()
	if err := reader.CloseWithError(errors.New("private")); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	args := []string{"--import-glossary", path}
	if code := run(args, nil, &out, writer); code != 1 || out.Len() != 0 {
		t.Errorf("exit %d, stdout %q", code, &out)
	}
	if code := run(args, nil, writer, &stderr); code != 1 || !strings.Contains(stderr.String(), "cannot write candidate") || strings.Contains(stderr.String(), "private") {
		t.Errorf("exit %d, stderr %q", code, &stderr)
	}
}
