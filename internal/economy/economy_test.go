package economy

import (
	"testing"
	"time"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/store"
)

func TestAnalyzeCraftsAndRankFarmSpots(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	gd := &data.GameData{
		Items: []data.Item{
			{ID: 384, Name: "Gobball Wool"},
			{ID: 385, Name: "Gobball Horn"},
			{ID: 312, Name: "Iron"},
			{ID: 2414, Name: "Gobball Amulet"},
		},
		Recipes: []data.Recipe{
			{
				ResultID:   2414,
				ResultName: "Gobball Amulet",
				Profession: "Jeweller",
				Level:      20,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 384, ItemName: "Gobball Wool", Qty: 6},
					{ItemID: 385, ItemName: "Gobball Horn", Qty: 4},
					{ItemID: 312, ItemName: "Iron", Qty: 2},
				},
			},
		},
		Zones: []data.Zone{
			{ID: "z1", Name: "Zone 1", MinLevel: 1, MaxLevel: 20, BaseKamasHr: 10000, BaseXPHr: 40000},
			{ID: "z2", Name: "Zone 2", MinLevel: 20, MaxLevel: 50, BaseKamasHr: 30000, BaseXPHr: 100000},
		},
	}

	svc := NewService(s)
	_, _ = svc.SetPrice("Talok", "Gobball Wool", 100, 0, 0, gd)
	_, _ = svc.SetPrice("Talok", "Gobball Horn", 150, 0, 0, gd)
	_, _ = svc.SetPrice("Talok", "Iron", 200, 0, 0, gd)
	_, _ = svc.SetPrice("Talok", "Gobball Amulet", 5000, 0, 0, gd)

	crafts, err := svc.AnalyzeCrafts("Talok", gd)
	if err != nil {
		t.Fatal(err)
	}
	if len(crafts) != 1 {
		t.Fatalf("expected 1 craft, got %d", len(crafts))
	}
	// Cost = 6*100 + 4*150 + 2*200 = 1600; fee = 2% of 5000 = 100; net = 5000 - 100 - 1600 = 3300
	if crafts[0].IngredientCost != 1600 || crafts[0].ListingFee != 100 || crafts[0].NetProfit != 3300 {
		t.Fatalf("unexpected craft analysis: %+v", crafts[0])
	}

	spots := RankFarmSpots(store.Profile{Level: 25, BonusPack: true, Wisdom: 100, Prospection: 100}, gd)
	if len(spots) != 2 || spots[0].ZoneID != "z2" || !spots[0].InBracket {
		t.Fatalf("unexpected farm spots: %+v", spots)
	}
}

func TestComputeOptimalLotMix(t *testing.T) {
	// Case 1: Mixed x10 + x1 (need 13, p1=100, p10=800 -> 1x10 + 3x1 = 1100)
	m1 := ComputeOptimalLotMix(13, 100, 800, 0)
	if m1.Missing || m1.Count10 != 1 || m1.Count1 != 3 || m1.TotalCost != 1100 || m1.LeftoverQty != 0 {
		t.Fatalf("unexpected lot mix 13: %+v", m1)
	}

	// Case 2: Overbuying x10 is cheaper than 9x1 (need 9, p1=100, p10=800 -> 1x10 = 800, leftover 1)
	m2 := ComputeOptimalLotMix(9, 100, 800, 0)
	if m2.Count10 != 1 || m2.Count1 != 0 || m2.TotalCost != 800 || m2.LeftoverQty != 1 {
		t.Fatalf("expected overbuy x10 for qty=9, got %+v", m2)
	}

	// Case 3: Missing x1, fallback to x10
	m3 := ComputeOptimalLotMix(5, 0, 750, 0)
	if m3.Missing || m3.Count10 != 1 || m3.TotalCost != 750 || m3.LeftoverQty != 5 {
		t.Fatalf("expected x10 fallback, got %+v", m3)
	}

	// Case 4: x100 + x10 + x1 (need 112, p1=20, p10=150, p100=1200 -> 1x100 + 1x10 + 2x1 = 1390)
	m4 := ComputeOptimalLotMix(112, 20, 150, 1200)
	if m4.Count100 != 1 || m4.Count10 != 1 || m4.Count1 != 2 || m4.TotalCost != 1390 {
		t.Fatalf("unexpected lot mix 112: %+v", m4)
	}

	// Case 5: No prices -> Missing
	m5 := ComputeOptimalLotMix(5, 0, 0, 0)
	if !m5.Missing {
		t.Fatalf("expected Missing=true when all lot prices are 0")
	}
}

func TestFreshnessBadge(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	if got := FreshnessBadge(now.Add(-2*time.Hour).Format(time.RFC3339), now); got != "fresh" {
		t.Fatalf("expected fresh, got %q", got)
	}
	if got := FreshnessBadge(now.Add(-72*time.Hour).Format(time.RFC3339), now); got != "aging" {
		t.Fatalf("expected aging, got %q", got)
	}
	if got := FreshnessBadge(now.Add(-10*24*time.Hour).Format(time.RFC3339), now); got != "stale" {
		t.Fatalf("expected stale, got %q", got)
	}
	if got := FreshnessBadge("", now); got != "missing" {
		t.Fatalf("expected missing, got %q", got)
	}
}

func TestCraftROIOptionsTaxBreakevenAndChecklist(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	gd := &data.GameData{
		Items: []data.Item{
			{ID: 1, Name: "Gobball Wool", Type: "resource"},
			{ID: 2, Name: "Gobball Leather", Type: "resource"},
			{ID: 3, Name: "Ash Wood", Type: "resource"},
			{ID: 10, Name: "Gobball Cape", Type: "equipment"},
			{ID: 11, Name: "Recall Potion", Type: "consumable"},
		},
		Recipes: []data.Recipe{
			{
				ResultID:   10,
				ResultName: "Gobball Cape",
				Profession: "Tailor",
				Level:      20,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 1, ItemName: "Gobball Wool", Qty: 10},
					{ItemID: 2, ItemName: "Gobball Leather", Qty: 4},
				},
			},
			{
				ResultID:   11,
				ResultName: "Recall Potion",
				Profession: "Alchemist",
				Level:      10,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 1, ItemName: "Gobball Wool", Qty: 1},
					{ItemID: 3, ItemName: "Ash Wood", Qty: 2},
				},
			},
		},
	}

	svc := NewService(s)
	// For qty=5 Gobball Cape: needs 50 Wool (5*x10=5*800=4000) + 20 Leather (2*x10=2*1500=3000) = 7000
	_, _ = svc.SetPrice("Talok", "Gobball Wool", 100, 800, 0, gd)
	_, _ = svc.SetPrice("Talok", "Gobball Leather", 200, 1500, 0, gd)
	_, _ = svc.SetPrice("Talok", "Gobball Cape", 3000, 0, 0, gd)

	prof := store.Profile{
		Server:      "Talok",
		Professions: []string{"Tailor"},
		Budget:      10000,
	}

	crafts, err := svc.AnalyzeCraftsWithOptions(prof, gd, CraftFilter{
		Qty:               5,
		OnlyMyProfessions: true,
		WithinBudget:      true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(crafts) != 1 || crafts[0].ResultName != "Gobball Cape" {
		t.Fatalf("expected only Gobball Cape matching Tailor & budget, got %+v", crafts)
	}
	c := crafts[0]
	// Total sell = 5 * 3000 = 15000; 2% fee = 300; 1% mod fee = 150; capital = 7000 + 300 = 7300; net = 15000 - 300 - 7000 = 7700
	if c.IngredientCost != 7000 || c.ListingFee != 300 || c.ModFeeEstimate != 150 || c.CapitalRequired != 7300 || c.NetProfit != 7700 {
		t.Fatalf("unexpected qty=5 tax/capital math: %+v", c)
	}
	if c.ItemTag != "gear" || c.Freshness != "fresh" || !c.MatchesProfession || !c.WithinBudget {
		t.Fatalf("unexpected tags/flags: %+v", c)
	}
	if c.BreakevenPrice <= 0 || len(c.ShoppingList) != 2 || len(c.SharedIngredients) != 1 {
		t.Fatalf("expected breakeven, shopping list, and shared ingredient (Gobball Wool), got %+v", c)
	}

	// Checklist should report Ash Wood and Recall Potion as missing
	checklist, err := svc.BuildPriceCheckChecklist(prof, gd)
	if err != nil {
		t.Fatal(err)
	}
	if len(checklist) != 2 {
		t.Fatalf("expected 2 missing items in checklist, got %+v", checklist)
	}
}

func TestFarmROIEngineDynamicPricesBonusPackAndSessionSpeed(t *testing.T) {
	if r := EffectiveDropRate(0.20, 100, 100, false); r != 0.20 {
		t.Fatalf("expected 0.20 at 100 PP without Bonus Pack, got %v", r)
	}
	if r := EffectiveDropRate(0.20, 100, 100, true); r != 0.50 {
		t.Fatalf("expected 0.50 at 100 PP with Bonus Pack (+150%%), got %v", r)
	}
	if r := EffectiveDropRate(0.20, 100, 120, true); r != 0 {
		t.Fatalf("expected 0 when PP < PPThreshold, got %v", r)
	}
	if r := EffectiveDropRate(0.60, 200, 100, true); r != 1.0 {
		t.Fatalf("expected cap at 1.0, got %v", r)
	}

	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	prof, err := s.CreateProfile(store.Profile{
		Name:        "FarmTester",
		Class:       "Cra",
		Level:       30,
		Server:      "Talok",
		Wisdom:      100,
		Prospection: 100,
		BonusPack:   true,
	})
	if err != nil {
		t.Fatal(err)
	}

	gd := &data.GameData{
		Game:          "dofus-touch",
		SchemaVersion: 1,
		Items: []data.Item{
			{ID: 384, Name: "Gobball Wool", Type: "resource", Level: 10},
		},
		Monsters: []data.Monster{
			{
				ID:          204,
				Name:        "Gobball",
				Level:       22,
				ZoneID:      "gobball-corner",
				Zone:        "Tainela / Gobball Corner",
				SubAreas:    []string{"Tainela"},
				HP:          210,
				AP:          6,
				MP:          3,
				Resistances: map[string]int{"neutral": 0, "earth": 0, "fire": 0, "water": 0, "air": 0},
				Drops: []data.MonsterDrop{
					{ItemID: 384, ItemName: "Gobball Wool", BaseRate: 0.40, PPThreshold: 100},
				},
			},
		},
		Zones: []data.Zone{
			{
				ID:                 "gobball-corner",
				Name:               "Tainela / Gobball Corner",
				SubAreas:           []string{"Tainela"},
				MinLevel:           20,
				MaxLevel:           50,
				BaseKamasHr:        10000,
				BaseXPHr:           100000,
				AvgGroupSize:       2.0,
				DefaultFightsPerHr: 20.0,
			},
		},
	}

	svc := NewService(s)

	// 1. Without HDV prices, falls back to baseline * dropMult (2.5x Bonus Pack)
	spots0, err := svc.RankFarmSpots(prof, gd)
	if err != nil || len(spots0) != 1 {
		t.Fatalf("RankFarmSpots baseline: %+v, err=%v", spots0, err)
	}
	if spots0[0].PriceSource != "baseline" || spots0[0].KamasPerHr != 25000 || spots0[0].XPPerHr != 500000 {
		t.Fatalf("unexpected baseline/bonus-pack math: %+v", spots0[0])
	}

	// 2. Record HDV price: Gobball Wool = 100k.
	// EffectiveRate = min(1.0, 0.40 * 2.5) = 1.0 -> 100 * 0.98 = 98 k/kill -> * 2.0 avgGroup = 196 k/fight -> * 20 fights/hr = 3920 k/hr
	if _, err := svc.SetPrice("Talok", "Gobball Wool", 100, 0, 0, gd); err != nil {
		t.Fatal(err)
	}
	spots1, err := svc.RankFarmSpots(prof, gd)
	if err != nil {
		t.Fatal(err)
	}
	if spots1[0].PriceSource != "hdv" || spots1[0].SpeedSource != "default" || spots1[0].KamasPerHr != 3920 {
		t.Fatalf("unexpected HDV Farm ROI: %+v", spots1[0])
	}

	// 3. Log a timed session: 10 fights in 600s (10 min) = 60.0 fights/hr -> 196 * 60 = 11760 k/hr
	if _, err := s.AddFarmSession(store.FarmSession{
		ProfileID:   prof.ID,
		ZoneID:      "gobball-corner",
		ZoneName:    "Tainela / Gobball Corner",
		DurationSec: 600,
		FightsDone:  10,
	}); err != nil {
		t.Fatal(err)
	}
	spots2, err := svc.RankFarmSpots(prof, gd)
	if err != nil {
		t.Fatal(err)
	}
	if spots2[0].SpeedSource != "learned" || spots2[0].FightsPerHr != 60.0 || spots2[0].KamasPerHr != 11760 {
		t.Fatalf("expected learned fights/hr=60 and kamas/hr=11760, got %+v", spots2[0])
	}
}
