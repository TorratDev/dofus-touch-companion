package planner

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"dofus-touch-companion/internal/build"
	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/economy"
	"dofus-touch-companion/internal/store"
)

// GoalMode controls how the deterministic Session Brief ranks milestones.
type GoalMode string

const (
	GoalBalanced  GoalMode = "balanced"
	GoalRushXP    GoalMode = "rush_xp"
	GoalMakeKamas GoalMode = "make_kamas"
)

// NormalizeGoalMode parses a user-supplied goal mode string, defaulting to balanced.
func NormalizeGoalMode(raw string) GoalMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "rush_xp", "xp", "rush", "level":
		return GoalRushXP
	case "make_kamas", "kamas", "gold", "economy":
		return GoalMakeKamas
	default:
		return GoalBalanced
	}
}

// NormalizeSessionMin snaps session duration to 30, 60, or 120 minutes.
func NormalizeSessionMin(min int, fallback int) int {
	v := min
	if v <= 0 {
		v = fallback
	}
	switch {
	case v <= 0:
		return 60
	case v <= 40:
		return 30
	case v <= 90:
		return 60
	default:
		return 120
	}
}

// BriefOptions configures a deterministic Session Brief run.
type BriefOptions struct {
	GoalMode   GoalMode
	SessionMin int
	Now        time.Time // optional clock override for deterministic tests (defaults to time.Now().UTC())
}

// MilestoneStatus pairs a curated milestone with live profile state, HDV price links, and ranking score.
type MilestoneStatus struct {
	CuratedMilestone
	Completed           bool    `json:"completed"`
	Unlocked            bool    `json:"unlocked"`
	Score               float64 `json:"score"`
	Reason              string  `json:"reason,omitempty"`
	LiveCost            int64   `json:"live_cost,omitempty"`
	BudgetGap           int64   `json:"budget_gap,omitempty"`
	LinkedItemName      string  `json:"linked_item_name,omitempty"`
	LinkedItemPrice     int64   `json:"linked_item_price,omitempty"`
	LinkedItemFreshness string  `json:"linked_item_freshness,omitempty"`
	ClassTip            string  `json:"class_tip,omitempty"`
}

// TrackGroup represents one of the 4 curated progression tracks with completion counts.
type TrackGroup struct {
	ID             TrackID           `json:"id"`
	Title          string            `json:"title"`
	Description    string            `json:"description"`
	CompletedCount int               `json:"completed_count"`
	TotalCount     int               `json:"total_count"`
	Items          []MilestoneStatus `json:"items"`
}

// PinnedBuildSummary surfaces the active pinned GoalBuild's live cost and budget gap in SessionBrief.
type PinnedBuildSummary struct {
	BuildID       int64    `json:"build_id"`
	BuildName     string   `json:"build_name"`
	TargetLevel   int      `json:"target_level"`
	RemainingCost int64    `json:"remaining_cost"`
	BudgetGap     int64    `json:"budget_gap"`
	OwnedCount    int      `json:"owned_count"`
	FilledSlots   int      `json:"filled_slots"`
	MissingPrices []string `json:"missing_prices,omitempty"`
}

// SessionBrief is the complete deterministic (<10ms) progression brief for a character.
type SessionBrief struct {
	ProfileID          int64               `json:"profile_id"`
	ProfileName        string              `json:"profile_name"`
	Class              string              `json:"class"`
	Elements           []string            `json:"elements"`
	Level              int                 `json:"level"`
	Budget             int64               `json:"budget"`
	GoalMode           GoalMode            `json:"goal_mode"`
	SessionMin         int                 `json:"session_min"`
	DailyDate          string              `json:"daily_date"`
	GeneratedInMicros  int64               `json:"generated_in_micros"`
	Recommended        []MilestoneStatus   `json:"recommended"`
	RecommendedMin     int                 `json:"recommended_min"`
	Tracks             []TrackGroup        `json:"tracks"`
	NextGearBreakpoint *MilestoneStatus    `json:"next_gear_breakpoint,omitempty"`
	PinnedBuild        *PinnedBuildSummary `json:"pinned_build,omitempty"`
	TotalCompleted     int                 `json:"total_completed"`
	TotalMilestones    int                 `json:"total_milestones"`
}

// ToggleMilestone persists completion of a curated milestone in milestone_checks.
func (s *Service) ToggleMilestone(profileID int64, track, milestoneID string, completed bool) error {
	return s.store.SetMilestoneCheck(profileID, track, milestoneID, completed)
}

// BuildSessionBrief builds the deterministic 4-track progression brief in <10ms without any LLM call.
func (s *Service) BuildSessionBrief(p store.Profile, gd *data.GameData, cat *Catalog, opts BriefOptions) (SessionBrief, error) {
	start := time.Now()
	now := opts.Now.UTC()
	if opts.Now.IsZero() {
		now = time.Now().UTC()
	}
	todayUTC := now.Format("2006-01-02")
	mode := NormalizeGoalMode(string(opts.GoalMode))
	sessionMin := NormalizeSessionMin(opts.SessionMin, p.Playtime)

	brief := SessionBrief{
		ProfileID:   p.ID,
		ProfileName: p.Name,
		Class:       p.Class,
		Elements:    p.Elements,
		Level:       p.Level,
		Budget:      p.Budget,
		GoalMode:    mode,
		SessionMin:  sessionMin,
		DailyDate:   todayUTC,
		Recommended: []MilestoneStatus{},
		Tracks:      make([]TrackGroup, 0, len(AllTracks)),
	}
	if cat == nil || len(cat.Milestones) == 0 {
		brief.GeneratedInMicros = time.Since(start).Microseconds()
		return brief, nil
	}

	checks, err := s.store.ListMilestoneChecks(p.ID)
	if err != nil {
		return SessionBrief{}, err
	}
	checkMap := make(map[string]store.MilestoneCheck, len(checks))
	for _, c := range checks {
		checkMap[c.MilestoneID+":"+c.TaskID] = c
	}

	prices, err := s.store.LatestPrices(p.Server)
	if err != nil {
		return SessionBrief{}, err
	}
	priceByName := make(map[string]store.PriceObservation, len(prices))
	for _, pr := range prices {
		priceByName[strings.ToLower(strings.TrimSpace(pr.ItemName))] = pr
	}

	// First pass: evaluate completion (with daily auto-reset) so prerequisite checks are accurate.
	completedByID := make(map[string]bool, len(cat.Milestones))
	for _, m := range cat.Milestones {
		c, ok := checkMap[string(m.Track)+":"+m.ID]
		if !ok {
			// Also check legacy/alternate key if stored without track prefix
			c, ok = checkMap[m.ID+":"+m.ID]
		}
		done := false
		if ok && c.Completed {
			if strings.EqualFold(m.Repeatable, "daily") {
				done = strings.HasPrefix(c.UpdatedAt, todayUTC)
			} else {
				done = true
			}
		}
		completedByID[m.ID] = done
	}

	// Second pass: enrich each milestone with HDV links, budget gap, class tip, and deterministic score.
	byTrack := make(map[TrackID][]MilestoneStatus, len(AllTracks))
	actionable := make([]MilestoneStatus, 0, len(cat.Milestones))
	var nextBP *MilestoneStatus

	for _, m := range cat.Milestones {
		done := completedByID[m.ID]
		unlocked := true
		for _, pre := range m.Prerequisites {
			if !completedByID[pre] {
				unlocked = false
				break
			}
		}

		st := MilestoneStatus{
			CuratedMilestone: m,
			Completed:        done,
			Unlocked:         unlocked,
			ClassTip:         classElementTip(p, m),
		}

		// Link HDV price for Almanax / daily / gear items.
		var linkedTotal int64
		var linkedCount int
		for _, itemName := range m.LinkedItems {
			pr, ok := priceByName[strings.ToLower(strings.TrimSpace(itemName))]
			if !ok {
				continue
			}
			unitPrice := pr.PriceUnit
			if unitPrice <= 0 && pr.Price10 > 0 {
				unitPrice = pr.Price10 / 10
			}
			if unitPrice <= 0 && pr.Price100 > 0 {
				unitPrice = pr.Price100 / 100
			}
			if unitPrice <= 0 {
				continue
			}
			linkedCount++
			linkedTotal += unitPrice
			if st.LinkedItemName == "" {
				st.LinkedItemName = pr.ItemName
				st.LinkedItemPrice = unitPrice
				st.LinkedItemFreshness = economy.FreshnessBadge(pr.ObservedAt, now)
			}
		}

		if m.Track == TrackGearBreakpoints {
			st.LiveCost = m.EstimatedCost
			if linkedCount > 0 && st.LiveCost <= 0 {
				st.LiveCost = linkedTotal
			}
			if st.LiveCost > p.Budget {
				st.BudgetGap = st.LiveCost - p.Budget
			}
			if !done && m.BreakpointLevel >= p.Level {
				if nextBP == nil || m.BreakpointLevel < nextBP.BreakpointLevel {
					cp := st
					nextBP = &cp
				}
			}
		}

		st.Score, st.Reason = scoreMilestone(p, st, mode)
		byTrack[m.Track] = append(byTrack[m.Track], st)

		brief.TotalMilestones++
		if done {
			brief.TotalCompleted++
		} else if m.Track != TrackGearBreakpoints && p.Level+10 >= m.MinLevel && p.Level <= m.MaxLevel+15 {
			actionable = append(actionable, st)
		}
	}

	// Fallback if character is lv 200 and all >= breakpoints are checked, or none matched.
	if nextBP == nil {
		bps := byTrack[TrackGearBreakpoints]
		if len(bps) > 0 {
			for i := range bps {
				if !bps[i].Completed {
					cp := bps[i]
					nextBP = &cp
					break
				}
			}
			if nextBP == nil {
				cp := bps[len(bps)-1]
				nextBP = &cp
			}
		}
	}
	brief.NextGearBreakpoint = nextBP

	if pinned, ok, err := s.store.GetPinnedGoalBuild(p.ID); err == nil && ok {
		if list, err := build.NewService(s.store).PriceBuild(p, gd, pinned); err == nil {
			brief.PinnedBuild = &PinnedBuildSummary{
				BuildID:       list.BuildID,
				BuildName:     list.BuildName,
				TargetLevel:   list.TargetLevel,
				RemainingCost: list.RemainingCost,
				BudgetGap:     list.BudgetGap,
				OwnedCount:    list.OwnedCount,
				FilledSlots:   list.FilledSlots,
				MissingPrices: list.MissingPrices,
			}
			if brief.NextGearBreakpoint != nil {
				brief.NextGearBreakpoint.LiveCost = list.RemainingCost
				brief.NextGearBreakpoint.BudgetGap = list.BudgetGap
			}
		}
	}

	for _, meta := range AllTracks {
		items := byTrack[meta.ID]
		doneCount := 0
		for _, it := range items {
			if it.Completed {
				doneCount++
			}
		}
		brief.Tracks = append(brief.Tracks, TrackGroup{
			ID:             meta.ID,
			Title:          meta.Title,
			Description:    meta.Description,
			CompletedCount: doneCount,
			TotalCount:     len(items),
			Items:          items,
		})
	}

	// Deterministic ranking for Session Brief recommendation.
	sort.SliceStable(actionable, func(i, j int) bool {
		if actionable[i].Score != actionable[j].Score {
			return actionable[i].Score > actionable[j].Score
		}
		if actionable[i].Priority != actionable[j].Priority {
			return actionable[i].Priority > actionable[j].Priority
		}
		return actionable[i].ID < actionable[j].ID
	})

	usedMin := 0
	for _, item := range actionable {
		if len(brief.Recommended) == 0 || usedMin+item.EstMinutes <= sessionMin {
			brief.Recommended = append(brief.Recommended, item)
			usedMin += item.EstMinutes
		}
		if usedMin >= sessionMin || len(brief.Recommended) >= 6 {
			break
		}
	}
	brief.RecommendedMin = usedMin
	brief.GeneratedInMicros = time.Since(start).Microseconds()
	return brief, nil
}

func scoreMilestone(p store.Profile, st MilestoneStatus, mode GoalMode) (float64, string) {
	xpW, kamasW, prioW := 0.40, 0.40, 0.20
	switch mode {
	case GoalRushXP:
		xpW, kamasW, prioW = 0.70, 0.15, 0.15
	case GoalMakeKamas:
		xpW, kamasW, prioW = 0.15, 0.70, 0.15
	}

	base := (st.XPWeight*xpW + st.KamasWeight*kamasW + (float64(st.Priority)/100.0)*prioW) * 100.0

	var reasonParts []string
	// Level fit bonus/penalty
	if p.Level >= st.MinLevel && p.Level <= st.MaxLevel {
		base += 18.0
		reasonParts = append(reasonParts, fmt.Sprintf("in-bracket (Lv %d-%d)", st.MinLevel, st.MaxLevel))
	} else if p.Level < st.MinLevel {
		gap := st.MinLevel - p.Level
		base -= float64(gap) * 2.5
		reasonParts = append(reasonParts, fmt.Sprintf("%d lvl below min", gap))
	} else {
		over := p.Level - st.MaxLevel
		base -= float64(over) * 1.2
	}

	if st.Unlocked {
		base += 8.0
	} else {
		base -= 18.0
		reasonParts = append(reasonParts, "prerequisite pending")
	}

	if strings.EqualFold(st.Repeatable, "daily") {
		base += 10.0
		reasonParts = append(reasonParts, "daily reset")
	}

	if st.AlmanaxOffering && st.LinkedItemPrice > 0 && st.RewardKamas > 0 {
		if st.LinkedItemPrice <= st.RewardKamas {
			base += 12.0
			reasonParts = append(reasonParts, fmt.Sprintf("Almanax +ROI (%d k vs %d k reward)", st.LinkedItemPrice, st.RewardKamas))
		} else {
			base -= 10.0
			reasonParts = append(reasonParts, fmt.Sprintf("Almanax pricey (%d k vs %d k reward)", st.LinkedItemPrice, st.RewardKamas))
		}
	}

	if p.BonusPack && st.XPWeight >= 0.8 {
		base += 4.0
	}

	if len(reasonParts) == 0 {
		reasonParts = append(reasonParts, fmt.Sprintf("high %s ROI", mode))
	}
	return base, strings.Join(reasonParts, " · ")
}

func classElementTip(p store.Profile, m CuratedMilestone) string {
	cls := strings.TrimSpace(p.Class)
	if cls == "" {
		return ""
	}
	elem := "your main element"
	if len(p.Elements) > 0 && strings.TrimSpace(p.Elements[0]) != "" {
		elem = strings.Join(p.Elements, "/")
	}
	switch m.Track {
	case TrackGearBreakpoints:
		return fmt.Sprintf("Prioritize %s stats and %s for %s.", elem, m.TargetAPMP, cls)
	case TrackTouchAccelerators:
		return fmt.Sprintf("%s (%s): focus fast burst/range clears for %dm.", cls, elem, m.EstMinutes)
	default:
		return ""
	}
}
