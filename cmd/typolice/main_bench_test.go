package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkCLI(b *testing.B) {
	dir := b.TempDir()
	binary := filepath.Join(dir, "typolice.exe")
	build := exec.Command("go", "build", "-o", binary, ".") // #nosec G204 -- Only the benchmark output directory varies.
	if out, err := build.CombinedOutput(); err != nil {
		b.Fatalf("building typolice: %v\n%s", err, out)
	}

	overlay := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlay, []byte(`{"My Service":["MyService"]}`), 0o600); err != nil {
		b.Fatal(err)
	}
	var paths []string
	body := strings.Repeat("変更内容と動作を確認します。The example uses GitHub.\n", 32)
	for i, line := range []string{
		"Chat GPT と AWS S3 を試す。", "No change here.", "Gitlab と MyService。",
		"AWS EC2 Auto Scaling; Github", "Chat GPT, Chat GPT.", "MyService launches.",
		"Amazon S3, GitHub, Amazon EC2.", "日本語の段落。", "AWS QuickSight", "VSCode, Open AI.",
	} {
		path := filepath.Join(dir, fmt.Sprintf("page-%d.md", i))
		content := fmt.Sprintf("# Page %d\n\n%s%s\n", i, body, line)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			b.Fatal(err)
		}
		paths = append(paths, path)
	}

	for _, tc := range []struct{ files, hits, overlayHits int }{{1, 2, 0}, {10, 14, 2}} {
		b.Run(fmt.Sprintf("Files%d", tc.files), func(b *testing.B) {
			args := []string{"--dictionary", overlay}
			for _, path := range paths[:tc.files] {
				args = append(args, "--file", path)
			}
			runCLI := func() []byte {
				cmd := exec.Command(binary, args...) // #nosec G204 -- The benchmark creates the binary and all input files.
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				out, err := cmd.Output()
				if err != nil || stderr.Len() != 0 {
					b.Fatalf("running typolice: %v\n%s", err, &stderr)
				}
				return out
			}

			want := runCLI()
			summaries := bytes.Count(want, []byte("Total typos found:")) + bytes.Count(want, []byte("No typos found."))
			if summaries != tc.files || bytes.Count(want, []byte("Typo: ")) != tc.hits ||
				bytes.Count(want, []byte("Preferred: My Service\n")) != tc.overlayHits ||
				!bytes.Contains(want, []byte("Preferred: ChatGPT\n")) ||
				!bytes.Contains(want, []byte("Preferred: Amazon S3\n")) {
				b.Fatalf("unexpected output for %d files: %s", tc.files, want)
			}
			for b.Loop() {
				if got := runCLI(); !bytes.Equal(got, want) {
					b.Fatalf("output changed: %s", got)
				}
			}
		})
	}
}
