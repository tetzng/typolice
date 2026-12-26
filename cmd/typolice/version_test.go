package main

import "testing"

func TestVersionChecksCLI(t *testing.T) {
	args := []string{"--prose", "--check", "protocol", "--check", "release-version", "--explain", "--fail-on", "high", "HTTP 2\nRelease: v 1.2.3"}
	want := "[review protocol] \"HTTP 2\" -> \"HTTP/2\" (protocol notation)\n" +
		"[review release-version] \"v 1.2.3\" -> \"v1.2.3\" (release version notation)\n" +
		"Total suggestions: 2\n"
	if got, code := executeCLI(t, args, ""); code != 0 || got != want {
		t.Fatalf("exit %d, got %q", code, got)
	}
}
