package economy

import (
	"math"
	"sort"
	"strings"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/store"
)

const (
	// BonusPackXPMultiplier is the verified Dofus Touch Bonus Pack XP multiplier (+150%).
	BonusPackXPMultiplier = 2.5
	// BonusPackDropMultiplier is the verified Dofus Touch Bonus Pack drop rate multiplier (+150%).
	BonusPackDropMultiplier = 2.5
	// DefaultAvgGroupSize is the fallback monster count per fight when a zone omits AvgGroupSize.
	DefaultAvgGroupSize = 2.0
	// DefaultFightsPerHour is the fallback clear speed before any timed sessions are recorded.
	DefaultFightsPerHour = 20.0
)

// DropROI represents one monster drop's expected value per kill at the player's PP, Bonus Pack, and HDV prices.
type DropROI struct {
	MonsterName   string  `json:"monster_name"`
	ItemID        int     `json:"item_id"`
	ItemName      string  `json:"item_name"`
	BaseRate      float64 `json:"base_rate"`
	EffectiveRate float64 `json:"effective_rate"`
	PPThreshold   int     `json:"pp_threshold,omitempty"`
	UnitPrice     int64   `json:"unit_price"`
	ExpectedKamas float64 `json:"expected_kamas"`
	MissingPrice  bool    `json:"missing_price"`
}

// FarmSpotRank ranks a farming zone for a given character profile using Touch drop rates,
// local server HDV prices, Bonus Pack multipliers, and learned clear speed.
type FarmSpotRank struct {
	ZoneID                string    `json:"zone_id"`
	ZoneName              string    `json:"zone_name"`
	SubAreas              []string  `json:"sub_areas,omitempty"`
	LevelRange            string    `json:"level_range"`
	ExpectedKamasPerFight float64   `json:"expected_kamas_per_fight"`
	FightsPerHr           float64   `json:"fights_per_hr"`
	SpeedSource           string    `json:"speed_source"` // "learned" | "default"
	SessionCount          int       `json:"session_count"`
	TotalFightsLogged     int       `json:"total_fights_logged"`
	PriceSource           string    `json:"price_source"` // "hdv" | "partial-hdv" | "baseline"
	MissingDropPrices     int       `json:"missing_drop_prices"`
	KamasPerHr            int64     `json:"kamas_per_hr"`
	XPPerHr               int64     `json:"xp_per_hr"`
	BonusPackApplied      bool      `json:"bonus_pack_applied"`
	DropMultiplier        float64   `json:"drop_multiplier"`
	XPMultiplier          float64   `json:"xp_multiplier"`
	KeyDrops              []string  `json:"key_drops"`
	Drops                 []DropROI `json:"drops,omitempty"`
	Recommended           string    `json:"recommended"`
	InBracket             bool      `json:"in_bracket"`
}

// EffectiveDropRate computes the Dofus Touch drop probability for a single roll given
// base rate (at 100 PP), player prospection, optional PP threshold, and Bonus Pack (+150%).
func EffectiveDropRate(baseRate float64, pp int, ppThreshold int, bonusPack bool) float64 {
	if baseRate <= 0 {
		return 0
	}
	effectivePP := pp
	if effectivePP <= 0 {
		effectivePP = 100
	}
	if ppThreshold > 0 && effectivePP < ppThreshold {
		return 0
	}
	mult := float64(effectivePP) / 100.0
	if bonusPack {
		mult *= BonusPackDropMultiplier
	}
	rate := baseRate * mult
	if rate > 1.0 {
		return 1.0
	}
	return rate
}

// RankFarmSpots computes Farm ROI for the profile's server HDV prices and recorded farm sessions.
func (s *Service) RankFarmSpots(p store.Profile, gd *data.GameData) ([]FarmSpotRank, error) {
	if gd == nil {
		return []FarmSpotRank{}, nil
	}
	prices, err := s.ListPrices(p.Server)
	if err != nil {
		return nil, err
	}
	var sessions []store.FarmSession
	if p.ID > 0 {
		sessions, err = s.store.ListFarmSessions(p.ID)
		if err != nil {
			return nil, err
		}
	}
	return ComputeFarmROI(p, gd, prices, sessions), nil
}

// RankFarmSpots estimates kamas/hr and xp/hr for each zone without stored HDV prices or sessions.
func RankFarmSpots(p store.Profile, gd *data.GameData) []FarmSpotRank {
	return ComputeFarmROI(p, gd, nil, nil)
}

// ComputeFarmROI calculates farming kamas/hour and XP/hour from monster drop tables,
// local server HDV prices, Bonus Pack (+150% XP/drops), and recorded session clear speeds.
func ComputeFarmROI(p store.Profile, gd *data.GameData, prices []PriceEntry, sessions []store.FarmSession) []FarmSpotRank {
	if gd == nil {
		return []FarmSpotRank{}
	}

	byItemID := make(map[int]PriceEntry, len(prices))
	byItemName := make(map[string]PriceEntry, len(prices))
	for _, pe := range prices {
		if pe.ItemID > 0 {
			byItemID[pe.ItemID] = pe
		}
		if key := strings.ToLower(strings.TrimSpace(pe.ItemName)); key != "" {
			byItemName[key] = pe
		}
	}

	type speedAgg struct {
		sessions int
		fights   int
		seconds  int
	}
	speedByZoneID := map[string]*speedAgg{}
	speedByZoneName := map[string]*speedAgg{}
	for _, sess := range sessions {
		durSec := sess.DurationSec
		if durSec <= 0 && sess.DurationMin > 0 {
			durSec = sess.DurationMin * 60
		}
		if sess.FightsDone <= 0 || durSec <= 0 {
			continue
		}
		if zid := strings.ToLower(strings.TrimSpace(sess.ZoneID)); zid != "" {
			agg := speedByZoneID[zid]
			if agg == nil {
				agg = &speedAgg{}
				speedByZoneID[zid] = agg
			}
			agg.sessions++
			agg.fights += sess.FightsDone
			agg.seconds += durSec
		}
		if zname := strings.ToLower(strings.TrimSpace(sess.ZoneName)); zname != "" {
			agg := speedByZoneName[zname]
			if agg == nil {
				agg = &speedAgg{}
				speedByZoneName[zname] = agg
			}
			agg.sessions++
			agg.fights += sess.FightsDone
			agg.seconds += durSec
		}
	}

	effectivePP := p.Prospection
	if effectivePP <= 0 {
		effectivePP = 100
	}
	dropMult := float64(effectivePP) / 100.0
	xpMult := 1.0 + float64(max(0, p.Wisdom))/100.0
	if p.BonusPack {
		dropMult *= BonusPackDropMultiplier
		xpMult *= BonusPackXPMultiplier
	}

	out := make([]FarmSpotRank, 0, len(gd.Zones))
	for _, z := range gd.Zones {
		inBracket := p.Level >= z.MinLevel && p.Level <= z.MaxLevel

		monsters := zoneMonsters(z, gd.Monsters)
		var dropROIs []DropROI
		var totalMonsterKamas float64
		pricedDrops := 0
		missingDrops := 0

		for _, m := range monsters {
			var monsterExpected float64
			for _, d := range m.Drops {
				effRate := EffectiveDropRate(d.BaseRate, effectivePP, d.PPThreshold, p.BonusPack)
				unitPrice := lookupUnitPrice(d, byItemID, byItemName)
				missing := unitPrice <= 0
				if missing {
					missingDrops++
				} else {
					pricedDrops++
				}
				expected := effRate * float64(unitPrice) * (1.0 - HDVFeeRate)
				monsterExpected += expected
				dropROIs = append(dropROIs, DropROI{
					MonsterName:   m.Name,
					ItemID:        d.ItemID,
					ItemName:      d.ItemName,
					BaseRate:      d.BaseRate,
					EffectiveRate: math.Round(effRate*1000) / 1000,
					PPThreshold:   d.PPThreshold,
					UnitPrice:     unitPrice,
					ExpectedKamas: math.Round(expected*10) / 10,
					MissingPrice:  missing,
				})
			}
			totalMonsterKamas += monsterExpected
		}

		avgGroupSize := z.AvgGroupSize
		if avgGroupSize <= 0 {
			avgGroupSize = DefaultAvgGroupSize
		}
		var expectedPerFight float64
		if len(monsters) > 0 {
			expectedPerFight = (totalMonsterKamas / float64(len(monsters))) * avgGroupSize
		}

		fightsPerHr := z.DefaultFightsPerHr
		if fightsPerHr <= 0 {
			fightsPerHr = DefaultFightsPerHour
		}
		speedSource := "default"
		sessionCount := 0
		totalFights := 0

		agg := speedByZoneID[strings.ToLower(z.ID)]
		if agg == nil {
			agg = speedByZoneName[strings.ToLower(z.Name)]
		}
		if agg != nil && agg.fights > 0 && agg.seconds > 0 {
			fightsPerHr = math.Round((float64(agg.fights)/(float64(agg.seconds)/3600.0))*10) / 10
			speedSource = "learned"
			sessionCount = agg.sessions
			totalFights = agg.fights
		}

		var kamasPerHr int64
		priceSource := "baseline"
		if pricedDrops > 0 {
			kamasPerHr = int64(math.Round(expectedPerFight * fightsPerHr))
			if missingDrops == 0 {
				priceSource = "hdv"
			} else {
				priceSource = "partial-hdv"
			}
		} else {
			kamasPerHr = int64(math.Round(float64(z.BaseKamasHr) * dropMult))
		}

		out = append(out, FarmSpotRank{
			ZoneID:                z.ID,
			ZoneName:              z.Name,
			SubAreas:              z.SubAreas,
			LevelRange:            formatLevelRange(z.MinLevel, z.MaxLevel),
			ExpectedKamasPerFight: math.Round(expectedPerFight*10) / 10,
			FightsPerHr:           fightsPerHr,
			SpeedSource:           speedSource,
			SessionCount:          sessionCount,
			TotalFightsLogged:     totalFights,
			PriceSource:           priceSource,
			MissingDropPrices:     missingDrops,
			KamasPerHr:            kamasPerHr,
			XPPerHr:               int64(math.Round(float64(z.BaseXPHr) * xpMult)),
			BonusPackApplied:      p.BonusPack,
			DropMultiplier:        math.Round(dropMult*100) / 100,
			XPMultiplier:          math.Round(xpMult*100) / 100,
			KeyDrops:              z.KeyDrops,
			Drops:                 dropROIs,
			Recommended:           z.Recommended,
			InBracket:             inBracket,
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

func zoneMonsters(z data.Zone, all []data.Monster) []data.Monster {
	subSet := make(map[string]bool, len(z.SubAreas))
	for _, sa := range z.SubAreas {
		subSet[strings.ToLower(strings.TrimSpace(sa))] = true
	}

	var regular []data.Monster
	var bosses []data.Monster
	for _, m := range all {
		matches := (m.ZoneID != "" && strings.EqualFold(m.ZoneID, z.ID)) ||
			strings.EqualFold(m.Zone, z.Name)
		if !matches && len(subSet) > 0 {
			for _, sa := range m.SubAreas {
				if subSet[strings.ToLower(strings.TrimSpace(sa))] {
					matches = true
					break
				}
			}
		}
		if !matches {
			continue
		}
		if m.IsBoss {
			bosses = append(bosses, m)
		} else {
			regular = append(regular, m)
		}
	}
	if len(regular) > 0 {
		return regular
	}
	return bosses
}

func lookupUnitPrice(d data.MonsterDrop, byID map[int]PriceEntry, byName map[string]PriceEntry) int64 {
	if d.ItemID > 0 {
		if pe, ok := byID[d.ItemID]; ok {
			if p := effectiveUnitPrice(pe); p > 0 {
				return p
			}
		}
	}
	if key := strings.ToLower(strings.TrimSpace(d.ItemName)); key != "" {
		if pe, ok := byName[key]; ok {
			if p := effectiveUnitPrice(pe); p > 0 {
				return p
			}
		}
	}
	return 0
}

func effectiveUnitPrice(pe PriceEntry) int64 {
	if pe.PriceUnit > 0 {
		return pe.PriceUnit
	}
	if pe.Price10 > 0 {
		return pe.Price10 / 10
	}
	if pe.Price100 > 0 {
		return pe.Price100 / 100
	}
	return 0
}
