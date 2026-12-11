package viewmodel

import "testing"

// A unified diff becomes rows that carry the numbers each line had and has.
func TestDiffRows(t *testing.T) {
	rows := DiffRows("--- a/main.go\n+++ b/main.go\n@@ -10,4 +10,5 @@\n package main\n-old\n+new\n+added\n keep\n")
	want := []DiffRow{
		{Kind: DiffHunk, Text: "@@ -10,4 +10,5 @@"},
		{Kind: DiffContext, Old: 10, New: 10, Text: "package main"},
		{Kind: DiffDelete, Old: 11, Text: "old"},
		{Kind: DiffAdd, New: 11, Text: "new"},
		{Kind: DiffAdd, New: 12, Text: "added"},
		{Kind: DiffContext, Old: 12, New: 13, Text: "keep"},
	}
	if len(rows) != len(want) {
		t.Fatalf("%d rows: %+v", len(rows), rows)
	}
	for i, row := range rows {
		if row != want[i] {
			t.Errorf("row %d is %+v, want %+v", i, row, want[i])
		}
	}
	// A header without counts still numbers its lines.
	rows = DiffRows("@@ -1 +1 @@\n-a\n+b\n")
	if len(rows) != 3 || rows[1].Old != 1 || rows[2].New != 1 {
		t.Errorf("rows %+v", rows)
	}
}
