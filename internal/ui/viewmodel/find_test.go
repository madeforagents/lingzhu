package viewmodel

import "testing"

// FindMatches finds every occurrence in user and assistant prose, ignoring case and skipping tools.
func TestFindMatches(t *testing.T) {
	rows := []Row{
		{Kind: RowMessage, Message: &Message{Role: RoleUser, Text: "Fix the Bug and the bug"}},
		{Kind: RowActivity, Parts: []PartRef{{Part: &Part{Type: PartTool, Output: "bug"}}}},
		{Kind: RowText, Parts: []PartRef{{Part: &Part{Type: PartText, Text: "The BUG is fixed"}}}},
		{Kind: RowMessage, Message: &Message{Role: RoleNotice, Text: "bug notice"}},
	}
	got := FindMatches(rows, "bug")
	want := []FindMatch{{Row: 0, Occurrence: 0}, {Row: 0, Occurrence: 1}, {Row: 2, Occurrence: 0}}
	if len(got) != len(want) {
		t.Fatalf("matches %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("match %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if got := FindMatches(rows, "  "); len(got) != 0 {
		t.Errorf("blank query matches %+v", got)
	}
}
