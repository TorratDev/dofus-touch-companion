package coach

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/economy"
	"dofus-touch-companion/internal/planner"
	"dofus-touch-companion/internal/store"
)

// TextChatClient is the minimal interface satisfied by *vision.Client for text-only inference.
type TextChatClient interface {
	ChatText(ctx context.Context, systemPrompt, userPrompt string, temperature float64) (content string, model string, provider string, err error)
}

// ProfileSummary is the compact active-character context injected into the coach prompt.
type ProfileSummary struct {
	Name        string   `json:"name"`
	Class       string   `json:"class"`
	Elements    []string `json:"elements"`
	Level       int      `json:"level"`
	Server      string   `json:"server"`
	Budget      int64    `json:"budget"`
	Playtime    int      `json:"playtime_min"`
	Professions []string `json:"professions,omitempty"`
	Wisdom      int      `json:"wisdom"`
	Prospection int      `json:"prospection"`
	BonusPack   bool     `json:"bonus_pack"`
}

// MilestoneHint summarizes an unchecked milestone for the coach snapshot.
type MilestoneHint struct {
	ID         string          `json:"id"`
	Track      planner.TrackID `json:"track"`
	Title      string          `json:"title"`
	MinLevel   int             `json:"min_level"`
	MaxLevel   int             `json:"max_level"`
	EstMinutes int             `json:"est_minutes"`
	Reason     string          `json:"reason,omitempty"`
}

// CraftHint summarizes a fresh, profitable craft from the server's HDV book.
type CraftHint struct {
	ResultName      string  `json:"result_name"`
	Profession      string  `json:"profession"`
	NetProfit       int64   `json:"net_profit"`
	ROIPercent      float64 `json:"roi_percent"`
	CapitalRequired int64   `json:"capital_required"`
	Freshness       string  `json:"freshness"`
}

// FarmHint summarizes a top-ranked farm spot for the active profile.
type FarmHint struct {
	ZoneName    string   `json:"zone_name"`
	LevelRange  string   `json:"level_range"`
	KamasPerHr  int64    `json:"kamas_per_hr"`
	XPPerHr     int64    `json:"xp_per_hr"`
	PriceSource string   `json:"price_source"`
	SpeedSource string   `json:"speed_source"`
	KeyDrops    []string `json:"key_drops,omitempty"`
	InBracket   bool     `json:"in_bracket"`
}

// GearBreakpointHint summarizes the next gear spike and live budget gap.
type GearBreakpointHint struct {
	BreakpointLevel int      `json:"breakpoint_level"`
	Title           string   `json:"title"`
	GearSets        []string `json:"gear_sets,omitempty"`
	TargetAPMP      string   `json:"target_ap_mp,omitempty"`
	EstimatedCost   int64    `json:"estimated_cost"`
	BudgetGap       int64    `json:"budget_gap"`
}

// Snapshot is the live, grounded state injected into the local LLM coach.
type Snapshot struct {
	GeneratedAt         string              `json:"generated_at"`
	Profile             ProfileSummary      `json:"profile"`
	GoalMode            planner.GoalMode    `json:"goal_mode"`
	SessionMin          int                 `json:"session_min"`
	UncheckedMilestones []MilestoneHint     `json:"unchecked_milestones"`
	TopFreshCrafts      []CraftHint         `json:"top_fresh_crafts"`
	TopFarmSpots        []FarmHint          `json:"top_farm_spots"`
	NextGearBreakpoint  *GearBreakpointHint `json:"next_gear_breakpoint,omitempty"`
}

// Response is returned by an on-demand coach query.
type Response struct {
	Answer    string   `json:"answer"`
	Model     string   `json:"model"`
	Provider  string   `json:"provider"`
	LatencyMs int64    `json:"latency_ms"`
	Snapshot  Snapshot `json:"snapshot"`
}

// Service builds grounded snapshots and runs on-demand coach queries.
type Service struct {
	store   *store.Store
	planner *planner.Service
	economy *economy.Service
}

func NewService(st *store.Store, pl *planner.Service, ec *economy.Service) *Service {
	return &Service{
		store:   st,
		planner: pl,
		economy: ec,
	}
}

// BuildSnapshot collects live profile, unchecked milestones, top 5 fresh crafts, top 3 farm spots, and budget gap.
func (s *Service) BuildSnapshot(p store.Profile, gd *data.GameData, cat *planner.Catalog, opts planner.BriefOptions) (Snapshot, error) {
	now := opts.Now.UTC()
	if opts.Now.IsZero() {
		now = time.Now().UTC()
	}
	mode := planner.NormalizeGoalMode(string(opts.GoalMode))
	sessionMin := planner.NormalizeSessionMin(opts.SessionMin, p.Playtime)

	snap := Snapshot{
		GeneratedAt: now.Format(time.RFC3339),
		Profile: ProfileSummary{
			Name:        p.Name,
			Class:       p.Class,
			Elements:    p.Elements,
			Level:       p.Level,
			Server:      p.Server,
			Budget:      p.Budget,
			Playtime:    p.Playtime,
			Professions: p.Professions,
			Wisdom:      p.Wisdom,
			Prospection: p.Prospection,
			BonusPack:   p.BonusPack,
		},
		GoalMode:            mode,
		SessionMin:          sessionMin,
		UncheckedMilestones: []MilestoneHint{},
		TopFreshCrafts:      []CraftHint{},
		TopFarmSpots:        []FarmHint{},
	}

	if s.planner != nil && cat != nil {
		brief, err := s.planner.BuildSessionBrief(p, gd, cat, opts)
		if err != nil {
			return Snapshot{}, err
		}
		seen := map[string]bool{}
		for _, r := range brief.Recommended {
			if len(snap.UncheckedMilestones) >= 10 {
				break
			}
			seen[r.ID] = true
			snap.UncheckedMilestones = append(snap.UncheckedMilestones, MilestoneHint{
				ID:         r.ID,
				Track:      r.Track,
				Title:      r.Title,
				MinLevel:   r.MinLevel,
				MaxLevel:   r.MaxLevel,
				EstMinutes: r.EstMinutes,
				Reason:     r.Reason,
			})
		}
		for _, tr := range brief.Tracks {
			if tr.ID == planner.TrackGearBreakpoints {
				continue
			}
			for _, it := range tr.Items {
				if len(snap.UncheckedMilestones) >= 10 {
					break
				}
				if it.Completed || seen[it.ID] {
					continue
				}
				if p.Level+15 >= it.MinLevel && p.Level <= it.MaxLevel+20 {
					seen[it.ID] = true
					snap.UncheckedMilestones = append(snap.UncheckedMilestones, MilestoneHint{
						ID:         it.ID,
						Track:      it.Track,
						Title:      it.Title,
						MinLevel:   it.MinLevel,
						MaxLevel:   it.MaxLevel,
						EstMinutes: it.EstMinutes,
						Reason:     it.Reason,
					})
				}
			}
		}
		if brief.NextGearBreakpoint != nil {
			bp := brief.NextGearBreakpoint
			snap.NextGearBreakpoint = &GearBreakpointHint{
				BreakpointLevel: bp.BreakpointLevel,
				Title:           bp.Title,
				GearSets:        bp.GearSets,
				TargetAPMP:      bp.TargetAPMP,
				EstimatedCost:   bp.LiveCost,
				BudgetGap:       bp.BudgetGap,
			}
		}
	}

	if s.economy != nil && gd != nil {
		crafts, err := s.economy.AnalyzeCraftsWithOptions(p, gd, economy.CraftFilter{Qty: 1})
		if err == nil {
			for _, c := range crafts {
				if c.Freshness != "fresh" || c.MissingPrices > 0 {
					continue
				}
				snap.TopFreshCrafts = append(snap.TopFreshCrafts, CraftHint{
					ResultName:      c.ResultName,
					Profession:      c.Profession,
					NetProfit:       c.NetProfit,
					ROIPercent:      c.ROIPercent,
					CapitalRequired: c.CapitalRequired,
					Freshness:       c.Freshness,
				})
				if len(snap.TopFreshCrafts) >= 5 {
					break
				}
			}
		}

		spots, err := s.economy.RankFarmSpots(p, gd)
		if err == nil {
			for _, sp := range spots {
				snap.TopFarmSpots = append(snap.TopFarmSpots, FarmHint{
					ZoneName:    sp.ZoneName,
					LevelRange:  sp.LevelRange,
					KamasPerHr:  sp.KamasPerHr,
					XPPerHr:     sp.XPPerHr,
					PriceSource: sp.PriceSource,
					SpeedSource: sp.SpeedSource,
					KeyDrops:    sp.KeyDrops,
					InBracket:   sp.InBracket,
				})
				if len(snap.TopFarmSpots) >= 3 {
					break
				}
			}
		}
	}

	return snap, nil
}

const coachSystemPrompt = `You are the Dofus Touch Companion local progression coach.
STRICT GROUNDING RULES:
1. Dofus Touch ONLY: never mention or invent Dofus PC/Unity-only classes (Eliotrope, Huppermage, Ouginak, Forgelance) or PC/Unity mechanics (Infinite Dreams, Temporis, Idols, DofusDB, Dofus Unity).
2. Cite ONLY prices, craft profits, farm spots, gear budgets, and milestones present in <LIVE_SNAPSHOT>. Never invent kamas prices or profit numbers.
3. If <LIVE_SNAPSHOT> has empty top_fresh_crafts or baseline farm spots, explicitly tell the player to record fresh HDV prices rather than guessing market values.
4. Tailor advice directly to the active profile's class, elements, level, budget, goal_mode, and session_min.
5. Keep the response concise, structured, and immediately actionable (3-5 bullet points max).`

// BuildPrompt constructs the grounded system and user prompts for the local LLM coach.
func BuildPrompt(snap Snapshot, question string) (string, string) {
	b, _ := json.MarshalIndent(snap, "", "  ")
	userPrompt := fmt.Sprintf("<LIVE_SNAPSHOT>\n%s\n</LIVE_SNAPSHOT>\n\nPlayer question: %s", string(b), strings.TrimSpace(question))
	return coachSystemPrompt, userPrompt
}

// Ask runs an on-demand coach query using the provided TextChatClient (reusing qwen3-vl:8b in text mode).
func (s *Service) Ask(
	ctx context.Context,
	client TextChatClient,
	p store.Profile,
	gd *data.GameData,
	cat *planner.Catalog,
	opts planner.BriefOptions,
	question string,
) (Response, error) {
	q := strings.TrimSpace(question)
	if q == "" {
		return Response{}, errors.New("coach question cannot be empty")
	}
	if client == nil {
		return Response{}, errors.New("vision/LLM client is nil")
	}

	snap, err := s.BuildSnapshot(p, gd, cat, opts)
	if err != nil {
		return Response{}, err
	}
	sys, usr := BuildPrompt(snap, q)

	start := time.Now()
	ans, model, provider, err := client.ChatText(ctx, sys, usr, 0.2)
	if err != nil {
		return Response{}, err
	}

	return Response{
		Answer:    ans,
		Model:     model,
		Provider:  provider,
		LatencyMs: time.Since(start).Milliseconds(),
		Snapshot:  snap,
	}, nil
}
