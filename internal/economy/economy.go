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
	HDVFeeRate     = 0.02 // 2% Dofus Touch market listing fee
	StaleAfterDays = 7
)

// PriceEntry is a server price book row enriched with staleness metadata.
type PriceEntry struct {
	store.PriceObservation
	Stale bool `json:"stale"`
}

// CraftAnalysis summarizes craft cost, listing fee, and net profit for one recipe.
type CraftAnalysis struct {
	ResultID       int     `json:"result_id"`
	ResultName     string  `json:"result_name"`
	Profession     string  `json:"profession"`
	Level          int     `json:"level"`
	IngredientCost int64   `json:"ingredient_cost"`
	SellPrice      int64   `json:"sell_price"`
	ListingFee     int64   `json:"listing_fee"`
	NetProfit      int64   `json:"net_profit"`
	ROIPercent     float64 `json:"roi_percent"`
	MissingPrices  int     `json:"missing_prices"`
	StalePrices    int     `json:"stale_prices"`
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
	t, err := time.Parse(time.RFC3339, observedAt)
	if err != nil {
		return true
	}
	return now.Sub(t) > StaleAfterDays*24*time.Hour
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
		out = append(out, PriceEntry{
			PriceObservation: o,
			Stale:            isStale(o.ObservedAt, now),
		})
	}
	return out, nil
}

// AnalyzeCrafts computes craft cost, 2% HDV fee, net profit, and ROI for every recipe in GameData.
func (s *Service) AnalyzeCrafts(server string, gd *data.GameData) ([]CraftAnalysis, error) {
	if gd == nil {
		return []CraftAnalysis{}, nil
	}
	prices, err := s.ListPrices(server)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]PriceEntry, len(prices))
	for _, p := range prices {
		byName[strings.ToLower(p.ItemName)] = p
	}

	results := make([]CraftAnalysis, 0, len(gd.Recipes))
	for _, r := range gd.Recipes {
		var cost int64
		var missing, stale int
		for _, ing := range r.Ingredients {
			pe, ok := byName[strings.ToLower(ing.ItemName)]
			if !ok || pe.PriceUnit <= 0 {
				missing++
				continue
			}
			if pe.Stale {
				stale++
			}
			cost += pe.PriceUnit * int64(ing.Qty)
		}
		var sell int64
		if pe, ok := byName[strings.ToLower(r.ResultName)]; ok && pe.PriceUnit > 0 {
			sell = pe.PriceUnit
			if pe.Stale {
				stale++
			}
		} else {
			missing++
		}
		fee := int64(math.Round(float64(sell) * HDVFeeRate))
		net := sell - fee - cost
		roi := 0.0
		if cost > 0 && sell > 0 {
			roi = (float64(net) / float64(cost)) * 100.0
		}
		results = append(results, CraftAnalysis{
			ResultID:       r.ResultID,
			ResultName:     r.ResultName,
			Profession:     r.Profession,
			Level:          r.Level,
			IngredientCost: cost,
			SellPrice:      sell,
			ListingFee:     fee,
			NetProfit:      net,
			ROIPercent:     math.Round(roi*10) / 10,
			MissingPrices:  missing,
			StalePrices:    stale,
		})
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].MissingPrices != results[j].MissingPrices {
			return results[i].MissingPrices < results[j].MissingPrices
		}
		return results[i].NetProfit > results[j].NetProfit
	})
	return results, nil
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
