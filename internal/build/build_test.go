package build

import (
	"context"
	"testing"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/store"
	"dofus-touch-companion/internal/vision"
)

type stubEquipmentExtractor struct {
	ext vision.EquipmentExtraction
}

func (s stubEquipmentExtractor) ExtractEquipment(_ context.Context, _ []byte) (vision.EquipmentExtraction, error) {
	return s.ext, nil
}

func TestParseBuildTextFull16Slots(t *testing.T) {
	gd := &data.GameData{
		Items: []data.Item{
			{ID: 2469, Name: "Gelano", Type: "equipment", Level: 60, Slot: "ring"},
			{ID: 9120, Name: "Coco Blop Ring", Type: "equipment", Level: 50, Slot: "ring"},
			{ID: 9121, Name: "Coco Blop Amulet", Type: "equipment", Level: 50, Slot: "amulet"},
			{ID: 7030, Name: "Ancestral Cape", Type: "equipment", Level: 114, Slot: "cape"},
		},
	}

	raw := `https://dofusfashionista.gg/touch/shared/abc123
Hat: Royal Gobball Headgear (Lv. 60)
Cape: ancestral cape
Amulet: coco blop amulet
Ring 1: gelano
Ring 2: Coco Blop Ring
Belt: Coco Blop Belt
Boots: Coco Blop Boots
Weapon: God Rod
Shield: Feudala Shield
Pet: Bwak Air
Dofus 1: Silver Dofus
Dofus 2: Cawwot Dofus
Dofus 3: Dokoko
Dofus 4: Shaker
Dofus 5: Nomad
Dofus 6: Acrobat`

	res := ParseBuildText(raw, gd)
	if res.MatchedCount != 16 {
		t.Fatalf("expected 16 matched slots, got %d (unmatched=%v)", res.MatchedCount, res.UnmatchedLines)
	}
	if res.Slots["cape"] != "Ancestral Cape" || res.Slots["ring1"] != "Gelano" || res.Slots["ring2"] != "Coco Blop Ring" {
		t.Fatalf("unexpected canonical slot mapping: %+v", res.Slots)
	}
	if res.TargetLevel != 114 {
		t.Fatalf("expected max matched item level 114, got %d", res.TargetLevel)
	}
}

func TestLoadCuratedTemplatesAllSixBreakpoints(t *testing.T) {
	cat, err := LoadTemplates("")
	if err != nil {
		t.Fatalf("LoadTemplates: %v", err)
	}
	expectedLevels := []int{60, 105, 130, 150, 180, 199}
	if len(cat.Templates) != len(expectedLevels) {
		t.Fatalf("expected %d templates, got %d", len(expectedLevels), len(cat.Templates))
	}
	for _, lvl := range expectedLevels {
		tpl, ok := cat.FindTemplate(string(rune('0'+lvl/100)) + "")
		_ = tpl
		_ = ok
	}
	for i, lvl := range expectedLevels {
		if cat.Templates[i].Level != lvl {
			t.Fatalf("template[%d] expected level %d, got %d", i, lvl, cat.Templates[i].Level)
		}
		if len(cat.Templates[i].Slots) != 16 {
			t.Fatalf("template %s expected 16 slots, got %d", cat.Templates[i].ID, len(cat.Templates[i].Slots))
		}
	}
}

func TestImportFromScreenshot(t *testing.T) {
	gd := &data.GameData{
		Items: []data.Item{
			{ID: 2469, Name: "Gelano", Type: "equipment", Level: 60, Slot: "ring"},
		},
	}
	res, err := ImportFromScreenshot(context.Background(), stubEquipmentExtractor{
		ext: vision.EquipmentExtraction{
			Slots: []vision.EquipmentSlotEntry{
				{Slot: "ring1", Name: "gelano"},
				{Slot: "hat", Name: "Royal Gobball Headgear"},
			},
		},
	}, []byte("png"), gd)
	if err != nil {
		t.Fatalf("ImportFromScreenshot: %v", err)
	}
	if res.MatchedCount != 2 || res.Slots["ring1"] != "Gelano" || res.Slots["hat"] != "Royal Gobball Headgear" {
		t.Fatalf("unexpected screenshot import: %+v", res)
	}
}

func TestPriceBuildConsolidatedLotMixOwnedAndOverrides(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	p, err := st.CreateProfile(store.Profile{
		Name:   "CraMain",
		Class:  "Cra",
		Level:  60,
		Server: "Talok",
		Budget: 15000,
	})
	if err != nil {
		t.Fatalf("CreateProfile: %v", err)
	}

	gd := &data.GameData{
		Items: []data.Item{
			{ID: 1, Name: "Gobball Headgear", Type: "equipment", Level: 20, Slot: "hat"},
			{ID: 2, Name: "Gobball Cape", Type: "equipment", Level: 20, Slot: "cape"},
			{ID: 3, Name: "Gelano", Type: "equipment", Level: 60, Slot: "ring"},
			{ID: 10, Name: "Gobball Wool", Type: "resource", Level: 10},
			{ID: 11, Name: "Gobball Leather", Type: "resource", Level: 10},
		},
		Recipes: []data.Recipe{
			{
				ResultID:   1,
				ResultName: "Gobball Headgear",
				Profession: "Tailor",
				Level:      20,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 10, ItemName: "Gobball Wool", Qty: 6},
					{ItemID: 11, ItemName: "Gobball Leather", Qty: 2},
				},
			},
			{
				ResultID:   2,
				ResultName: "Gobball Cape",
				Profession: "Tailor",
				Level:      20,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 10, ItemName: "Gobball Wool", Qty: 6},
				},
			},
		},
	}

	// Set HDV prices:
	// Gobball Headgear HDV = 12000k, Gobball Cape HDV = 8000k, Gelano HDV = 50000k
	// Gobball Wool: x1 = 500k, x10 = 3500k (cheaper than 10*500k = 5000k, and 6+6=12 total -> 1x10 + 2x1 = 4500k vs naive 6000k!)
	// Gobball Leather: x1 = 400k
	for _, obs := range []store.PriceObservation{
		{Server: "Talok", ItemID: 1, ItemName: "Gobball Headgear", PriceUnit: 12000},
		{Server: "Talok", ItemID: 2, ItemName: "Gobball Cape", PriceUnit: 8000},
		{Server: "Talok", ItemID: 3, ItemName: "Gelano", PriceUnit: 50000},
		{Server: "Talok", ItemID: 10, ItemName: "Gobball Wool", PriceUnit: 500, Price10: 3500},
		{Server: "Talok", ItemID: 11, ItemName: "Gobball Leather", PriceUnit: 400},
	} {
		if _, err := st.AddPriceObservation(obs); err != nil {
			t.Fatalf("AddPriceObservation %s: %v", obs.ItemName, err)
		}
	}

	gb, err := st.SaveGoalBuild(store.GoalBuild{
		ProfileID:   p.ID,
		Name:        "Starter Build",
		TargetLevel: 60,
		Slots: map[string]string{
			"hat":    "Gobball Headgear",
			"cape":   "Gobball Cape",
			"ring1":  "Gelano",
			"amulet": "Unpriced Amulet",
		},
	})
	if err != nil {
		t.Fatalf("SaveGoalBuild: %v", err)
	}

	svc := NewService(st)
	list, err := svc.PriceBuild(p, gd, gb)
	if err != nil {
		t.Fatalf("PriceBuild: %v", err)
	}

	// RemainingCost = Gelano(50000) + 12 Wool (1x10 @3500 + 2x1 @1000 = 4500) + 2 Leather (2x400 = 800) = 55300
	if list.RemainingCost != 55300 {
		t.Fatalf("expected RemainingCost 55300 (with x10 lot aggregation), got %d", list.RemainingCost)
	}
	if list.BudgetGap != 40300 {
		t.Fatalf("expected BudgetGap 40300 (55300 - 15000), got %d", list.BudgetGap)
	}
	if len(list.MissingPrices) != 1 || list.MissingPrices[0] != "Unpriced Amulet" {
		t.Fatalf("expected Unpriced Amulet missing, got %v", list.MissingPrices)
	}

	// Override hat to "buy" (e.g. FM'd piece) -> cape alone needs 6 Wool (6*500=3000) + hat buy (12000) + Gelano (50000) = 65000
	gb.ModeOverrides["hat"] = "buy"
	listBuyOverride, err := svc.PriceBuild(p, gd, gb)
	if err != nil {
		t.Fatalf("PriceBuild override: %v", err)
	}
	if listBuyOverride.RemainingCost != 65000 {
		t.Fatalf("expected RemainingCost 65000 with hat buy override, got %d", listBuyOverride.RemainingCost)
	}

	// Mark Gelano ("ring1") and Cape ("cape") as Already Owned -> only hat buy (12000) remains
	gb.OwnedSlots["ring1"] = true
	gb.OwnedSlots["cape"] = true
	listOwned, err := svc.PriceBuild(p, gd, gb)
	if err != nil {
		t.Fatalf("PriceBuild owned: %v", err)
	}
	if listOwned.RemainingCost != 12000 || listOwned.BudgetGap != 0 {
		t.Fatalf("expected RemainingCost 12000 and BudgetGap 0, got %d / %d", listOwned.RemainingCost, listOwned.BudgetGap)
	}
	if len(listOwned.CraftMaterials) != 0 {
		t.Fatalf("expected 0 craft materials when all crafted pieces are owned or overridden to buy, got %+v", listOwned.CraftMaterials)
	}

	// PinAndSync adds missing prices to watchlist
	_, added, err := svc.PinAndSync(p, gd, gb.ID)
	if err != nil {
		t.Fatalf("PinAndSync: %v", err)
	}
	if len(added) != 1 || added[0] != "Unpriced Amulet" {
		t.Fatalf("expected Unpriced Amulet added to watchlist, got %v", added)
	}
}
