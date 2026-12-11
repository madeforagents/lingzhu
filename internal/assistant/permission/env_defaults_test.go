package permission

import "testing"

// Env files ask by default, the example file does not, and saving an approval for the exact path settles it.
func TestEnvDefaultsAsk(t *testing.T) {
	base := Defaults()
	for _, resource := range []string{".env", "pkg/.env", "pkg/.env.local"} {
		if got := Check(base, nil, Request{Action: "read", Resources: []string{resource}}); got != Ask {
			t.Errorf("read %s = %v, want ask", resource, got)
		}
	}
	for _, resource := range []string{".env.example", "pkg/.env.example", "pkg/readme.md"} {
		if got := Check(base, nil, Request{Action: "read", Resources: []string{resource}}); got != Allow {
			t.Errorf("read %s = %v, want allow", resource, got)
		}
	}
	saved := []Rule{{Action: "read", Resource: "pkg/.env", Effect: Allow}}
	if got := Check(base, saved, Request{Action: "read", Resources: []string{"pkg/.env"}}); got != Allow {
		t.Errorf("saved env read = %v, want allow", got)
	}
}
