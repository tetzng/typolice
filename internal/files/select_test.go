package files_test

import (
	"os"
	"path"
	"testing"

	"github.com/tetzng/typolice/internal/files"
)

func TestSelectionRejectsReplacementLinks(t *testing.T) {
	for _, name := range []string{"docs/a.md", "docs"} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.Mkdir("docs", 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile("docs/a.md", []byte("Github"), 0o600); err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(".")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = root.Close() }()
			s, err := files.Select(root, []string{"docs/*.md"}, nil, func(string) bool { return false })
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(name, name+".old"); err != nil {
				t.Fatal(err)
			}
			target := path.Base(name) + ".old"
			if err := os.Symlink(target, name); err != nil {
				t.Skip(err)
			}
			if f, err := s.Open("docs/a.md"); err == nil || f != nil {
				t.Fatal("opened replacement symlink")
			}
		})
	}
}
