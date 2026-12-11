package app

import (
	"testing"

	"lingzhu/internal/assistant/permission"
)

// Saved approvals can be forgotten from preferences.
func TestDeleteSavedRule(t *testing.T) {
	a := newTestApp(t)
	a.rememberRules([]permission.Rule{
		{Action: "shell", Resource: "git status *", Effect: permission.Allow},
		{Action: "read", Resource: "pkg/.env", Effect: permission.Allow},
	})
	if len(a.savedRulesSnapshot()) != 2 {
		t.Fatalf("rules %+v", a.savedRulesSnapshot())
	}
	a.deleteSavedRule("shell", "git status *")
	rules := a.savedRulesSnapshot()
	if len(rules) != 1 || rules[0].Action != "read" {
		t.Errorf("after delete %+v", rules)
	}
}
