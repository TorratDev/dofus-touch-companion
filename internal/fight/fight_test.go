package fight

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/store"
	"dofus-touch-companion/internal/vision"
)

type stubFightVision struct {
	ext           vision.FightExtraction
	gotKeepAlive  string
	chatAns       string
	gotChatPrompt string
}

func (s *stubFightVision) ExtractFight(ctx context.Context, pngBytes []byte, keepAliveOverride string) (vision.FightExtraction, error) {
	s.gotKeepAlive = keepAliveOverride
	return s.ext, nil
}

func (s *stubFightVision) ChatTextWithKeepAlive(ctx context.Context, systemPrompt, userPrompt string, temperature float64, keepAliveOverride string) (string, string, string, error) {
	s.gotKeepAlive = keepAliveOverride
	s.gotChatPrompt = systemPrompt + "\n" + userPrompt
	return s.chatAns, "qwen3-vl:8b", "ollama", nil
}

func loadTestDataAndCatalog(t *testing.T) (*data.GameData, *TacticsCatalog) {
	t.Helper()
	gd, err := data.Load(filepath.Join("..", "..", "data", "touch.json"))
	if err != nil {
		t.Fatalf("data.Load: %v", err)
	}
	cat, err := LoadCatalog(filepath.Join("..", "..", "data", "fight_tactics.json"))
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	return gd, cat
}

func TestSearchMonstersInstantZeroLLM(t *testing.T) {
	gd, cat := loadTestDataAndCatalog(t)
	start := time.Now()
	res := SearchMonsters(gd, cat, "gobball", false, 10)
	elapsed := time.Since(start)
	if elapsed > 20*time.Millisecond {
		t.Fatalf("expected instant search (<5ms typical), took %v", elapsed)
	}
	if len(res) < 3 {
		t.Fatalf("expected multiple gobball matches, got %+v", res)
	}
	if !res[0].IsBoss && res[0].Name != "Gobball" {
		t.Fatalf("unexpected top match: %+v", res[0])
	}
}

func TestBuildFightCardHighlightsProfileElementsAndNotes(t *testing.T) {
	gd, cat := loadTestDataAndCatalog(t)
	p := store.Profile{
		Name:     "PyroCra",
		Class:    "Cra",
		Level:    115,
		Elements: []string{"fire", "air"},
	}
	notes := map[int]store.BossNote{
		104: {
			BossID:    104,
			BossName:  "Ancestral Treechnid",
			Notes:     "Use Explosive Arrow on turn 2",
			UpdatedAt: "2026-12-07T08:00:00Z",
		},
	}

	card := BuildFightCard(p, gd, cat, []MonsterEntry{{MonsterID: 104, Count: 1}}, notes)
	if card.RecommendedElement != "fire" {
		t.Fatalf("expected recommended element 'fire' (-15%%), got %q", card.RecommendedElement)
	}
	if len(card.Monsters) != 1 {
		t.Fatalf("expected 1 monster card, got %d", len(card.Monsters))
	}
	mc := card.Monsters[0]
	if mc.PersonalNote != "Use Explosive Arrow on turn 2" {
		t.Fatalf("expected personal note to propagate, got %q", mc.PersonalNote)
	}
	if len(mc.DungeonAchievements) == 0 || mc.DeInvulnTrigger == "" {
		t.Fatalf("expected curated achievements and trigger on Ancestral Treechnid, got %+v", mc)
	}
	fireMatched := false
	for _, cell := range mc.Elements {
		if cell.Element == "fire" {
			fireMatched = cell.ProfileMatch && cell.Tier == "weak" && cell.Resistance == -15
		}
	}
	if !fireMatched {
		t.Fatalf("expected fire cell to be ProfileMatch=true, Tier=weak, Resistance=-15; got %+v", mc.Elements)
	}
}

func TestScanFightScreenshotDungeonModeAndUnmatched(t *testing.T) {
	gd, cat := loadTestDataAndCatalog(t)
	stub := &stubFightVision{
		ext: vision.FightExtraction{
			ViewType: vision.FightViewCombatTimeline,
			Monsters: []vision.FightDetectedMonster{
				{Name: "Moowolf", Level: 140, Count: 1},
				{Name: "Unknown Shadow Mob", Level: 99, Count: 1},
			},
			Model:     "qwen3-vl:8b",
			Provider:  "ollama",
			KeepAlive: "10m",
		},
	}

	p := store.Profile{Name: "Hydro", Class: "Enutrof", Level: 140, Elements: []string{"water"}}
	res, err := ScanFightScreenshot(context.Background(), stub, p, gd, cat, nil, []byte("\x89PNGfake"), true)
	if err != nil {
		t.Fatalf("ScanFightScreenshot: %v", err)
	}
	if stub.gotKeepAlive != "10m" {
		t.Fatalf("expected Dungeon Mode keep_alive=10m, got %q", stub.gotKeepAlive)
	}
	if len(res.Card.Monsters) != 1 || res.Card.Monsters[0].Monster.Name != "Moowolf" {
		t.Fatalf("expected Moowolf in FightCard, got %+v", res.Card.Monsters)
	}
	if res.Card.RecommendedElement != "water" {
		t.Fatalf("expected water recommended vs Moowolf (-10%%), got %q", res.Card.RecommendedElement)
	}
	if len(res.Unmatched) != 1 || res.Unmatched[0] != "Unknown Shadow Mob" {
		t.Fatalf("expected unmatched mob to be reported honestly, got %v", res.Unmatched)
	}
}

func TestAskTacticsGroundedPrompt(t *testing.T) {
	gd, cat := loadTestDataAndCatalog(t)
	p := store.Profile{Name: "Pyro", Class: "Cra", Level: 140, Elements: []string{"fire"}}
	card := BuildFightCard(p, gd, cat, []MonsterEntry{{MonsterID: 105, Count: 1}}, nil)

	stub := &stubFightVision{chatAns: "- Stay out of Moowolf linear charge range."}
	resp, err := AskTactics(context.Background(), stub, card, "", true)
	if err != nil {
		t.Fatalf("AskTactics: %v", err)
	}
	if stub.gotKeepAlive != "10m" {
		t.Fatalf("expected keep_alive=10m in dungeon mode, got %q", stub.gotKeepAlive)
	}
	if !strings.Contains(stub.gotChatPrompt, "Dofus Touch ONLY") || !strings.Contains(stub.gotChatPrompt, "Moowolf") {
		t.Fatalf("expected grounded Touch-only prompt with Moowolf card, got %q", stub.gotChatPrompt)
	}
	if resp.Answer == "" {
		t.Fatalf("expected non-empty tactics answer")
	}
}
