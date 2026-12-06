package economy

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/store"
	"dofus-touch-companion/internal/vision"
)

type mockExtractor struct {
	results map[string]vision.HDVExtraction
}

func (m mockExtractor) ExtractHDV(_ context.Context, pngBytes []byte, _ store.HDVCropBox) (vision.HDVExtraction, error) {
	key := string(pngBytes)
	if res, ok := m.results[key]; ok {
		return res, nil
	}
	return vision.HDVExtraction{ViewType: vision.ViewList}, nil
}

func writeDummyPNG(t *testing.T, dir, name string) (string, []byte) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	// Append unique comment-free deterministic marker? No, PNG decoder ignores trailing bytes or we can vary pixel!
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}
	return p, buf.Bytes()
}

func writeUniquePNG(t *testing.T, dir, name string, r byte) (string, []byte) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.SetRGBA(0, 0, color.RGBA{R: r, G: 10, B: 20, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}
	return p, buf.Bytes()
}

func TestFuzzyMatcherTop3AndContextBoost(t *testing.T) {
	gd := &data.GameData{
		Items: []data.Item{
			{ID: 384, Name: "Gobball Wool", Type: "resource", Level: 10},
			{ID: 385, Name: "Gobball Horn", Type: "resource", Level: 10},
			{ID: 2411, Name: "Royal Gobball Wool", Type: "resource", Level: 35},
			{ID: 2419, Name: "Gobball Headgear", Type: "equipment", Level: 20},
		},
	}

	// Truncated OCR name
	cands := MatchItem("Gobball Headg...", "equipment_listings", gd, nil)
	if len(cands) == 0 || cands[0].ItemName != "Gobball Headgear" {
		t.Fatalf("expected Gobball Headgear top match, got %+v", cands)
	}
	if len(cands) > 3 {
		t.Fatalf("expected at most 3 candidates, got %d", len(cands))
	}

	// Typo tolerance
	cands = MatchItem("Gobal Wool", "list", gd, map[string]bool{"gobball wool": true})
	if len(cands) == 0 || cands[0].ItemName != "Gobball Wool" {
		t.Fatalf("expected Gobball Wool top match for typo, got %+v", cands)
	}
}

func TestCheckPriceAnomalies(t *testing.T) {
	// Lot order violation: price_10 < price_1
	anoms := CheckPriceAnomalies(500, 300, 2000, nil)
	if len(anoms) == 0 || !hasHighSeverity(anoms) {
		t.Fatalf("expected high-severity anomaly for p10 < p1, got %+v", anoms)
	}

	// Lot order violation: price_100 < price_10
	anoms = CheckPriceAnomalies(100, 900, 800, nil)
	if !hasHighSeverity(anoms) {
		t.Fatalf("expected high-severity anomaly for p100 < p10, got %+v", anoms)
	}

	// >3x unit-price jump (x1 = 100, x10 = 4000 -> 400/u = 4x)
	anoms = CheckPriceAnomalies(100, 4000, 0, nil)
	if len(anoms) == 0 {
		t.Fatalf("expected unit_price_jump anomaly, got none")
	}

	// Historical >3x and <0.3x outlier
	prev := &store.PriceObservation{PriceUnit: 100, Price10: 900}
	anomsHigh := CheckPriceAnomalies(350, 900, 0, prev)
	if len(anomsHigh) == 0 {
		t.Fatalf("expected historical outlier_high anomaly")
	}
	anomsLow := CheckPriceAnomalies(20, 900, 0, prev)
	if len(anomsLow) == 0 {
		t.Fatalf("expected historical outlier_low anomaly")
	}
}

func TestHDVQueueBatchDedupeEquipmentCollapseAndCommit(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	gd := &data.GameData{
		Game:          "dofus-touch",
		SchemaVersion: 1,
		Items: []data.Item{
			{ID: 384, Name: "Gobball Wool", Type: "resource", Level: 10},
			{ID: 385, Name: "Gobball Horn", Type: "resource", Level: 10},
			{ID: 312, Name: "Iron", Type: "resource", Level: 1},
			{ID: 2414, Name: "Gobball Amulet", Type: "equipment", Level: 20},
		},
		Recipes: []data.Recipe{
			{
				ResultID:   2414,
				ResultName: "Gobball Amulet",
				Profession: "Jeweller",
				Level:      20,
				Ingredients: []data.RecipeIngredient{
					{ItemID: 384, ItemName: "Gobball Wool", Qty: 6},
					{ItemID: 385, ItemName: "Gobball Horn", Qty: 4},
					{ItemID: 312, ItemName: "Iron", Qty: 2},
				},
			},
		},
	}

	dir := t.TempDir()
	p1, b1 := writeUniquePNG(t, dir, "page1.png", 1)
	p2, b2 := writeUniquePNG(t, dir, "page2.png", 2)
	p3, b3 := writeUniquePNG(t, dir, "equip.png", 3)

	ext := mockExtractor{
		results: map[string]vision.HDVExtraction{
			string(b1): {
				ViewType: vision.ViewList,
				Items: []vision.HDVItem{
					{Name: "Gobball Wool", Price1: 120, Price10: 1100},
					{Name: "Gobball Horn", Price1: 200},
				},
			},
			string(b2): {
				ViewType: vision.ViewLotDetail,
				Items: []vision.HDVItem{
					{Name: "Gobball Wool", Price1: 110, Price100: 9500},
					{Name: "Iron", Price1: 50, Price10: 450},
				},
			},
			string(b3): {
				ViewType: vision.ViewEquipmentListings,
				Items: []vision.HDVItem{
					{Name: "Gobball Amulet", UnitPrice: 15000},
					{Name: "Gobball Amulet", UnitPrice: 12000},
					{Name: "Gobball Amulet", UnitPrice: 18000},
				},
			},
		},
	}

	svc := NewService(st)
	q := NewHDVQueue(svc, nil)

	q.Enqueue(p1, "page1.png", "Talok", gd, nil, store.HDVCropBox{}, ext)
	q.Enqueue(p2, "page2.png", "Talok", gd, nil, store.HDVCropBox{}, ext)
	q.Enqueue(p3, "equip.png", "Talok", gd, nil, store.HDVCropBox{}, ext)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		snap := q.Snapshot()
		done := 0
		for _, j := range snap.Jobs {
			if j.Status == "done" {
				done++
			}
		}
		if done == 3 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	snap := q.Snapshot()
	if len(snap.Rows) != 4 {
		t.Fatalf("expected 4 deduplicated staged rows, got %d: %+v", len(snap.Rows), snap.Rows)
	}

	// Verify Gobball Wool merged across page1 & page2 (lowest p1=110, p10=1100, p100=9500)
	var wool, amulet StagedRow
	for _, r := range snap.Rows {
		if r.SelectedItemName == "Gobball Wool" {
			wool = r
		}
		if r.SelectedItemName == "Gobball Amulet" {
			amulet = r
		}
	}
	if wool.Price1 != 110 || wool.Price10 != 1100 || wool.Price100 != 9500 || len(wool.Sources) != 2 {
		t.Fatalf("unexpected merged Gobball Wool row: %+v", wool)
	}
	if amulet.Price1 != 12000 || amulet.SecondLowestPrice != 15000 {
		t.Fatalf("expected collapsed equipment_listings lowest=12000 2nd=15000, got %+v", amulet)
	}

	// Commit and verify persistence + instant ROI summary
	summary, err := q.CommitSelected("Talok", gd)
	if err != nil {
		t.Fatalf("CommitSelected: %v", err)
	}
	if summary.SavedCount != 4 {
		t.Fatalf("expected 4 saved rows, got %d", summary.SavedCount)
	}
	if summary.TopCraft != "Gobball Amulet" || summary.TopProfit <= 0 {
		t.Fatalf("expected Gobball Amulet top craft summary, got %+v", summary)
	}

	latest, err := st.LatestPrices("Talok")
	if err != nil || len(latest) != 4 {
		t.Fatalf("expected 4 persisted prices in SQLite, got %d (err=%v)", len(latest), err)
	}
}
