// Package skills discovers SKILL.md instruction packs in a workspace and the user's global folders, as opencode does: only their names are advertised, and the body loads on demand.
package skills

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Skill is one discovered instruction pack.
type Skill struct {
	ID          string
	Name        string
	Description string
	Path        string
	BaseDir     string
	// AutoInvoke says the skill is advertised to the model; a manual-only skill still loads by id.
	AutoInvoke bool
}

// Catalog is the skills one workspace sees, project skills winning over global ones with the same id.
type Catalog struct {
	list []Skill
	byID map[string]Skill
}

// Discover scans the skill roots from global to project, later roots replacing earlier ones per id.
func Discover(workspace, globalDir, homeDir string) *Catalog {
	catalog := &Catalog{byID: map[string]Skill{}}
	roots := skillRoots(workspace, globalDir, homeDir)
	for _, root := range roots {
		for _, skill := range scanRoot(root) {
			catalog.byID[skill.ID] = skill
		}
	}
	for _, skill := range catalog.byID {
		catalog.list = append(catalog.list, skill)
	}
	sort.Slice(catalog.list, func(i, j int) bool { return catalog.list[i].ID < catalog.list[j].ID })
	return catalog
}

// skillRoots lists the folders skills may live in, lowest precedence first.
func skillRoots(workspace, globalDir, homeDir string) []string {
	var roots []string
	add := func(dir string) {
		if dir != "" {
			roots = append(roots, dir)
		}
	}
	if homeDir != "" {
		add(filepath.Join(homeDir, ".claude", "skills"))
		add(filepath.Join(homeDir, ".agents", "skills"))
	}
	if globalDir != "" {
		add(filepath.Join(globalDir, "skills"))
	}
	if workspace != "" {
		add(filepath.Join(workspace, ".agents", "skills"))
		add(filepath.Join(workspace, ".claude", "skills"))
		add(filepath.Join(workspace, ".lingzhu", "skills"))
	}
	return roots
}

// scanRoot reads one skills folder: each SKILL.md names its folder, each other .md file its own path.
func scanRoot(root string) []Skill {
	var out []Skill
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		name := entry.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".md") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		id := filepath.ToSlash(rel)
		base := filepath.Base(path)
		if strings.EqualFold(base, "SKILL.md") {
			id = filepath.ToSlash(filepath.Dir(rel))
		} else {
			id = strings.TrimSuffix(id, filepath.Ext(id))
		}
		if id == "" || id == "." {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		meta, _ := ParseFrontmatter(string(data))
		skill := Skill{
			ID:         id,
			Name:       firstNonEmpty(meta["name"], filepath.Base(id)),
			Path:       path,
			BaseDir:    filepath.Dir(path),
			AutoInvoke: !strings.EqualFold(meta["metadata.opencode/autoinvoke"], "false") && !strings.EqualFold(meta["autoinvoke"], "false"),
		}
		skill.Description = meta["description"]
		out = append(out, skill)
		return nil
	})
	return out
}

// Skills lists the catalog's skills by id.
func (c *Catalog) Skills() []Skill {
	if c == nil {
		return nil
	}
	return append([]Skill(nil), c.list...)
}

// PromptList renders the advertised skills for a system prompt, or empty when there are none to advertise.
func (c *Catalog) PromptList() string {
	if c == nil {
		return ""
	}
	var lines []string
	for _, skill := range c.list {
		if !skill.AutoInvoke {
			continue
		}
		line := "- " + skill.ID
		if skill.Description != "" {
			line += ": " + skill.Description
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// Load reads one skill's full text by id.
func (c *Catalog) Load(id string) (Skill, string, bool) {
	if c == nil {
		return Skill{}, "", false
	}
	skill, ok := c.byID[id]
	if !ok {
		return Skill{}, "", false
	}
	data, err := os.ReadFile(skill.Path)
	if err != nil {
		return Skill{}, "", false
	}
	_, body := ParseFrontmatter(string(data))
	return skill, body, true
}

// ParseFrontmatter splits a leading --- block of key: value lines from the body after it.
func ParseFrontmatter(content string) (map[string]string, string) {
	meta := map[string]string{}
	if !strings.HasPrefix(content, "---") {
		return meta, content
	}
	rest := content[3:]
	rest = strings.TrimPrefix(rest, "\r\n")
	rest = strings.TrimPrefix(rest, "\n")
	var body string
	for {
		line, remaining, found := strings.Cut(rest, "\n")
		if !found {
			return meta, content
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" {
			body = remaining
			break
		}
		if key, value, ok := strings.Cut(trimmed, ":"); ok {
			meta[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
		}
		rest = remaining
	}
	return meta, strings.TrimLeft(body, "\r\n")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
