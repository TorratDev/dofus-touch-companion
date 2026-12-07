package coach

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/economy"
	"dofus-touch-companion/internal/planner"
	"dofus-touch-companion/internal/store"
	"dofus-touch-companion/internal/vision"
)

func TestBuildSnapshotAndGroundedPrompt(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	gd, err := data.Load("../../data/touch.json")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := planner.LoadCatalog(planner.DefaultCatalogPath("../../data/touch.json"))
	if err != nil {
		t.Fatal(err)
	}

	p, err := st.CreateProfile(store.Profile{
		Name:     "CoachCra",
		Class:    "Cra",
		Elements: []string{"Intelligence"},
		Level:    55,
		Server:   "Talok",
		Budget:   150000,
		Playtime: 60,
	})
	if err != nil {
		t.Fatal(err)
	}

	ec := economy.NewService(st)
	pl := planner.NewService(st)
	svc := NewService(st, pl, ec)

	// Record fresh prices for a craft (Recall Potion = Five-Leaf Clover + Ash Wood, or Wholemeal Bread = Wheat)
	if _, err := ec.SetPrice("Talok", "Wheat", 50, 450, 4000, gd); err != nil {
		t.Fatal(err)
	}
	if _, err := ec.SetPrice("Talok", "Flax", 40, 360, 3200, gd); err != nil {
		t.Fatal(err)
	}
	if _, err := ec.SetPrice("Talok", "Wholemeal Bread", 400, 3800, 35000, gd); err != nil {
		t.Fatal(err)
	}

	snap, err := svc.BuildSnapshot(p, gd, cat, planner.BriefOptions{
		GoalMode:   planner.GoalMakeKamas,
		SessionMin: 60,
		Now:        time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}

	if snap.Profile.Class != "Cra" || snap.Profile.Level != 55 {
		t.Fatalf("unexpected profile summary: %+v", snap.Profile)
	}
	if len(snap.UncheckedMilestones) == 0 {
		t.Fatal("expected unchecked milestones in snapshot")
	}
	if len(snap.TopFreshCrafts) == 0 || len(snap.TopFreshCrafts) > 5 {
		t.Fatalf("expected 1..5 fresh crafts, got %d", len(snap.TopFreshCrafts))
	}
	if len(snap.TopFarmSpots) == 0 || len(snap.TopFarmSpots) > 3 {
		t.Fatalf("expected 1..3 farm spots, got %d", len(snap.TopFarmSpots))
	}
	if snap.NextGearBreakpoint == nil || snap.NextGearBreakpoint.BudgetGap != 300000 {
		t.Fatalf("expected Lv 60 breakpoint with 300000 budget gap, got %+v", snap.NextGearBreakpoint)
	}

	sys, usr := BuildPrompt(snap, "How should I close my Lv 60 gear gap?")
	if !strings.Contains(sys, "Dofus Touch ONLY") || !strings.Contains(sys, "Eliotrope") {
		t.Fatalf("expected strict Touch grounding rules in system prompt")
	}
	if !strings.Contains(usr, "Wholemeal Bread") || !strings.Contains(usr, "300000") {
		t.Fatalf("expected live snapshot figures in user prompt")
	}
}

func TestAskReusesVisionClientQwen3VL(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	gd, err := data.Load("../../data/touch.json")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := planner.LoadCatalog(planner.DefaultCatalogPath("../../data/touch.json"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := st.CreateProfile(store.Profile{
		Name:   "IopRunner",
		Class:  "Iop",
		Level:  30,
		Server: "Talok",
		Budget: 50000,
	})
	if err != nil {
		t.Fatal(err)
	}

	var seenModel string
	var seenUserPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		seenModel, _ = body["model"].(string)
		msgs, _ := body["messages"].([]any)
		if len(msgs) >= 2 {
			u, _ := msgs[1].(map[string]any)
			seenUserPrompt, _ = u["content"].(string)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": map[string]any{"content": "As a Lv 30 Iop, clear Silver Dofus and Gobball Lair next."},
		})
	}))
	defer srv.Close()

	vc := vision.NewClient(store.OllamaConfig{Endpoint: srv.URL}, nil)
	svc := NewService(st, planner.NewService(st), economy.NewService(st))

	resp, err := svc.Ask(context.Background(), vc, p, gd, cat, planner.BriefOptions{
		GoalMode:   planner.GoalRushXP,
		SessionMin: 60,
	}, "What should I do for the next hour?")
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if seenModel != "qwen3-vl:8b" || resp.Model != "qwen3-vl:8b" {
		t.Fatalf("expected qwen3-vl:8b reuse, got %q / %q", seenModel, resp.Model)
	}
	if !strings.Contains(seenUserPrompt, "IopRunner") {
		t.Fatalf("expected live profile in prompt")
	}
	if !strings.Contains(resp.Answer, "Silver Dofus") {
		t.Fatalf("unexpected coach answer: %q", resp.Answer)
	}
}
