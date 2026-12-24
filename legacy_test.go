package typolice_test

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice"
)

func TestRunLegacyDictionaries(t *testing.T) {
	preferred := make(map[string][]string)
	for _, path := range []string{"aws_service_names.json", "format_variants.json"} {
		data, err := fs.ReadFile(os.DirFS("data"), path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &preferred); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}

	byVariant := make(map[string]string)
	for name, variants := range preferred {
		for _, variant := range variants {
			byVariant[variant] = name
		}
	}
	if len(preferred) != 268 || len(byVariant) != 1123 {
		t.Fatalf("got %d preferred names and %d variants, want 268 and 1123", len(preferred), len(byVariant))
	}

	names := slices.Sorted(maps.Keys(preferred))
	if got := typolice.Run(strings.Join(names, "\n")); len(got) != 0 {
		t.Fatalf("unexpected correction for a preferred name: %+v", got[0])
	}

	variants := slices.Sorted(maps.Keys(byVariant))
	text := strings.Join(variants, "\n")
	got := typolice.Run(text)
	if len(got) != 1190 {
		t.Fatalf("got %d findings, want 1123 full matches and 67 additional prefix matches", len(got))
	}

	var want []typolice.CheckResult
	for _, variant := range variants {
		for end := range variant {
			if name, ok := byVariant[variant[:end]]; ok {
				want = append(want, typolice.CheckResult{Typo: variant[:end], Preferred: name})
			}
		}
		want = append(want, typolice.CheckResult{Typo: variant, Preferred: byVariant[variant]})
	}
	if len(got) != len(want) {
		t.Fatalf("got %d findings, dictionary accounts for %d", len(got), len(want))
	}
	checkFindings(t, &typolice.Checker{}, text, want)
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("finding %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestRunLegacyContexts(t *testing.T) {
	github := typolice.CheckResult{Typo: "Github", Preferred: "GitHub"}
	chatGPT := typolice.CheckResult{Typo: "Chat GPT", Preferred: "ChatGPT"}
	cases := []struct {
		text string
		want []typolice.CheckResult
	}{
		{"🍎 GithubでChat GPT、Github", []typolice.CheckResult{github, chatGPT, github}},
		{"github.com", nil},
		{"aws s3 cp", nil},
		{"an open AI model", nil},
		{"myGithubClient", []typolice.CheckResult{github}},
		{"Amazon query", []typolice.CheckResult{{Typo: "Amazon q", Preferred: "Amazon Q"}}},
		{"CHATGPT", nil},
		{"Chat\u3000GPT", nil},
	}
	for _, tc := range cases {
		if got := typolice.Run(tc.text); !slices.Equal(got, tc.want) {
			t.Errorf("Run(%q) = %+v, want %+v", tc.text, got, tc.want)
		}
	}
}
