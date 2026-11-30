package permission

import "testing"

// Everything is allowed by default except writing outside the workspace,
// as opencode allows every action and only external access is configurable.
func TestDefaults(t *testing.T) {
	tests := []struct {
		action, resource string
		want             Effect
	}{
		{"read", "main.go", Allow},
		{"read", "C:/Users/me/.ssh/id_rsa", Allow},
		{"read", "config/.env", Allow},
		{"glob", "**/*.go", Allow},
		{"grep", "func main", Allow},
		{"edit", "main.go", Allow},
		{"shell", "go test ./...", Allow},
		{"webfetch", "https://example.com/docs", Allow},
		{"external_directory", "C:/elsewhere/file", Ask},
	}
	for _, test := range tests {
		if got := Check(Defaults(), nil, Request{Action: test.action, Resources: []string{test.resource}}); got != test.want {
			t.Errorf("%s %s = %s, want %s", test.action, test.resource, got, test.want)
		}
	}
}

// A saved approval settles only an ask, and an explicit deny wins over it.
func TestSavedApproval(t *testing.T) {
	saved := []Rule{{Action: "external_directory", Resource: "/away/*", Effect: Allow}}
	req := Request{Action: "external_directory", Resources: []string{"/away/file"}}
	if got := Check(Defaults(), saved, req); got != Allow {
		t.Errorf("saved approval = %s", got)
	}
	other := Request{Action: "external_directory", Resources: []string{"/elsewhere/file"}}
	if got := Check(Defaults(), saved, other); got != Ask {
		t.Errorf("unapproved path = %s", got)
	}
	denied := []Rule{{Action: "external_directory", Resource: "/away/*", Effect: Deny}}
	if got := Check(append(Defaults(), denied...), saved, req); got != Deny {
		t.Errorf("deny after a saved allow = %s", got)
	}
}

func TestWildcards(t *testing.T) {
	if !match("*.md", "docs/readme.md") || match("*.go", "main.ts") {
		t.Error("wildcard match is wrong")
	}
	// A rule's star matches a value that starts with one, as a glob
	// pattern does.
	if !match("*", "**/*.go") {
		t.Error("star did not match a value starting with a star")
	}
	if !match("ses_?", "ses_a") || match("ses_?", "ses_ab") {
		t.Error("single-character wildcard is wrong")
	}
}

func TestSavedRules(t *testing.T) {
	rules := Saved(Request{Action: "shell", Resources: []string{"echo hi"}})
	if len(rules) != 1 || rules[0].Action != "shell" || rules[0].Resource != "echo hi" || rules[0].Effect != Allow {
		t.Errorf("rules %+v", rules)
	}
	file := Request{Action: "external_directory", Resources: []string{"/away/a"}, Save: []string{"/away/a"}}
	rules = Saved(file)
	if got := Check(Defaults(), rules, file); got != Allow {
		t.Errorf("saved path approval = %s", got)
	}
	other := Request{Action: "external_directory", Resources: []string{"/away/b"}, Save: []string{"/away/b"}}
	if got := Check(Defaults(), rules, other); got != Ask {
		t.Errorf("approval leaked to another path: %s", got)
	}
}
