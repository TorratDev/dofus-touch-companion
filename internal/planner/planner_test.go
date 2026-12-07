package planner

import (
	"testing"
	"time"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/store"
)

func TestBuildPlanAndToggleTask(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	p, err := s.CreateProfile(store.Profile{Name: "PlannerHero", Level: 28})
	if err != nil {
		t.Fatal(err)
	}
	gd := &data.GameData{
		Milestones: []data.Milestone{
			{ID: "m1-20", Title: "1-20", MinLevel: 1, MaxLevel: 20},
			{
				ID:       "m20-50",
				Title:    "20-50",
				MinLevel: 20,
				MaxLevel: 50,
				Tasks: []data.MilestoneTask{
					{ID: "t1", Title: "Gobball Dungeon", Kind: "dungeon"},
					{ID: "t2", Title: "Silver Dofus", Kind: "quest"},
				},
			},
		},
	}

	svc := NewService(s)
	if err := svc.ToggleTask(p.ID, "m20-50", "t1", true); err != nil {
		t.Fatal(err)
	}
	plan, err := svc.BuildPlan(p, gd)
	if err != nil {
		t.Fatal(err)
	}
	if plan.MilestoneID != "m20-50" || plan.LevelsToNext != 22 || plan.CompletedCount != 1 || plan.TotalCount != 2 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
}

func TestLoadAndValidateCuratedCatalog(t *testing.T) {
	cat, err := LoadCatalog(DefaultCatalogPath(""))
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	if len(cat.Milestones) < 40 || len(cat.Milestones) > 60 {
		t.Fatalf("expected 40-60 curated milestones, got %d", len(cat.Milestones))
	}

	counts := map[TrackID]int{}
	for _, m := range cat.Milestones {
		counts[m.Track]++
	}
	for _, tr := range AllTracks {
		if counts[tr.ID] == 0 {
			t.Fatalf("track %s has 0 milestones", tr.ID)
		}
	}
}

func TestSessionBriefRankingDailyResetAndLatency(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	cat, err := LoadCatalog(DefaultCatalogPath(""))
	if err != nil {
		t.Fatal(err)
	}

	p, err := s.CreateProfile(store.Profile{
		Name:     "TouchCra",
		Class:    "Cra",
		Elements: []string{"Intelligence"},
		Level:    58,
		Server:   "Talok",
		Budget:   200000,
		Playtime: 60,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Record a live price for Gobball Wool (linked to Almanax offering)
	if _, err := s.AddPriceObservation(store.PriceObservation{
		Server:    "Talok",
		ItemID:    384,
		ItemName:  "Gobball Wool",
		PriceUnit: 450,
		Source:    "manual",
	}); err != nil {
		t.Fatal(err)
	}

	svc := NewService(s)
	nowUTC := time.Now().UTC()

	// Check off a permanent milestone and a daily milestone today.
	if err := svc.ToggleMilestone(p.ID, string(TrackDofusQuests), "dq-incarnam", true); err != nil {
		t.Fatal(err)
	}
	if err := svc.ToggleMilestone(p.ID, string(TrackDailyChecklist), "dc-daily-missions", true); err != nil {
		t.Fatal(err)
	}

	briefXP, err := svc.BuildSessionBrief(p, nil, cat, BriefOptions{
		GoalMode:   GoalRushXP,
		SessionMin: 30,
		Now:        nowUTC,
	})
	if err != nil {
		t.Fatal(err)
	}
	if briefXP.GeneratedInMicros >= 10000 {
		t.Fatalf("expected <10ms brief generation, got %d us", briefXP.GeneratedInMicros)
	}
	if briefXP.SessionMin != 30 || briefXP.RecommendedMin > 30 && len(briefXP.Recommended) > 1 {
		t.Fatalf("unexpected 30m session budget: %d min across %d items", briefXP.RecommendedMin, len(briefXP.Recommended))
	}
	if briefXP.NextGearBreakpoint == nil || briefXP.NextGearBreakpoint.BreakpointLevel != 60 {
		t.Fatalf("expected next gear breakpoint Lv 60, got %+v", briefXP.NextGearBreakpoint)
	}
	if briefXP.NextGearBreakpoint.BudgetGap != 250000 {
		t.Fatalf("expected budget gap 250000 (450000 - 200000), got %d", briefXP.NextGearBreakpoint.BudgetGap)
	}

	// Verify daily checklist item is marked completed today and Almanax has live HDV price.
	var foundDailyDone, foundAlmanax bool
	for _, tr := range briefXP.Tracks {
		if tr.ID == TrackDailyChecklist {
			for _, it := range tr.Items {
				if it.ID == "dc-daily-missions" && it.Completed {
					foundDailyDone = true
				}
				if it.ID == "dc-almanax" && it.LinkedItemName == "Gobball Wool" && it.LinkedItemPrice == 450 {
					foundAlmanax = true
				}
			}
		}
	}
	if !foundDailyDone {
		t.Fatal("expected dc-daily-missions to be completed today")
	}
	if !foundAlmanax {
		t.Fatal("expected dc-almanax to link Gobball Wool price 450")
	}

	// Advance clock by 24h -> daily checklist should auto-reset while permanent milestone stays checked.
	tomorrow := nowUTC.Add(24 * time.Hour)
	briefTomorrow, err := svc.BuildSessionBrief(p, nil, cat, BriefOptions{
		GoalMode:   GoalMakeKamas,
		SessionMin: 120,
		Now:        tomorrow,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range briefTomorrow.Tracks {
		if tr.ID == TrackDailyChecklist {
			for _, it := range tr.Items {
				if it.ID == "dc-daily-missions" && it.Completed {
					t.Fatal("expected dc-daily-missions to auto-reset on next UTC day")
				}
			}
		}
		if tr.ID == TrackDofusQuests {
			for _, it := range tr.Items {
				if it.ID == "dq-incarnam" && !it.Completed {
					t.Fatal("expected permanent milestone dq-incarnam to stay completed")
				}
			}
		}
	}
}

func TestSessionBriefPinnedBuildBudgetGap(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	p, err := s.CreateProfile(store.Profile{
		Name:   "PinnedBuilder",
		Class:  "Cra",
		Level:  58,
		Server: "Talok",
		Budget: 10000,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.AddPriceObservation(store.PriceObservation{
		Server:    "Talok",
		ItemName:  "Gelano",
		PriceUnit: 55000,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddPriceObservation(store.PriceObservation{
		Server:    "Talok",
		ItemName:  "Coco Blop Amulet",
		PriceUnit: 15000,
	}); err != nil {
		t.Fatal(err)
	}

	gb, err := s.SaveGoalBuild(store.GoalBuild{
		ProfileID:   p.ID,
		Name:        "Lv 60 16-Slot Goal",
		TargetLevel: 60,
		Slots: map[string]string{
			"hat": "Caracap", "cape": "Tofu Cape", "amulet": "Coco Blop Amulet",
			"ring1": "Gelano", "ring2": "Coco Blop Ring", "belt": "Coco Blop Belt",
			"boots": "Coco Blop Boots", "weapon": "God Rod", "shield": "Feudala Shield",
			"pet": "Bwak Air", "dofus1": "Silver Dofus", "dofus2": "Cawwot Dofus",
			"dofus3": "Dokoko", "dofus4": "Acrobat", "dofus5": "Survivor", "dofus6": "Scholar",
		},
		OwnedSlots: map[string]bool{"amulet": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PinGoalBuild(p.ID, gb.ID); err != nil {
		t.Fatal(err)
	}

	cat, err := LoadCatalog("")
	if err != nil {
		t.Fatal(err)
	}

	svc := NewService(s)
	brief, err := svc.BuildSessionBrief(p, &data.GameData{}, cat, BriefOptions{
		GoalMode:   GoalBalanced,
		SessionMin: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	if brief.PinnedBuild == nil {
		t.Fatal("expected PinnedBuild in SessionBrief")
	}
	if brief.PinnedBuild.FilledSlots != 16 || brief.PinnedBuild.OwnedCount != 1 {
		t.Fatalf("unexpected PinnedBuild counts: %+v", brief.PinnedBuild)
	}
	// Only Gelano (55000) is priced and unowned; Coco Blop Amulet is owned -> RemainingCost=55000, BudgetGap=45000
	if brief.PinnedBuild.RemainingCost != 55000 || brief.PinnedBuild.BudgetGap != 45000 {
		t.Fatalf("expected RemainingCost 55000 and BudgetGap 45000, got %+v", brief.PinnedBuild)
	}
	if brief.NextGearBreakpoint == nil || brief.NextGearBreakpoint.BudgetGap != 45000 || brief.NextGearBreakpoint.LiveCost != 55000 {
		t.Fatalf("expected NextGearBreakpoint synced with pinned build, got %+v", brief.NextGearBreakpoint)
	}
}
