package store

import (
	"path/filepath"
	"testing"
)

func TestStoreMigrationsAndMultiCharacterProfiles(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "companion.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	// Re-open to verify idempotent migrations.
	s2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("re-Open: %v", err)
	}
	s2.Close()

	p1, err := s.CreateProfile(Profile{
		Name:        "MainCra",
		Class:       "Cra",
		Elements:    []string{"fire", "air"},
		Level:       45,
		Server:      "Talok",
		Budget:      150000,
		Playtime:    90,
		Professions: []string{"Tailor", "Alchemist"},
		Wisdom:      80,
		Prospection: 130,
		BonusPack:   true,
	})
	if err != nil {
		t.Fatalf("CreateProfile p1: %v", err)
	}
	p2, err := s.CreateProfile(Profile{
		Name:   "AltEni",
		Class:  "Eniripsa",
		Level:  30,
		Server: "Talok",
	})
	if err != nil {
		t.Fatalf("CreateProfile p2: %v", err)
	}

	if err := s.SetActiveProfile(p1.ID); err != nil {
		t.Fatalf("SetActiveProfile: %v", err)
	}
	active, err := s.ActiveProfile()
	if err != nil || active.ID != p1.ID {
		t.Fatalf("ActiveProfile = %+v, err=%v", active, err)
	}

	// Add shared server price observation while p1 is active.
	if _, err := s.AddPriceObservation(PriceObservation{
		Server:    "Talok",
		ItemID:    384,
		ItemName:  "Gobball Wool",
		PriceUnit: 120,
		Price10:   1100,
		Price100:  9500,
	}); err != nil {
		t.Fatalf("AddPriceObservation: %v", err)
	}

	// Switch to AltEni on same server; price book is preserved.
	if err := s.SetActiveProfile(p2.ID); err != nil {
		t.Fatalf("SetActiveProfile p2: %v", err)
	}
	active, err = s.ActiveProfile()
	if err != nil || active.ID != p2.ID {
		t.Fatalf("expected p2 active, got %+v", active)
	}
	prices, err := s.LatestPrices("Talok")
	if err != nil || len(prices) != 1 || prices[0].PriceUnit != 120 {
		t.Fatalf("LatestPrices = %+v, err=%v", prices, err)
	}

	// Farm sessions, boss notes, milestone checks, goal builds, settings.
	if _, err := s.AddFarmSession(FarmSession{
		ProfileID:   p2.ID,
		ZoneID:      "gobball-corner",
		ZoneName:    "Gobball Corner",
		DurationMin: 30,
		DurationSec: 1800,
		FightsDone:  15,
		KamasEarned: 18000,
		XPEarned:    65000,
	}); err != nil {
		t.Fatalf("AddFarmSession: %v", err)
	}
	sessions, err := s.ListFarmSessions(p2.ID)
	if err != nil || len(sessions) != 1 || sessions[0].DurationSec != 1800 || sessions[0].FightsDone != 15 {
		t.Fatalf("ListFarmSessions = %+v, err=%v", sessions, err)
	}

	if _, err := s.UpsertBossNote(BossNote{
		BossID:   101,
		BossName: "Royal Gobball",
		Notes:    "Focus adds first",
	}); err != nil {
		t.Fatalf("UpsertBossNote: %v", err)
	}
	notes, err := s.ListBossNotes()
	if err != nil || len(notes) != 1 {
		t.Fatalf("ListBossNotes = %+v, err=%v", notes, err)
	}

	if err := s.SetMilestoneCheck(p2.ID, "m20-50", "gobball-dungeon", true); err != nil {
		t.Fatalf("SetMilestoneCheck: %v", err)
	}
	checks, err := s.ListMilestoneChecks(p2.ID)
	if err != nil || len(checks) != 1 || !checks[0].Completed {
		t.Fatalf("ListMilestoneChecks = %+v, err=%v", checks, err)
	}

	gb, err := s.SaveGoalBuild(GoalBuild{
		ProfileID:   p2.ID,
		Name:        "Lvl 50 Fire/Wis",
		TargetLevel: 50,
		Slots:       map[string]string{"hat": "Gobball Headgear", "cape": "Gobball Cape"},
	})
	if err != nil || gb.ID == 0 {
		t.Fatalf("SaveGoalBuild: %+v, err=%v", gb, err)
	}
	builds, err := s.ListGoalBuilds(p2.ID)
	if err != nil || len(builds) != 1 || builds[0].Slots["hat"] != "Gobball Headgear" {
		t.Fatalf("ListGoalBuilds = %+v, err=%v", builds, err)
	}

	cfg, err := s.GetAppSettings()
	if err != nil {
		t.Fatalf("GetAppSettings: %v", err)
	}
	cfg.AlwaysOnTop = true
	cfg.Hotkeys.FightScreenshot = "F9"
	if err := s.SaveAppSettings(cfg); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	cfg2, err := s.GetAppSettings()
	if err != nil || !cfg2.AlwaysOnTop || cfg2.Hotkeys.FightScreenshot != "F9" {
		t.Fatalf("GetAppSettings after save = %+v, err=%v", cfg2, err)
	}

	if err := s.SetCapturePinned("2026-12-07_08-00-00.000_fight.png", true); err != nil {
		t.Fatalf("SetCapturePinned(true): %v", err)
	}
	if err := s.SetCapturePinned("2026-12-07_08-00-00.000_fight.png", true); err != nil {
		t.Fatalf("SetCapturePinned(duplicate): %v", err)
	}
	pinned, err := s.ListPinnedCaptures()
	if err != nil || len(pinned) != 1 || pinned[0] != "2026-12-07_08-00-00.000_fight.png" {
		t.Fatalf("ListPinnedCaptures = %+v, err=%v", pinned, err)
	}
	if err := s.SetCapturePinned("2026-12-07_08-00-00.000_fight.png", false); err != nil {
		t.Fatalf("SetCapturePinned(false): %v", err)
	}
	pinned2, err := s.ListPinnedCaptures()
	if err != nil || len(pinned2) != 0 {
		t.Fatalf("ListPinnedCaptures after unpin = %+v, err=%v", pinned2, err)
	}
}

func TestGoalBuildPinOwnedModesAndWatchlist(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	p, err := s.CreateProfile(Profile{Name: "Builder", Class: "Cra", Level: 60, Server: "Talok"})
	if err != nil {
		t.Fatalf("CreateProfile: %v", err)
	}

	b1, err := s.SaveGoalBuild(GoalBuild{
		ProfileID:     p.ID,
		Name:          "Lv60 Set",
		TargetLevel:   60,
		Slots:         map[string]string{"hat": "Royal Gobball Headgear", "cape": "Gobball Cape"},
		OwnedSlots:    map[string]bool{"hat": true},
		ModeOverrides: map[string]string{"cape": "buy"},
	})
	if err != nil {
		t.Fatalf("SaveGoalBuild b1: %v", err)
	}
	b2, err := s.SaveGoalBuild(GoalBuild{
		ProfileID:   p.ID,
		Name:        "Lv105 Set",
		TargetLevel: 105,
		Slots:       map[string]string{"hat": "White Rat Mask"},
	})
	if err != nil {
		t.Fatalf("SaveGoalBuild b2: %v", err)
	}

	got1, ok, err := s.GetGoalBuild(p.ID, b1.ID)
	if err != nil || !ok {
		t.Fatalf("GetGoalBuild: ok=%v err=%v", ok, err)
	}
	if !got1.OwnedSlots["hat"] || got1.ModeOverrides["cape"] != "buy" {
		t.Fatalf("expected owned/mode persisted, got %+v", got1)
	}

	if err := s.PinGoalBuild(p.ID, b1.ID); err != nil {
		t.Fatalf("PinGoalBuild b1: %v", err)
	}
	if err := s.PinGoalBuild(p.ID, b2.ID); err != nil {
		t.Fatalf("PinGoalBuild b2: %v", err)
	}

	pinned, ok, err := s.GetPinnedGoalBuild(p.ID)
	if err != nil || !ok || pinned.ID != b2.ID {
		t.Fatalf("expected b2 pinned, got %+v (ok=%v err=%v)", pinned, ok, err)
	}
	builds, err := s.ListGoalBuilds(p.ID)
	if err != nil || len(builds) != 2 {
		t.Fatalf("ListGoalBuilds: %v", err)
	}
	if !builds[0].IsPinned || builds[0].ID != b2.ID || builds[1].IsPinned {
		t.Fatalf("expected only b2 pinned and ordered first, got %+v", builds)
	}

	added, err := s.AddToWatchlist(p.ID, []string{"Gobball Wool", "gobball wool", "Ash Wood"})
	if err != nil {
		t.Fatalf("AddToWatchlist: %v", err)
	}
	if len(added) != 2 {
		t.Fatalf("expected 2 unique items added, got %v", added)
	}
	added2, err := s.AddToWatchlist(p.ID, []string{"Ash Wood"})
	if err != nil || len(added2) != 0 {
		t.Fatalf("expected 0 duplicate items added, got %v (err=%v)", added2, err)
	}
}
