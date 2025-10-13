package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

func captureOutput(run func()) string {
	r, w, err := os.Pipe()
	if err != nil {
		panic(err)
	}
	defer r.Close()

	originalStdout := os.Stdout
	os.Stdout = w
	run()
	w.Close()
	os.Stdout = originalStdout

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		panic(err)
	}

	return buf.String()
}

func TestMainReportsTypo(t *testing.T) {
	originalArgs := os.Args
	defer func() { os.Args = originalArgs }()

	os.Args = []string{"typolice", "AWS S3 buckets are common."}

	output := captureOutput(func() {
		main()
	})

	if !strings.Contains(output, "Typo: AWS S3, Preferred: Amazon S3") {
		t.Fatalf("expected CLI to report typo, got output %q", output)
	}

	if !strings.Contains(output, "Total typos found:  1") {
		t.Fatalf("expected total tally in output, got %q", output)
	}
}

func TestMainNoTypos(t *testing.T) {
	originalArgs := os.Args
	defer func() { os.Args = originalArgs }()

	os.Args = []string{"typolice", "All terms are correct here."}

	output := captureOutput(func() {
		main()
	})

	if strings.TrimSpace(output) != "No typos found." {
		t.Fatalf("expected no-typo message, got %q", output)
	}
}
