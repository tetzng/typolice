package typolice_test

import (
	"slices"
	"sync"
	"testing"

	"github.com/tetzng/typolice"
)

func TestProse(t *testing.T) {
	text := "\xff「Git　Hub」でChat GPT、Git\xffHub GitHub CHATGPT gcp GCP"
	want := []typolice.Finding{
		{Start: 4, End: 13, Typo: "Git　Hub", Preferred: "GitHub"},
		{Start: 19, End: 27, Typo: "Chat GPT", Preferred: "ChatGPT"},
		{Start: 45, End: 52, Typo: "CHATGPT", Preferred: "ChatGPT"},
		{Start: 57, End: 60, Typo: "GCP", Preferred: "Google Cloud"},
	}
	for _, checker := range []*typolice.Checker{typolice.NewProseChecker(), typolice.NewProseChecker(nil)} {
		if got := checker.Findings(text); !slices.Equal(got, want) {
			t.Errorf("got %+v want %+v", got, want)
		}
	}
}

func TestProseLiteralOverrides(t *testing.T) {
	custom := map[string][]string{"Team": {"Github", "MyService", "GitHub", "GPT", "AWS EC2", "EC2 Auto Scaling", "A B", "猫猫"}}
	checker := typolice.NewProseChecker(custom, map[string][]string{"Local": {"Github", "B C", "Chat GPT Plus"}})
	custom["Team"][1] = "myservice"
	text := "myGithubClient github GitHub myservice xMyService Chat GPT Plus Chat GPT AWS EC2 Auto Scaling A B C 猫猫猫"
	want := []typolice.CheckResult{
		{Typo: "Github", Preferred: "Local"},
		{Typo: "github", Preferred: "GitHub"},
		{Typo: "GitHub", Preferred: "Team"},
		{Typo: "MyService", Preferred: "Team"},
		{Typo: "Chat GPT Plus", Preferred: "Local"},
		{Typo: "Chat GPT", Preferred: "ChatGPT"},
		{Typo: "AWS EC2 Auto Scaling", Preferred: "Amazon EC2 Auto Scaling"},
		{Typo: "A B", Preferred: "Team"},
		{Typo: "猫猫", Preferred: "Team"},
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if got := checker.Check(text); !slices.Equal(got, want) {
				t.Errorf("got %+v want %+v", got, want)
			}
			checkFindings(t, checker, text, want)
		})
	}
	wg.Wait()
	if got := typolice.NewProseChecker().Check("GitHub MyService"); len(got) > 0 {
		t.Errorf("overrides leaked: %+v", got)
	}
}
