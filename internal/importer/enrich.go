package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dofus-touch-companion/internal/data"
)

const (
	DefaultCacheDir            = ".cache/encyclopedia"
	DefaultEnrichBaseURL       = "https://www.dofus-touch.com/en/mmorpg/encyclopedia/items"
	DefaultMonsterEnrichURL    = "https://www.dofus-touch.com/en/mmorpg/encyclopedia/monsters"
	DefaultEnrichInterval      = 1200 * time.Millisecond
)

// EnrichOptions configures on-demand encyclopedia enrichment with disk caching and rate limiting.
type EnrichOptions struct {
	From           string        // must be "encyclopedia"
	Only           string        // "image_url" | "stats" | "set_name" | "drops"
	CacheDir       string        // defaults to .cache/encyclopedia
	BaseURL        string        // defaults to DefaultEnrichBaseURL
	MonsterBaseURL string        // defaults to DefaultMonsterEnrichURL
	RateLimit      time.Duration // defaults to DefaultEnrichInterval
	Limit          int           // optional max uncached entries to fetch (0 = all)
	Refresh        bool          // bypass cache
	Client         *http.Client
}

// EnrichReport summarizes what an Enrich run read from cache, fetched, and updated.
type EnrichReport struct {
	CacheHits     int `json:"cache_hits"`
	Fetched       int `json:"fetched"`
	Updated       int `json:"updated"`
	Skipped       int `json:"skipped"`
	TotalItems    int `json:"total_items"`
	TotalMonsters int `json:"total_monsters,omitempty"`
}

type cachedItemPayload struct {
	ItemID    int            `json:"item_id"`
	Locale    string         `json:"locale"`
	ImageURL  string         `json:"image_url,omitempty"`
	SetName   string         `json:"set_name,omitempty"`
	Stats     map[string]int `json:"stats,omitempty"`
	FetchedAt string         `json:"fetched_at"`
}

type cachedMonsterPayload struct {
	MonsterID   int                `json:"monster_id"`
	Locale      string             `json:"locale"`
	HP          int                `json:"hp,omitempty"`
	AP          int                `json:"ap,omitempty"`
	MP          int                `json:"mp,omitempty"`
	Resistances map[string]int     `json:"resistances,omitempty"`
	SubAreas    []string           `json:"sub_areas,omitempty"`
	Drops       []data.MonsterDrop `json:"drops,omitempty"`
	FetchedAt   string             `json:"fetched_at"`
}

var (
	ogImageRe  = regexp.MustCompile(`(?i)<meta[^>]+property=["']og:image["'][^>]+content=["']([^"']+)["']`)
	htmlDropRe = regexp.MustCompile(`(?i)data-drop-item-id=["'](\d+)["'][^>]*data-drop-name=["']([^"']+)["'][^>]*data-drop-rate=["']([0-9.]+)["']`)
)

// Enrich updates a single field on GameData items from cached or politely rate-limited encyclopedia pages.
func Enrich(ctx context.Context, gd *data.GameData, opts EnrichOptions) (EnrichReport, error) {
	var rep EnrichReport
	if gd == nil {
		return rep, fmt.Errorf("cannot enrich nil GameData")
	}
	if strings.ToLower(strings.TrimSpace(opts.From)) != "encyclopedia" {
		return rep, fmt.Errorf("unsupported -from %q (expected \"encyclopedia\")", opts.From)
	}
	only := strings.ToLower(strings.TrimSpace(opts.Only))
	switch only {
	case "image_url", "stats", "set_name", "drops":
	default:
		return rep, fmt.Errorf("unsupported -only %q (supported: image_url, stats, set_name, drops)", opts.Only)
	}

	if opts.CacheDir == "" {
		opts.CacheDir = DefaultCacheDir
	}
	if opts.BaseURL == "" {
		opts.BaseURL = DefaultEnrichBaseURL
	}
	if opts.MonsterBaseURL == "" {
		opts.MonsterBaseURL = DefaultMonsterEnrichURL
	}
	if opts.RateLimit <= 0 {
		opts.RateLimit = DefaultEnrichInterval
	}
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: 15 * time.Second}
	}
	if err := os.MkdirAll(opts.CacheDir, 0o755); err != nil {
		return rep, fmt.Errorf("create cache dir %s: %w", opts.CacheDir, err)
	}

	locale := gd.Locale
	if locale == "" {
		locale = "en"
	}
	if only == "drops" {
		return enrichMonsterDrops(ctx, gd, opts, locale)
	}
	rep.TotalItems = len(gd.Items)

	var lastFetch time.Time
	for i := range gd.Items {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		it := &gd.Items[i]
		cacheFile := filepath.Join(opts.CacheDir, fmt.Sprintf("%s_%d.json", locale, it.ID))

		var payload cachedItemPayload
		loadedFromCache := false
		if !opts.Refresh {
			if raw, err := os.ReadFile(cacheFile); err == nil {
				if err := json.Unmarshal(raw, &payload); err == nil {
					loadedFromCache = true
					rep.CacheHits++
				}
			}
		}

		if !loadedFromCache {
			if opts.Limit > 0 && rep.Fetched >= opts.Limit {
				rep.Skipped++
				continue
			}
			if !lastFetch.IsZero() {
				wait := opts.RateLimit - time.Since(lastFetch)
				if wait > 0 {
					select {
					case <-ctx.Done():
						return rep, ctx.Err()
					case <-time.After(wait):
					}
				}
			}

			fetched, err := fetchItemEncyclopedia(ctx, opts.Client, opts.BaseURL, locale, it.ID)
			lastFetch = time.Now()
			if err != nil {
				return rep, fmt.Errorf("enrich item %d (%s): %w", it.ID, it.Name, err)
			}
			payload = fetched
			rep.Fetched++

			if raw, err := json.MarshalIndent(payload, "", "  "); err == nil {
				_ = os.WriteFile(cacheFile, raw, 0o644)
			}
		}

		if applyEnrichField(it, only, payload) {
			rep.Updated++
		}
	}

	return rep, nil
}

func fetchItemEncyclopedia(ctx context.Context, client *http.Client, baseURL, locale string, itemID int) (cachedItemPayload, error) {
	url := fmt.Sprintf("%s/%d", strings.TrimRight(baseURL, "/"), itemID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return cachedItemPayload{}, err
	}
	req.Header.Set("User-Agent", "dofus-touch-companion/0.2a (polite on-demand cache)")
	req.Header.Set("Accept", "application/json, text/html")

	resp, err := client.Do(req)
	if err != nil {
		return cachedItemPayload{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return cachedItemPayload{}, fmt.Errorf("HTTP %d from encyclopedia; halting without anti-bot bypass", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return cachedItemPayload{}, fmt.Errorf("HTTP %d from encyclopedia", resp.StatusCode)
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return cachedItemPayload{}, err
	}
	body := string(bodyBytes)
	lower := strings.ToLower(body)
	if strings.Contains(lower, "cf-challenge") || strings.Contains(lower, "captcha") || strings.Contains(lower, "verify you are human") {
		return cachedItemPayload{}, fmt.Errorf("anti-bot challenge detected; halting without bypass")
	}

	out := cachedItemPayload{
		ItemID:    itemID,
		Locale:    locale,
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
	}

	// Support structured JSON endpoints (or test servers) as well as HTML og:image fallback.
	var jsonResp cachedItemPayload
	if json.Unmarshal(bodyBytes, &jsonResp) == nil && (jsonResp.ImageURL != "" || jsonResp.SetName != "" || len(jsonResp.Stats) > 0) {
		out.ImageURL = jsonResp.ImageURL
		out.SetName = jsonResp.SetName
		out.Stats = jsonResp.Stats
		return out, nil
	}

	if m := ogImageRe.FindStringSubmatch(body); len(m) == 2 {
		out.ImageURL = strings.TrimSpace(m[1])
	}
	return out, nil
}

func applyEnrichField(it *data.Item, only string, p cachedItemPayload) bool {
	switch only {
	case "image_url":
		if p.ImageURL != "" && it.ImageURL != p.ImageURL {
			it.ImageURL = p.ImageURL
			return true
		}
	case "set_name":
		if p.SetName != "" && it.SetName != p.SetName {
			it.SetName = p.SetName
			return true
		}
	case "stats":
		if len(p.Stats) > 0 {
			it.Stats = p.Stats
			return true
		}
	}
	return false
}

func enrichMonsterDrops(ctx context.Context, gd *data.GameData, opts EnrichOptions, locale string) (EnrichReport, error) {
	var rep EnrichReport
	rep.TotalMonsters = len(gd.Monsters)

	var lastFetch time.Time
	for i := range gd.Monsters {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		m := &gd.Monsters[i]
		cacheFile := filepath.Join(opts.CacheDir, fmt.Sprintf("monster_%s_%d.json", locale, m.ID))

		var payload cachedMonsterPayload
		loadedFromCache := false
		if !opts.Refresh {
			if raw, err := os.ReadFile(cacheFile); err == nil {
				if err := json.Unmarshal(raw, &payload); err == nil {
					loadedFromCache = true
					rep.CacheHits++
				}
			}
		}

		if !loadedFromCache {
			if opts.Limit > 0 && rep.Fetched >= opts.Limit {
				rep.Skipped++
				continue
			}
			if !lastFetch.IsZero() {
				wait := opts.RateLimit - time.Since(lastFetch)
				if wait > 0 {
					select {
					case <-ctx.Done():
						return rep, ctx.Err()
					case <-time.After(wait):
					}
				}
			}

			fetched, err := fetchMonsterEncyclopedia(ctx, opts.Client, opts.MonsterBaseURL, locale, m.ID)
			lastFetch = time.Now()
			if err != nil {
				return rep, fmt.Errorf("enrich monster %d (%s): %w", m.ID, m.Name, err)
			}
			payload = fetched
			rep.Fetched++

			if raw, err := json.MarshalIndent(payload, "", "  "); err == nil {
				_ = os.WriteFile(cacheFile, raw, 0o644)
			}
		}

		if applyMonsterDrops(m, payload) {
			rep.Updated++
		}
	}

	return rep, nil
}

func fetchMonsterEncyclopedia(ctx context.Context, client *http.Client, baseURL, locale string, monsterID int) (cachedMonsterPayload, error) {
	url := fmt.Sprintf("%s/%d", strings.TrimRight(baseURL, "/"), monsterID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return cachedMonsterPayload{}, err
	}
	req.Header.Set("User-Agent", "dofus-touch-companion/0.2b (polite on-demand cache)")
	req.Header.Set("Accept", "application/json, text/html")

	resp, err := client.Do(req)
	if err != nil {
		return cachedMonsterPayload{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return cachedMonsterPayload{}, fmt.Errorf("HTTP %d from encyclopedia; halting without anti-bot bypass", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return cachedMonsterPayload{}, fmt.Errorf("HTTP %d from encyclopedia", resp.StatusCode)
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return cachedMonsterPayload{}, err
	}
	body := string(bodyBytes)
	lower := strings.ToLower(body)
	if strings.Contains(lower, "cf-challenge") || strings.Contains(lower, "captcha") || strings.Contains(lower, "verify you are human") {
		return cachedMonsterPayload{}, fmt.Errorf("anti-bot challenge detected; halting without bypass")
	}

	out := cachedMonsterPayload{
		MonsterID: monsterID,
		Locale:    locale,
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
	}

	var jsonResp cachedMonsterPayload
	if json.Unmarshal(bodyBytes, &jsonResp) == nil && (len(jsonResp.Drops) > 0 || len(jsonResp.SubAreas) > 0 || len(jsonResp.Resistances) > 0 || jsonResp.HP > 0) {
		out.HP = jsonResp.HP
		out.AP = jsonResp.AP
		out.MP = jsonResp.MP
		out.Resistances = jsonResp.Resistances
		out.SubAreas = jsonResp.SubAreas
		out.Drops = jsonResp.Drops
		return out, nil
	}

	for _, match := range htmlDropRe.FindAllStringSubmatch(body, -1) {
		id, err1 := strconv.Atoi(match[1])
		rate, err2 := strconv.ParseFloat(match[3], 64)
		if err1 != nil || err2 != nil || id <= 0 || rate <= 0 {
			continue
		}
		if rate > 1.0 {
			rate = rate / 100.0
		}
		out.Drops = append(out.Drops, data.MonsterDrop{
			ItemID:   id,
			ItemName: strings.TrimSpace(match[2]),
			BaseRate: rate,
		})
	}
	return out, nil
}

func applyMonsterDrops(m *data.Monster, p cachedMonsterPayload) bool {
	updated := false
	if len(p.Drops) > 0 {
		m.Drops = p.Drops
		updated = true
	}
	if len(p.SubAreas) > 0 {
		m.SubAreas = p.SubAreas
		updated = true
	}
	if p.HP > 0 {
		m.HP = p.HP
		updated = true
	}
	if p.AP > 0 {
		m.AP = p.AP
		updated = true
	}
	if p.MP > 0 {
		m.MP = p.MP
		updated = true
	}
	if len(p.Resistances) > 0 {
		m.Resistances = p.Resistances
		updated = true
	}
	return updated
}
