package typolice

import "testing"

func TestPreview(t *testing.T) {
	project := Project{CheckGlyphs: true, FoldWidth: true, Rules: map[RuleID]string{RuleCustom: "high", RuleAmbiguous: "high"}}
	c, err := project.NewChecker(true, map[string][]string{"Acme": {"acm"}})
	if err != nil {
		t.Fatal(err)
	}
	const kept = "an open AI model, GCP, Google Cloud Platform, Ｇithub, Git\u200bHub, acm"
	const suppressed = "<!-- typolice:ignore-next-line spelling -- example -->\r\nChat GPT\r\n"
	for _, tc := range []struct{ input, want string }{
		{"", ""},
		{"\ufeff🍎 Chat GPT、" + kept + "\r\nAWS S3!", "\ufeff🍎 ChatGPT、" + kept + "\r\nAmazon S3!"},
		{"\ufeff" + suppressed + "Chat GPT\n", "\ufeff" + suppressed + "ChatGPT\n"},
		{"\ufeff```\nChat GPT\n```\nChat GPT", "\ufeff```\nChat GPT\n```\nChatGPT"},
		{"Chat GPT Chat GPT\n`Chat GPT` https://example.org/Github\n", "ChatGPT ChatGPT\n`Chat GPT` https://example.org/Github\n"},
	} {
		got, err := c.Preview(tc.input)
		if err != nil || got != tc.want {
			t.Errorf("%q: got %q, %v, want %q", tc.input, got, err, tc.want)
		}
	}
}

func TestPreviewRejectsUnsafeInputs(t *testing.T) {
	c := NewProseChecker()
	for _, text := range []string{"\xff", "\x00", "\r", "\x1b", "<!-- typolice:ignore-next-line spelling -->\n"} {
		if got, err := c.Preview(text + "Chat GPT"); err == nil || got != "" {
			t.Errorf("previewed %q: %q, %v", text, got, err)
		}
	}
	for _, format := range []string{"", "json", "html", "go", "go-strings", "line-comments"} {
		other := NewChecker()
		if format != "" {
			var err error
			other, err = c.WithFormat(format)
			if err != nil {
				t.Fatal(err)
			}
		}
		if got, err := other.Preview("Chat GPT"); err == nil || got != "" {
			t.Errorf("previewed %q: %q, %v", format, got, err)
		}
	}
	chain := NewProseChecker(map[string][]string{"Team": {"ChatGPT app"}})
	if got, err := chain.Preview("Chat GPT app"); err == nil || got != "" {
		t.Errorf("introduced custom suggestion: %q, %v", got, err)
	}
}

func TestConflictingCorrections(t *testing.T) {
	first := Finding{Start: 0, End: 6, Typo: "Github", Preferred: "GitHub"}
	for _, next := range []Finding{
		first,
		{Start: 3, End: 6, Typo: "hub", Preferred: "Hub"},
		{Start: 7, End: 15, Typo: "Chat Gpt", Preferred: "ChatGPT"},
		{Start: 7, End: 15, Typo: "Chat GPT", Preferred: "Chat\nGPT"},
		{Start: 6, End: 15, Typo: "\nChat GPT", Preferred: "ChatGPT"},
		{Start: 7, End: 16, Typo: "Chat GPT!", Preferred: "ChatGPT"},
	} {
		ds := []Diagnostic{{Finding: first, SafeToFix: true}, {Finding: next, SafeToFix: true}}
		if got, _, err := applyCorrections("Github\nChat GPT", ds, nil); err == nil || got != "" {
			t.Errorf("accepted %+v: %q, %v", next, got, err)
		}
	}
}
