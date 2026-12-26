package main

import (
	"strings"
	"testing"
)

func TestLocations(t *testing.T) {
	const text = "Header\r\n🍎 Chat　GPT\t日Chat\u00a0GPT Chat  GPT\nVSCode"
	path := projectFile(t, t.TempDir(), "draft.md", text)
	want := path + ":2:3: [high spelling] \"Chat⟨U+3000⟩GPT\" -> \"ChatGPT\" (extra space)\n" +
		path + ":2:13: [high spelling] \"Chat⟨NBSP⟩GPT\" -> \"ChatGPT\" (extra space)\n" +
		path + ":2:22: [high spelling] \"Chat⟨space⟩⟨space⟩GPT\" -> \"ChatGPT\" (extra space)\n" +
		path + ":3:1: [high spelling] \"VSCode\" -> \"VS⟨space⟩Code\" (missing space)\nTotal suggestions: 4\n"
	for _, args := range [][]string{{"--file", path}, {"--stdin-filename", path, "--explain"}} {
		got, code := executeCLI(t, append([]string{"--prose", "--locations"}, args...), text)
		if code != 0 || got != want {
			t.Errorf("%q: exit %d, got %q, want %q", args, code, got, want)
		}
	}
}

func TestLocationOverlaps(t *testing.T) {
	dict := projectFile(t, t.TempDir(), "local.json", `{"Local":["Z","Z\tY","Y\r\nX","X"]}`)
	text := "日\xffZ\tY\r\nX"
	want := "arg[1]:1:3: [review custom] \"Z\" -> \"Local\" (custom dictionary entry)\n" +
		"arg[1]:1:3: [review custom] \"Z⟨tab⟩Y\" -> \"Local\" (custom dictionary entry)\n" +
		"arg[1]:1:5: [review custom] \"Y⟨CR⟩⟨LF⟩X\" -> \"Local\" (custom dictionary entry)\n" +
		"arg[1]:2:1: [review custom] \"X\" -> \"Local\" (custom dictionary entry)\nTotal suggestions: 4\n"
	if got, code := executeCLI(t, []string{"--locations", "--dict", dict, text}, ""); code != 0 || got != want {
		t.Fatalf("exit %d, got %q, want %q", code, got, want)
	}
}

func TestLocationAcrossWindows(t *testing.T) {
	text := strings.Repeat(".", (32<<10)-1) + "🍎Github\r\n" + strings.Repeat("日", 33000) + "Github"
	got, code := executeCLI(t, []string{"--locations", "--stdin"}, text)
	if code != 0 || !strings.HasPrefix(got, "stdin:1:32769: ") || !strings.Contains(got, "\nstdin:2:33001: ") {
		t.Errorf("exit %d, got %q", code, got)
	}
}

func TestRedactHidesLocations(t *testing.T) {
	got, code := executeCLI(t, []string{"--locations", "--redact", "--stdin-filename", "private.md"}, "Github")
	if code != 0 || got != "[high spelling] byte 1\nTotal suggestions: 1\n" {
		t.Fatalf("exit %d, got %q", code, got)
	}
}

func TestLocationPathEncoding(t *testing.T) {
	for path, label := range map[string]string{
		"文\uFFFD.md":     "文\uFFFD.md",
		"priv\x9b31m.md": `"priv\x9b31m.md"`,
		"two\nlines":     `"two\nlines"`,
	} {
		got, code := executeCLI(t, []string{"--locations", "--stdin-filename", path}, "Github")
		if code != 0 || !strings.HasPrefix(got, label+":1:1: ") {
			t.Errorf("path %q: exit %d, got %q", path, code, got)
		}
	}
}
