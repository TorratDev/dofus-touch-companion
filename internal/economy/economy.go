package economy

import (
	"math"
	"sort"
	"strings"
	"time"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/store"
)

const (
	HDVFeeRate        = 0.02 // 2% Dofus Touch market listing fee
	HDVModFeeDownRate = 0.01 // 1% price-lowering modification fee
	FreshMaxAge       = 24 * time.Hour
	StaleAfterDays    = 7
)

// PriceEntry is a server price book row enriched with staleness metadata.
type PriceEntry struct {
	store.PriceObservation
	Stale     bool   `json:"stale"`
	Freshness string `json:"freshness"` // fresh | aging | stale | missing
}

// ShoppingLine is one ingredient line in a CraftAnalysis optimal lot-mix shopping list.
type ShoppingLine struct {
	ItemID      int    `json:"item_id"`
	ItemName    string `json:"item_name"`
	RequiredQty int    `json:"required_qty"`
	Count1      int    `json:"count_1"`
	Count10     int    `json:"count_10"`
	Count100    int    `json:"count_100"`
	LeftoverQty int    `json:"leftover_qty"`
	Cost        int64  `json:"cost"`
	Freshness   string `json:"freshness"`
	SharedCount int    `json:"shared_count"`
	Missing     bool   `json:"missing"`
}

// CraftAnalysis summarizes craft cost, listing fee, lot-mix shopping list, and net profit for one recipe.
type CraftAnalysis struct {
	ResultID          int            `json:"result_id"`
	ResultName        string         `json:"result_name"`
	Profession        string         `json:"profession"`
	Level             int            `json:"level"`
	Qty               int            `json:"qty"`
	ItemTag           string         `json:"item_tag"` // gear | stackable
	IngredientCost    int64          `json:"ingredient_cost"`
	SellPrice         int64          `json:"sell_price"`
	ListingFee        int64          `json:"listing_fee"`
	ModFeeEstimate    int64          `json:"mod_fee_estimate"`
	CapitalRequired   int64          `json:"capital_required"`
	BreakevenPrice    int64          `json:"breakeven_price"`
	NetProfit         int64          `json:"net_profit"`
	ROIPercent        float64        `json:"roi_percent"`
	MissingPrices     int            `json:"missing_prices"`
	StalePrices       int            `json:"stale_prices"`
	Freshness         string         `json:"freshness"` // fresh | aging | stale | missing
	MatchesProfession bool           `json:"matches_profession"`
	WithinBudget      bool           `json:"within_budget"`
	SharedIngredients []string       `json:"shared_ingredients,omitempty"`
	ShoppingList      []ShoppingLine `json:"shopping_list,omitempty"`
}

// CraftFilter configures craft ROI calculation and filtering.
type CraftFilter struct {
	Qty               int
	OnlyMyProfessions bool
	WithinBudget      bool
	Profession        string
}

// PriceCheckItem represents a missing or stale ingredient/result for the HUD checklist.
type PriceCheckItem struct {
	ItemID        int      `json:"item_id"`
	ItemName      string   `json:"item_name"`
	Status        string   `json:"status"` // missing | stale
	UsedByRecipes int      `json:"used_by_recipes"`
	Professions   []string `json:"professions"`
	Priority      bool     `json:"priority"`
}

// FarmSpotRank ranks a farming zone for a given character profile.
type FarmSpotRank struct {
	ZoneID      string   `json:"zone_id"`
	ZoneName    string   `json:"zone_name"`
	LevelRange  string   `json:"level_range"`
	KamasPerHr  int64    `json:"kamas_per_hr"`
	XPPerHr     int64    `json:"xp_per_hr"`
	KeyDrops    []string `json:"key_drops"`
	Recommended string   `json:"recommended"`
	InBracket   bool     `json:"in_bracket"`
}

// Service provides shared-server HDV price book, craft profitability, and farm ROI calculations.
type Service struct {
	store *store.Store
}

func NewService(s *store.Store) *Service {
	return &Service{store: s}
}

func isStale(observedAt string, now time.Time) bool {
	return FreshnessBadge(observedAt, now) == "stale"
}

// FreshnessBadge classifies a price observation timestamp as fresh (<24h), aging (1-7d), stale (>7d), or missing.
func FreshnessBadge(observedAt string, now time.Time) string {
	if strings.TrimSpace(observedAt) == "" {
		return "missing"
	}
	t, err := time.Parse(time.RFC3339, observedAt)
	if err != nil {
		return "stale"
	}
	age := now.Sub(t)
	if age <= FreshMaxAge {
		return "fresh"
	}
	if age <= StaleAfterDays*24*time.Hour {
		return "aging"
	}
	return "stale"
}

// SetPrice records a price observation on the given server, resolving item ID from GameData if available.
func (s *Service) SetPrice(server, itemName string, unit, x10, x100 int64, gd *data.GameData) (store.PriceObservation, error) {
	itemID := 0
	resolvedName := strings.TrimSpace(itemName)
	if gd != nil {
		if it, ok := gd.FindItem(itemName); ok {
			itemID = it.ID
			resolvedName = it.Name
		}
	}
	return s.store.AddPriceObservation(store.PriceObservation{
		Server:    server,
		ItemID:    itemID,
		ItemName:  resolvedName,
		PriceUnit: unit,
		Price10:   x10,
		Price100:  x100,
		Source:    "manual",
	})
}

// ListPrices returns the latest prices for a server with staleness flags.
func (s *Service) ListPrices(server string) ([]PriceEntry, error) {
	obs, err := s.store.LatestPrices(server)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := make([]PriceEntry, 0, len(obs))
	for _, o := range obs {
		f := FreshnessBadge(o.ObservedAt, now)
		out = append(out, PriceEntry{
			PriceObservation: o,
			Stale:            f == "stale",
			Freshness:        f,
		})
	}
	return out, nil
}

// AnalyzeCrafts computes craft cost, 2% HDV fee, net profit, and ROI for every recipe in GameData (qty=1).
func (s *Service) AnalyzeCrafts(server string, gd *data.GameData) ([]CraftAnalysis, error) {
	return s.AnalyzeCraftsWithOptions(store.Profile{Server: server}, gd, CraftFilter{Qty: 1})
}

// AnalyzeCraftsWithOptions computes lot-mix Craft ROI, breakeven, capital required, and shopping lists.
func (s *Service) AnalyzeCraftsWithOptions(p store.Profile, gd *data.GameData, opts CraftFilter) ([]CraftAnalysis, error) {
	if gd == nil {
		return []CraftAnalysis{}, nil
	}
	qty := opts.Qty
	if qty <= 0 {
		qty = 1
	}

	prices, err := s.ListPrices(p.Server)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]PriceEntry, len(prices))
	for _, pe := range prices {
		byName[strings.ToLower(pe.ItemName)] = pe
	}

	itemTypes := make(map[int]string, len(gd.Items))
	for _, it := range gd.Items {
		itemTypes[it.ID] = it.Type
	}

	ingRecipeCount := make(map[string]int)
	for _, r := range gd.Recipes {
		for _, ing := range r.Ingredients {
			ingRecipeCount[strings.ToLower(ing.ItemName)]++
		}
	}

	profSet := make(map[string]bool, len(p.Professions))
	for _, pr := range p.Professions {
		if trimmed := strings.TrimSpace(strings.ToLower(pr)); trimmed != "" {
			profSet[trimmed] = true
		}
	}
	filterProf := strings.TrimSpace(strings.ToLower(opts.Profession))

	results := make([]CraftAnalysis, 0, len(gd.Recipes))
	for _, r := range gd.Recipes {
		if filterProf != "" && strings.ToLower(r.Profession) != filterProf {
			continue
		}
		matchesProf := len(profSet) == 0 || profSet[strings.ToLower(r.Profession)]
		if opts.OnlyMyProfessions && len(profSet) > 0 && !matchesProf {
			continue
		}

		tag := "stackable"
		if itemTypes[r.ResultID] == "equipment" {
			tag = "gear"
		}

		var cost int64
		var missing, stale int
		freshRank := 0 // 0=fresh, 1=aging, 2=stale, 3=missing
		bumpFresh := func(f string) {
			rank := map[string]int{"fresh": 0, "aging": 1, "stale": 2, "missing": 3}[f]
			if rank > freshRank {
				freshRank = rank
			}
		}

		shopping := make([]ShoppingLine, 0, len(r.Ingredients))
		var shared []string

		for _, ing := range r.Ingredients {
			reqQty := ing.Qty * qty
			sharedCount := ingRecipeCount[strings.ToLower(ing.ItemName)]
			if sharedCount > 1 {
				shared = append(shared, ing.ItemName)
			}

			pe, ok := byName[strings.ToLower(ing.ItemName)]
			if !ok {
				missing++
				bumpFresh("missing")
				shopping = append(shopping, ShoppingLine{
					ItemID:      ing.ItemID,
					ItemName:    ing.ItemName,
					RequiredQty: reqQty,
					Freshness:   "missing",
					SharedCount: sharedCount,
					Missing:     true,
				})
				continue
			}

			mix := ComputeOptimalLotMix(reqQty, pe.PriceUnit, pe.Price10, pe.Price100)
			if mix.Missing {
				missing++
				bumpFresh("missing")
			} else {
				cost += mix.TotalCost
				if pe.Stale {
					stale++
				}
				bumpFresh(pe.Freshness)
			}

			shopping = append(shopping, ShoppingLine{
				ItemID:      ing.ItemID,
				ItemName:    ing.ItemName,
				RequiredQty: reqQty,
				Count1:      mix.Count1,
				Count10:     mix.Count10,
				Count100:    mix.Count100,
				LeftoverQty: mix.LeftoverQty,
				Cost:        mix.TotalCost,
				Freshness:   pe.Freshness,
				SharedCount: sharedCount,
				Missing:     mix.Missing,
			})
		}

		var sellUnit int64
		if pe, ok := byName[strings.ToLower(r.ResultName)]; ok && pe.PriceUnit > 0 {
			sellUnit = pe.PriceUnit
			if pe.Stale {
				stale++
			}
			bumpFresh(pe.Freshness)
		} else {
			missing++
			bumpFresh("missing")
		}

		totalSell := sellUnit * int64(qty)
		fee := int64(math.Round(float64(totalSell) * HDVFeeRate))
		modFee := int64(math.Round(float64(totalSell) * HDVModFeeDownRate))
		capital := cost + fee
		net := totalSell - fee - cost

		var breakeven int64
		if cost > 0 {
			unitCost := float64(cost) / float64(qty)
			breakeven = int64(math.Ceil(unitCost / (1.0 - HDVFeeRate)))
		}

		withinBudget := p.Budget <= 0 || capital <= p.Budget
		if opts.WithinBudget && p.Budget > 0 && !withinBudget {
			continue
		}

		roi := 0.0
		if cost > 0 && totalSell > 0 {
			roi = (float64(net) / float64(cost)) * 100.0
		}

		freshLabel := []string{"fresh", "aging", "stale", "missing"}[freshRank]

		results = append(results, CraftAnalysis{
			ResultID:          r.ResultID,
			ResultName:        r.ResultName,
			Profession:        r.Profession,
			Level:             r.Level,
			Qty:               qty,
			ItemTag:           tag,
			IngredientCost:    cost,
			SellPrice:         totalSell,
			ListingFee:        fee,
			ModFeeEstimate:    modFee,
			CapitalRequired:   capital,
			BreakevenPrice:    breakeven,
			NetProfit:         net,
			ROIPercent:        math.Round(roi*10) / 10,
			MissingPrices:     missing,
			StalePrices:       stale,
			Freshness:         freshLabel,
			MatchesProfession: matchesProf,
			WithinBudget:      withinBudget,
			SharedIngredients: shared,
			ShoppingList:      shopping,
		})
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].MissingPrices != results[j].MissingPrices {
			return results[i].MissingPrices < results[j].MissingPrices
		}
		if results[i].MatchesProfession != results[j].MatchesProfession {
			return results[i].MatchesProfession
		}
		return results[i].NetProfit > results[j].NetProfit
	})
	return results, nil
}

// BuildPriceCheckChecklist returns missing or stale items needed across recipes,
// prioritized by active profile professions and shared recipe usage.
func (s *Service) BuildPriceCheckChecklist(p store.Profile, gd *data.GameData) ([]PriceCheckItem, error) {
	if gd == nil {
		return []PriceCheckItem{}, nil
	}
	prices, err := s.ListPrices(p.Server)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]PriceEntry, len(prices))
	for _, pe := range prices {
		byName[strings.ToLower(pe.ItemName)] = pe
	}

	profSet := make(map[string]bool, len(p.Professions))
	for _, pr := range p.Professions {
		if trimmed := strings.TrimSpace(strings.ToLower(pr)); trimmed != "" {
			profSet[trimmed] = true
		}
	}

	type agg struct {
		itemID   int
		name     string
		status   string
		count    int
		profs    map[string]bool
		priority bool
	}
	items := map[string]*agg{}

	consider := func(id int, name, prof string) {
		key := strings.ToLower(name)
		pe, ok := byName[key]
		status := ""
		if !ok || (pe.PriceUnit <= 0 && pe.Price10 <= 0 && pe.Price100 <= 0) {
			status = "missing"
		} else if pe.Stale {
			status = "stale"
		} else {
			return
		}
		a, exists := items[key]
		if !exists {
			a = &agg{itemID: id, name: name, status: status, profs: map[string]bool{}}
			items[key] = a
		}
		a.count++
		if prof != "" {
			a.profs[prof] = true
			if profSet[strings.ToLower(prof)] {
				a.priority = true
			}
		}
	}

	for _, r := range gd.Recipes {
		consider(r.ResultID, r.ResultName, r.Profession)
		for _, ing := range r.Ingredients {
			consider(ing.ItemID, ing.ItemName, r.Profession)
		}
	}

	out := make([]PriceCheckItem, 0, len(items))
	for _, a := range items {
		profs := make([]string, 0, len(a.profs))
		for pr := range a.profs {
			profs = append(profs, pr)
		}
		sort.Strings(profs)
		out = append(out, PriceCheckItem{
			ItemID:        a.itemID,
			ItemName:      a.name,
			Status:        a.status,
			UsedByRecipes: a.count,
			Professions:   profs,
			Priority:      a.priority,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority
		}
		if out[i].Status != out[j].Status {
			return out[i].Status == "missing"
		}
		if out[i].UsedByRecipes != out[j].UsedByRecipes {
			return out[i].UsedByRecipes > out[j].UsedByRecipes
		}
		return out[i].ItemName < out[j].ItemName
	})
	return out, nil
}

// RankFarmSpots estimates kamas/hr and xp/hr for each zone adjusted for profile level, Bonus Pack, and wisdom/prospection.
func RankFarmSpots(p store.Profile, gd *data.GameData) []FarmSpotRank {
	if gd == nil {
		return []FarmSpotRank{}
	}
	xpMult := 1.0 + float64(p.Wisdom)/200.0
	kamasMult := 1.0 + float64(max(0, p.Prospection-100))/300.0
	if p.BonusPack {
		xpMult *= 1.5
		kamasMult *= 1.25
	}

	out := make([]FarmSpotRank, 0, len(gd.Zones))
	for _, z := range gd.Zones {
		inBracket := p.Level >= z.MinLevel && p.Level <= z.MaxLevel
		out = append(out, FarmSpotRank{
			ZoneID:      z.ID,
			ZoneName:    z.Name,
			LevelRange:  formatLevelRange(z.MinLevel, z.MaxLevel),
			KamasPerHr:  int64(math.Round(float64(z.BaseKamasHr) * kamasMult)),
			XPPerHr:     int64(math.Round(float64(z.BaseXPHr) * xpMult)),
			KeyDrops:    z.KeyDrops,
			Recommended: z.Recommended,
			InBracket:   inBracket,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].InBracket != out[j].InBracket {
			return out[i].InBracket
		}
		return out[i].KamasPerHr > out[j].KamasPerHr
	})
	return out
}

func formatLevelRange(minLvl, maxLvl int) string {
	return stringInt(minLvl) + "-" + stringInt(maxLvl)
}

func stringInt(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
