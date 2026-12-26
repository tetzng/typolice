package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type cliResult struct {
	stdout, stderr string
	status         int
}

func captureCLI(args []string, stdin string) cliResult {
	var out, stderr strings.Builder
	status := run(args, strings.NewReader(stdin), &out, &stderr)
	return cliResult{stdout: out.String(), stderr: stderr.String(), status: status}
}

func executeCLI(t *testing.T, args []string, stdin string) (string, int) {
	t.Helper()
	got := captureCLI(args, stdin)
	if got.stderr != "" {
		t.Logf("stderr: %q", got.stderr)
	}
	return got.stdout, got.status
}

func TestRunFailsWhenStdoutIsClosed(t *testing.T) {
	reader, writer := io.Pipe()
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	exitCode := run([]string{"AWS S3"}, strings.NewReader(""), writer, &stderr)
	if exitCode != 1 {
		t.Fatalf("expected exit code 1, got %d", exitCode)
	}
	if !strings.Contains(stderr.String(), "error writing output") {
		t.Fatalf("expected a write error, got %q", stderr.String())
	}
}

func TestRunTextFlagReportsTypo(t *testing.T) {
	output, exitCode := executeCLI(t, []string{"--text", "AWS S3 buckets are common."}, "")

	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d", exitCode)
	}

	if !strings.Contains(output, "Typo: AWS S3, Preferred: Amazon S3") {
		t.Fatalf("expected CLI to report typo, got output %q", output)
	}

	if !strings.Contains(output, "Total typos found:  1") {
		t.Fatalf("expected total tally in output, got %q", output)
	}
}

func TestRunFileFlagProcessesContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	content := "Gitlab pairs with Chat GPT in this doc."
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}

	output, exitCode := executeCLI(t, []string{"--file", path}, "")

	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d", exitCode)
	}

	if !strings.Contains(output, "Typo: Gitlab, Preferred: GitLab") {
		t.Fatalf("expected GitLab correction, got %q", output)
	}

	if !strings.Contains(output, "Typo: Chat GPT, Preferred: ChatGPT") {
		t.Fatalf("expected ChatGPT correction, got %q", output)
	}

	if !strings.Contains(output, "Total typos found:  2") {
		t.Fatalf("expected total of 2 typos, got %q", output)
	}
}

func TestRunReadsFromStdin(t *testing.T) {
	output, exitCode := executeCLI(t, []string{"--stdin"}, "Chat GPT via stdin.")

	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d", exitCode)
	}

	if !strings.Contains(output, "Typo: Chat GPT, Preferred: ChatGPT") {
		t.Fatalf("expected ChatGPT correction from stdin, got %q", output)
	}
}

func TestRunMultipleInputsDisplayHeaders(t *testing.T) {
	output, exitCode := executeCLI(t, []string{"--text", "AWS S3 showcase", "Chat GPT snippet"}, "")

	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d", exitCode)
	}

	if !strings.Contains(output, "== text[1] ==") {
		t.Fatalf("expected header for text input, got %q", output)
	}

	if !strings.Contains(output, "== arg[1] ==") {
		t.Fatalf("expected header for positional input, got %q", output)
	}

	if strings.Count(output, "Total typos found:  1") < 2 {
		t.Fatalf("expected totals for each input, got %q", output)
	}
}

func TestRunAppliesDictionaryOverlay(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "overlay.json")
	content := `{"My Service": ["MyService"]}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write overlay file: %v", err)
	}

	output, exitCode := executeCLI(t, []string{"--dictionary", path, "--text", "MyService launches today."}, "")

	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d", exitCode)
	}

	if !strings.Contains(output, "Typo: MyService, Preferred: My Service") {
		t.Fatalf("expected overlay correction, got %q", output)
	}
}

func TestRunRejectsDuplicateDictionaryKeysBeforeScanning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.json")
	data := `{"private":["first"],"priv\u0061te":["second"]}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"--dict", path, "AWS S3"}, strings.NewReader(""), &stdout, &stderr)
	want := "error loading dictionary " + path + ": entry 2: duplicate preferred form\n"
	if code != 1 || stdout.Len() != 0 || stderr.String() != want {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
}

func TestRunLastDictionaryWinsPerAlias(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.json")
	last := filepath.Join(dir, "last.json")
	if err := os.WriteFile(first, []byte(`{"Team":["AWS S3","aws-3"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(last, []byte(`{"Local":["AWS S3"]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	output, code := executeCLI(t, []string{"--dictionary", first, "--dict", last, "AWS S3, aws-3"}, "")
	want := "Typo: AWS S3, Preferred: Local\nTypo: aws-3, Preferred: Team\nTotal typos found:  2\n"
	if code != 0 || output != want {
		t.Fatalf("exit %d, stdout %q", code, output)
	}
}

func TestRunRejectsOversizedDictionariesBeforeScanning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.json")
	const data = `{"private":["alias"]}`
	padded := data + strings.Repeat(" ", (128<<10)+1-len(data))
	if err := os.WriteFile(path, []byte(padded), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"--dictionary", path, "--dict", path, "AWS S3"}, strings.NewReader(""), &stdout, &stderr)
	want := "error loading dictionary " + path + ": byte 131072: combined dictionary size exceeds 262144 bytes\n"
	if code != 1 || stdout.Len() != 0 || stderr.String() != want {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
}

func TestRunRejectsChainsAndCyclesBeforeReadingInputs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files []string
		want  string
	}{
		{
			"chain in one file",
			[]string{`{"secretC":["secretB"],"secretB":["other","secretA"]}`},
			"dictionary chain: dictionary 1, sorted key 1, alias 1 -> dictionary 1, sorted key 2, alias 1",
		},
		{
			"cycle after override",
			[]string{`{"secretB":["secretA"],"secretC":["secretB"]}`, `{"secretA":["other","secretB"]}`},
			"dictionary cycle: dictionary 1, sorted key 1, alias 1 -> dictionary 2, sorted key 1, alias 2 -> dictionary 1, sorted key 1, alias 1",
		},
		{
			"cycle takes priority over chain",
			[]string{`{"A":["D"],"B":["A"],"X":["Y"],"Y":["X"]}`},
			"dictionary cycle: dictionary 1, sorted key 3, alias 1 -> dictionary 1, sorted key 4, alias 1 -> dictionary 1, sorted key 3, alias 1",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var args []string
			for _, data := range tc.files {
				path := filepath.Join(t.TempDir(), "overlay.json")
				if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
				args = append(args, "--dict", path)
			}
			args = append(args, "--file", filepath.Join(t.TempDir(), "missing"))
			var stdout, stderr bytes.Buffer
			code := run(args, strings.NewReader(""), &stdout, &stderr)
			if code != 1 || stdout.Len() != 0 || stderr.String() != tc.want+"\n" {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
			}
		})
	}
}
