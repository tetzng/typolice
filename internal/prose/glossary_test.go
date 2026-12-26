package prose

import "testing"

func TestGlossaryMetadata(t *testing.T) {
	const source = "https://www.postgresql.org/docs/current/history.html"
	const checked = "2026-12-26"
	for _, entry := range []glossaryEntry{
		{"", source, checked, "1997-01-01", ""},
		{"Bad\tName", source, checked, "1997-01-01", ""},
		{"PostgreSQL", "https://", checked, "1997-01-01", ""},
		{"PostgreSQL", source, "2025-02-29", "1997-01-01", ""},
		{"PostgreSQL", source, checked, "1997-01-32", ""},
		{"PostgreSQL", source, checked, "1997-01-01", "1999"},
		{"PostgreSQL", source, checked, "1997-01-01", "1997-01-01"},
		{"PostgreSQL", source, checked, "1997-01-01", "1996-01-01"},
	} {
		if entry.valid() {
			t.Errorf("accepted %+v", entry)
		}
	}
}

func TestGlossaryCollision(t *testing.T) {
	active, err := DeveloperNames("1997-01-01")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(Names{General: append(active, "Postgre SQL")}); err == nil {
		t.Fatal("accepted ambiguous PostgreSQL spelling")
	}
}
