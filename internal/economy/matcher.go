package economy

import (
	"math"
	"sort"
	"strings"
	"unicode"

	"dofus-touch-companion/internal/data"
)

// MatchCandidate is a ranked canonical item match for an OCR-extracted name.
type MatchCandidate struct {
	ItemID   int     `json:"item_id"`
	ItemName string  `json:"item_name"`
	ItemType string  `json:"item_type"`
	Score    float64 `json:"score"`
}

// MatchItem returns the top-3 canonical GameData items matching rawName with context boosts.
func MatchItem(rawName string, viewType string, gd *data.GameData, boostNames map[string]bool) []MatchCandidate {
	if gd == nil || len(gd.Items) == 0 {
		return nil
	}
	normQuery := normalizeName(rawName)
	if normQuery == "" {
		return nil
	}

	candidates := make([]MatchCandidate, 0, len(gd.Items))
	for _, it := range gd.Items {
		normItem := normalizeName(it.Name)
		score := stringSimilarity(normQuery, normItem)

		// Substring / prefix bonus for truncated HDV names (e.g. "Gobball Headg...")
		if strings.HasPrefix(normItem, normQuery) {
			score = max(score, 0.88)
		} else if strings.Contains(normItem, normQuery) && len(normQuery) >= 4 {
			score = max(score, 0.78)
		}

		// View-type context boost
		switch viewType {
		case "equipment_listings":
			if it.Type == "equipment" {
				score += 0.08
			}
		case "list", "lot_detail":
			if it.Type == "resource" || it.Type == "consumable" {
				score += 0.04
			}
		}

		// Profile / profession / watchlist context boost
		if boostNames != nil && boostNames[strings.ToLower(it.Name)] {
			score += 0.05
		}

		if score > 0.25 {
			candidates = append(candidates, MatchCandidate{
				ItemID:   it.ID,
				ItemName: it.Name,
				ItemType: it.Type,
				Score:    math.Round(min(1.0, score)*1000) / 1000,
			})
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		return len(candidates[i].ItemName) < len(candidates[j].ItemName)
	})

	if len(candidates) > 3 {
		candidates = candidates[:3]
	}
	return candidates
}

func normalizeName(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.ReplaceAll(s, "...", "")
	s = strings.ReplaceAll(s, "…", "")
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

func stringSimilarity(a, b string) float64 {
	if a == b {
		return 1.0
	}
	if a == "" || b == "" {
		return 0
	}
	dist := levenshtein(a, b)
	maxLen := max(len([]rune(a)), len([]rune(b)))
	levScore := 1.0 - float64(dist)/float64(maxLen)

	// Token overlap (Jaccard) helps when words are reordered or partially truncated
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

	return 0.65*levScore + 0.35*jaccard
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
			curr[j] = min(
				prev[j]+1,
				min(curr[j-1]+1, prev[j-1]+cost),
			)
		}
		prev, curr = curr, prev
	}
	return prev[len(rb)]
}
