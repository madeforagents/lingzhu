package app

import (
	"fmt"
	"os"
	"path/filepath"

	"lingzhu/internal/workspace/skills"
)

// skillsCatalog discovers the skills a workspace sees, global folders included.
func (a *App) skillsCatalog(workspace string) *skills.Catalog {
	home, _ := os.UserHomeDir()
	return skills.Discover(workspace, a.dataDir, home)
}

// skillText formats one skill's loaded instructions for the skill tool.
func skillText(catalog *skills.Catalog, id string) (string, bool) {
	skill, body, ok := catalog.Load(id)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("Skill %q from %s\n\n%s", skill.ID, filepath.ToSlash(skill.BaseDir), body), true
}
