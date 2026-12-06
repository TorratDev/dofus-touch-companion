package importer

import (
	"fmt"
	"strings"

	"dofus-touch-companion/internal/data"
)

// PCOnlyClasses lists classes that exist in Dofus PC/Unity but NOT in Dofus Touch.
var PCOnlyClasses = []string{
	"eliotrope",
	"huppermage",
	"ouginak",
	"forgelance",
}

// PCOnlyMarkers lists PC/Unity-exclusive features or game labels.
var PCOnlyMarkers = []string{
	"dofusdb",
	"dofus unity",
	"infinite dreams",
	"temporis",
}

// ValidationError describes a single Touch-invariant violation.
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// ValidateTouchData checks that GameData satisfies all Dofus Touch invariants.
func ValidateTouchData(gd *data.GameData) []ValidationError {
	var errs []ValidationError
	add := func(field, msg string) {
		errs = append(errs, ValidationError{Field: field, Message: msg})
	}

	if gd == nil {
		add("game_data", "dataset is nil")
		return errs
	}
	if gd.Game != "dofus-touch" {
		add("game", fmt.Sprintf("expected \"dofus-touch\", got %q", gd.Game))
	}
	if strings.Contains(strings.ToLower(gd.Source), "dofusdb") {
		add("source", fmt.Sprintf("DofusDB source %q is forbidden (PC/Unity data)", gd.Source))
	}
	if gd.SchemaVersion < 1 {
		add("schema_version", fmt.Sprintf("must be >= 1, got %d", gd.SchemaVersion))
	}
	if len(gd.Items) == 0 {
		add("items", "items list cannot be empty")
	}

	itemByID := make(map[int]data.Item, len(gd.Items))
	for i, it := range gd.Items {
		prefix := fmt.Sprintf("items[%d]", i)
		if it.ID <= 0 {
			add(prefix+".id", fmt.Sprintf("must be positive, got %d", it.ID))
		} else if _, dup := itemByID[it.ID]; dup {
			add(prefix+".id", fmt.Sprintf("duplicate item id %d", it.ID))
		} else {
			itemByID[it.ID] = it
		}
		if strings.TrimSpace(it.Name) == "" {
			add(prefix+".name", "item name cannot be empty")
		}
		switch it.Type {
		case "resource", "equipment", "consumable":
		default:
			add(prefix+".type", fmt.Sprintf("invalid type %q (must be resource, equipment, or consumable)", it.Type))
		}
		if it.Level < 0 || it.Level > 200 {
			add(prefix+".level", fmt.Sprintf("level %d out of range [0, 200]", it.Level))
		}

		checkTextForPC(prefix, it.Name+" "+it.SetName+" "+it.Description, add)
		for _, cr := range it.ClassRestrictions {
			checkTextForPC(prefix+".class_restrictions", cr, add)
		}
	}

	for i, s := range gd.Sets {
		prefix := fmt.Sprintf("sets[%d]", i)
		if s.ID <= 0 {
			add(prefix+".id", fmt.Sprintf("must be positive, got %d", s.ID))
		}
		if strings.TrimSpace(s.Name) == "" {
			add(prefix+".name", "set name cannot be empty")
		}
		checkTextForPC(prefix, s.Name, add)
		for _, id := range s.ItemIDs {
			if _, ok := itemByID[id]; !ok {
				add(prefix+".item_ids", fmt.Sprintf("references unknown item id %d", id))
			}
		}
	}

	for i, r := range gd.Recipes {
		prefix := fmt.Sprintf("recipes[%d]", i)
		if r.ResultID <= 0 {
			add(prefix+".result_id", fmt.Sprintf("must be positive, got %d", r.ResultID))
		} else if _, ok := itemByID[r.ResultID]; !ok {
			add(prefix+".result_id", fmt.Sprintf("references unknown result item id %d", r.ResultID))
		}
		if strings.TrimSpace(r.ResultName) == "" {
			add(prefix+".result_name", "result_name cannot be empty")
		}
		if strings.TrimSpace(r.Profession) == "" {
			add(prefix+".profession", "profession cannot be empty")
		}
		if len(r.Ingredients) == 0 {
			add(prefix+".ingredients", "recipe must have at least one ingredient")
		}
		for j, ing := range r.Ingredients {
			ingPrefix := fmt.Sprintf("%s.ingredients[%d]", prefix, j)
			if ing.Qty <= 0 {
				add(ingPrefix+".qty", fmt.Sprintf("qty must be > 0, got %d", ing.Qty))
			}
			if _, ok := itemByID[ing.ItemID]; !ok {
				add(ingPrefix+".item_id", fmt.Sprintf("references unknown item id %d", ing.ItemID))
			}
		}
		checkTextForPC(prefix, r.ResultName, add)
	}

	monsterByID := make(map[int]data.Monster, len(gd.Monsters))
	requiredElements := []string{"neutral", "earth", "fire", "water", "air"}
	for i, m := range gd.Monsters {
		prefix := fmt.Sprintf("monsters[%d]", i)
		if m.ID <= 0 {
			add(prefix+".id", fmt.Sprintf("must be positive, got %d", m.ID))
		} else if _, dup := monsterByID[m.ID]; dup {
			add(prefix+".id", fmt.Sprintf("duplicate monster id %d", m.ID))
		} else {
			monsterByID[m.ID] = m
		}
		if strings.TrimSpace(m.Name) == "" {
			add(prefix+".name", "monster name cannot be empty")
		}
		if m.Level < 1 || m.Level > 200 {
			add(prefix+".level", fmt.Sprintf("level %d out of range [1, 200]", m.Level))
		}
		if m.HP <= 0 {
			add(prefix+".hp", fmt.Sprintf("hp must be > 0, got %d", m.HP))
		}
		if m.AP <= 0 {
			add(prefix+".ap", fmt.Sprintf("ap must be > 0, got %d", m.AP))
		}
		if m.MP < 0 {
			add(prefix+".mp", fmt.Sprintf("mp must be >= 0, got %d", m.MP))
		}
		for _, elem := range requiredElements {
			if _, ok := m.Resistances[elem]; !ok {
				add(prefix+".resistances", fmt.Sprintf("missing elemental resistance %q", elem))
			}
		}
		for j, d := range m.Drops {
			dropPrefix := fmt.Sprintf("%s.drops[%d]", prefix, j)
			if d.ItemID <= 0 {
				add(dropPrefix+".item_id", fmt.Sprintf("must be positive, got %d", d.ItemID))
			} else if _, ok := itemByID[d.ItemID]; !ok {
				add(dropPrefix+".item_id", fmt.Sprintf("references unknown item id %d", d.ItemID))
			}
			if strings.TrimSpace(d.ItemName) == "" {
				add(dropPrefix+".item_name", "drop item_name cannot be empty")
			}
			if d.BaseRate <= 0 || d.BaseRate > 1.0 {
				add(dropPrefix+".base_rate", fmt.Sprintf("base_rate %v out of range (0, 1]", d.BaseRate))
			}
			if d.PPThreshold < 0 {
				add(dropPrefix+".pp_threshold", fmt.Sprintf("pp_threshold must be >= 0, got %d", d.PPThreshold))
			}
			checkTextForPC(dropPrefix, d.ItemName, add)
		}
		checkTextForPC(prefix, m.Name+" "+m.Zone+" "+strings.Join(m.SubAreas, " ")+" "+m.Notes, add)
	}

	for i, ms := range gd.Milestones {
		prefix := fmt.Sprintf("milestones[%d]", i)
		checkTextForPC(prefix, ms.Title+" "+strings.Join(ms.GearHints, " "), add)
		for j, t := range ms.Tasks {
			checkTextForPC(fmt.Sprintf("%s.tasks[%d]", prefix, j), t.Title, add)
		}
	}

	return errs
}

// Validate returns an aggregated error if ValidateTouchData finds any violation.
func Validate(gd *data.GameData) error {
	errs := ValidateTouchData(gd)
	if len(errs) == 0 {
		return nil
	}
	msgs := make([]string, 0, min(len(errs), 5))
	for i := 0; i < len(errs) && i < 5; i++ {
		msgs = append(msgs, errs[i].Error())
	}
	extra := ""
	if len(errs) > 5 {
		extra = fmt.Sprintf(" (+%d more)", len(errs)-5)
	}
	return fmt.Errorf("touch data validation failed (%d errors): %s%s", len(errs), strings.Join(msgs, "; "), extra)
}

func checkTextForPC(field, text string, add func(string, string)) {
	lower := strings.ToLower(text)
	for _, cls := range PCOnlyClasses {
		if strings.Contains(lower, cls) {
			add(field, fmt.Sprintf("contains PC-only class %q", cls))
		}
	}
	for _, marker := range PCOnlyMarkers {
		if strings.Contains(lower, marker) {
			add(field, fmt.Sprintf("contains PC/Unity marker %q", marker))
		}
	}
}
