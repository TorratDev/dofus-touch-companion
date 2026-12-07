package planner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// TrackID identifies one of the four curated Dofus Touch progression tracks.
type TrackID string

const (
	TrackDofusQuests       TrackID = "dofus_quests"
	TrackTouchAccelerators TrackID = "touch_accelerators"
	TrackDailyChecklist    TrackID = "daily_checklist"
	TrackGearBreakpoints   TrackID = "gear_breakpoints"
)

// TrackMeta describes a track's display metadata.
type TrackMeta struct {
	ID          TrackID
	Title       string
	Description string
}

var AllTracks = []TrackMeta{
	{
		ID:          TrackDofusQuests,
		Title:       "Core Dofus & Quest Gates",
		Description: "Silver -> Cawwot -> Dokoko -> Emerald -> Crimson -> Turquoise/Ice Dofus and island access gates.",
	},
	{
		ID:          TrackTouchAccelerators,
		Title:       "Touch-Specific Accelerators",
		Description: "Albuera & Lairs, Ascension Island floors, and Dungeon/Monster Achievement brackets.",
	},
	{
		ID:          TrackDailyChecklist,
		Title:       "Daily High-ROI Checklist",
		Description: "Auto-resets daily (UTC): Almanax offering linked to HDV prices, Daily Missions, and Dopples.",
	},
	{
		ID:          TrackGearBreakpoints,
		Title:       "Gear Power-Spike Breakpoints",
		Description: "Key level 60 / 80 / 105 / 130 / 150 / 175 / 190 / 200 spikes with live budget gap.",
	},
}

// CuratedMilestone represents a single curated progression step in data/milestones.json.
type CuratedMilestone struct {
	ID              string   `json:"id"`
	Track           TrackID  `json:"track"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	MinLevel        int      `json:"min_level"`
	MaxLevel        int      `json:"max_level"`
	EstMinutes      int      `json:"est_minutes"`
	XPWeight        float64  `json:"xp_weight"`
	KamasWeight     float64  `json:"kamas_weight"`
	Priority        int      `json:"priority"`
	Prerequisites   []string `json:"prerequisites,omitempty"`
	Repeatable      string   `json:"repeatable,omitempty"` // "" | "daily"
	AlmanaxOffering bool     `json:"almanax_offering,omitempty"`
	RewardKamas     int64    `json:"reward_kamas,omitempty"`
	BreakpointLevel int      `json:"breakpoint_level,omitempty"`
	GearSets        []string `json:"gear_sets,omitempty"`
	TargetAPMP      string   `json:"target_ap_mp,omitempty"`
	EstimatedCost   int64    `json:"estimated_cost,omitempty"`
	LinkedItems     []string `json:"linked_items,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	Rewards         []string `json:"rewards,omitempty"`
}

// Catalog holds the versioned curated Dofus Touch milestones dataset.
type Catalog struct {
	Game          string             `json:"game"`
	SchemaVersion int                `json:"schema_version"`
	Version       string             `json:"version"`
	Milestones    []CuratedMilestone `json:"milestones"`
}

// DefaultCatalogPath locates milestones.json next to dataPath or in data/milestones.json.
func DefaultCatalogPath(dataPath string) string {
	candidates := []string{}
	if strings.TrimSpace(dataPath) != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(dataPath), "milestones.json"))
	}
	candidates = append(candidates,
		filepath.FromSlash("data/milestones.json"),
		filepath.FromSlash("../data/milestones.json"),
		filepath.FromSlash("../../data/milestones.json"),
		filepath.FromSlash("../../../data/milestones.json"),
	)
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return filepath.FromSlash("data/milestones.json")
}

// LoadCatalog reads and validates a curated milestones JSON file.
func LoadCatalog(path string) (*Catalog, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultCatalogPath("")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read milestones catalog %s: %w", path, err)
	}
	var cat Catalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		return nil, fmt.Errorf("parse milestones catalog %s: %w", path, err)
	}
	if err := ValidateCatalog(&cat); err != nil {
		return nil, err
	}
	return &cat, nil
}

// FindMilestone looks up a curated milestone by ID.
func (c *Catalog) FindMilestone(id string) (CuratedMilestone, bool) {
	if c == nil {
		return CuratedMilestone{}, false
	}
	q := strings.TrimSpace(id)
	for _, m := range c.Milestones {
		if m.ID == q {
			return m, true
		}
	}
	return CuratedMilestone{}, false
}

var forbiddenPCMarkers = []string{
	"eliotrope", "huppermage", "ouginak", "forgelance",
	"dofusdb", "dofus unity", "infinite dreams", "temporis", "idols",
}

// ValidateCatalog enforces Dofus Touch invariants on the curated milestone catalog.
func ValidateCatalog(c *Catalog) error {
	if c == nil {
		return fmt.Errorf("catalog is nil")
	}
	if c.Game != "dofus-touch" {
		return fmt.Errorf("unexpected catalog game %q (expected \"dofus-touch\")", c.Game)
	}
	if c.SchemaVersion < 1 {
		return fmt.Errorf("catalog schema_version must be >= 1, got %d", c.SchemaVersion)
	}
	if len(c.Milestones) < 40 || len(c.Milestones) > 60 {
		return fmt.Errorf("catalog must contain 40-60 milestones, got %d", len(c.Milestones))
	}

	seen := make(map[string]bool, len(c.Milestones))
	breakpoints := make([]int, 0, 8)
	for i, m := range c.Milestones {
		if strings.TrimSpace(m.ID) == "" {
			return fmt.Errorf("milestones[%d]: empty id", i)
		}
		if seen[m.ID] {
			return fmt.Errorf("duplicate milestone id %q", m.ID)
		}
		seen[m.ID] = true

		switch m.Track {
		case TrackDofusQuests, TrackTouchAccelerators, TrackDailyChecklist, TrackGearBreakpoints:
		default:
			return fmt.Errorf("milestone %q: invalid track %q", m.ID, m.Track)
		}
		if strings.TrimSpace(m.Title) == "" {
			return fmt.Errorf("milestone %q: empty title", m.ID)
		}
		if m.MinLevel < 1 || m.MaxLevel > 200 || m.MinLevel > m.MaxLevel {
			return fmt.Errorf("milestone %q: invalid level range %d-%d", m.ID, m.MinLevel, m.MaxLevel)
		}
		if m.EstMinutes <= 0 {
			return fmt.Errorf("milestone %q: est_minutes must be > 0", m.ID)
		}
		if m.Track == TrackGearBreakpoints && m.BreakpointLevel > 0 {
			breakpoints = append(breakpoints, m.BreakpointLevel)
		}

		blob := strings.ToLower(m.Title + " " + m.Description + " " + strings.Join(m.GearSets, " ") + " " + strings.Join(m.Rewards, " "))
		for _, marker := range forbiddenPCMarkers {
			if strings.Contains(blob, marker) {
				return fmt.Errorf("milestone %q: contains forbidden PC/Unity term %q", m.ID, marker)
			}
		}
	}

	requiredBreakpoints := []int{60, 80, 105, 130, 150, 175, 190, 200}
	for _, bp := range requiredBreakpoints {
		if !slices.Contains(breakpoints, bp) {
			return fmt.Errorf("catalog missing gear breakpoint level %d", bp)
		}
	}
	return nil
}
