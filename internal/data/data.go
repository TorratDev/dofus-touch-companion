package data

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const DefaultRelativePath = "data/touch.json"

// GameData is the read-only Dofus Touch game dataset loaded from data/touch.json.
type GameData struct {
	Game          string       `json:"game"`
	GameVersion   string       `json:"game_version"`
	Source        string       `json:"source"`
	ImportedAt    string       `json:"imported_at"`
	Locale        string       `json:"locale"`
	SchemaVersion int          `json:"schema_version"`
	Items         []Item       `json:"items"`
	Recipes       []Recipe     `json:"recipes"`
	Sets          []ItemSet    `json:"sets,omitempty"`
	Professions   []Profession `json:"professions,omitempty"`
	Monsters      []Monster    `json:"monsters"`
	Zones         []Zone       `json:"zones"`
	Milestones    []Milestone  `json:"milestones"`
}

// ItemSet represents an equipment set and its bonuses in Dofus Touch.
type ItemSet struct {
	ID      int                      `json:"id"`
	Name    string                   `json:"name"`
	Level   int                      `json:"level"`
	ItemIDs []int                    `json:"item_ids"`
	Bonuses map[string]map[string]int `json:"bonuses,omitempty"`
}

// Profession represents a crafting or gathering profession in Dofus Touch.
type Profession struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"` // crafting | gathering
}

// ItemConditions represents equip conditions for an item or trophy in Dofus Touch.
type ItemConditions struct {
	MaxSetBonus int            `json:"max_set_bonus,omitempty"` // e.g. 1 for "< 2 set bonus" (Nomad, Shaker)
	MinStats    map[string]int `json:"min_stats,omitempty"`     // e.g. {"intelligence": 150}
	MaxStats    map[string]int `json:"max_stats,omitempty"`
}

// Item represents an equipment piece, resource, or consumable.
type Item struct {
	ID                int             `json:"id"`
	Name              string          `json:"name"`
	Type              string          `json:"type"` // resource | equipment | consumable
	Level             int             `json:"level"`
	Slot              string          `json:"slot,omitempty"`
	SetName           string          `json:"set_name,omitempty"`
	Stats             map[string]int  `json:"stats,omitempty"`
	Conditions        *ItemConditions `json:"conditions,omitempty"`
	ImageURL          string          `json:"image_url,omitempty"`
	Description       string          `json:"description,omitempty"`
	ClassRestrictions []string        `json:"class_restrictions,omitempty"`
}

// RecipeIngredient is a single required item and quantity for a craft.
type RecipeIngredient struct {
	ItemID   int    `json:"item_id"`
	ItemName string `json:"item_name"`
	Qty      int    `json:"qty"`
}

// Recipe describes how an item is crafted.
type Recipe struct {
	ResultID    int                `json:"result_id"`
	ResultName  string             `json:"result_name"`
	Profession  string             `json:"profession"`
	Level       int                `json:"level"`
	Ingredients []RecipeIngredient `json:"ingredients"`
}

// MonsterDrop represents a single resource/equipment drop on a monster's loot table.
type MonsterDrop struct {
	ItemID      int     `json:"item_id"`
	ItemName    string  `json:"item_name"`
	BaseRate    float64 `json:"base_rate"`               // probability at 100 PP in (0, 1], e.g. 0.45 for 45%
	PPThreshold int     `json:"pp_threshold,omitempty"`  // minimum prospection required (default 100 if 0)
	MaxPerFight int     `json:"max_per_fight,omitempty"` // optional cap per monster kill
}

// Monster represents a Dofus Touch monster or dungeon boss.
type Monster struct {
	ID          int            `json:"id"`
	Name        string         `json:"name"`
	Level       int            `json:"level"`
	IsBoss      bool           `json:"is_boss"`
	Zone        string         `json:"zone"`
	ZoneID      string         `json:"zone_id,omitempty"`
	SubAreas    []string       `json:"sub_areas,omitempty"`
	HP          int            `json:"hp"`
	AP          int            `json:"ap"`
	MP          int            `json:"mp"`
	Resistances map[string]int `json:"resistances,omitempty"`
	Drops       []MonsterDrop  `json:"drops,omitempty"`
	Notes       string         `json:"notes,omitempty"`
}

// Zone represents a farming spot with baseline kamas and XP per hour.
type Zone struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	SubAreas           []string `json:"sub_areas,omitempty"`
	MinLevel           int      `json:"min_level"`
	MaxLevel           int      `json:"max_level"`
	BaseKamasHr        int      `json:"base_kamas_hr"`
	BaseXPHr           int      `json:"base_xp_hr"`
	AvgGroupSize       float64  `json:"avg_group_size,omitempty"`
	DefaultFightsPerHr float64  `json:"default_fights_per_hr,omitempty"`
	KeyDrops           []string `json:"key_drops,omitempty"`
	Recommended        string   `json:"recommended,omitempty"`
}

// MilestoneTask is an actionable step inside a progression milestone.
type MilestoneTask struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"` // quest | dungeon | gear | farm | profession
}

// Milestone represents a level bracket in the road to level 200.
type Milestone struct {
	ID        string          `json:"id"`
	Title     string          `json:"title"`
	MinLevel  int             `json:"min_level"`
	MaxLevel  int             `json:"max_level"`
	GearHints []string        `json:"gear_hints,omitempty"`
	Tasks     []MilestoneTask `json:"tasks"`
}

// DefaultPath returns the default data/touch.json path.
func DefaultPath() string {
	return filepath.FromSlash(DefaultRelativePath)
}

// Load reads and validates a GameData JSON file.
func Load(path string) (*GameData, error) {
	if path == "" {
		path = DefaultPath()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read game data %s: %w", path, err)
	}
	var gd GameData
	if err := json.Unmarshal(raw, &gd); err != nil {
		return nil, fmt.Errorf("parse game data %s: %w", path, err)
	}
	if gd.Game != "dofus-touch" {
		return nil, fmt.Errorf("unexpected game %q (expected \"dofus-touch\")", gd.Game)
	}
	if gd.SchemaVersion <= 0 {
		return nil, fmt.Errorf("invalid schema_version %d", gd.SchemaVersion)
	}
	return &gd, nil
}

// FindItem looks up an item by case-insensitive name or exact ID string.
func (g *GameData) FindItem(query string) (Item, bool) {
	q := strings.TrimSpace(strings.ToLower(query))
	for _, it := range g.Items {
		if strings.ToLower(it.Name) == q {
			return it, true
		}
	}
	for _, it := range g.Items {
		if fmt.Sprintf("%d", it.ID) == q {
			return it, true
		}
	}
	return Item{}, false
}

// FindRecipe looks up a recipe by case-insensitive result name or result ID string.
func (g *GameData) FindRecipe(query string) (Recipe, bool) {
	q := strings.TrimSpace(strings.ToLower(query))
	for _, r := range g.Recipes {
		if strings.ToLower(r.ResultName) == q || fmt.Sprintf("%d", r.ResultID) == q {
			return r, true
		}
	}
	return Recipe{}, false
}

// FindZone looks up a zone by case-insensitive ID or Name.
func (g *GameData) FindZone(query string) (Zone, bool) {
	q := strings.TrimSpace(strings.ToLower(query))
	if q == "" {
		return Zone{}, false
	}
	for _, z := range g.Zones {
		if strings.ToLower(z.ID) == q || strings.ToLower(z.Name) == q {
			return z, true
		}
	}
	return Zone{}, false
}

// Save atomically writes GameData as formatted JSON to path.
func Save(path string, gd *GameData) error {
	if path == "" {
		path = DefaultPath()
	}
	if gd == nil {
		return fmt.Errorf("cannot save nil GameData")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create data dir %s: %w", dir, err)
	}
	raw, err := json.MarshalIndent(gd, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal game data: %w", err)
	}
	raw = append(raw, '\n')

	tmp, err := os.CreateTemp(dir, ".touch-*.json.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if _, err := tmp.Write(raw); err != nil {
		cleanup()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}
