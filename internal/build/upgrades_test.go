package build

import (
	"path/filepath"
	"strings"
	"testing"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/store"
)

func openTestStore(t *testing.T) (*store.Store, store.Profile) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	p, err := st.CreateProfile(store.Profile{
		Name:     "TestCra",
		Class:    "Cra",
		Elements: []string{"fire", "air"},
		Level:    120,
		Server:   "Talok",
		Budget:   500000,
	})
	if err != nil {
		t.Fatalf("CreateProfile: %v", err)
	}
	return st, p
}

func testUpgradeGameData() *data.GameData {
	return &data.GameData{
		Game:          "dofus-touch",
		SchemaVersion: 1,
		Items: []data.Item{
			// Gobball Set (5 pieces)
			{ID: 2414, Name: "Gobball Amulet", Type: "equipment", Level: 20, Slot: "amulet", SetName: "Gobball Set", Stats: map[string]int{"strength": 15, "intelligence": 15, "vitality": 20}},
			{ID: 2416, Name: "Gobball Cape", Type: "equipment", Level: 20, Slot: "cape", SetName: "Gobball Set", Stats: map[string]int{"strength": 20, "intelligence": 20, "vitality": 25}},
			{ID: 2419, Name: "Gobball Headgear", Type: "equipment", Level: 20, Slot: "hat", SetName: "Gobball Set", Stats: map[string]int{"strength": 25, "intelligence": 25, "vitality": 30}},
			{ID: 2422, Name: "Gobball Ring", Type: "equipment", Level: 20, Slot: "ring", SetName: "Gobball Set", Stats: map[string]int{"vitality": 20, "wisdom": 5}},
			{ID: 2425, Name: "Gobball Boots", Type: "equipment", Level: 20, Slot: "boots", SetName: "Gobball Set", Stats: map[string]int{"vitality": 25, "strength": 10}},

			// Prespic Set (2 pieces)
			{ID: 2543, Name: "Prespic Cloak", Type: "equipment", Level: 38, Slot: "cape", SetName: "Prespic Set", Stats: map[string]int{"wisdom": 25, "reflect": 4}},
			{ID: 2544, Name: "Prespic Hat", Type: "equipment", Level: 38, Slot: "hat", SetName: "Prespic Set", Stats: map[string]int{"wisdom": 30, "damage": 4}},

			// Coco Blop Set (3 pieces for testing)
			{ID: 9120, Name: "Coco Blop Ring", Type: "equipment", Level: 50, Slot: "ring", SetName: "Coco Blop Set", Stats: map[string]int{"agility": 25, "vitality": 35, "wisdom": 10}},
			{ID: 9121, Name: "Coco Blop Amulet", Type: "equipment", Level: 50, Slot: "amulet", SetName: "Coco Blop Set", Stats: map[string]int{"ap": 1, "agility": 20, "vitality": 30}},
			{ID: 9122, Name: "Coco Blop Belt", Type: "equipment", Level: 50, Slot: "belt", SetName: "Coco Blop Set", Stats: map[string]int{"agility": 20, "vitality": 30, "wisdom": 10}},

			// Standalone & Condition-gated items
			{ID: 2469, Name: "Gelano", Type: "equipment", Level: 60, Slot: "ring", Stats: map[string]int{"ap": 1}},
			{ID: 2550, Name: "Caracap", Type: "equipment", Level: 60, Slot: "hat", Stats: map[string]int{"ap": 1}},
			{ID: 2551, Name: "Limbo Wand", Type: "equipment", Level: 105, Slot: "weapon", Stats: map[string]int{"ap": 1, "mp": 1, "intelligence": 40}, Conditions: &data.ItemConditions{MinStats: map[string]int{"intelligence": 150}}},
			{ID: 9901, Name: "Iop-Only Helm", Type: "equipment", Level: 50, Slot: "hat", Stats: map[string]int{"ap": 1, "strength": 100}, ClassRestrictions: []string{"Iop"}},
			{ID: 9902, Name: "Endgame Crown", Type: "equipment", Level: 200, Slot: "hat", Stats: map[string]int{"ap": 1, "intelligence": 100, "vitality": 300}},
			{ID: 9903, Name: "Budget Fire Hat", Type: "equipment", Level: 60, Slot: "hat", Stats: map[string]int{"intelligence": 60, "vitality": 100}},
			{ID: 9904, Name: "Expensive Fire Hat", Type: "equipment", Level: 60, Slot: "hat", Stats: map[string]int{"intelligence": 70, "vitality": 120}},
			{ID: 9905, Name: "Intel Staff", Type: "equipment", Level: 60, Slot: "weapon", Stats: map[string]int{"intelligence": 160}},

			// Trophies
			{ID: 15601, Name: "Shaker", Type: "equipment", Level: 100, Slot: "dofus", Stats: map[string]int{"ap": 1}, Conditions: &data.ItemConditions{MaxSetBonus: 1}},
			{ID: 15602, Name: "Nomad", Type: "equipment", Level: 100, Slot: "dofus", Stats: map[string]int{"mp": 1}, Conditions: &data.ItemConditions{MaxSetBonus: 1}},
			{ID: 15603, Name: "Acrobat", Type: "equipment", Level: 50, Slot: "dofus", Stats: map[string]int{"agility": 30}},
		},
		Sets: []data.ItemSet{
			{
				ID:      1,
				Name:    "Gobball Set",
				Level:   20,
				ItemIDs: []int{2414, 2416, 2419, 2422, 2425},
				Bonuses: map[string]map[string]int{
					"2": {"strength": 10, "intelligence": 10},
					"4": {"strength": 30, "intelligence": 30, "vitality": 40},
					"5": {"ap": 1, "strength": 50, "intelligence": 50},
				},
			},
			{
				ID:      2,
				Name:    "Prespic Set",
				Level:   38,
				ItemIDs: []int{2543, 2544},
				Bonuses: map[string]map[string]int{
					"2": {"wisdom": 20, "damage": 5},
				},
			},
			{
				ID:      3,
				Name:    "Coco Blop Set",
				Level:   50,
				ItemIDs: []int{9120, 9121, 9122},
				Bonuses: map[string]map[string]int{
					"2": {"agility": 20, "vitality": 40},
					"3": {"agility": 30, "vitality": 60, "damage": 5},
				},
			},
		},
	}
}

func TestSetBonusDeltaAndAPBreakWarning(t *testing.T) {
	st, p := openTestStore(t)
	gd := testUpgradeGameData()
	svc := NewService(st)

	// 5-piece Gobball Set grants +1 AP, +50 str, +50 int.
	// Replacing Gobball Headgear (+25 int, +25 str, +30 vit) with Budget Fire Hat (+60 int, +100 vit)
	// drops Gobball Set from 5->4 pieces: loses 5pc (+1 AP, +50 int, +50 str) and falls back to 4pc (+30 int, +30 str, +40 vit).
	gb := store.GoalBuild{
		ProfileID:   p.ID,
		Name:        "Gobball 5pc",
		TargetLevel: 60,
		Slots: map[string]string{
			"amulet": "Gobball Amulet",
			"cape":   "Gobball Cape",
			"hat":    "Gobball Headgear",
			"ring1":  "Gobball Ring",
			"boots":  "Gobball Boots",
		},
	}

	report, err := svc.FindUpgrades(p, gd, gb, UpgradeOptions{
		Slot:          "hat",
		IncludeUnsafe: true,
	})
	if err != nil {
		t.Fatalf("FindUpgrades: %v", err)
	}

	var found *UpgradeSuggestion
	for i := range report.Suggestions {
		if report.Suggestions[i].CandidateName == "Budget Fire Hat" {
			found = &report.Suggestions[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected Budget Fire Hat in suggestions, got %+v", report.Suggestions)
	}
	if !found.BreaksSetAP {
		t.Fatalf("expected BreaksSetAP=true when dropping Gobball 5pc")
	}
	if found.SetBonusDelta["ap"] != -1 {
		t.Fatalf("expected SetBonusDelta[ap] = -1, got %d", found.SetBonusDelta["ap"])
	}
	// Net intelligence: -25 (item) + 60 (new item) + (30 - 50) (set) = +15
	if found.NetStatDelta["intelligence"] != 15 {
		t.Fatalf("expected NetStatDelta[intelligence] = 15, got %d", found.NetStatDelta["intelligence"])
	}
	if len(found.Warnings) == 0 || !strings.Contains(strings.ToLower(found.Warnings[0]), "ap") {
		t.Fatalf("expected AP break warning, got %v", found.Warnings)
	}
}

func TestSetBonusGainIncludedInNetDelta(t *testing.T) {
	st, p := openTestStore(t)
	gd := testUpgradeGameData()
	svc := NewService(st)

	// Prespic Cloak equipped; equipping Prespic Hat activates 2pc Prespic Set (+20 wis, +5 damage).
	gb := store.GoalBuild{
		ProfileID:   p.ID,
		Name:        "Prespic 1pc",
		TargetLevel: 50,
		Slots: map[string]string{
			"cape": "Prespic Cloak",
		},
	}

	report, err := svc.FindUpgrades(p, gd, gb, UpgradeOptions{Slot: "hat"})
	if err != nil {
		t.Fatalf("FindUpgrades: %v", err)
	}

	var found *UpgradeSuggestion
	for i := range report.Suggestions {
		if report.Suggestions[i].CandidateName == "Prespic Hat" {
			found = &report.Suggestions[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected Prespic Hat in suggestions")
	}
	if found.SetBonusDelta["wisdom"] != 20 || found.SetBonusDelta["damage"] != 5 {
		t.Fatalf("unexpected SetBonusDelta: %+v", found.SetBonusDelta)
	}
	// Item (+30 wis, +4 dmg) + Set (+20 wis, +5 dmg) = +50 wis, +9 dmg
	if found.NetStatDelta["wisdom"] != 50 || found.NetStatDelta["damage"] != 9 {
		t.Fatalf("unexpected NetStatDelta: %+v", found.NetStatDelta)
	}
}

func TestTrophySetBonusConditionEnforcement(t *testing.T) {
	st, p := openTestStore(t)
	gd := testUpgradeGameData()
	svc := NewService(st)

	// Build has Nomad (<2 set bonus) + 2pc Coco Blop (1 set bonus = OK).
	// Equipping a 3rd Coco Blop piece (Coco Blop Belt -> 2 set bonuses) MUST be rejected.
	// Equipping a 2nd Prespic piece (Prespic Hat -> 1+1 = 2 set bonuses) MUST also be rejected.
	gb := store.GoalBuild{
		ProfileID:   p.ID,
		Name:        "Nomad + 2pc Blop",
		TargetLevel: 105,
		Slots: map[string]string{
			"ring1":  "Coco Blop Ring",
			"amulet": "Coco Blop Amulet",
			"cape":   "Prespic Cloak",
			"dofus1": "Nomad",
		},
	}

	// Safe-only search for belt: Coco Blop Belt must NOT appear.
	beltReport, err := svc.FindUpgrades(p, gd, gb, UpgradeOptions{Slot: "belt"})
	if err != nil {
		t.Fatalf("FindUpgrades belt: %v", err)
	}
	for _, s := range beltReport.Suggestions {
		if s.CandidateName == "Coco Blop Belt" {
			t.Fatalf("expected Coco Blop Belt to be rejected due to Nomad <2 set bonus")
		}
	}

	// IncludeUnsafe=true must surface Coco Blop Belt with trophy_set_bonus violation.
	unsafeBelt, err := svc.FindUpgrades(p, gd, gb, UpgradeOptions{Slot: "belt", IncludeUnsafe: true})
	if err != nil {
		t.Fatalf("FindUpgrades belt unsafe: %v", err)
	}
	var blopBelt *UpgradeSuggestion
	for i := range unsafeBelt.Suggestions {
		if unsafeBelt.Suggestions[i].CandidateName == "Coco Blop Belt" {
			blopBelt = &unsafeBelt.Suggestions[i]
			break
		}
	}
	if blopBelt == nil || blopBelt.Safe {
		t.Fatalf("expected Coco Blop Belt marked Safe=false, got %+v", blopBelt)
	}
	if len(blopBelt.Violations) == 0 || blopBelt.Violations[0].Kind != "trophy_set_bonus" {
		t.Fatalf("expected trophy_set_bonus violation, got %+v", blopBelt.Violations)
	}

	// Safe-only search for hat: Prespic Hat (completing 2nd 2pc set) must NOT appear.
	hatReport, err := svc.FindUpgrades(p, gd, gb, UpgradeOptions{Slot: "hat"})
	if err != nil {
		t.Fatalf("FindUpgrades hat: %v", err)
	}
	for _, s := range hatReport.Suggestions {
		if s.CandidateName == "Prespic Hat" {
			t.Fatalf("expected Prespic Hat to be rejected due to Nomad <2 set bonus")
		}
	}

	// Equipping Shaker into a build that already has 2 set bonuses (3pc Coco Blop) must be rejected.
	gbTwoBonuses := store.GoalBuild{
		ProfileID:   p.ID,
		Name:        "3pc Blop",
		TargetLevel: 105,
		Slots: map[string]string{
			"ring1":  "Coco Blop Ring",
			"amulet": "Coco Blop Amulet",
			"belt":   "Coco Blop Belt",
		},
	}
	dofusReport, err := svc.FindUpgrades(p, gd, gbTwoBonuses, UpgradeOptions{Slot: "dofus1"})
	if err != nil {
		t.Fatalf("FindUpgrades dofus1: %v", err)
	}
	for _, s := range dofusReport.Suggestions {
		if s.CandidateName == "Shaker" || s.CandidateName == "Nomad" {
			t.Fatalf("expected %s to be rejected when build already has 2 set bonuses", s.CandidateName)
		}
	}
}

func TestLevelClassAndMinStatConditions(t *testing.T) {
	st, p := openTestStore(t)
	gd := testUpgradeGameData()
	svc := NewService(st)

	gb := store.GoalBuild{
		ProfileID:   p.ID,
		Name:        "Condition Check",
		TargetLevel: 120,
		Slots: map[string]string{
			"ring1": "Gelano",
		},
	}

	// Safe hat search: Iop-Only Helm (class) and Endgame Crown (level 200 > 120) must be rejected.
	hatReport, err := svc.FindUpgrades(p, gd, gb, UpgradeOptions{Slot: "hat"})
	if err != nil {
		t.Fatalf("FindUpgrades hat: %v", err)
	}
	for _, s := range hatReport.Suggestions {
		if s.CandidateName == "Iop-Only Helm" || s.CandidateName == "Endgame Crown" {
			t.Fatalf("expected %s to be rejected by class/level condition", s.CandidateName)
		}
	}

	// Limbo Wand requires intelligence >= 150.
	// With empty hat (total int = 40 from Limbo Wand itself < 150), Limbo Wand must be rejected.
	weaponReport, err := svc.FindUpgrades(p, gd, gb, UpgradeOptions{Slot: "weapon"})
	if err != nil {
		t.Fatalf("FindUpgrades weapon: %v", err)
	}
	for _, s := range weaponReport.Suggestions {
		if s.CandidateName == "Limbo Wand" {
			t.Fatalf("expected Limbo Wand to be rejected when intelligence < 150")
		}
	}

	// With enough intelligence on other slots (Gobball 4pc + Budget Fire Hat = 15+20+60+30 = 125 + 40 from Limbo = 165 >= 150),
	// Limbo Wand is allowed.
	gbHighInt := store.GoalBuild{
		ProfileID:   p.ID,
		Name:        "High Int",
		TargetLevel: 120,
		Slots: map[string]string{
			"hat":    "Budget Fire Hat", // 60 int
			"amulet": "Gobball Amulet",  // 15 int
			"cape":   "Gobball Cape",    // 20 int
			"ring1":  "Gobball Ring",    // 0 int
			"boots":  "Gobball Boots",   // 0 int (+30 int from 4pc Gobball = 125 int before weapon)
		},
	}
	weaponReportOK, err := svc.FindUpgrades(p, gd, gbHighInt, UpgradeOptions{Slot: "weapon"})
	if err != nil {
		t.Fatalf("FindUpgrades weapon high int: %v", err)
	}
	foundLimbo := false
	for _, s := range weaponReportOK.Suggestions {
		if s.CandidateName == "Limbo Wand" {
			foundLimbo = true
			break
		}
	}
	if !foundLimbo {
		t.Fatalf("expected Limbo Wand to be allowed when intelligence >= 150")
	}
}

func TestBudgetFilterAndROIRanking(t *testing.T) {
	st, p := openTestStore(t)
	gd := testUpgradeGameData()
	svc := NewService(st)

	// Record HDV prices: Budget Fire Hat = 100k, Expensive Fire Hat = 800k (over 500k budget).
	for _, obs := range []struct {
		name string
		unit int64
	}{
		{"Budget Fire Hat", 100000},
		{"Expensive Fire Hat", 800000},
		{"Caracap", 250000},
	} {
		if _, err := st.AddPriceObservation(store.PriceObservation{
			Server:    p.Server,
			ItemName:  obs.name,
			PriceUnit: obs.unit,
		}); err != nil {
			t.Fatalf("AddPriceObservation: %v", err)
		}
	}

	gb := store.GoalBuild{
		ProfileID:   p.ID,
		Name:        "Budget Test",
		TargetLevel: 120,
		Slots:       map[string]string{},
	}

	report, err := svc.FindUpgrades(p, gd, gb, UpgradeOptions{
		Slot:      "hat",
		MaxBudget: 500000,
	})
	if err != nil {
		t.Fatalf("FindUpgrades: %v", err)
	}

	for _, s := range report.Suggestions {
		if s.CandidateName == "Expensive Fire Hat" {
			t.Fatalf("expected Expensive Fire Hat (800k) to be excluded under 500k budget")
		}
	}
	if len(report.Suggestions) == 0 {
		t.Fatalf("expected at least one priced hat suggestion")
	}
	// Budget Fire Hat (score 240 / 1.0 = 240 ROI/100k) should outrank Caracap (score 120 / 2.5 = 48 ROI/100k).
	if report.Suggestions[0].CandidateName != "Budget Fire Hat" {
		t.Fatalf("expected Budget Fire Hat ranked #1 by ROI, got %s", report.Suggestions[0].CandidateName)
	}
}
