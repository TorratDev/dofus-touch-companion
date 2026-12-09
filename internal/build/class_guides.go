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

const DefaultClassGuidesRelativePath = "data/class_guides.json"

var forbiddenPCMarkers = []string{
	"eliotrope", "huppermage", "ouginak", "forgelance",
	"dofus unity", "infinite dreams", "temporis", "idols",
}

// ElementStage is one level bracket along an element's Lv 1->200 gear progression.
type ElementStage struct {
	MinLevel       int               `json:"min_level"`
	MaxLevel       int               `json:"max_level"`
	TargetLevel    int               `json:"target_level"`
	Title          string            `json:"title"`
	TargetAPMP     string            `json:"target_ap_mp"`
	KeySets        []string          `json:"key_sets"`
	Slots          map[string]string `json:"slots"`
	ProgressionTip string            `json:"progression_tip"`
}

// StageOverride lets a specific class variation customize one level bracket.
type StageOverride struct {
	Title          string            `json:"title,omitempty"`
	TargetAPMP     string            `json:"target_ap_mp,omitempty"`
	KeySets        []string          `json:"key_sets,omitempty"`
	Slots          map[string]string `json:"slots,omitempty"`
	ProgressionTip string            `json:"progression_tip,omitempty"`
}

// ClassVariation describes an elemental/playstyle build path for a Dofus Touch class.
type ClassVariation struct {
	ID             string                   `json:"id"`
	Name           string                   `json:"name"`
	Element        string                   `json:"element"`
	Playstyle      string                   `json:"playstyle"`
	Recommended    bool                     `json:"recommended"`
	Difficulty     string                   `json:"difficulty"`
	Summary        string                   `json:"summary"`
	StatAllocation string                   `json:"stat_allocation"`
	KeySpells      []string                 `json:"key_spells"`
	StageOverrides map[string]StageOverride `json:"stage_overrides,omitempty"`
}

// ClassGuide holds all curated variations for one Dofus Touch class.
type ClassGuide struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Aliases     []string         `json:"aliases"`
	RoleSummary string           `json:"role_summary"`
	Variations  []ClassVariation `json:"variations"`
}

// ClassGuideCatalog holds the Lv 1->200 element ladders and all 16 Dofus Touch classes.
type ClassGuideCatalog struct {
	Game          string                    `json:"game"`
	SchemaVersion int                       `json:"schema_version"`
	ElementTracks map[string][]ElementStage `json:"element_tracks"`
	Classes       []ClassGuide              `json:"classes"`
}

// RoadmapStage is a resolved stage in a ClassRoadmap with progression status relative to currentLevel.
type RoadmapStage struct {
	ElementStage
	Status string `json:"status"` // "completed" | "current" | "next" | "upcoming"
}

// ClassRoadmap is the Lv 1->200 progression plan for a selected class & variation.
type ClassRoadmap struct {
	Class           ClassGuide     `json:"class"`
	Variation       ClassVariation `json:"variation"`
	CurrentLevel    int            `json:"current_level"`
	NextTargetLevel int            `json:"next_target_level"`
	Stages          []RoadmapStage `json:"stages"`
}

// DefaultClassGuidesPath resolves data/class_guides.json by walking up parent directories if needed.
func DefaultClassGuidesPath() string {
	candidates := []string{
		filepath.FromSlash(DefaultClassGuidesRelativePath),
		filepath.Join("..", filepath.FromSlash(DefaultClassGuidesRelativePath)),
		filepath.Join("..", "..", filepath.FromSlash(DefaultClassGuidesRelativePath)),
		filepath.Join("..", "..", "..", filepath.FromSlash(DefaultClassGuidesRelativePath)),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return filepath.FromSlash(DefaultClassGuidesRelativePath)
}

// LoadClassGuides reads and validates the curated Dofus Touch class & variation guides.
func LoadClassGuides(path string) (*ClassGuideCatalog, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultClassGuidesPath()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read class guides %s: %w", path, err)
	}
	lower := strings.ToLower(string(raw))
	for _, m := range forbiddenPCMarkers {
		if strings.Contains(lower, m) {
			return nil, fmt.Errorf("class guides %s contains forbidden PC-only marker %q", path, m)
		}
	}
	var cat ClassGuideCatalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		return nil, fmt.Errorf("parse class guides %s: %w", path, err)
	}
	if err := ValidateClassGuides(&cat); err != nil {
		return nil, err
	}
	return &cat, nil
}

// ValidateClassGuides enforces Dofus Touch invariants on the class guides catalog.
func ValidateClassGuides(c *ClassGuideCatalog) error {
	if c == nil {
		return fmt.Errorf("class guides catalog is nil")
	}
	if c.Game != "dofus-touch" {
		return fmt.Errorf("unexpected game %q (expected \"dofus-touch\")", c.Game)
	}
	if c.SchemaVersion < 1 {
		return fmt.Errorf("schema_version must be >= 1")
	}
	if len(c.Classes) != 16 {
		return fmt.Errorf("expected 16 Dofus Touch classes, got %d", len(c.Classes))
	}
	for el, stages := range c.ElementTracks {
		if len(stages) == 0 {
			return fmt.Errorf("element track %q has no stages", el)
		}
		for i, st := range stages {
			if st.TargetLevel <= 0 || st.MinLevel <= 0 || st.MaxLevel < st.MinLevel {
				return fmt.Errorf("element track %q stage %d has invalid level bounds", el, i)
			}
		}
	}
	seenClass := make(map[string]bool, len(c.Classes))
	for _, cls := range c.Classes {
		if cls.ID == "" || cls.Name == "" {
			return fmt.Errorf("class entry missing id or name")
		}
		if seenClass[cls.ID] {
			return fmt.Errorf("duplicate class id %q", cls.ID)
		}
		seenClass[cls.ID] = true
		if len(cls.Variations) == 0 {
			return fmt.Errorf("class %q has no variations", cls.ID)
		}
		for _, v := range cls.Variations {
			if v.ID == "" || v.Name == "" {
				return fmt.Errorf("class %q has variation missing id or name", cls.ID)
			}
			if _, ok := c.ElementTracks[v.Element]; !ok {
				return fmt.Errorf("variation %q references unknown element track %q", v.ID, v.Element)
			}
		}
	}
	return nil
}

// FindClass looks up a class by ID, Name, or Alias (case-insensitive).
func (c *ClassGuideCatalog) FindClass(query string) (ClassGuide, bool) {
	if c == nil {
		return ClassGuide{}, false
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return ClassGuide{}, false
	}
	for _, cls := range c.Classes {
		if strings.ToLower(cls.ID) == q || strings.ToLower(cls.Name) == q {
			return cls, true
		}
		for _, al := range cls.Aliases {
			if strings.ToLower(strings.TrimSpace(al)) == q {
				return cls, true
			}
		}
	}
	for _, cls := range c.Classes {
		if strings.Contains(strings.ToLower(cls.Name), q) {
			return cls, true
		}
	}
	return ClassGuide{}, false
}

// BuildRoadmap builds the Lv 1->200 progression ladder for a class and variation at currentLevel.
func (c *ClassGuideCatalog) BuildRoadmap(classQuery, variationID string, currentLevel int) (ClassRoadmap, error) {
	if c == nil || len(c.Classes) == 0 {
		return ClassRoadmap{}, fmt.Errorf("class guides catalog not loaded")
	}
	if currentLevel <= 0 {
		currentLevel = 1
	}

	cls, ok := c.FindClass(classQuery)
	if !ok {
		cls = c.Classes[0]
	}

	var chosen ClassVariation
	foundVar := false
	vq := strings.ToLower(strings.TrimSpace(variationID))
	if vq != "" {
		for _, v := range cls.Variations {
			if strings.ToLower(v.ID) == vq || strings.ToLower(v.Element) == vq {
				chosen = v
				foundVar = true
				break
			}
		}
	}
	if !foundVar {
		for _, v := range cls.Variations {
			if v.Recommended {
				chosen = v
				foundVar = true
				break
			}
		}
		if !foundVar {
			chosen = cls.Variations[0]
		}
	}

	baseStages := c.ElementTracks[chosen.Element]
	stages := make([]RoadmapStage, 0, len(baseStages))
	nextMarked := false
	nextTarget := 0

	for _, base := range baseStages {
		merged := ElementStage{
			MinLevel:       base.MinLevel,
			MaxLevel:       base.MaxLevel,
			TargetLevel:    base.TargetLevel,
			Title:          base.Title,
			TargetAPMP:     base.TargetAPMP,
			KeySets:        append([]string(nil), base.KeySets...),
			Slots:          make(map[string]string, len(base.Slots)),
			ProgressionTip: base.ProgressionTip,
		}
		for k, v := range base.Slots {
			merged.Slots[k] = v
		}
		if ov, ok := chosen.StageOverrides[strconv.Itoa(base.TargetLevel)]; ok {
			if strings.TrimSpace(ov.Title) != "" {
				merged.Title = ov.Title
			}
			if strings.TrimSpace(ov.TargetAPMP) != "" {
				merged.TargetAPMP = ov.TargetAPMP
			}
			if len(ov.KeySets) > 0 {
				merged.KeySets = append([]string(nil), ov.KeySets...)
			}
			if strings.TrimSpace(ov.ProgressionTip) != "" {
				merged.ProgressionTip = ov.ProgressionTip
			}
			for k, v := range ov.Slots {
				if strings.TrimSpace(v) == "" {
					delete(merged.Slots, k)
				} else {
					merged.Slots[k] = v
				}
			}
		}

		var status string
		switch {
		case currentLevel > merged.MaxLevel:
			status = "completed"
		case currentLevel >= merged.MinLevel && currentLevel <= merged.MaxLevel:
			status = "current"
			if nextTarget == 0 {
				nextTarget = merged.TargetLevel
			}
		case !nextMarked:
			status = "next"
			nextMarked = true
			if nextTarget == 0 {
				nextTarget = merged.TargetLevel
			}
		default:
			status = "upcoming"
		}

		stages = append(stages, RoadmapStage{
			ElementStage: merged,
			Status:       status,
		})
	}

	if nextTarget == 0 && len(stages) > 0 {
		nextTarget = stages[len(stages)-1].TargetLevel
	}

	return ClassRoadmap{
		Class:           cls,
		Variation:       chosen,
		CurrentLevel:    currentLevel,
		NextTargetLevel: nextTarget,
		Stages:          stages,
	}, nil
}

// StageToGoalBuild converts a RoadmapStage into a GoalBuild ready to persist and price.
func StageToGoalBuild(className, variationName string, stage RoadmapStage, profileID int64) store.GoalBuild {
	slots := make(map[string]string, len(stage.Slots))
	for k, v := range stage.Slots {
		if strings.TrimSpace(v) != "" {
			slots[k] = strings.TrimSpace(v)
		}
	}
	notes := strings.TrimSpace(stage.ProgressionTip)
	if stage.TargetAPMP != "" {
		if notes != "" {
			notes = stage.TargetAPMP + " · " + notes
		} else {
			notes = stage.TargetAPMP
		}
	}
	return store.GoalBuild{
		ProfileID:     profileID,
		Name:          fmt.Sprintf("%s %s (Lv %d)", className, variationName, stage.TargetLevel),
		TargetLevel:   stage.TargetLevel,
		Slots:         slots,
		OwnedSlots:    map[string]bool{},
		ModeOverrides: map[string]string{},
		Notes:         notes,
	}
}
