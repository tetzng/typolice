package prose_test

import (
	"testing"

	"github.com/tetzng/typolice/internal/prose"
)

func TestNearSpellingTies(t *testing.T) {
	m, err := prose.New(prose.Names{General: []string{"GitHub", "GitHut", "GitHug", "GitHubb"}})
	if err != nil {
		t.Fatal(err)
	}
	names := m.NearSpellings()
	if names["GitHu"] != "" || names["GitHubb"] != "" || names["GitHub"] != "" || names["GtiHub"] != "GitHub" {
		t.Fatalf("expected only unique corrections of unknown words: %v", names)
	}
}

func TestNearSpellingAtWordBoundary(t *testing.T) {
	m, err := prose.New(prose.Names{General: []string{"GitHub", "GithHub", "JavaScript", "JavasScriptt", "ExampleAPI"}})
	if err != nil {
		t.Fatal(err)
	}
	names := m.NearSpellings()
	if names["GithHub"] != "" || names["JavasScript"] != "" || names["ExampleApPI"] != "" || names["ExampleaAPI"] != "ExampleAPI" {
		t.Fatal("expected unique names only at lowercase to uppercase boundaries")
	}
}
