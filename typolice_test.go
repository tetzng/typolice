package typolice

import "testing"

func TestRunCoversPrimaryMappings(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []CheckResult
	}{
		{
			name: "no typos",
			text: "This string is perfectly formatted.",
			want: nil,
		},
		{
			name: "common casing typo",
			text: "Chat GPT models assist users.",
			want: []CheckResult{
				{Typo: "Chat GPT", Preferred: "ChatGPT"},
			},
		},
		{
			name: "aws service alias",
			text: "AWS S3 buckets store data at scale.",
			want: []CheckResult{
				{Typo: "AWS S3", Preferred: "Amazon S3"},
			},
		},
		{
			name: "multiple typos preserve order",
			text: "Chat GPT follows AWS S3 and Gitlab in this text.",
			want: []CheckResult{
				{Typo: "Chat GPT", Preferred: "ChatGPT"},
				{Typo: "AWS S3", Preferred: "Amazon S3"},
				{Typo: "Gitlab", Preferred: "GitLab"},
			},
		},
		{
			name: "duplicate typos are reported",
			text: "AWS S3 appears twice: AWS S3 again.",
			want: []CheckResult{
				{Typo: "AWS S3", Preferred: "Amazon S3"},
				{Typo: "AWS S3", Preferred: "Amazon S3"},
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got := Run(tc.text)

			if len(got) != len(tc.want) {
				t.Fatalf("expected %d results, got %d (results: %+v)", len(tc.want), len(got), got)
			}

			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("result %d: expected %+v, got %+v", i, tc.want[i], got[i])
				}
			}
		})
	}
}

func TestRunWithOverlaysAddsCustomDictionary(t *testing.T) {
	overlay := map[string][]string{
		"My Service": {"MyService"},
	}

	results := RunWithOverlays("MyService ships tomorrow.", overlay)

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	if results[0] != (CheckResult{Typo: "MyService", Preferred: "My Service"}) {
		t.Fatalf("unexpected result: %+v", results[0])
	}
}

func TestRunWithOverlaysOverridesExistingMapping(t *testing.T) {
	overlay := map[string][]string{
		"Awesome Storage": {"AWS S3"},
	}

	results := RunWithOverlays("AWS S3 is now rebranded.", overlay)

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	if results[0].Preferred != "Awesome Storage" {
		t.Fatalf("expected override to map to Awesome Storage, got %q", results[0].Preferred)
	}
}
