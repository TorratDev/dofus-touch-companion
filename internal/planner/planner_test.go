package planner

import (
	"testing"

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
