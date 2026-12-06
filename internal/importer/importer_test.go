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
