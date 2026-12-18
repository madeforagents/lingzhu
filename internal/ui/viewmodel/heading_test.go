package viewmodel

import "testing"

// The latest completed heading among Markdown, bold and HTML lines names the thought.
func TestReasoningHeading(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"atx", "work\n## Reading the config\nbody", "Reading the config"},
		{"strong", "final\n**Check the tests**\nmore", "Check the tests"},
		{"setext", "Planning\n========\nbody", "Planning"},
		{"html", "notes\n<h2>Read <b>the</b> file</h2>", "Read the file"},
		{"latest wins", "# One\nbody\n## Two", "Two"},
		{"cleans marks", "## `foo` and [bar](https://x) *baz*", "foo and bar baz"},
		{"ignores partial bold", "## Kept\n**streaming", "Kept"},
		{"none", "just prose\nwithout headings", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := reasoningHeading(tc.src); got != tc.want {
				t.Errorf("heading %q, want %q", got, tc.want)
			}
		})
	}
}
