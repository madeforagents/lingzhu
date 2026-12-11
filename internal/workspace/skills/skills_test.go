package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Project skills win over global ones, manual-only skills still load, and bodies come back without frontmatter.
func TestDiscoverAndLoad(t *testing.T) {
	ws := t.TempDir()
	global := t.TempDir()
	write := func(root, rel, content string) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(global, "skills/review/SKILL.md", "---\ndescription: global review\n---\nglobal body\n")
	write(ws, ".lingzhu/skills/review/SKILL.md", "---\nname: Review\ndescription: project review\n---\nproject body\n")
	write(ws, ".agents/skills/manual/SKILL.md", "---\ndescription: quiet\nmetadata.opencode/autoinvoke: false\n---\nmanual body\n")
	write(ws, ".lingzhu/skills/plain.md", "# Plain\nbody\n")

	catalog := Discover(ws, global, "")
	if len(catalog.Skills()) != 3 {
		t.Fatalf("skills %+v", catalog.Skills())
	}
	list := catalog.PromptList()
	if !strings.Contains(list, "review: project review") {
		t.Errorf("project skill did not win: %q", list)
	}
	if strings.Contains(list, "manual") {
		t.Errorf("manual-only skill advertised: %q", list)
	}
	skill, body, ok := catalog.Load("review")
	if !ok || skill.Name != "Review" || strings.TrimSpace(body) != "project body" {
		t.Errorf("load review %+v %q ok=%v", skill, body, ok)
	}
	if _, body, ok := catalog.Load("manual"); !ok || !strings.Contains(body, "manual body") {
		t.Errorf("load manual %q ok=%v", body, ok)
	}
	if _, _, ok := catalog.Load("missing"); ok {
		t.Error("loaded a missing skill")
	}
}
