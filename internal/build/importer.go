package build

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/vision"
)

// EquipmentExtractor abstracts vision extraction for equipment screenshots.
type EquipmentExtractor interface {
	ExtractEquipment(ctx context.Context, pngBytes []byte) (vision.EquipmentExtraction, error)
}

// ImportResult summarizes a parsed or vision-extracted 16-slot build.
type ImportResult struct {
	Name           string            `json:"name"`
	TargetLevel    int               `json:"target_level"`
	Slots          map[string]string `json:"slots"`
	MatchedCount   int               `json:"matched_count"`
	UnmatchedLines []string          `json:"unmatched_lines,omitempty"`
	Source         string            `json:"source"`
}

var (
	reBulletPrefix = regexp.MustCompile(`^\s*(?:[-*•]+|\d+[.)])\s*`)
	reLevelSuffix  = regexp.MustCompile(`\s*[\(\[]\s*(?:lv\.?|lvl\.?|level|niv\.?)\s*\d+\s*[\)\]]\s*$`)
)

// ParseBuildText parses a pasted dofusfashionista.gg/touch/ or dofusbook item list
// into a canonical 16-slot map.
func ParseBuildText(raw string, gd *data.GameData) ImportResult {
	res := ImportResult{
		Name:   "Imported Build",
		Slots:  map[string]string{},
		Source: "paste",
	}

	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")

	// Support single-line comma-separated lists if there is only one non-empty line without colons.
	if len(lines) == 1 && strings.Contains(lines[0], ",") && !strings.Contains(lines[0], ":") {
		lines = strings.Split(lines[0], ",")
	}

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
			strings.HasPrefix(lower, "dofusfashionista") || strings.HasPrefix(lower, "dofusbook") {
			continue
		}
		if strings.HasPrefix(line, "#") {
			title := strings.TrimSpace(strings.TrimLeft(line, "#"))
			if title != "" && res.Name == "Imported Build" {
				res.Name = title
			}
			continue
		}

		line = reBulletPrefix.ReplaceAllString(line, "")
		slotHint, itemName := splitSlotAndItem(line)
		itemName = cleanItemName(itemName)
		if itemName == "" {
			continue
		}
		if isSectionHeader(itemName) && slotHint == "" {
			continue
		}

		canonicalName := itemName
		inferredSlot := ""
		if gd != nil {
			if it, ok := gd.FindItem(itemName); ok {
				canonicalName = it.Name
				inferredSlot = NormalizeSlot(it.Slot)
				if it.Level > res.TargetLevel {
					res.TargetLevel = it.Level
				}
			}
		}

		targetSlot := allocateSlot(res.Slots, slotHint, inferredSlot)
		if targetSlot == "" {
			res.UnmatchedLines = append(res.UnmatchedLines, line)
			continue
		}
		res.Slots[targetSlot] = canonicalName
		res.MatchedCount++
	}

	if res.TargetLevel == 0 {
		res.TargetLevel = 200
	}
	return res
}

// ImportFromScreenshot extracts equipped items from a Dofus Touch screenshot via vision AI.
func ImportFromScreenshot(ctx context.Context, extractor EquipmentExtractor, pngBytes []byte, gd *data.GameData) (ImportResult, error) {
	if extractor == nil {
		return ImportResult{}, fmt.Errorf("equipment extractor is nil")
	}
	ext, err := extractor.ExtractEquipment(ctx, pngBytes)
	if err != nil {
		return ImportResult{}, err
	}
	res := ImportResult{
		Name:   "Screenshot Build",
		Slots:  map[string]string{},
		Source: "screenshot",
	}
	for _, entry := range ext.Slots {
		name := cleanItemName(entry.Name)
		if name == "" {
			continue
		}
		canonical := name
		inferred := ""
		if gd != nil {
			if it, ok := gd.FindItem(name); ok {
				canonical = it.Name
				inferred = NormalizeSlot(it.Slot)
				if it.Level > res.TargetLevel {
					res.TargetLevel = it.Level
				}
			}
		}
		slot := allocateSlot(res.Slots, NormalizeSlot(entry.Slot), inferred)
		if slot == "" {
			res.UnmatchedLines = append(res.UnmatchedLines, fmt.Sprintf("%s: %s", entry.Slot, entry.Name))
			continue
		}
		res.Slots[slot] = canonical
		res.MatchedCount++
	}
	if res.TargetLevel == 0 {
		res.TargetLevel = 200
	}
	return res, nil
}

func splitSlotAndItem(line string) (slotHint string, item string) {
	for _, sep := range []string{":", "\t", " - ", " – "} {
		idx := strings.Index(line, sep)
		if idx <= 0 {
			continue
		}
		left := strings.TrimSpace(line[:idx])
		right := strings.TrimSpace(line[idx+len(sep):])
		if norm := NormalizeSlot(left); norm != "" && right != "" {
			return norm, right
		}
	}
	return "", line
}

func cleanItemName(s string) string {
	s = strings.TrimSpace(s)
	s = reLevelSuffix.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

func isSectionHeader(s string) bool {
	switch strings.ToLower(strings.TrimSpace(strings.TrimSuffix(s, ":"))) {
	case "equipment", "equipments", "dofus", "trophies", "dofus / trophies", "characteristics", "stats", "build":
		return true
	}
	return false
}

func allocateSlot(occupied map[string]string, hint, inferred string) string {
	tryOrder := func(candidates ...string) string {
		for _, c := range candidates {
			if c != "" && occupied[c] == "" {
				return c
			}
		}
		return ""
	}

	resolveCandidate := func(s string) string {
		switch s {
		case "":
			return ""
		case "ring":
			return tryOrder("ring1", "ring2")
		case "dofus":
			return tryOrder("dofus1", "dofus2", "dofus3", "dofus4", "dofus5", "dofus6")
		default:
			return tryOrder(s)
		}
	}

	if s := resolveCandidate(hint); s != "" {
		return s
	}
	if s := resolveCandidate(inferred); s != "" {
		return s
	}
	// Fall back to the next open slot so full 16-slot unlabeled lists import cleanly.
	return tryOrder(AllSlots...)
}
