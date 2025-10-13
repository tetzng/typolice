package typolice

import "testing"

func TestRunReportsDuplicateTypos(t *testing.T) {
	text := "AWS S3 is an object storage service. AWS S3 appears twice."

	results := Run(text)

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	for _, result := range results {
		if result.Typo != "AWS S3" {
			t.Fatalf("expected typo 'AWS S3', got %q", result.Typo)
		}

		if result.Preferred != "Amazon S3" {
			t.Fatalf("expected preferred 'Amazon S3', got %q", result.Preferred)
		}
	}
}

func TestRunMaintainsOccurrenceOrder(t *testing.T) {
	text := "Chat GPT precedes AWS S3 which precedes another Chat GPT."

	results := Run(text)

	expected := []CheckResult{
		{Typo: "Chat GPT", Preferred: "ChatGPT"},
		{Typo: "AWS S3", Preferred: "Amazon S3"},
		{Typo: "Chat GPT", Preferred: "ChatGPT"},
	}

	if len(results) != len(expected) {
		t.Fatalf("expected %d results, got %d", len(expected), len(results))
	}

	for i := range expected {
		if results[i] != expected[i] {
			t.Fatalf("result %d: expected %+v, got %+v", i, expected[i], results[i])
		}
	}
}
