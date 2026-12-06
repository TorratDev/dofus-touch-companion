package importer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"dofus-touch-companion/internal/data"
)

func TestTouchSeedAndValidatorPass(t *testing.T) {
	gd, err := TouchSeedSource{}.Fetch(context.Background(), FetchOptions{Locale: "en"})
	if err != nil {
		t.Fatalf("Fetch seed: %v", err)
	}
	if err := Validate(gd); err != nil {
		t.Fatalf("expected seed data to pass validation, got: %v", err)
	}
	if gd.Game != "dofus-touch" {
		t.Fatalf("expected game=dofus-touch, got %q", gd.Game)
	}
	if len(gd.Professions) == 0 || len(gd.Sets) == 0 {
		t.Fatalf("expected professions and sets in seed data")
	}
}

func TestValidatorRejectsPCOnlyClassesAndDofusDB(t *testing.T) {
	base, err := TouchSeedSource{}.Fetch(context.Background(), FetchOptions{})
	if err != nil {
		t.Fatalf("Fetch seed: %v", err)
	}

	for _, cls := range []string{"Eliotrope", "Huppermage", "Ouginak", "Forgelance"} {
		bad := *base
		bad.Items = append([]data.Item{}, base.Items...)
		bad.Items = append(bad.Items, data.Item{
			ID:                99999,
			Name:              cls + " Crown",
			Type:              "equipment",
			Level:             100,
			ClassRestrictions: []string{cls},
		})
		if err := Validate(&bad); err == nil {
			t.Fatalf("expected validator to fail for PC-only class %q", cls)
		}
	}

	// Reject DofusDB source
	badSource := *base
	badSource.Source = "https://dofusdb.fr/items"
	if err := Validate(&badSource); err == nil {
		t.Fatalf("expected validator to reject dofusdb source")
	}

	// Reject wrong game
	badGame := *base
	badGame.Game = "dofus-unity"
	if err := Validate(&badGame); err == nil {
		t.Fatalf("expected validator to reject non-touch game")
	}

	// Reject duplicate item IDs
	dupItem := *base
	dupItem.Items = append([]data.Item{}, base.Items...)
	dupItem.Items = append(dupItem.Items, dupItem.Items[0])
	if err := Validate(&dupItem); err == nil {
		t.Fatalf("expected validator to reject duplicate item id")
	}

	// Reject unknown ingredient reference
	badRecipe := *base
	badRecipe.Recipes = append([]data.Recipe{}, base.Recipes...)
	badRecipe.Recipes = append(badRecipe.Recipes, data.Recipe{
		ResultID:   2414,
		ResultName: "Broken Recipe",
		Profession: "Tailor",
		Level:      10,
		Ingredients: []data.RecipeIngredient{
			{ItemID: 999999, ItemName: "Missing", Qty: 1},
		},
	})
	if err := Validate(&badRecipe); err == nil {
		t.Fatalf("expected validator to reject unknown ingredient item_id")
	}
}

func TestHTTPJSONSourceRejectsDofusDB(t *testing.T) {
	_, err := HTTPJSONSource{}.Fetch(context.Background(), FetchOptions{
		URL: "https://api.dofusdb.fr/items",
	})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "dofusdb") {
		t.Fatalf("expected DofusDB rejection error, got %v", err)
	}
}

func TestUpdateWritesValidatedTouchJSON(t *testing.T) {
	out := filepath.Join(t.TempDir(), "touch.json")
	gd, err := Update(context.Background(), TouchSeedSource{}, FetchOptions{Locale: "en"}, out, false)
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if gd.Game != "dofus-touch" {
		t.Fatalf("unexpected game %q", gd.Game)
	}
	loaded, err := data.Load(out)
	if err != nil {
		t.Fatalf("data.Load(%s): %v", out, err)
	}
	if len(loaded.Items) != len(gd.Items) {
		t.Fatalf("item count mismatch: got %d, want %d", len(loaded.Items), len(gd.Items))
	}
}

func TestEnrichDiskCacheAndRateLimitStopOn429(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if r.URL.Path == "/999" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"item_id":   384,
			"image_url": "https://cdn.example.test/384.png",
		})
		_ = n
	}))
	defer srv.Close()

	cacheDir := filepath.Join(t.TempDir(), "enc_cache")
	gd := &data.GameData{
		Game:          "dofus-touch",
		Locale:        "en",
		SchemaVersion: 1,
		Items: []data.Item{
			{ID: 384, Name: "Gobball Wool", Type: "resource", Level: 10},
		},
	}

	opts := EnrichOptions{
		From:      "encyclopedia",
		Only:      "image_url",
		CacheDir:  cacheDir,
		BaseURL:   srv.URL,
		RateLimit: 10 * time.Millisecond,
	}

	rep1, err := Enrich(context.Background(), gd, opts)
	if err != nil {
		t.Fatalf("first Enrich: %v", err)
	}
	if rep1.Fetched != 1 || rep1.Updated != 1 || gd.Items[0].ImageURL != "https://cdn.example.test/384.png" {
		t.Fatalf("unexpected first enrich report/item: %+v / %+v", rep1, gd.Items[0])
	}

	// Second run must hit disk cache and make 0 HTTP calls.
	gd.Items[0].ImageURL = ""
	rep2, err := Enrich(context.Background(), gd, opts)
	if err != nil {
		t.Fatalf("second Enrich: %v", err)
	}
	if rep2.CacheHits != 1 || rep2.Fetched != 0 || hits.Load() != 1 {
		t.Fatalf("expected cache hit with 0 new fetches, got rep=%+v hits=%d", rep2, hits.Load())
	}

	// Verify cached file exists
	if _, err := os.Stat(filepath.Join(cacheDir, "en_384.json")); err != nil {
		t.Fatalf("expected cache file on disk: %v", err)
	}

	// Verify 429 halts cleanly without bypass
	gdErr := &data.GameData{
		Game:          "dofus-touch",
		Locale:        "en",
		SchemaVersion: 1,
		Items:         []data.Item{{ID: 999, Name: "RateLimited", Type: "resource", Level: 1}},
	}
	if _, err := Enrich(context.Background(), gdErr, opts); err == nil {
		t.Fatalf("expected error on HTTP 429")
	}
}

func TestValidateMonstersDropsAndEnrichDrops(t *testing.T) {
	gd, err := (TouchSeedSource{}).Fetch(context.Background(), FetchOptions{Locale: "en"})
	if err != nil {
		t.Fatalf("seed fetch: %v", err)
	}
	if err := Validate(gd); err != nil {
		t.Fatalf("seed validation failed: %v", err)
	}
	if len(gd.Monsters) < 15 {
		t.Fatalf("expected comprehensive monsters in seed, got %d", len(gd.Monsters))
	}
	for _, m := range gd.Monsters {
		if len(m.SubAreas) == 0 || len(m.Drops) == 0 || len(m.Resistances) != 5 {
			t.Fatalf("monster %s missing sub_areas/drops/5-resistances: %+v", m.Name, m)
		}
	}

	// Reject missing elemental resistance and out-of-range drop rate
	bad := &data.GameData{
		Game:          "dofus-touch",
		SchemaVersion: 1,
		Items:         []data.Item{{ID: 1, Name: "Wool", Type: "resource", Level: 10}},
		Monsters: []data.Monster{{
			ID:          1,
			Name:        "Broken Mob",
			Level:       10,
			HP:          100,
			AP:          6,
			MP:          3,
			Resistances: map[string]int{"neutral": 0},
			Drops:       []data.MonsterDrop{{ItemID: 999, ItemName: "Ghost", BaseRate: 1.5}},
		}},
	}
	if err := Validate(bad); err == nil {
		t.Fatalf("expected validation failure for missing resistances and invalid drop")
	}

	// Test Enrich Only="drops" with disk cache and 429 stop
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if strings.HasSuffix(r.URL.Path, "/999") {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"monster_id":204,"sub_areas":["Tainela"],"drops":[{"item_id":384,"item_name":"Gobball Wool","base_rate":0.65,"pp_threshold":100}]}`))
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	gdEnrich := &data.GameData{
		Game:          "dofus-touch",
		Locale:        "en",
		SchemaVersion: 1,
		Items:         []data.Item{{ID: 384, Name: "Gobball Wool", Type: "resource", Level: 10}},
		Monsters: []data.Monster{{
			ID:          204,
			Name:        "Gobball",
			Level:       22,
			HP:          210,
			AP:          6,
			MP:          3,
			Resistances: map[string]int{"neutral": 0, "earth": 0, "fire": 0, "water": 0, "air": 0},
		}},
	}
	opts := EnrichOptions{
		From:           "encyclopedia",
		Only:           "drops",
		CacheDir:       cacheDir,
		MonsterBaseURL: srv.URL,
		RateLimit:      10 * time.Millisecond,
	}
	rep1, err := Enrich(context.Background(), gdEnrich, opts)
	if err != nil {
		t.Fatalf("first Enrich drops: %v", err)
	}
	if rep1.Fetched != 1 || rep1.Updated != 1 || len(gdEnrich.Monsters[0].Drops) != 1 || gdEnrich.Monsters[0].Drops[0].BaseRate != 0.65 {
		t.Fatalf("unexpected drop enrich result: %+v / %+v", rep1, gdEnrich.Monsters[0])
	}

	gdEnrich.Monsters[0].Drops = nil
	rep2, err := Enrich(context.Background(), gdEnrich, opts)
	if err != nil {
		t.Fatalf("second Enrich drops: %v", err)
	}
	if rep2.CacheHits != 1 || rep2.Fetched != 0 || hits.Load() != 1 {
		t.Fatalf("expected cache hit with 0 fetches, got %+v hits=%d", rep2, hits.Load())
	}

	gdErr := &data.GameData{
		Game:          "dofus-touch",
		Locale:        "en",
		SchemaVersion: 1,
		Monsters:      []data.Monster{{ID: 999, Name: "RateLimitedMob", Level: 10, HP: 100, AP: 6, MP: 3}},
	}
	if _, err := Enrich(context.Background(), gdErr, opts); err == nil {
		t.Fatalf("expected error on HTTP 429 for monster drops")
	}
}
