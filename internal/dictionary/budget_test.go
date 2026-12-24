package dictionary

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestBudgetAcrossFiles(t *testing.T) {
	const overlay = `{"private":["\u6771"]}`
	for _, tc := range []struct {
		name string
		used Budget
		want string
	}{
		{"raw bytes", Budget{fileBytes: maxFileBytes - 2*len(overlay)}, "byte 1: combined dictionary size exceeds 262144 bytes"},
		{"aliases", Budget{aliases: maxAliases - 2}, "entry 1, alias 1: combined alias count exceeds 2048"},
		{"decoded bytes", Budget{aliasBytes: maxAliasBytes - 6}, "entry 1, alias 1: combined alias size exceeds 24576 bytes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			budget := tc.used
			for range 2 {
				dict, err := budget.Read(strings.NewReader(overlay))
				if err != nil || len(dict["private"]) != 1 || dict["private"][0] != "東" {
					t.Fatalf("expected both files to fit, got %v, %v", dict, err)
				}
			}

			got, err := budget.Read(strings.NewReader(overlay))
			if got != nil || err == nil || err.Error() != tc.want {
				t.Fatalf("got %v, %v, want only %q", got, err, tc.want)
			}
		})
	}
}

func TestBudgetAliasLength(t *testing.T) {
	var budget Budget
	alias := strings.Repeat("東", 42) + "ab"
	if _, err := budget.Read(strings.NewReader(`{"private":["` + alias + `"]}`)); err != nil {
		t.Fatal(err)
	}
	got, err := budget.Read(strings.NewReader(`{"private":["x","` + alias + `c"]}`))
	if got != nil || err == nil || err.Error() != "entry 1, alias 2: alias exceeds 128 bytes" {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestBudgetStopsAtFirstExcessByte(t *testing.T) {
	budget := Budget{fileBytes: maxFileBytes - 2}
	r := strings.NewReader("{} private")
	got, err := budget.Read(r)
	if got != nil || err == nil || err.Error() != "byte 3: combined dictionary size exceeds 262144 bytes" || r.Len() != len("private") {
		t.Fatalf("got %v, %v with %d bytes unread", got, err, r.Len())
	}
}

func TestBudgetReadErrors(t *testing.T) {
	var budget Budget
	if _, err := budget.Read(iotest.ErrReader(io.ErrUnexpectedEOF)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected read error, got %v", err)
	}
	got, err := budget.Read(strings.NewReader("{\"private\":[\"\xff\"]}"))
	if got != nil || err == nil || err.Error() != "byte 14: invalid UTF-8" {
		t.Fatalf("got %v, %v", got, err)
	}
}
