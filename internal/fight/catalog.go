package fight

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const DefaultTacticsRelativePath = "data/fight_tactics.json"

// AchievementReminder is a concise Dofus Touch dungeon achievement tip.
type AchievementReminder struct {
	Name string `json:"name"`
	Tip  string `json:"tip"`
}

// MonsterTactics holds curated Touch-only tactical metadata for a monster or boss.
type MonsterTactics struct {
	MonsterID           int                   `json:"monster_id"`
	MonsterName         string                `json:"monster_name"`
	DangerBadges        []string              `json:"danger_badges,omitempty"`
	DeInvulnTrigger     string                `json:"de_invuln_trigger,omitempty"`
	DungeonAchievements []AchievementReminder `json:"dungeon_achievements,omitempty"`
}

// TacticsCatalog indexes curated Touch fight tactics by monster ID and lowercase name.
type TacticsCatalog struct {
	SchemaVersion int              `json:"schema_version"`
	Game          string           `json:"game"`
	Entries       []MonsterTactics `json:"entries"`
	byID          map[int]MonsterTactics
	byName        map[string]MonsterTactics
}

// DefaultCatalogPath resolves data/fight_tactics.json relative to base or current working dir.
func DefaultCatalogPath(base string) string {
	var candidates []string
	if b := strings.TrimSpace(base); b != "" {
		candidates = append(candidates,
			filepath.Join(filepath.Dir(b), "fight_tactics.json"),
			filepath.Join(b, filepath.FromSlash(DefaultTacticsRelativePath)),
		)
	}
	candidates = append(candidates,
		filepath.FromSlash(DefaultTacticsRelativePath),
		filepath.Join("..", filepath.FromSlash(DefaultTacticsRelativePath)),
		filepath.Join("..", "..", filepath.FromSlash(DefaultTacticsRelativePath)),
		filepath.Join("..", "..", "..", filepath.FromSlash(DefaultTacticsRelativePath)),
	)
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return filepath.FromSlash(DefaultTacticsRelativePath)
}

// LoadCatalog reads data/fight_tactics.json and indexes its entries.
// If path does not exist, an empty non-nil catalog is returned without failing.
func LoadCatalog(path string) (*TacticsCatalog, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultCatalogPath("")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &TacticsCatalog{
				Game:   "dofus-touch",
				byID:   map[int]MonsterTactics{},
				byName: map[string]MonsterTactics{},
			}, nil
		}
		return nil, err
	}
	var cat TacticsCatalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		return nil, err
	}
	cat.buildIndex()
	return &cat, nil
}

func (c *TacticsCatalog) buildIndex() {
	c.byID = make(map[int]MonsterTactics, len(c.Entries))
	c.byName = make(map[string]MonsterTactics, len(c.Entries))
	for _, e := range c.Entries {
		if e.MonsterID > 0 {
			c.byID[e.MonsterID] = e
		}
		if k := strings.ToLower(strings.TrimSpace(e.MonsterName)); k != "" {
			c.byName[k] = e
		}
	}
}

// Lookup returns curated tactics for a monster ID or name.
func (c *TacticsCatalog) Lookup(id int, name string) (MonsterTactics, bool) {
	if c == nil {
		return MonsterTactics{}, false
	}
	if t, ok := c.byID[id]; ok {
		return t, true
	}
	if t, ok := c.byName[strings.ToLower(strings.TrimSpace(name))]; ok {
		return t, true
	}
	return MonsterTactics{}, false
}
