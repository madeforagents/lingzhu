package permission

import "testing"

// Workspace reads and edits are allowed; shell commands and .env files ask.
func TestDefaults(t *testing.T) {
	tests := []struct {
		action, resource string
		want             Effect
	}{
		{"read", "main.go", Allow},
		{"grep", "func main", Allow},
		{"edit", "main.go", Allow},
		{"shell", "go test ./...", Ask},
		{"read", ".env", Ask},
		{"read", "config/.env", Ask},
		{"read", "config/.env.local", Ask},
		{"read", "config/.env.example", Allow},
		{"external_directory", "/tmp/file", Ask},
	}
	for _, test := range tests {
		if got := Check(Defaults(), nil, Request{Action: test.action, Resources: []string{test.resource}}); got != test.want {
			t.Errorf("%s %s = %s, want %s", test.action, test.resource, got, test.want)
		}
	}
}

// The last matching rule wins, and a saved approval settles only an ask.
func TestSavedApproval(t *testing.T) {
	saved := []Rule{{Action: "shell", Resource: "go test*", Effect: Allow}}
	req := Request{Action: "shell", Resources: []string{"go test ./..."}}
	if got := Check(Defaults(), saved, req); got != Allow {
		t.Errorf("saved approval = %s", got)
	}
	if got := Check(Defaults(), saved, Request{Action: "shell", Resources: []string{"rm -rf build"}}); got != Ask {
		t.Errorf("other command = %s", got)
	}
	denied := []Rule{{Action: "shell", Resource: "rm*", Effect: Deny}}
	if got := Check(Defaults(), denied, req); got != Ask {
		t.Errorf("saved rules changed an ask: %s", got)
	}
	if got := Check(append(Defaults(), denied...), saved, Request{Action: "shell", Resources: []string{"rm x"}}); got != Deny {
		t.Errorf("explicit deny after a saved allow = %s", got)
	}
}

func TestWildcards(t *testing.T) {
	if !match("*.env", "config/.env") || match("*.go", "main.ts") {
		t.Error("wildcard match is wrong")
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
	file := Request{Action: "read", Resources: []string{"pkg/.env"}, Save: []string{"C:/a/pkg/.env"}}
	rules = Saved(file)
	if got := Check(Defaults(), rules, file); got != Allow {
		t.Errorf("saved file approval = %s", got)
	}
	other := Request{Action: "read", Resources: []string{"pkg/.env"}, Save: []string{"C:/b/pkg/.env"}}
	if got := Check(Defaults(), rules, other); got != Ask {
		t.Errorf("approval leaked to another workspace: %s", got)
	}
}
