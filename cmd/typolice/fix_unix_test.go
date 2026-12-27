//go:build linux || darwin

package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"github.com/tetzng/typolice"
)

func checkFile(t *testing.T, path, want string) os.FileInfo {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("."), path)
	if err != nil || string(data) != want {
		t.Fatalf("got %q, %v, want %q", data, err, want)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestFix(t *testing.T) {
	t.Chdir(t.TempDir())
	const before = "\ufeffChat GPT\r\n`Chat GPT` GCP\r\nGithub"
	const after = "\ufeffChatGPT\r\n`Chat GPT` GCP\r\nGitHub"
	path := projectFile(t, ".", "sample.md", before)
	stamp := time.Unix(1_000_000_000, 0)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	args := []string{"--prose", "--fix", "--file", path}
	guarded := append(slices.Clone(args), "--expect-sha256", fmt.Sprintf("%X", sha256.Sum256([]byte(before))))
	if got, code := executeCLI(t, guarded, ""); got != "" || code != 0 {
		t.Fatalf("fix: status %d: %s", code, got)
	}
	fixed := checkFile(t, path, after)
	if !fixed.ModTime().After(stamp) {
		t.Fatal("the replacement kept a stale modification time")
	}
	if fixed.Mode() != 0o600 {
		t.Fatalf("wrong permissions: %v", fixed.Mode())
	}
	if _, code := executeCLI(t, guarded, ""); code != 1 {
		t.Fatalf("accepted stale digest on second run: %d", code)
	}
	if got, code := executeCLI(t, args, ""); got != "" || code != 0 {
		t.Fatalf("repeat: status %d: %s", code, got)
	}
	rechecked := checkFile(t, path, after)
	if !os.SameFile(fixed, rechecked) || !fixed.ModTime().Equal(rechecked.ModTime()) {
		t.Fatal("replaced or touched file despite no changes")
	}
	projectFile(t, ".", path, "Chat GPT\n")
	if _, code := executeCLI(t, args, ""); code != 0 {
		t.Fatalf("unguarded fix: status %d", code)
	}
	checkFile(t, path, "ChatGPT\n")
}

func TestFixRejectsUnsafeInputs(t *testing.T) {
	t.Chdir(t.TempDir())
	path := projectFile(t, ".", "secret.md", "secret Chat GPT")
	fail := func(args ...string) {
		t.Helper()
		var out, stderr bytes.Buffer
		if status := run(args, nil, &out, &stderr); status != 1 || out.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "secret") {
			t.Fatalf("%q: status %d stdout %q stderr %q", args, status, out.String(), stderr.String())
		}
	}
	fail("--fix", "--file", path)
	fail("--prose", "--fix")
	fail("--prose", "--file", path, "--expect-sha256", strings.Repeat("a", 64))
	args := []string{"--prose", "--fix", "--file", path}
	projectFile(t, ".", "project.json", `{"exclude":["secret.md"]}`)
	for _, option := range []string{"--config=project.json", "--diff", "--redact", "--format=json", "--stdin", "--text=secret", "--file=secret", "--glob=*", "--dict=secret", "--max-results=1", "--expect-sha256=", "--expect-sha256=" + strings.Repeat("x", 64), "--expect-sha256=" + strings.Repeat("a", 64), "secret"} {
		fail(append(args, option)...)
	}
	if err := os.Symlink(".", "link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, "alias"); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo("pipe", 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"link/" + path, "alias", "pipe", ".", "missing", projectFile(t, ".", "bad.md", "Chat GPT\xff")} {
		fail("--prose", "--fix", "--file", bad)
	}
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	fail(args...)
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, "other"); err != nil {
		t.Fatal(err)
	}
	fail(args...)
	checkFile(t, path, "secret Chat GPT")
}

func TestFixRejectsConcurrentChanges(t *testing.T) {
	for _, change := range []string{"bytes", "identity", "permissions", "directory", "parent-link"} {
		t.Run(change, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.Mkdir("docs", 0o700); err != nil {
				t.Fatal(err)
			}
			const original = "Chat GPT"
			path := projectFile(t, "docs", "note.md", original)
			before := checkFile(t, path, original)
			want := original
			var edited os.FileInfo
			err := fixFile(path, nil, func(text string) (string, error) {
				after, err := typolice.NewProseChecker().Preview(text)
				if err != nil || after != "ChatGPT" {
					t.Fatalf("preview %q: %v", after, err)
				}
				switch change {
				case "bytes":
					want = "new text"
					projectFile(t, ".", path, want)
				case "identity":
					projectFile(t, ".", "new", want)
					if err := os.Rename("new", path); err != nil {
						t.Fatal(err)
					}
				case "permissions":
					if err := os.Chmod(path, 0o400); err != nil {
						t.Fatal(err)
					}
				case "directory", "parent-link":
					if err := os.Rename("docs", "moved"); err != nil {
						t.Fatal(err)
					}
					if change == "parent-link" {
						if err := os.Symlink("moved", "docs"); err != nil {
							t.Fatal(err)
						}
					} else {
						if err := os.Mkdir("docs", 0o700); err != nil {
							t.Fatal(err)
						}
						projectFile(t, ".", path, want)
					}
				}
				if err := os.Chtimes(path, before.ModTime(), before.ModTime()); err != nil {
					t.Fatal(err)
				}
				edited = checkFile(t, path, want)
				return after, nil
			})
			if err == nil {
				t.Fatal("accepted concurrent change")
			}
			got := checkFile(t, path, want)
			if !os.SameFile(got, edited) || got.Mode() != edited.Mode() {
				t.Fatal("overwrote concurrent edit")
			}
			if change == "directory" {
				checkFile(t, "moved/note.md", original)
			}
		})
	}
}

type editBeforeEOF func()

func (edit editBeforeEOF) Read([]byte) (int, error) {
	edit()
	return 0, io.EOF
}

func TestFixFailureLeavesOriginal(t *testing.T) {
	t.Chdir(t.TempDir())
	path := projectFile(t, ".", "note.md", "Chat GPT")
	dir, err := os.OpenRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dir.Close() }()
	if err := dir.Chmod(path, 0o740); err != nil {
		t.Fatal(err)
	}
	target := fixTarget{dir: dir, name: path, info: checkFile(t, path, "Chat GPT")}
	if err := target.open(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = target.file.Close() }()
	if _, code := executeCLI(t, []string{"--prose", "--fix", "--file", path}, ""); code != 1 {
		t.Fatal("accepted second writer")
	}
	partial := io.MultiReader(strings.NewReader("Chat"), iotest.ErrReader(io.ErrUnexpectedEOF))
	if err := target.replace(partial, dir.Rename); err == nil {
		t.Fatal("accepted partial write")
	}
	tampered := io.MultiReader(strings.NewReader("ChatGPT"), editBeforeEOF(func() {
		files, err := os.ReadDir(".")
		if err != nil || len(files) != 2 || !strings.HasPrefix(files[0].Name(), ".typolice-") {
			t.Fatal("expected a staged file")
		}
		if err := dir.WriteFile(files[0].Name(), []byte("damaged"), 0o600); err != nil {
			t.Fatal(err)
		}
	}))
	if err := target.replace(tampered, dir.Rename); err == nil {
		t.Fatal("accepted a same-size change to the staged correction")
	}
	tried := false
	if err := target.replace(strings.NewReader("ChatGPT"), func(string, string) error {
		tried = true
		return errors.New("replace failed")
	}); err == nil || !tried {
		t.Fatal("expected replace failure")
	}
	if !os.SameFile(target.info, checkFile(t, path, "Chat GPT")) {
		t.Fatal("replaced original")
	}
	if files, err := os.ReadDir("."); err != nil || len(files) != 1 {
		t.Fatalf("left temporary files: %v %v", files, err)
	}
	if err := target.replace(strings.NewReader("ChatGPT"), dir.Rename); err != nil {
		t.Fatal(err)
	}
	if mode := checkFile(t, path, "ChatGPT").Mode(); mode != 0o740 {
		t.Fatalf("permissions changed on retry: %v", mode)
	}
}

const metadataFixture = "private.md"

func TestFixRejectsMetadataLoss(t *testing.T) {
	for name, add := range map[string]func(*testing.T){
		"inherited": addFixDefaultACL,
		"acl":       addFixACL,
		"attribute": addFixAttribute,
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			const original = "private Chat GPT"
			path := projectFile(t, ".", metadataFixture, original)
			add(t)
			before := checkFile(t, path, original)
			got := captureCLI([]string{"--prose", "--fix", "--file", path}, "")
			if got.status != 1 || got.stdout != "" || !strings.Contains(got.stderr, "--diff") || strings.Contains(got.stderr, "private") {
				t.Fatalf("expected a private refusal with preview guidance, got %+v", got)
			}
			after := checkFile(t, path, original)
			if !os.SameFile(before, after) || before.Mode() != after.Mode() || !before.ModTime().Equal(after.ModTime()) {
				t.Fatal("replaced or touched the original")
			}
			if files, err := os.ReadDir("."); err != nil || len(files) != 1 {
				t.Fatal("left temporary files")
			}
		})
	}
}
