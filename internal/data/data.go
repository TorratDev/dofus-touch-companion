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
	Game          string      `json:"game"`
	GameVersion   string      `json:"game_version"`
	Source        string      `json:"source"`
	ImportedAt    string      `json:"imported_at"`
	Locale        string      `json:"locale"`
	SchemaVersion int         `json:"schema_version"`
	Items         []Item      `json:"items"`
	Recipes       []Recipe    `json:"recipes"`
	Monsters      []Monster   `json:"monsters"`
	Zones         []Zone      `json:"zones"`
	Milestones    []Milestone `json:"milestones"`
}

// Item represents an equipment piece, resource, or consumable.
type Item struct {
	ID       int            `json:"id"`
	Name     string         `json:"name"`
	Type     string         `json:"type"` // resource | equipment | consumable
	Level    int            `json:"level"`
	Slot     string         `json:"slot,omitempty"`
	SetName  string         `json:"set_name,omitempty"`
	Stats    map[string]int `json:"stats,omitempty"`
	ImageURL string         `json:"image_url,omitempty"`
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

// Monster represents a Dofus Touch monster or dungeon boss.
type Monster struct {
	ID          int            `json:"id"`
	Name        string         `json:"name"`
	Level       int            `json:"level"`
	IsBoss      bool           `json:"is_boss"`
	Zone        string         `json:"zone"`
	HP          int            `json:"hp"`
	AP          int            `json:"ap"`
	MP          int            `json:"mp"`
	Resistances map[string]int `json:"resistances,omitempty"`
	Notes       string         `json:"notes,omitempty"`
}

// Zone represents a farming spot with baseline kamas and XP per hour.
type Zone struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	MinLevel     int      `json:"min_level"`
	MaxLevel     int      `json:"max_level"`
	BaseKamasHr  int      `json:"base_kamas_hr"`
	BaseXPHr     int      `json:"base_xp_hr"`
	KeyDrops     []string `json:"key_drops,omitempty"`
	Recommended  string   `json:"recommended,omitempty"`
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
