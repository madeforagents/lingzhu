package tool

import "testing"

// Every tool the app ships reads as the kind of work it does, and names the
// input a row shows.
func TestDescribe(t *testing.T) {
	cases := []struct {
		name  string
		kind  Kind
		first string
		path  bool
	}{
		{"read", KindRead, "path", true},
		{"edit", KindEdit, "path", true},
		{"write", KindEdit, "path", true},
		{"glob", KindSearch, "pattern", false},
		{"grep", KindSearch, "pattern", false},
		{"shell", KindShell, "command", false},
	}
	for _, c := range cases {
		d := Describe(c.name)
		if d.Kind != c.kind {
			t.Errorf("%s kind %v, want %v", c.name, d.Kind, c.kind)
		}
		if len(d.Summary) == 0 || d.Summary[0] != c.first {
			t.Errorf("%s summary %q", c.name, d.Summary)
		}
		if d.Path != c.path {
			t.Errorf("%s path %v, want %v", c.name, d.Path, c.path)
		}
	}
}

// A tool the app does not ship still names something to show.
func TestDescribeUnknown(t *testing.T) {
	d := Describe("mcp_thing")
	if d.Kind != KindOther {
		t.Errorf("kind %v", d.Kind)
	}
	if len(d.Summary) == 0 {
		t.Error("no summary keys for an unknown tool")
	}
}
