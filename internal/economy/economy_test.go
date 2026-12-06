package economy

import (
	"testing"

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
