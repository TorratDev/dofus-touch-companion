package build

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/economy"
	"dofus-touch-companion/internal/store"
)

// ConditionViolation describes a violated item, trophy, level, class, or stat condition.
type ConditionViolation struct {
	Slot     string `json:"slot"`
	ItemName string `json:"item_name"`
	Kind     string `json:"kind"` // "level" | "class" | "trophy_set_bonus" | "min_stat" | "max_stat"
	Message  string `json:"message"`
}

// BuildEval summarizes total stats, active set counts, and set bonuses for a build.
type BuildEval struct {
	TotalStats         map[string]int            `json:"total_stats"`
	ItemStats          map[string]int            `json:"item_stats"`
	SetBonuses         map[string]int            `json:"set_bonuses"`
	SetCounts          map[string]int            `json:"set_counts"`
	ActiveSetBonuses   map[string]map[string]int `json:"active_set_bonuses"`
	TotalSetBonusCount int                       `json:"total_set_bonus_count"`
}

// UpgradeOptions configures FindUpgrades filtering and ranking.
type UpgradeOptions struct {
	Slot          string `json:"slot"`
	MaxBudget     int64  `json:"max_budget"`
	IncludeUnsafe bool   `json:"include_unsafe"`
	Limit         int    `json:"limit"`
}

// UpgradeSuggestion represents a single-slot candidate upgrade with set-bonus & condition analysis.
type UpgradeSuggestion struct {
	Slot           string               `json:"slot"`
	SlotLabel      string               `json:"slot_label"`
	CurrentItem    string               `json:"current_item"`
	CandidateID    int                  `json:"candidate_id"`
	CandidateName  string               `json:"candidate_name"`
	CandidateLevel int                  `json:"candidate_level"`
	Cost           int64                `json:"cost"`
	CostSource     string               `json:"cost_source"` // "buy" | "craft" | "unknown"
	MissingPrice   bool                 `json:"missing_price"`
	NetStatDelta   map[string]int       `json:"net_stat_delta"`
	SetBonusDelta  map[string]int       `json:"set_bonus_delta"`
	ScoreDelta     float64              `json:"score_delta"`
	ROIPer100k     float64              `json:"roi_per_100k"`
	Safe           bool                 `json:"safe"`
	BreaksSetAP    bool                 `json:"breaks_set_ap"`
	BreaksSetMP    bool                 `json:"breaks_set_mp"`
	Warnings       []string             `json:"warnings"`
	Violations     []ConditionViolation `json:"violations"`
}

// UpgradeReport is the complete result of a single-slot upgrade search.
type UpgradeReport struct {
	BuildID           int64                `json:"build_id"`
	BuildName         string               `json:"build_name"`
	Server            string               `json:"server"`
	ProfileLevel      int                  `json:"profile_level"`
	ProfileClass      string               `json:"profile_class"`
	Budget            int64                `json:"budget"`
	CurrentEval       BuildEval            `json:"current_eval"`
	CurrentViolations []ConditionViolation `json:"current_violations"`
	Suggestions       []UpgradeSuggestion  `json:"suggestions"`
	RejectedCount     int                  `json:"rejected_count"`
}

// EvaluateBuild computes item stats, distinct set piece counts, active set bonuses,
// and total stats for a 16-slot equipment map.
func EvaluateBuild(slots map[string]string, gd *data.GameData) BuildEval {
	eval := BuildEval{
		TotalStats:       map[string]int{},
		ItemStats:        map[string]int{},
		SetBonuses:       map[string]int{},
		SetCounts:        map[string]int{},
		ActiveSetBonuses: map[string]map[string]int{},
	}
	if gd == nil {
		return eval
	}

	// Build set lookup indexes by name and by item ID.
	setByName := make(map[string]data.ItemSet, len(gd.Sets))
	setByItemID := make(map[int]data.ItemSet)
	for _, s := range gd.Sets {
		setByName[strings.ToLower(strings.TrimSpace(s.Name))] = s
		for _, id := range s.ItemIDs {
			setByItemID[id] = s
		}
	}

	distinctSetItems := map[string]map[int]bool{}

	for _, slot := range AllSlots {
		rawName := strings.TrimSpace(slots[slot])
		if rawName == "" {
			continue
		}
		it, ok := gd.FindItem(rawName)
		if !ok {
			continue
		}

		for stat, val := range it.Stats {
			eval.ItemStats[stat] += val
			eval.TotalStats[stat] += val
		}

		var matchedSet data.ItemSet
		hasSet := false
		if it.SetName != "" {
			if s, ok := setByName[strings.ToLower(strings.TrimSpace(it.SetName))]; ok {
				matchedSet = s
				hasSet = true
			}
		}
		if !hasSet {
			if s, ok := setByItemID[it.ID]; ok {
				matchedSet = s
				hasSet = true
			}
		}
		if hasSet {
			if distinctSetItems[matchedSet.Name] == nil {
				distinctSetItems[matchedSet.Name] = map[int]bool{}
			}
			distinctSetItems[matchedSet.Name][it.ID] = true
		}
	}

	for _, s := range gd.Sets {
		ids := distinctSetItems[s.Name]
		count := len(ids)
		if count == 0 {
			continue
		}
		eval.SetCounts[s.Name] = count
		if count >= 2 {
			eval.TotalSetBonusCount += count - 1
			if bonus := highestSetBonus(s, count); len(bonus) > 0 {
				copied := make(map[string]int, len(bonus))
				for stat, val := range bonus {
					copied[stat] = val
					eval.SetBonuses[stat] += val
					eval.TotalStats[stat] += val
				}
				eval.ActiveSetBonuses[s.Name] = copied
			}
		}
	}

	return eval
}

func highestSetBonus(s data.ItemSet, count int) map[string]int {
	bestTier := 0
	var best map[string]int
	for k, bonus := range s.Bonuses {
		tier, err := strconv.Atoi(strings.TrimSpace(k))
		if err != nil || tier < 2 || tier > count {
			continue
		}
		if tier > bestTier {
			bestTier = tier
			best = bonus
		}
	}
	return best
}

// CheckBuildConditions validates level, class, trophy set-bonus cap, and stat conditions
// across every equipped item in the build.
func CheckBuildConditions(p store.Profile, slots map[string]string, eval BuildEval, gd *data.GameData) []ConditionViolation {
	var violations []ConditionViolation
	if gd == nil {
		return violations
	}

	for _, slot := range AllSlots {
		rawName := strings.TrimSpace(slots[slot])
		if rawName == "" {
			continue
		}
		it, ok := gd.FindItem(rawName)
		if !ok {
			continue
		}

		// Level check
		if p.Level > 0 && it.Level > p.Level {
			violations = append(violations, ConditionViolation{
				Slot:     slot,
				ItemName: it.Name,
				Kind:     "level",
				Message:  fmt.Sprintf("%s requires level %d (profile is %d)", it.Name, it.Level, p.Level),
			})
		}

		// Class restriction check
		if len(it.ClassRestrictions) > 0 && strings.TrimSpace(p.Class) != "" {
			allowed := false
			for _, cls := range it.ClassRestrictions {
				if strings.EqualFold(strings.TrimSpace(cls), strings.TrimSpace(p.Class)) {
					allowed = true
					break
				}
			}
			if !allowed {
				violations = append(violations, ConditionViolation{
					Slot:     slot,
					ItemName: it.Name,
					Kind:     "class",
					Message:  fmt.Sprintf("%s is restricted to %s (profile is %s)", it.Name, strings.Join(it.ClassRestrictions, "/"), p.Class),
				})
			}
		}

		// Trophy / Set-bonus cap check (< 2 set bonus for Nomad/Shaker)
		maxSetBonus := 0
		if it.Conditions != nil && it.Conditions.MaxSetBonus > 0 {
			maxSetBonus = it.Conditions.MaxSetBonus
		} else {
			lowerName := strings.ToLower(it.Name)
			if lowerName == "nomad" || lowerName == "shaker" {
				maxSetBonus = 1
			}
		}
		if maxSetBonus > 0 && eval.TotalSetBonusCount > maxSetBonus {
			violations = append(violations, ConditionViolation{
				Slot:     slot,
				ItemName: it.Name,
				Kind:     "trophy_set_bonus",
				Message:  fmt.Sprintf("%s requires <= %d set bonus (build has %d)", it.Name, maxSetBonus, eval.TotalSetBonusCount),
			})
		}

		// Min/Max stat conditions
		if it.Conditions != nil {
			for stat, minVal := range it.Conditions.MinStats {
				if eval.TotalStats[stat] < minVal {
					violations = append(violations, ConditionViolation{
						Slot:     slot,
						ItemName: it.Name,
						Kind:     "min_stat",
						Message:  fmt.Sprintf("%s requires %s >= %d (build has %d)", it.Name, stat, minVal, eval.TotalStats[stat]),
					})
				}
			}
			for stat, maxVal := range it.Conditions.MaxStats {
				if eval.TotalStats[stat] > maxVal {
					violations = append(violations, ConditionViolation{
						Slot:     slot,
						ItemName: it.Name,
						Kind:     "max_stat",
						Message:  fmt.Sprintf("%s requires %s <= %d (build has %d)", it.Name, stat, maxVal, eval.TotalStats[stat]),
					})
				}
			}
		}
	}

	return violations
}

// FindUpgrades searches for safe, high-ROI single-slot upgrades under budget without
// breaking set bonuses or violating item/trophy conditions.
func (s *Service) FindUpgrades(p store.Profile, gd *data.GameData, gb store.GoalBuild, opts UpgradeOptions) (UpgradeReport, error) {
	budget := opts.MaxBudget
	if budget <= 0 {
		budget = p.Budget
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 15
	}

	currentEval := EvaluateBuild(gb.Slots, gd)
	currentViolations := CheckBuildConditions(p, gb.Slots, currentEval, gd)

	report := UpgradeReport{
		BuildID:           gb.ID,
		BuildName:         gb.Name,
		Server:            p.Server,
		ProfileLevel:      p.Level,
		ProfileClass:      p.Class,
		Budget:            budget,
		CurrentEval:       currentEval,
		CurrentViolations: currentViolations,
		Suggestions:       []UpgradeSuggestion{},
	}

	if gd == nil {
		return report, nil
	}

	prices, err := s.store.LatestPrices(p.Server)
	if err != nil {
		return UpgradeReport{}, err
	}
	priceByName := make(map[string]store.PriceObservation, len(prices))
	for _, pr := range prices {
		priceByName[strings.ToLower(strings.TrimSpace(pr.ItemName))] = pr
	}

	targetSlots := AllSlots
	if strings.TrimSpace(opts.Slot) != "" {
		norm := NormalizeSlot(opts.Slot)
		switch norm {
		case "ring":
			targetSlots = []string{"ring1", "ring2"}
		case "dofus":
			targetSlots = []string{"dofus1", "dofus2", "dofus3", "dofus4", "dofus5", "dofus6"}
		case "":
			return report, fmt.Errorf("unknown slot %q", opts.Slot)
		default:
			targetSlots = []string{norm}
		}
	}

	for _, slot := range targetSlots {
		currentName := strings.TrimSpace(gb.Slots[slot])

		// Track items already equipped in other slots to avoid duplicate suggestions.
		equippedElsewhere := map[string]bool{}
		for otherSlot, name := range gb.Slots {
			if otherSlot == slot || strings.TrimSpace(name) == "" {
				continue
			}
			equippedElsewhere[strings.ToLower(strings.TrimSpace(name))] = true
		}

		for _, cand := range gd.Items {
			if cand.Type != "equipment" || !itemFitsSlot(cand.Slot, slot) {
				continue
			}
			if currentName != "" && strings.EqualFold(cand.Name, currentName) {
				continue
			}
			if equippedElsewhere[strings.ToLower(cand.Name)] {
				continue
			}

			cost, costSource, missingPrice := candidateCost(cand, gd, priceByName)
			if budget > 0 && !missingPrice && cost > budget {
				report.RejectedCount++
				continue
			}

			// Simulate swapping slot -> cand.Name
			afterSlots := make(map[string]string, len(gb.Slots)+1)
			for k, v := range gb.Slots {
				afterSlots[k] = v
			}
			afterSlots[slot] = cand.Name

			afterEval := EvaluateBuild(afterSlots, gd)
			netDelta := diffStatMaps(currentEval.TotalStats, afterEval.TotalStats)
			setDelta := diffStatMaps(currentEval.SetBonuses, afterEval.SetBonuses)
			violations := CheckBuildConditions(p, afterSlots, afterEval, gd)

			if len(violations) > 0 && !opts.IncludeUnsafe {
				report.RejectedCount++
				continue
			}

			scoreDelta := scoreStatDelta(netDelta, p.Elements)
			if scoreDelta <= 0 && !opts.IncludeUnsafe {
				continue
			}

			var warnings []string
			breaksAP := setDelta["ap"] < 0
			breaksMP := setDelta["mp"] < 0
			brokenSets := findLostBonusSets(currentEval.ActiveSetBonuses, afterEval.ActiveSetBonuses)

			if breaksAP {
				if len(brokenSets) > 0 {
					warnings = append(warnings, fmt.Sprintf("Breaks set AP bonus (%s: %d AP)", strings.Join(brokenSets, ", "), setDelta["ap"]))
				} else {
					warnings = append(warnings, fmt.Sprintf("Breaks set AP bonus (%d AP)", setDelta["ap"]))
				}
			}
			if breaksMP {
				if len(brokenSets) > 0 {
					warnings = append(warnings, fmt.Sprintf("Breaks set MP bonus (%s: %d MP)", strings.Join(brokenSets, ", "), setDelta["mp"]))
				} else {
					warnings = append(warnings, fmt.Sprintf("Breaks set MP bonus (%d MP)", setDelta["mp"]))
				}
			}
			if !breaksAP && !breaksMP && len(brokenSets) > 0 {
				warnings = append(warnings, fmt.Sprintf("Reduces set bonus (%s)", strings.Join(brokenSets, ", ")))
			}

			roi := 0.0
			if cost > 0 && scoreDelta > 0 {
				roi = scoreDelta / (float64(cost) / 100000.0)
			}

			report.Suggestions = append(report.Suggestions, UpgradeSuggestion{
				Slot:           slot,
				SlotLabel:      SlotLabel(slot),
				CurrentItem:    currentName,
				CandidateID:    cand.ID,
				CandidateName:  cand.Name,
				CandidateLevel: cand.Level,
				Cost:           cost,
				CostSource:     costSource,
				MissingPrice:   missingPrice,
				NetStatDelta:   netDelta,
				SetBonusDelta:  setDelta,
				ScoreDelta:     scoreDelta,
				ROIPer100k:     roi,
				Safe:           len(violations) == 0,
				BreaksSetAP:    breaksAP,
				BreaksSetMP:    breaksMP,
				Warnings:       warnings,
				Violations:     violations,
			})
		}
	}

	sort.Slice(report.Suggestions, func(i, j int) bool {
		a, b := report.Suggestions[i], report.Suggestions[j]
		if a.Safe != b.Safe {
			return a.Safe
		}
		aBreaks := a.BreaksSetAP || a.BreaksSetMP
		bBreaks := b.BreaksSetAP || b.BreaksSetMP
		if aBreaks != bBreaks {
			return !aBreaks
		}
		if a.ROIPer100k != b.ROIPer100k && (a.Cost > 0 && b.Cost > 0) {
			return a.ROIPer100k > b.ROIPer100k
		}
		if a.ScoreDelta != b.ScoreDelta {
			return a.ScoreDelta > b.ScoreDelta
		}
		if a.Cost != b.Cost {
			return a.Cost < b.Cost
		}
		return a.CandidateName < b.CandidateName
	})

	if len(report.Suggestions) > limit {
		report.Suggestions = report.Suggestions[:limit]
	}

	return report, nil
}

func itemFitsSlot(itemSlot, targetSlot string) bool {
	normItem := NormalizeSlot(itemSlot)
	if normItem == "" {
		return false
	}
	if normItem == targetSlot {
		return true
	}
	if normItem == "ring" && (targetSlot == "ring1" || targetSlot == "ring2") {
		return true
	}
	if normItem == "dofus" && strings.HasPrefix(targetSlot, "dofus") {
		return true
	}
	return false
}

func candidateCost(it data.Item, gd *data.GameData, priceByName map[string]store.PriceObservation) (int64, string, bool) {
	var buyPrice int64
	if pr, ok := priceByName[strings.ToLower(strings.TrimSpace(it.Name))]; ok {
		unit := pr.PriceUnit
		if unit <= 0 && pr.Price10 > 0 {
			unit = pr.Price10 / 10
		}
		if unit <= 0 && pr.Price100 > 0 {
			unit = pr.Price100 / 100
		}
		if unit > 0 {
			buyPrice = unit
		}
	}

	var craftCost int64
	hasCompleteCraft := false
	if recipe, ok := gd.FindRecipe(it.Name); ok && len(recipe.Ingredients) > 0 {
		allPriced := true
		var sum int64
		for _, ing := range recipe.Ingredients {
			pr, ok := priceByName[strings.ToLower(strings.TrimSpace(ing.ItemName))]
			if !ok {
				allPriced = false
				break
			}
			lm := economy.ComputeOptimalLotMix(ing.Qty, pr.PriceUnit, pr.Price10, pr.Price100)
			if lm.Missing {
				allPriced = false
				break
			}
			sum += lm.TotalCost
		}
		if allPriced {
			craftCost = sum
			hasCompleteCraft = true
		}
	}

	switch {
	case buyPrice > 0 && hasCompleteCraft:
		if craftCost < buyPrice {
			return craftCost, "craft", false
		}
		return buyPrice, "buy", false
	case buyPrice > 0:
		return buyPrice, "buy", false
	case hasCompleteCraft:
		return craftCost, "craft", false
	default:
		return 0, "unknown", true
	}
}

func diffStatMaps(before, after map[string]int) map[string]int {
	delta := map[string]int{}
	for k, v := range after {
		if d := v - before[k]; d != 0 {
			delta[k] = d
		}
	}
	for k, v := range before {
		if _, seen := after[k]; !seen && v != 0 {
			delta[k] = -v
		}
	}
	return delta
}

func findLostBonusSets(before, after map[string]map[string]int) []string {
	var lost []string
	for setName, bStats := range before {
		aStats := after[setName]
		for stat, bVal := range bStats {
			if aStats[stat] < bVal {
				lost = append(lost, setName)
				break
			}
		}
	}
	sort.Strings(lost)
	return lost
}

func scoreStatDelta(delta map[string]int, elements []string) float64 {
	primary := map[string]bool{}
	for _, el := range elements {
		switch strings.ToLower(strings.TrimSpace(el)) {
		case "fire", "intelligence":
			primary["intelligence"] = true
		case "earth", "strength":
			primary["strength"] = true
		case "water", "chance":
			primary["chance"] = true
		case "air", "agility":
			primary["agility"] = true
		}
	}

	score := 0.0
	for stat, val := range delta {
		if val == 0 {
			continue
		}
		weight := 0.25
		switch stat {
		case "ap":
			weight = 120
		case "mp":
			weight = 100
		case "range":
			weight = 35
		case "critical":
			weight = 15
		case "damage", "power":
			weight = 8
		case "strength", "intelligence", "chance", "agility":
			if primary[stat] {
				weight = 3.0
			} else {
				weight = 0.5
			}
		case "vitality":
			weight = 0.6
		case "wisdom":
			weight = 1.0
		case "prospection":
			weight = 0.5
		}
		score += float64(val) * weight
	}
	return score
}
