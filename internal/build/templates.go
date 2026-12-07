package build

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"dofus-touch-companion/internal/store"
)

const DefaultTemplatesRelativePath = "data/build_templates.json"

// BuildTemplate represents a curated Dofus Touch level-breakpoint build template.
type BuildTemplate struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Level      int               `json:"level"`
	Role       string            `json:"role"`
	Elements   []string          `json:"elements"`
	TargetAPMP string            `json:"target_ap_mp"`
	Notes      string            `json:"notes"`
	Slots      map[string]string `json:"slots"`
}

// TemplateCatalog holds all curated Dofus Touch build templates.
type TemplateCatalog struct {
	Game          string          `json:"game"`
	SchemaVersion int             `json:"schema_version"`
	Templates     []BuildTemplate `json:"templates"`
}

// DefaultTemplatesPath resolves data/build_templates.json by walking up parent directories if needed.
func DefaultTemplatesPath() string {
	candidates := []string{
		filepath.FromSlash(DefaultTemplatesRelativePath),
		filepath.Join("..", filepath.FromSlash(DefaultTemplatesRelativePath)),
		filepath.Join("..", "..", filepath.FromSlash(DefaultTemplatesRelativePath)),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return filepath.FromSlash(DefaultTemplatesRelativePath)
}

// LoadTemplates reads and validates curated Dofus Touch build templates.
func LoadTemplates(path string) (*TemplateCatalog, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultTemplatesPath()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read build templates %s: %w", path, err)
	}
	var cat TemplateCatalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		return nil, fmt.Errorf("parse build templates %s: %w", path, err)
	}
	if cat.Game != "dofus-touch" {
		return nil, fmt.Errorf("unexpected game %q in %s", cat.Game, path)
	}
	if len(cat.Templates) == 0 {
		return nil, fmt.Errorf("no templates found in %s", path)
	}
	return &cat, nil
}

// FindTemplate looks up a template by exact ID, level string (e.g. "60", "105"), or substring of Name.
func (c *TemplateCatalog) FindTemplate(query string) (BuildTemplate, bool) {
	if c == nil {
		return BuildTemplate{}, false
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return BuildTemplate{}, false
	}
	if lvl, err := strconv.Atoi(q); err == nil {
		for _, t := range c.Templates {
			if t.Level == lvl {
				return t, true
			}
		}
	}
	for _, t := range c.Templates {
		if strings.ToLower(t.ID) == q || strings.ToLower(t.Name) == q {
			return t, true
		}
	}
	for _, t := range c.Templates {
		if strings.Contains(strings.ToLower(t.Name), q) || strings.Contains(strings.ToLower(t.ID), q) {
			return t, true
		}
	}
	return BuildTemplate{}, false
}

// ToGoalBuild converts a curated BuildTemplate into a GoalBuild ready to persist for a profile.
func ToGoalBuild(tpl BuildTemplate, profileID int64) store.GoalBuild {
	slots := make(map[string]string, len(tpl.Slots))
	for k, v := range tpl.Slots {
		if strings.TrimSpace(v) != "" {
			slots[k] = strings.TrimSpace(v)
		}
	}
	notes := strings.TrimSpace(tpl.Notes)
	if tpl.TargetAPMP != "" {
		if notes != "" {
			notes = tpl.TargetAPMP + " · " + notes
		} else {
			notes = tpl.TargetAPMP
		}
	}
	return store.GoalBuild{
		ProfileID:     profileID,
		Name:          tpl.Name,
		TargetLevel:   tpl.Level,
		Slots:         slots,
		OwnedSlots:    map[string]bool{},
		ModeOverrides: map[string]string{},
		Notes:         notes,
	}
}
