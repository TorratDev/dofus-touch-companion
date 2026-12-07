package build

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/economy"
	"dofus-touch-companion/internal/store"
)

// Service computes consolidated Craft-vs-Buy shopping lists and manages pinned GoalBuilds.
type Service struct {
	store *store.Store
}

// NewService constructs a build Service backed by Store.
func NewService(st *store.Store) *Service {
	return &Service{store: st}
}

// SlotPriceLine represents a single equipment slot in a GoalBuild with Craft vs. Buy analysis.
type SlotPriceLine struct {
	Slot            string `json:"slot"`
	SlotLabel       string `json:"slot_label"`
	ItemID          int    `json:"item_id"`
	ItemName        string `json:"item_name"`
	Owned           bool   `json:"owned"`
	Craftable       bool   `json:"craftable"`
	BuyPrice        int64  `json:"buy_price"`
	CraftCost       int64  `json:"craft_cost"`
	RecommendedMode string `json:"recommended_mode"` // "buy" | "craft"
	ModeOverride    string `json:"mode_override"`    // "" (auto) | "buy" | "craft"
	EffectiveMode   string `json:"effective_mode"`   // "buy" | "craft"
	MissingBuyPrice bool   `json:"missing_buy_price"`
	MissingCraftMat int    `json:"missing_craft_mats"`
	Freshness       string `json:"freshness,omitempty"`
}

// ShoppingMaterial is a consolidated resource row across all unowned crafted pieces in a build.
type ShoppingMaterial struct {
	ItemID     int                  `json:"item_id"`
	ItemName   string               `json:"item_name"`
	TotalQty   int                  `json:"total_qty"`
	UsedBy     []string             `json:"used_by"`
	LotMix     economy.LotMixResult `json:"lot_mix"`
	PriceUnit  int64                `json:"price_unit"`
	Price10    int64                `json:"price_10"`
	Price100   int64                `json:"price_100"`
	Freshness  string               `json:"freshness,omitempty"`
	MissingHDV bool                 `json:"missing_hdv"`
}

// BuildShoppingList is the complete economic breakdown for a GoalBuild.
type BuildShoppingList struct {
	BuildID          int64              `json:"build_id"`
	BuildName        string             `json:"build_name"`
	TargetLevel      int                `json:"target_level"`
	IsPinned         bool               `json:"is_pinned"`
	Server           string             `json:"server"`
	ProfileBudget    int64              `json:"profile_budget"`
	FilledSlots      int                `json:"filled_slots"`
	OwnedCount       int                `json:"owned_count"`
	Slots            []SlotPriceLine    `json:"slots"`
	CraftMaterials   []ShoppingMaterial `json:"craft_materials"`
	TotalBuyOnlyCost int64              `json:"total_buy_only_cost"`
	TotalOptimalCost int64              `json:"total_optimal_cost"`
	OwnedValue       int64              `json:"owned_value"`
	RemainingCost    int64              `json:"remaining_cost"`
	BudgetGap        int64              `json:"budget_gap"`
	CraftSavings     int64              `json:"craft_savings"`
	MissingPrices    []string           `json:"missing_prices"`
}

// PriceBuild computes per-slot Buy vs Craft verdicts, consolidated x1/x10/x100 lot-mix
// shopping lists across crafted pieces, and remaining kamas needed.
func (s *Service) PriceBuild(p store.Profile, gd *data.GameData, gb store.GoalBuild) (BuildShoppingList, error) {
	out := BuildShoppingList{
		BuildID:       gb.ID,
		BuildName:     gb.Name,
		TargetLevel:   gb.TargetLevel,
		IsPinned:      gb.IsPinned,
		Server:        p.Server,
		ProfileBudget: p.Budget,
		Slots:         []SlotPriceLine{},
		CraftMaterials: []ShoppingMaterial{},
		MissingPrices: []string{},
	}

	prices, err := s.store.LatestPrices(p.Server)
	if err != nil {
		return BuildShoppingList{}, err
	}
	priceByName := make(map[string]store.PriceObservation, len(prices))
	for _, pr := range prices {
		priceByName[strings.ToLower(strings.TrimSpace(pr.ItemName))] = pr
	}

	lookupUnitBuy := func(name string) (int64, string) {
		pr, ok := priceByName[strings.ToLower(strings.TrimSpace(name))]
		if !ok {
			return 0, ""
		}
		unit := pr.PriceUnit
		if unit <= 0 && pr.Price10 > 0 {
			unit = pr.Price10 / 10
		}
		if unit <= 0 && pr.Price100 > 0 {
			unit = pr.Price100 / 100
		}
		if unit <= 0 {
			return 0, ""
		}
		return unit, economy.FreshnessBadge(pr.ObservedAt, time.Now().UTC())
	}

	type matAgg struct {
		itemID   int
		itemName string
		qty      int
		usedBy   map[string]bool
	}
	craftMats := map[string]*matAgg{}

	// First pass: evaluate each populated slot in canonical 16-slot order.
	for _, slot := range AllSlots {
		rawName := strings.TrimSpace(gb.Slots[slot])
		if rawName == "" {
			continue
		}
		out.FilledSlots++
		owned := gb.OwnedSlots[slot]
		if owned {
			out.OwnedCount++
		}

		itemName := rawName
		itemID := 0
		if gd != nil {
			if it, ok := gd.FindItem(rawName); ok {
				itemName = it.Name
				itemID = it.ID
			}
		}

		buyPrice, freshness := lookupUnitBuy(itemName)
		line := SlotPriceLine{
			Slot:            slot,
			SlotLabel:       SlotLabel(slot),
			ItemID:          itemID,
			ItemName:        itemName,
			Owned:           owned,
			BuyPrice:        buyPrice,
			MissingBuyPrice: buyPrice <= 0,
			ModeOverride:    normalizeModeOverride(gb.ModeOverrides[slot]),
			Freshness:       freshness,
		}

		var recipe data.Recipe
		var hasRecipe bool
		if gd != nil {
			recipe, hasRecipe = gd.FindRecipe(itemName)
		}
		if hasRecipe {
			line.Craftable = true
			var craftCost int64
			missingMats := 0
			for _, ing := range recipe.Ingredients {
				pr, ok := priceByName[strings.ToLower(strings.TrimSpace(ing.ItemName))]
				if !ok || (pr.PriceUnit <= 0 && pr.Price10 <= 0 && pr.Price100 <= 0) {
					missingMats++
					continue
				}
				lm := economy.ComputeOptimalLotMix(ing.Qty, pr.PriceUnit, pr.Price10, pr.Price100)
				if lm.Missing {
					missingMats++
					continue
				}
				craftCost += lm.TotalCost
			}
			line.CraftCost = craftCost
			line.MissingCraftMat = missingMats
		}

		// Recommend Craft if craftable with full mat pricing and cheaper than HDV buy (or no HDV price).
		if line.Craftable && line.MissingCraftMat == 0 && (line.BuyPrice <= 0 || line.CraftCost < line.BuyPrice) {
			line.RecommendedMode = "craft"
		} else {
			line.RecommendedMode = "buy"
		}

		if line.ModeOverride == "buy" || (line.ModeOverride == "craft" && line.Craftable) {
			line.EffectiveMode = line.ModeOverride
		} else {
			line.EffectiveMode = line.RecommendedMode
		}

		pieceBuyOrBest := line.BuyPrice
		if pieceBuyOrBest <= 0 && line.Craftable && line.MissingCraftMat == 0 {
			pieceBuyOrBest = line.CraftCost
		}
		out.TotalBuyOnlyCost += pieceBuyOrBest

		effectivePieceCost := line.BuyPrice
		if line.EffectiveMode == "craft" {
			effectivePieceCost = line.CraftCost
		}
		out.TotalOptimalCost += effectivePieceCost

		if owned {
			if pieceBuyOrBest > 0 {
				out.OwnedValue += pieceBuyOrBest
			} else if effectivePieceCost > 0 {
				out.OwnedValue += effectivePieceCost
			}
		} else {
			if line.EffectiveMode == "craft" && hasRecipe {
				for _, ing := range recipe.Ingredients {
					key := strings.ToLower(strings.TrimSpace(ing.ItemName))
					agg, ok := craftMats[key]
					if !ok {
						agg = &matAgg{
							itemID:   ing.ItemID,
							itemName: ing.ItemName,
							usedBy:   map[string]bool{},
						}
						craftMats[key] = agg
					}
					agg.qty += ing.Qty
					agg.usedBy[itemName] = true
				}
			} else {
				out.RemainingCost += line.BuyPrice
			}
		}

		out.Slots = append(out.Slots, line)
	}

	// Second pass: compute consolidated optimal x1/x10/x100 lot-mix across all crafted pieces.
	missingSet := map[string]bool{}
	addMissing := func(name string) {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			return
		}
		key := strings.ToLower(trimmed)
		if !missingSet[key] {
			missingSet[key] = true
			out.MissingPrices = append(out.MissingPrices, trimmed)
		}
	}

	for _, slotLine := range out.Slots {
		if !slotLine.Owned && slotLine.EffectiveMode == "buy" && slotLine.MissingBuyPrice {
			addMissing(slotLine.ItemName)
		}
	}

	for _, agg := range craftMats {
		pr, ok := priceByName[strings.ToLower(strings.TrimSpace(agg.itemName))]
		var lm economy.LotMixResult
		fresh := ""
		if ok {
			lm = economy.ComputeOptimalLotMix(agg.qty, pr.PriceUnit, pr.Price10, pr.Price100)
			fresh = economy.FreshnessBadge(pr.ObservedAt, time.Now().UTC())
		} else {
			lm = economy.LotMixResult{RequiredQty: agg.qty, Missing: true}
		}
		usedBy := make([]string, 0, len(agg.usedBy))
		for u := range agg.usedBy {
			usedBy = append(usedBy, u)
		}
		sort.Strings(usedBy)

		mat := ShoppingMaterial{
			ItemID:     agg.itemID,
			ItemName:   agg.itemName,
			TotalQty:   agg.qty,
			UsedBy:     usedBy,
			LotMix:     lm,
			PriceUnit:  pr.PriceUnit,
			Price10:    pr.Price10,
			Price100:   pr.Price100,
			Freshness:  fresh,
			MissingHDV: lm.Missing,
		}
		if lm.Missing {
			addMissing(agg.itemName)
		} else {
			out.RemainingCost += lm.TotalCost
		}
		out.CraftMaterials = append(out.CraftMaterials, mat)
	}

	sort.Slice(out.CraftMaterials, func(i, j int) bool {
		if out.CraftMaterials[i].MissingHDV != out.CraftMaterials[j].MissingHDV {
			return out.CraftMaterials[i].MissingHDV
		}
		if out.CraftMaterials[i].LotMix.TotalCost != out.CraftMaterials[j].LotMix.TotalCost {
			return out.CraftMaterials[i].LotMix.TotalCost > out.CraftMaterials[j].LotMix.TotalCost
		}
		return out.CraftMaterials[i].ItemName < out.CraftMaterials[j].ItemName
	})
	sort.Strings(out.MissingPrices)

	if out.RemainingCost > p.Budget {
		out.BudgetGap = out.RemainingCost - p.Budget
	}
	if out.TotalBuyOnlyCost > out.TotalOptimalCost {
		out.CraftSavings = out.TotalBuyOnlyCost - out.TotalOptimalCost
	}
	return out, nil
}

// FeedMissingPricesToWatchlist pushes missing HDV prices from a BuildShoppingList into profile.Watchlist.
func (s *Service) FeedMissingPricesToWatchlist(profileID int64, list BuildShoppingList) ([]string, error) {
	if len(list.MissingPrices) == 0 {
		return []string{}, nil
	}
	return s.store.AddToWatchlist(profileID, list.MissingPrices)
}

// PinAndSync pins buildID for the profile and feeds any missing build prices into the HDV watchlist.
func (s *Service) PinAndSync(p store.Profile, gd *data.GameData, buildID int64) (BuildShoppingList, []string, error) {
	if err := s.store.PinGoalBuild(p.ID, buildID); err != nil {
		return BuildShoppingList{}, nil, err
	}
	gb, ok, err := s.store.GetGoalBuild(p.ID, buildID)
	if err != nil {
		return BuildShoppingList{}, nil, err
	}
	if !ok {
		return BuildShoppingList{}, nil, fmt.Errorf("goal build %d not found", buildID)
	}
	list, err := s.PriceBuild(p, gd, gb)
	if err != nil {
		return BuildShoppingList{}, nil, err
	}
	added, err := s.FeedMissingPricesToWatchlist(p.ID, list)
	if err != nil {
		return BuildShoppingList{}, nil, err
	}
	return list, added, nil
}

func normalizeModeOverride(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "buy":
		return "buy"
	case "craft":
		return "craft"
	default:
		return ""
	}
}
