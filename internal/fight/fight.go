package fight

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/store"
	"dofus-touch-companion/internal/vision"
)

// ElementOrder defines the canonical display order for Dofus Touch resistances.
var ElementOrder = []string{"neutral", "earth", "fire", "water", "air"}

// FightVisionClient abstracts vision extraction and grounded tactics chat for testing.
type FightVisionClient interface {
	ExtractFight(ctx context.Context, pngBytes []byte, keepAliveOverride string) (vision.FightExtraction, error)
	ChatTextWithKeepAlive(ctx context.Context, systemPrompt, userPrompt string, temperature float64, keepAliveOverride string) (content string, model string, provider string, err error)
}

// SearchResult is a zero-LLM instant search match for Path 1 quick-search.
type SearchResult struct {
	ID           int      `json:"id"`
	Name         string   `json:"name"`
	Level        int      `json:"level"`
	IsBoss       bool     `json:"is_boss"`
	Zone         string   `json:"zone"`
	HP           int      `json:"hp"`
	DangerBadges []string `json:"danger_badges,omitempty"`
}

// MonsterEntry pairs a canonical Monster ID with its count in an encounter.
type MonsterEntry struct {
	MonsterID int `json:"monster_id"`
	Count     int `json:"count"`
}

// ElementCell is one element cell in a monster's resistance matrix.
type ElementCell struct {
	Element      string `json:"element"`
	Resistance   int    `json:"resistance"`
	Tier         string `json:"tier"` // weak | neutral | resist | heavy
	ProfileMatch bool   `json:"profile_match"`
}

// MonsterCard is the scannable Fight Card for a single monster/boss.
type MonsterCard struct {
	Monster               data.Monster          `json:"monster"`
	Count                 int                   `json:"count"`
	Elements              []ElementCell         `json:"elements"`
	BestProfileElement    string                `json:"best_profile_element,omitempty"`
	BestProfileResistance int                   `json:"best_profile_resistance,omitempty"`
	DangerBadges          []string              `json:"danger_badges"`
	DeInvulnTrigger       string                `json:"de_invuln_trigger,omitempty"`
	DungeonAchievements   []AchievementReminder `json:"dungeon_achievements,omitempty"`
	PersonalNote          string                `json:"personal_note,omitempty"`
	NoteUpdatedAt         string                `json:"note_updated_at,omitempty"`
}

// GroupElementSummary aggregates elemental resistances across all monsters in an encounter.
type GroupElementSummary struct {
	Element       string `json:"element"`
	AvgResistance int    `json:"avg_resistance"`
	MinResistance int    `json:"min_resistance"`
	MaxResistance int    `json:"max_resistance"`
	Tier          string `json:"tier"`
	ProfileMatch  bool   `json:"profile_match"`
}

// FightCard is the complete 2-second scannable tactical card for the encounter.
type FightCard struct {
	ProfileName        string                `json:"profile_name"`
	ProfileClass       string                `json:"profile_class"`
	ProfileLevel       int                   `json:"profile_level"`
	ProfileElements    []string              `json:"profile_elements"`
	Monsters           []MonsterCard         `json:"monsters"`
	GroupMatrix        []GroupElementSummary `json:"group_matrix"`
	RecommendedElement string                `json:"recommended_element,omitempty"`
	AllDangerBadges    []string              `json:"all_danger_badges"`
}

// FightScanResult is returned by Path 2 screenshot scanning.
type FightScanResult struct {
	ViewType   vision.FightViewType `json:"view_type"`
	Card       FightCard            `json:"card"`
	Unmatched  []string             `json:"unmatched,omitempty"`
	Model      string               `json:"model,omitempty"`
	Provider   string               `json:"provider,omitempty"`
	DurationMs int64                `json:"duration_ms,omitempty"`
	KeepAlive  string               `json:"keep_alive,omitempty"`
}

// TacticsResponse is returned by the optional "Ask Tactics" LLM button.
type TacticsResponse struct {
	Answer    string `json:"answer"`
	Model     string `json:"model"`
	Provider  string `json:"provider"`
	LatencyMs int64  `json:"latency_ms"`
}

// SearchMonsters performs an instant (<5ms, zero-LLM) search across Touch monsters and dungeons.
func SearchMonsters(gd *data.GameData, cat *TacticsCatalog, query string, bossesOnly bool, limit int) []SearchResult {
	if gd == nil || len(gd.Monsters) == 0 {
		return []SearchResult{}
	}
	if limit <= 0 {
		limit = 20
	}
	q := normalizeText(query)
	type scored struct {
		res   SearchResult
		score int
	}
	var matches []scored
	for _, m := range gd.Monsters {
		if bossesOnly && !m.IsBoss {
			continue
		}
		nameNorm := normalizeText(m.Name)
		zoneNorm := normalizeText(m.Zone)
		lvlStr := strconv.Itoa(m.Level)

		score := 0
		switch {
		case q == "":
			if m.IsBoss {
				score = 100
			} else {
				score = 50
			}
		case nameNorm == q:
			score = 1000
		case strings.HasPrefix(nameNorm, q):
			score = 800
		case strings.Contains(nameNorm, q):
			score = 600
		case strings.Contains(zoneNorm, q):
			score = 400
		case lvlStr == q:
			score = 350
		default:
			continue
		}
		if m.IsBoss {
			score += 50
		}

		var badges []string
		if t, ok := cat.Lookup(m.ID, m.Name); ok {
			badges = append(badges, t.DangerBadges...)
		}
		matches = append(matches, scored{
			res: SearchResult{
				ID:           m.ID,
				Name:         m.Name,
				Level:        m.Level,
				IsBoss:       m.IsBoss,
				Zone:         m.Zone,
				HP:           m.HP,
				DangerBadges: badges,
			},
			score: score,
		})
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		if matches[i].res.Level != matches[j].res.Level {
			return matches[i].res.Level < matches[j].res.Level
		}
		return matches[i].res.Name < matches[j].res.Name
	})

	if len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]SearchResult, len(matches))
	for i := range matches {
		out[i] = matches[i].res
	}
	return out
}

// BuildFightCard constructs a grounded, scannable FightCard from Touch monster IDs and profile elements.
func BuildFightCard(
	p store.Profile,
	gd *data.GameData,
	cat *TacticsCatalog,
	entries []MonsterEntry,
	notesByID map[int]store.BossNote,
) FightCard {
	profElems := normalizeProfileElements(p.Elements)
	profElemSet := make(map[string]bool, len(profElems))
	for _, el := range profElems {
		profElemSet[el] = true
	}

	card := FightCard{
		ProfileName:     p.Name,
		ProfileClass:    p.Class,
		ProfileLevel:    p.Level,
		ProfileElements: profElems,
		Monsters:        []MonsterCard{},
		GroupMatrix:     []GroupElementSummary{},
		AllDangerBadges: []string{},
	}

	if gd == nil || len(entries) == 0 {
		return card
	}

	byID := make(map[int]data.Monster, len(gd.Monsters))
	for _, m := range gd.Monsters {
		byID[m.ID] = m
	}

	badgeSeen := map[string]bool{}
	for _, ent := range entries {
		m, ok := byID[ent.MonsterID]
		if !ok {
			continue
		}
		cnt := ent.Count
		if cnt <= 0 {
			cnt = 1
		}

		cells := make([]ElementCell, 0, len(ElementOrder))
		bestProfElem := ""
		bestProfRes := math.MaxInt32
		for _, el := range ElementOrder {
			res := m.Resistances[el]
			isMatch := profElemSet[el]
			cells = append(cells, ElementCell{
				Element:      el,
				Resistance:   res,
				Tier:         resistanceTier(res),
				ProfileMatch: isMatch,
			})
			if isMatch && res < bestProfRes {
				bestProfRes = res
				bestProfElem = el
			}
		}
		if bestProfElem == "" {
			bestProfRes = 0
		}

		var badges []string
		var deInvuln string
		var achs []AchievementReminder
		if t, ok := cat.Lookup(m.ID, m.Name); ok {
			badges = append(badges, t.DangerBadges...)
			deInvuln = t.DeInvulnTrigger
			achs = append(achs, t.DungeonAchievements...)
		}
		if badges == nil {
			badges = []string{}
		}
		for _, b := range badges {
			if !badgeSeen[b] {
				badgeSeen[b] = true
				card.AllDangerBadges = append(card.AllDangerBadges, b)
			}
		}

		personalNote := ""
		noteUpdated := ""
		if n, ok := notesByID[m.ID]; ok {
			personalNote = n.Notes
			noteUpdated = n.UpdatedAt
		}

		card.Monsters = append(card.Monsters, MonsterCard{
			Monster:               m,
			Count:                 cnt,
			Elements:              cells,
			BestProfileElement:    bestProfElem,
			BestProfileResistance: bestProfRes,
			DangerBadges:          badges,
			DeInvulnTrigger:       deInvuln,
			DungeonAchievements:   achs,
			PersonalNote:          personalNote,
			NoteUpdatedAt:         noteUpdated,
		})
	}

	if len(card.Monsters) > 0 {
		bestOverallElem := ""
		bestOverallAvg := math.MaxInt32
		bestProfElem := ""
		bestProfAvg := math.MaxInt32

		for idx, el := range ElementOrder {
			sum := 0
			minR := math.MaxInt32
			maxR := math.MinInt32
			for _, mc := range card.Monsters {
				r := mc.Elements[idx].Resistance
				sum += r
				if r < minR {
					minR = r
				}
				if r > maxR {
					maxR = r
				}
			}
			avg := int(math.Round(float64(sum) / float64(len(card.Monsters))))
			isMatch := profElemSet[el]
			card.GroupMatrix = append(card.GroupMatrix, GroupElementSummary{
				Element:       el,
				AvgResistance: avg,
				MinResistance: minR,
				MaxResistance: maxR,
				Tier:          resistanceTier(avg),
				ProfileMatch:  isMatch,
			})
			if avg < bestOverallAvg {
				bestOverallAvg = avg
				bestOverallElem = el
			}
			if isMatch && avg < bestProfAvg {
				bestProfAvg = avg
				bestProfElem = el
			}
		}
		if bestProfElem != "" {
			card.RecommendedElement = bestProfElem
		} else {
			card.RecommendedElement = bestOverallElem
		}
	}

	return card
}

// MatchMonster fuzzy-matches an OCR monster name against GameData.Monsters.
func MatchMonster(rawName string, levelHint int, gd *data.GameData) (data.Monster, float64, bool) {
	if gd == nil || len(gd.Monsters) == 0 {
		return data.Monster{}, 0, false
	}
	normQuery := normalizeText(rawName)
	if normQuery == "" {
		return data.Monster{}, 0, false
	}

	var best data.Monster
	bestScore := 0.0
	for _, m := range gd.Monsters {
		normMob := normalizeText(m.Name)
		score := similarity(normQuery, normMob)
		if strings.HasPrefix(normMob, normQuery) && len(normQuery) >= 4 {
			score = max(score, 0.88)
		} else if strings.Contains(normMob, normQuery) && len(normQuery) >= 4 {
			score = max(score, 0.78)
		}
		if levelHint > 0 && m.Level > 0 {
			diff := m.Level - levelHint
			if diff < 0 {
				diff = -diff
			}
			if diff == 0 {
				score += 0.08
			} else if diff <= 5 {
				score += 0.04
			}
		}
		if score > bestScore {
			bestScore = score
			best = m
		}
	}
	if bestScore < 0.55 {
		return data.Monster{}, bestScore, false
	}
	return best, min(1.0, bestScore), true
}

// ScanFightScreenshot runs Path 2 vision extraction on a screenshot and maps results to grounded Touch stats.
func ScanFightScreenshot(
	ctx context.Context,
	client FightVisionClient,
	p store.Profile,
	gd *data.GameData,
	cat *TacticsCatalog,
	notesByID map[int]store.BossNote,
	pngBytes []byte,
	dungeonMode bool,
) (FightScanResult, error) {
	if client == nil {
		return FightScanResult{}, errors.New("vision client is nil")
	}
	if len(pngBytes) == 0 {
		return FightScanResult{}, errors.New("screenshot is empty")
	}

	keepAlive := ""
	if dungeonMode {
		keepAlive = "10m"
	}

	ext, err := client.ExtractFight(ctx, pngBytes, keepAlive)
	if err != nil {
		return FightScanResult{}, err
	}

	entriesByID := map[int]int{}
	order := []int{}
	var unmatched []string

	for _, det := range ext.Monsters {
		m, _, ok := MatchMonster(det.Name, det.Level, gd)
		if !ok {
			if strings.TrimSpace(det.Name) != "" {
				unmatched = append(unmatched, det.Name)
			}
			continue
		}
		cnt := det.Count
		if cnt <= 0 {
			cnt = 1
		}
		if _, exists := entriesByID[m.ID]; !exists {
			order = append(order, m.ID)
		}
		entriesByID[m.ID] += cnt
	}

	entries := make([]MonsterEntry, 0, len(order))
	for _, id := range order {
		entries = append(entries, MonsterEntry{MonsterID: id, Count: entriesByID[id]})
	}

	return FightScanResult{
		ViewType:   ext.ViewType,
		Card:       BuildFightCard(p, gd, cat, entries, notesByID),
		Unmatched:  unmatched,
		Model:      ext.Model,
		Provider:   ext.Provider,
		DurationMs: ext.DurationMs,
		KeepAlive:  ext.KeepAlive,
	}, nil
}

const fightTacticsSystemPrompt = `You are the Dofus Touch Fight Prep Assistant.
STRICT GROUNDING RULES:
1. Dofus Touch ONLY: never mention or invent Dofus PC/Unity-only classes (Eliotrope, Huppermage, Ouginak, Forgelance) or PC/Unity mechanics (Idols, Infinite Dreams, Temporis, DofusDB, Dofus Unity).
2. Cite ONLY resistances, HP/AP/MP, danger badges, de-invuln triggers, and personal notes present in <FIGHT_CARD>. Never invent monster stats or spell effects.
3. Tailor the advice to the active profile's class and elements.
4. Keep the response ultra-concise (3-5 short bullet points) so the player can read it inside a 30-second turn timer.`

// BuildTacticsPrompt builds the grounded system and user prompts for the optional "Ask Tactics" button.
func BuildTacticsPrompt(card FightCard, question string) (string, string) {
	q := strings.TrimSpace(question)
	if q == "" {
		q = "Give me a 30-second turn-timer tactical summary: target priority, best element to hit, and how to handle any boss mechanics or danger badges."
	}
	b, _ := json.MarshalIndent(card, "", "  ")
	userPrompt := fmt.Sprintf("<FIGHT_CARD>\n%s\n</FIGHT_CARD>\n\nPlayer question: %s", string(b), q)
	return fightTacticsSystemPrompt, userPrompt
}

// AskTactics runs the optional grounded LLM tactical advice query over a FightCard.
func AskTactics(
	ctx context.Context,
	client FightVisionClient,
	card FightCard,
	question string,
	dungeonMode bool,
) (TacticsResponse, error) {
	if client == nil {
		return TacticsResponse{}, errors.New("vision/LLM client is nil")
	}
	if len(card.Monsters) == 0 {
		return TacticsResponse{}, errors.New("select or scan at least one monster first")
	}
	keepAlive := ""
	if dungeonMode {
		keepAlive = "10m"
	}
	sys, usr := BuildTacticsPrompt(card, question)
	start := time.Now()
	ans, model, provider, err := client.ChatTextWithKeepAlive(ctx, sys, usr, 0.2, keepAlive)
	if err != nil {
		return TacticsResponse{}, err
	}
	return TacticsResponse{
		Answer:    ans,
		Model:     model,
		Provider:  provider,
		LatencyMs: time.Since(start).Milliseconds(),
	}, nil
}

func resistanceTier(r int) string {
	switch {
	case r < 0:
		return "weak"
	case r == 0:
		return "neutral"
	case r < 20:
		return "resist"
	default:
		return "heavy"
	}
}

func normalizeProfileElements(elems []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(elems))
	for _, raw := range elems {
		el := strings.ToLower(strings.TrimSpace(raw))
		switch el {
		case "str", "strength":
			el = "earth"
		case "int", "intelligence":
			el = "fire"
		case "cha", "chance":
			el = "water"
		case "agi", "agility":
			el = "air"
		}
		if el != "" && !seen[el] {
			seen[el] = true
			out = append(out, el)
		}
	}
	return out
}

func normalizeText(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := false
	for _, r := range s {
		r = foldAccent(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

func foldAccent(r rune) rune {
	switch r {
	case 'à', 'â', 'ä', 'á', 'ã':
		return 'a'
	case 'é', 'è', 'ê', 'ë':
		return 'e'
	case 'î', 'ï', 'í', 'ì':
		return 'i'
	case 'ô', 'ö', 'ó', 'ò', 'õ':
		return 'o'
	case 'ù', 'û', 'ü', 'ú':
		return 'u'
	case 'ç':
		return 'c'
	case 'ñ':
		return 'n'
	default:
		return r
	}
}

func similarity(a, b string) float64 {
	if a == b {
		return 1.0
	}
	if a == "" || b == "" {
		return 0
	}
	dist := levenshtein(a, b)
	maxLen := max(len([]rune(a)), len([]rune(b)))
	lev := 1.0 - float64(dist)/float64(maxLen)

	ta := strings.Fields(a)
	tb := strings.Fields(b)
	setA := make(map[string]bool, len(ta))
	for _, t := range ta {
		setA[t] = true
	}
	inter := 0
	unionSet := make(map[string]bool, len(ta)+len(tb))
	for _, t := range ta {
		unionSet[t] = true
	}
	for _, t := range tb {
		unionSet[t] = true
		if setA[t] {
			inter++
		}
	}
	jaccard := 0.0
	if len(unionSet) > 0 {
		jaccard = float64(inter) / float64(len(unionSet))
	}
	return 0.65*lev + 0.35*jaccard
}

func levenshtein(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}
	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			curr[j] = min(prev[j]+1, min(curr[j-1]+1, prev[j-1]+cost))
		}
		prev, curr = curr, prev
	}
	return prev[len(rb)]
}
