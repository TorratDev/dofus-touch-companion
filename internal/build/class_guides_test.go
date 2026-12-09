package build

import (
	"testing"
)

func TestLoadClassGuides(t *testing.T) {
	cat, err := LoadClassGuides("")
	if err != nil {
		t.Fatalf("LoadClassGuides() error: %v", err)
	}
	if len(cat.Classes) != 16 {
		t.Fatalf("expected 16 classes, got %d", len(cat.Classes))
	}

	// Alias lookup (Spanish name "Anutrof" -> Enutrof).
	cls, ok := cat.FindClass("Anutrof")
	if !ok {
		t.Fatalf("expected FindClass(\"Anutrof\") to match Enutrof")
	}
	if cls.ID != "enutrof" {
		t.Fatalf("expected id enutrof, got %q", cls.ID)
	}
	if len(cls.Variations) < 3 {
		t.Fatalf("expected >= 3 variations for Enutrof, got %d", len(cls.Variations))
	}
}

func TestBuildRoadmapStatusProgression(t *testing.T) {
	cat, err := LoadClassGuides("")
	if err != nil {
		t.Fatalf("LoadClassGuides() error: %v", err)
	}

	// Lv 11 Enutrof Wisdom path -> stage 0 (1-20) is "current", stage 1 (20-50) is "next".
	rm, err := cat.BuildRoadmap("Enutrof", "enu-wisdom", 11)
	if err != nil {
		t.Fatalf("BuildRoadmap error: %v", err)
	}
	if rm.Variation.Element != "wisdom" {
		t.Fatalf("expected wisdom variation, got %q", rm.Variation.Element)
	}
	if len(rm.Stages) != 8 {
		t.Fatalf("expected 8 stages 1->200, got %d", len(rm.Stages))
	}
	if rm.Stages[0].Status != "current" {
		t.Fatalf("expected stage 0 status=current at lv 11, got %q", rm.Stages[0].Status)
	}
	if rm.Stages[1].Status != "next" {
		t.Fatalf("expected stage 1 status=next at lv 11, got %q", rm.Stages[1].Status)
	}
	if rm.Stages[len(rm.Stages)-1].TargetLevel != 200 {
		t.Fatalf("expected final stage target_level=200, got %d", rm.Stages[len(rm.Stages)-1].TargetLevel)
	}

	// Lv 115 -> stages 0..3 completed, stage 4 (110-140) current.
	rmMid, err := cat.BuildRoadmap("Enutrof", "enu-water", 115)
	if err != nil {
		t.Fatalf("BuildRoadmap mid error: %v", err)
	}
	if rmMid.Stages[0].Status != "completed" || rmMid.Stages[3].Status != "completed" {
		t.Fatalf("expected early stages completed at lv 115, got %q / %q", rmMid.Stages[0].Status, rmMid.Stages[3].Status)
	}
	if rmMid.Stages[4].Status != "current" {
		t.Fatalf("expected stage 4 (110-140) current at lv 115, got %q", rmMid.Stages[4].Status)
	}

	gb := StageToGoalBuild(rmMid.Class.Name, rmMid.Variation.Name, rmMid.Stages[4], 1)
	if gb.TargetLevel != 130 || len(gb.Slots) == 0 {
		t.Fatalf("unexpected GoalBuild from stage: %+v", gb)
	}
}
