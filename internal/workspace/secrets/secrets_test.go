package secrets

import (
	"strings"
	"testing"

	"lingzhu/internal/storage/store"
)

type fakeVault struct {
	values map[string]string
}

func (v *fakeVault) Load(scope, project, name string) (string, error) {
	return v.values[scope+"\x00"+project+"\x00"+name], nil
}

func (v *fakeVault) Save(scope, project, name, value string) error {
	if v.values == nil {
		v.values = map[string]string{}
	}
	v.values[scope+"\x00"+project+"\x00"+name] = value
	return nil
}

func (v *fakeVault) Delete(scope, project, name string) error {
	delete(v.values, scope+"\x00"+project+"\x00"+name)
	return nil
}

// Saving, resolving, rotating and deleting a secret updates prompts, values and redaction.
func TestManagerLifecycle(t *testing.T) {
	vault := &fakeVault{values: map[string]string{}}
	var persisted []store.EnvSecret
	manager := New(vault, func(list []store.EnvSecret) error {
		persisted = list
		return nil
	})
	workspace := t.TempDir()
	project := ProjectKey(workspace)
	if err := manager.Save("global", "", "TOKEN", "global_value_123"); err != nil {
		t.Fatal(err)
	}
	if err := manager.Save("project", project, "API_KEY", "project_value_123"); err != nil {
		t.Fatal(err)
	}
	if len(persisted) != 2 {
		t.Fatalf("persisted %+v", persisted)
	}
	if got := manager.Prompt(workspace); got != "- API_KEY (project)\n- TOKEN (global)" {
		t.Errorf("prompt %q", got)
	}
	if values := manager.Values(workspace); values["API_KEY"] != "project_value_123" || values["TOKEN"] != "global_value_123" {
		t.Errorf("values %+v", values)
	}
	if got := manager.Redact(workspace, "a project_value_123 b global_value_123"); strings.Contains(got, "project_value_123") || !strings.Contains(got, "[REDACTED:API_KEY]") {
		t.Errorf("redacted %q", got)
	}
	if err := manager.Save("project", project, "API_KEY", "rotated_value_456"); err != nil {
		t.Fatal(err)
	}
	if got := manager.Redact(workspace, "old project_value_123 new rotated_value_456"); strings.Contains(got, "project_value_123") || strings.Contains(got, "rotated_value_456") {
		t.Errorf("rotated redaction %q", got)
	}
	if meta, value, ok := manager.Find(project, "API_KEY"); !ok || meta.Scope != "project" || value != "rotated_value_456" {
		t.Errorf("find %+v %q %v", meta, value, ok)
	}
	if err := manager.Delete("project", project, "API_KEY"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := manager.Find(project, "API_KEY"); ok {
		t.Error("deleted secret still found")
	}
	if got := manager.Redact(workspace, "rotated_value_456"); strings.Contains(got, "rotated_value_456") {
		t.Errorf("deleted value not redacted: %q", got)
	}
}
