package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestRedactInputs(t *testing.T) {
	dir := t.TempDir()
	dict := projectFile(t, dir, "private.json", `{"privateReplacement\n\u001b":["privateAlias"]}`)
	path := projectFile(t, dir, "private.txt", "日privateAlias\r\nprivateAlias")
	stdin := strings.Repeat("x", 1<<17) + " https://private.invalid/\x1b\xff\x00\nAWS S3"
	want := "== text[1] ==\n[review custom] byte 1\nTotal suggestions: 1\n\n" +
		"== arg[1] ==\nTotal suggestions: 0\n\n" +
		"== file[1] ==\n[review custom] byte 4\n[review custom] byte 18\nTotal suggestions: 2\n\n" +
		"== stdin ==\n[high aws-prefix] byte 131102\nTotal suggestions: 1\n"
	for _, flags := range [][]string{nil, {"--explain"}, {"--explain", "--prose"}} {
		args := append([]string{"--redact", "--dict", dict, "--file", path, "--stdin-filename", "private\x1b\n.md"}, flags...)
		args = append(args, "--text", "privateAlias", "privateContext")
		var out, stderr bytes.Buffer
		code := run(args, strings.NewReader(stdin), &out, &stderr)
		if code != 0 || out.String() != want || stderr.Len() != 0 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", flags, code, out.String(), stderr.String())
		}
	}
}

func TestRedactInspectionAndDirectives(t *testing.T) {
	dir := t.TempDir()
	dict := projectFile(t, dir, "private.json", `{"privateReplacement":["privateAlias"]}`)
	cfg := projectFile(t, dir, "private-config.json", `{"dictionaries":["private.json"],"rules":{"custom":"off"}}`)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--dict", dict, "--inspect", "privateAlias"}, "literal: --dictionary 1\n[review custom] byte 1\n"},
		{[]string{"--config", cfg, "--inspect", "privateAlias"}, "literal: project 1\n[suppressed custom] (rule off)\n"},
		{[]string{"--prose", "<!-- typolice:ignore-next-line spelling -- privateReason -->\nprivateContext"}, "Line 1: unused suppression\nTotal suggestions: 0\n"},
	} {
		var out, stderr bytes.Buffer
		code := run(append([]string{"--redact"}, tc.args...), nil, &out, &stderr)
		if code != 0 || out.String() != tc.want || stderr.Len() != 0 {
			t.Errorf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
		}
	}
}

func TestRedactErrors(t *testing.T) {
	dir := t.TempDir()
	path := projectFile(t, dir, "private.txt", "AWS S3")
	bad := projectFile(t, dir, "private.json", `{"private":["x","x"]}`)
	cfg := projectFile(t, dir, "private-project.json", `{"dictionaries":["private.json"]}`)
	const secret = "private\xff\x1b\n"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--file", path, "--file", path + secret}, "error reading file[2]"},
		{[]string{"--dict", path + secret}, "cannot read command-line dictionary 1"},
		{[]string{"--dict", bad}, "command-line dictionary 1: entry 1, alias 2: duplicate alias"},
		{[]string{"--config", cfg}, "error loading config: cannot read or validate project dictionary 1"},
		{[]string{"--stdin-filename", secret}, "error reading stdin"},
		{[]string{"--unknown=" + secret}, "invalid flag or value. See typolice --help."},
	} {
		stdin := io.MultiReader(strings.NewReader("privateAlias"), iotest.ErrReader(errors.New(secret)))
		var out, stderr bytes.Buffer
		code := run(append([]string{"--redact"}, tc.args...), stdin, &out, &stderr)
		if code != 1 || out.Len() != 0 || stderr.String() != tc.want+"\n" {
			t.Errorf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
		}
	}
}

func TestRedactWriteErrors(t *testing.T) {
	for _, args := range [][]string{{"Github"}, {"--inspect", "Github"}, {"Github", "Github"}} {
		reader, writer := io.Pipe()
		if err := reader.CloseWithError(errors.New("private\x1b")); err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		code := run(append([]string{"--redact"}, args...), nil, writer, &stderr)
		if code != 1 || stderr.String() != "error writing output\n" {
			t.Errorf("exit %d, stderr %q", code, stderr.String())
		}
	}
}
