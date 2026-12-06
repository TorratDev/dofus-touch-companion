package importer

import (
	"context"
	"time"

	"dofus-touch-companion/internal/data"
)

// TouchSeedSource provides a curated, verified offline Dofus Touch dataset.
type TouchSeedSource struct{}

func (TouchSeedSource) Name() string { return "touch-seed-offline" }

func (TouchSeedSource) Fetch(_ context.Context, opts FetchOptions) (*data.GameData, error) {
	locale := opts.Locale
	if locale == "" {
		locale = "en"
	}

	return &data.GameData{
		Game:          "dofus-touch",
		GameVersion:   "3.14.3",
		Source:        "touch-seed-offline",
		ImportedAt:    time.Now().UTC().Format(time.RFC3339),
		Locale:        locale,
		SchemaVersion: 1,
		Professions: []data.Profession{
			{ID: 1, Name: "Alchemist", Category: "crafting"},
			{ID: 2, Name: "Baker", Category: "crafting"},
			{ID: 3, Name: "Jeweller", Category: "crafting"},
			{ID: 4, Name: "Shoemaker", Category: "crafting"},
			{ID: 5, Name: "Tailor", Category: "crafting"},
			{ID: 6, Name: "Blacksmith", Category: "crafting"},
			{ID: 7, Name: "Carver", Category: "crafting"},
			{ID: 8, Name: "Handyman", Category: "crafting"},
			{ID: 9, Name: "Miner", Category: "gathering"},
			{ID: 10, Name: "Lumberjack", Category: "gathering"},
			{ID: 11, Name: "Farmer", Category: "gathering"},
			{ID: 12, Name: "Fisherman", Category: "gathering"},
		},
		Items: []data.Item{
			// Resources
			{ID: 384, Name: "Gobball Wool", Type: "resource", Level: 10},
			{ID: 385, Name: "Gobball Horn", Type: "resource", Level: 10},
			{ID: 887, Name: "Gobball Leather", Type: "resource", Level: 12},
			{ID: 2411, Name: "Royal Gobball Wool", Type: "resource", Level: 35},
			{ID: 2412, Name: "Royal Gobball Leather", Type: "resource", Level: 35},
			{ID: 301, Name: "Tofu Feather", Type: "resource", Level: 8},
			{ID: 302, Name: "Tofu Beak", Type: "resource", Level: 8},
			{ID: 442, Name: "Ash Wood", Type: "resource", Level: 1},
			{ID: 473, Name: "Chestnut Wood", Type: "resource", Level: 10},
			{ID: 312, Name: "Iron", Type: "resource", Level: 1},
			{ID: 441, Name: "Copper", Type: "resource", Level: 10},
			{ID: 289, Name: "Wheat", Type: "resource", Level: 1},
			{ID: 421, Name: "Flax", Type: "resource", Level: 1},
			{ID: 395, Name: "Five-Leaf Clover", Type: "resource", Level: 20},
			{ID: 380, Name: "Prespic Tail", Type: "resource", Level: 25},
			{ID: 381, Name: "Prespic Hair", Type: "resource", Level: 25},
			{ID: 1770, Name: "Coco Blop Flower", Type: "resource", Level: 45},
			{ID: 1771, Name: "Morello Cherry Blop Flower", Type: "resource", Level: 45},
			{ID: 1772, Name: "Indigo Blop Flower", Type: "resource", Level: 45},
			{ID: 1773, Name: "Pippin Blop Flower", Type: "resource", Level: 45},
			{ID: 1778, Name: "Blop Pollen", Type: "resource", Level: 45},
			{ID: 2247, Name: "Gelatinous Blue", Type: "resource", Level: 55},
			{ID: 2248, Name: "Gelatinous Strawberry", Type: "resource", Level: 55},
			{ID: 7020, Name: "Ancestral Treechnid Bark", Type: "resource", Level: 110},
			{ID: 7021, Name: "Ancestral Treechnid Amber", Type: "resource", Level: 110},
			{ID: 8250, Name: "Moowolf Wool", Type: "resource", Level: 140},
			{ID: 8251, Name: "Moowolf Leather", Type: "resource", Level: 140},

			// Equipment
			{ID: 2414, Name: "Gobball Amulet", Type: "equipment", Level: 20, Slot: "amulet", SetName: "Gobball Set", Stats: map[string]int{"strength": 15, "intelligence": 15, "vitality": 20}},
			{ID: 2416, Name: "Gobball Cape", Type: "equipment", Level: 20, Slot: "cape", SetName: "Gobball Set", Stats: map[string]int{"strength": 20, "intelligence": 20, "vitality": 25}},
			{ID: 2419, Name: "Gobball Headgear", Type: "equipment", Level: 20, Slot: "hat", SetName: "Gobball Set", Stats: map[string]int{"strength": 25, "intelligence": 25, "vitality": 30}},
			{ID: 2422, Name: "Gobball Ring", Type: "equipment", Level: 20, Slot: "ring", SetName: "Gobball Set", Stats: map[string]int{"vitality": 20, "wisdom": 5}},
			{ID: 2425, Name: "Gobball Boots", Type: "equipment", Level: 20, Slot: "boots", SetName: "Gobball Set", Stats: map[string]int{"vitality": 25, "strength": 10}},
			{ID: 2540, Name: "Tofu Cape", Type: "equipment", Level: 30, Slot: "cape", SetName: "Tofu Set", Stats: map[string]int{"agility": 35, "mp": 1}},
			{ID: 2543, Name: "Prespic Cloak", Type: "equipment", Level: 38, Slot: "cape", SetName: "Prespic Set", Stats: map[string]int{"wisdom": 25, "reflect": 4}},
			{ID: 2544, Name: "Prespic Hat", Type: "equipment", Level: 38, Slot: "hat", SetName: "Prespic Set", Stats: map[string]int{"wisdom": 30, "damage": 4}},
			{ID: 2469, Name: "Gelano", Type: "equipment", Level: 60, Slot: "ring", Stats: map[string]int{"ap": 1}},
			{ID: 9120, Name: "Coco Blop Ring", Type: "equipment", Level: 50, Slot: "ring", SetName: "Coco Blop Set", Stats: map[string]int{"agility": 25, "vitality": 35, "wisdom": 10}},
			{ID: 9121, Name: "Coco Blop Amulet", Type: "equipment", Level: 50, Slot: "amulet", SetName: "Coco Blop Set", Stats: map[string]int{"ap": 1, "agility": 20, "vitality": 30}},
			{ID: 7030, Name: "Ancestral Cape", Type: "equipment", Level: 114, Slot: "cape", SetName: "Ancestral Set", Stats: map[string]int{"strength": 40, "chance": 40, "vitality": 120, "wisdom": 25}},
			{ID: 8260, Name: "Moowolf Cape", Type: "equipment", Level: 143, Slot: "cape", SetName: "Moowolf Set", Stats: map[string]int{"strength": 50, "vitality": 150, "wisdom": 30, "critical": 4}},

			// Consumables
			{ID: 2610, Name: "Recall Potion", Type: "consumable", Level: 10},
			{ID: 2611, Name: "Bonta Potion", Type: "consumable", Level: 20},
			{ID: 2612, Name: "Brakmar Potion", Type: "consumable", Level: 20},
			{ID: 2620, Name: "Wholemeal Bread", Type: "consumable", Level: 15},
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
				ItemIDs: []int{9120, 9121},
				Bonuses: map[string]map[string]int{
					"2": {"agility": 20, "vitality": 40},
				},
			},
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
			{
				ResultID:   2416,
				ResultName: "Gobball Cape",
				Profession: "Tailor",
				Level:      20,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 384, ItemName: "Gobball Wool", Qty: 10},
					{ItemID: 887, ItemName: "Gobball Leather", Qty: 4},
				},
			},
			{
				ResultID:   2419,
				ResultName: "Gobball Headgear",
				Profession: "Tailor",
				Level:      20,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 384, ItemName: "Gobball Wool", Qty: 8},
					{ItemID: 385, ItemName: "Gobball Horn", Qty: 6},
					{ItemID: 2411, ItemName: "Royal Gobball Wool", Qty: 1},
				},
			},
			{
				ResultID:   2425,
				ResultName: "Gobball Boots",
				Profession: "Shoemaker",
				Level:      20,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 887, ItemName: "Gobball Leather", Qty: 6},
					{ItemID: 384, ItemName: "Gobball Wool", Qty: 4},
				},
			},
			{
				ResultID:   2540,
				ResultName: "Tofu Cape",
				Profession: "Tailor",
				Level:      30,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 301, ItemName: "Tofu Feather", Qty: 20},
					{ItemID: 302, ItemName: "Tofu Beak", Qty: 8},
				},
			},
			{
				ResultID:   2543,
				ResultName: "Prespic Cloak",
				Profession: "Tailor",
				Level:      38,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 380, ItemName: "Prespic Tail", Qty: 10},
					{ItemID: 381, ItemName: "Prespic Hair", Qty: 12},
				},
			},
			{
				ResultID:   2544,
				ResultName: "Prespic Hat",
				Profession: "Tailor",
				Level:      38,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 381, ItemName: "Prespic Hair", Qty: 15},
					{ItemID: 887, ItemName: "Gobball Leather", Qty: 4},
				},
			},
			{
				ResultID:   9120,
				ResultName: "Coco Blop Ring",
				Profession: "Jeweller",
				Level:      50,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 1770, ItemName: "Coco Blop Flower", Qty: 10},
					{ItemID: 1778, ItemName: "Blop Pollen", Qty: 6},
					{ItemID: 441, ItemName: "Copper", Qty: 4},
				},
			},
			{
				ResultID:   2469,
				ResultName: "Gelano",
				Profession: "Jeweller",
				Level:      60,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 2247, ItemName: "Gelatinous Blue", Qty: 12},
					{ItemID: 2248, ItemName: "Gelatinous Strawberry", Qty: 12},
					{ItemID: 441, ItemName: "Copper", Qty: 8},
				},
			},
			{
				ResultID:   7030,
				ResultName: "Ancestral Cape",
				Profession: "Tailor",
				Level:      114,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 7020, ItemName: "Ancestral Treechnid Bark", Qty: 8},
					{ItemID: 7021, ItemName: "Ancestral Treechnid Amber", Qty: 4},
					{ItemID: 473, ItemName: "Chestnut Wood", Qty: 10},
				},
			},
			{
				ResultID:   8260,
				ResultName: "Moowolf Cape",
				Profession: "Tailor",
				Level:      143,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 8250, ItemName: "Moowolf Wool", Qty: 12},
					{ItemID: 8251, ItemName: "Moowolf Leather", Qty: 8},
				},
			},
			{
				ResultID:   2610,
				ResultName: "Recall Potion",
				Profession: "Alchemist",
				Level:      10,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 442, ItemName: "Ash Wood", Qty: 2},
					{ItemID: 301, ItemName: "Tofu Feather", Qty: 1},
				},
			},
			{
				ResultID:   2611,
				ResultName: "Bonta Potion",
				Profession: "Alchemist",
				Level:      20,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 395, ItemName: "Five-Leaf Clover", Qty: 2},
					{ItemID: 421, ItemName: "Flax", Qty: 2},
				},
			},
			{
				ResultID:   2620,
				ResultName: "Wholemeal Bread",
				Profession: "Baker",
				Level:      15,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 289, ItemName: "Wheat", Qty: 4},
					{ItemID: 421, ItemName: "Flax", Qty: 2},
				},
			},
		},
		Monsters: []data.Monster{
			{
				ID:          101,
				Name:        "Royal Gobball",
				Level:       40,
				IsBoss:      true,
				Zone:        "Gobball Dungeon",
				HP:          950,
				AP:          8,
				MP:          4,
				Resistances: map[string]int{"neutral": 10, "earth": 25, "fire": -10, "water": 0, "air": 0},
				Notes:       "Hits hard in melee; keep MP reduction or pushback ready. Weak to Fire.",
			},
			{
				ID:          102,
				Name:        "Royal Tofu",
				Level:       50,
				IsBoss:      true,
				Zone:        "Tofu House",
				HP:          1200,
				AP:          8,
				MP:          6,
				Resistances: map[string]int{"neutral": 0, "earth": -15, "fire": 0, "water": 10, "air": 30},
				Notes:       "Summons Tofus and kites with high MP. Pin it in a corner early.",
			},
			{
				ID:          103,
				Name:        "Wa Wabbit",
				Level:       80,
				IsBoss:      true,
				Zone:        "Wa Wabbit's Castle",
				HP:          2200,
				AP:          9,
				MP:          4,
				Resistances: map[string]int{"neutral": 15, "earth": 10, "fire": 10, "water": 10, "air": 10},
				Notes:       "Watch glyph placement and summon rotation; clear Cawottes when blocking LoS.",
			},
			{
				ID:          104,
				Name:        "Ancestral Treechnid",
				Level:       110,
				IsBoss:      true,
				Zone:        "Treechnid Dungeon",
				HP:          3400,
				AP:          10,
				MP:          4,
				Resistances: map[string]int{"neutral": 15, "earth": 30, "fire": -15, "water": 10, "air": 10},
				Notes:       "Summons Abraknyds and heals; focus fire damage and control summons.",
			},
			{
				ID:          105,
				Name:        "Moowolf",
				Level:       140,
				IsBoss:      true,
				Zone:        "Canidae Dungeon",
				HP:          4800,
				AP:          11,
				MP:          5,
				Resistances: map[string]int{"neutral": 20, "earth": 25, "fire": 5, "water": -10, "air": 15},
				Notes:       "High melee burst and AP drain; stay out of linear charge range.",
			},
		},
		Zones: []data.Zone{
			{
				ID:          "incarnam-fields",
				Name:        "Incarnam Fields",
				MinLevel:    1,
				MaxLevel:    20,
				BaseKamasHr: 12000,
				BaseXPHr:    45000,
				KeyDrops:    []string{"Gobball Wool", "Tofu Feather"},
				Recommended: "Solo / starter quests",
			},
			{
				ID:          "gobball-corner",
				Name:        "Tainela / Gobball Corner",
				MinLevel:    20,
				MaxLevel:    50,
				BaseKamasHr: 32000,
				BaseXPHr:    120000,
				KeyDrops:    []string{"Gobball Wool", "Gobball Horn", "Gobball Leather"},
				Recommended: "Fast resource farming & Gobball Set",
			},
			{
				ID:          "wabbit-island",
				Name:        "Wabbit Island",
				MinLevel:    50,
				MaxLevel:    100,
				BaseKamasHr: 65000,
				BaseXPHr:    340000,
				KeyDrops:    []string{"Cawwot Dofus quest mats"},
				Recommended: "XP + Cawwot Dofus progression",
			},
			{
				ID:          "moon-island",
				Name:        "Moon Island",
				MinLevel:    100,
				MaxLevel:    150,
				BaseKamasHr: 115000,
				BaseXPHr:    720000,
				KeyDrops:    []string{"Kanniball resources", "Moon drops"},
				Recommended: "Group or strong solo element build",
			},
			{
				ID:          "otomai-jungle",
				Name:        "Otomai Island (Jungle & Zoth)",
				MinLevel:    150,
				MaxLevel:    200,
				BaseKamasHr: 190000,
				BaseXPHr:    1450000,
				KeyDrops:    []string{"Zoth resources", "Otomai quest drops"},
				Recommended: "High-level XP & kamas grind",
			},
		},
		Milestones: []data.Milestone{
			{
				ID:        "m1-20",
				Title:     "Incarnam to Astrub (1-20)",
				MinLevel:  1,
				MaxLevel:  20,
				GearHints: []string{"Boon Set", "Adventurer Set"},
				Tasks: []data.MilestoneTask{
					{ID: "incarnam-quests", Title: "Complete Incarnam main questline & dungeon", Kind: "quest"},
					{ID: "silver-dofus-start", Title: "Descend to Astrub and start Silver Dofus", Kind: "quest"},
					{ID: "gather-prof", Title: "Pick up Alchemist / Miner / Lumberjack basics", Kind: "profession"},
				},
			},
			{
				ID:        "m20-50",
				Title:     "Early Sets & Silver Dofus (20-50)",
				MinLevel:  20,
				MaxLevel:  50,
				GearHints: []string{"Gobball Set", "Tofu Set", "Prespic Set (Wisdom)"},
				Tasks: []data.MilestoneTask{
					{ID: "gobball-dungeon", Title: "Clear Gobball Dungeon (Royal Gobball)", Kind: "dungeon"},
					{ID: "silver-dofus", Title: "Finish Silver Dofus questline in Astrub", Kind: "quest"},
					{ID: "build-20-40", Title: "Equip Gobball or Tofu set for 7+ AP / 4+ MP", Kind: "gear"},
				},
			},
			{
				ID:        "m50-100",
				Title:     "Cawwot Dofus & Midgame (50-100)",
				MinLevel:  50,
				MaxLevel:  100,
				GearHints: []string{"Blop Set + Gelano", "Royal Gobball / Tofu"},
				Tasks: []data.MilestoneTask{
					{ID: "cawwot-dofus", Title: "Complete Wa Wabbit's Castle for Cawwot Dofus", Kind: "quest"},
					{ID: "gelano-goal", Title: "Save kamas or craft Gelano (+1 AP ring)", Kind: "gear"},
					{ID: "dungeons-50-80", Title: "Run Kwakwa / Bwork / Koolich dungeons", Kind: "dungeon"},
				},
			},
			{
				ID:        "m100-150",
				Title:     "Crimson / Emerald Prep (100-150)",
				MinLevel:  100,
				MaxLevel:  150,
				GearHints: []string{"Black Rat / White Rat", "Royal Mastogob", "8-10 AP / 5 MP"},
				Tasks: []data.MilestoneTask{
					{ID: "otomai-access", Title: "Unlock Otomai Island and complete early reset quests", Kind: "quest"},
					{ID: "trophy-slots", Title: "Fill trophy / Dofus slots for main element", Kind: "gear"},
					{ID: "frigost-1", Title: "Enter Frigost I and clear Royal Pingwin / Mastogob", Kind: "dungeon"},
				},
			},
			{
				ID:        "m150-200",
				Title:     "Endgame Push to 200 (150-200)",
				MinLevel:  150,
				MaxLevel:  200,
				GearHints: []string{"11/6 AP/MP endgame set", "Exo AP/MP & Ochre/Turquoise"},
				Tasks: []data.MilestoneTask{
					{ID: "frigost-2", Title: "Progress Frigost II dungeons (Korriander / Kolosso)", Kind: "dungeon"},
					{ID: "endgame-build", Title: "Lock in level 190-200 goal build in Build tab", Kind: "gear"},
					{ID: "kamas-loop", Title: "Run daily HDV craft + high-ROI farming loop", Kind: "farm"},
				},
			},
		},
	}, nil
}
