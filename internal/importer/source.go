package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"dofus-touch-companion/internal/data"
)

// FetchOptions configures a Source.Fetch call.
type FetchOptions struct {
	Locale    string
	InputPath string
	URL       string
}

// Source represents a pluggable Dofus Touch data provider.
type Source interface {
	Name() string
	Fetch(ctx context.Context, opts FetchOptions) (*data.GameData, error)
}

// LocalJSONSource imports a local canonical Touch JSON file offline.
type LocalJSONSource struct{}

func (LocalJSONSource) Name() string { return "local-json" }

func (LocalJSONSource) Fetch(_ context.Context, opts FetchOptions) (*data.GameData, error) {
	if strings.TrimSpace(opts.InputPath) == "" {
		return nil, fmt.Errorf("local-json source requires InputPath")
	}
	raw, err := os.ReadFile(opts.InputPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", opts.InputPath, err)
	}
	var gd data.GameData
	if err := json.Unmarshal(raw, &gd); err != nil {
		return nil, fmt.Errorf("parse %s: %w", opts.InputPath, err)
	}
	if gd.ImportedAt == "" {
		gd.ImportedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if gd.Locale == "" && opts.Locale != "" {
		gd.Locale = opts.Locale
	}
	return &gd, nil
}

// HTTPJSONSource fetches a Touch JSON snapshot from a user-provided URL, rejecting DofusDB.
type HTTPJSONSource struct {
	Client *http.Client
}

func (HTTPJSONSource) Name() string { return "http-json" }

func (s HTTPJSONSource) Fetch(ctx context.Context, opts FetchOptions) (*data.GameData, error) {
	u := strings.TrimSpace(opts.URL)
	if u == "" {
		return nil, fmt.Errorf("http-json source requires URL")
	}
	if strings.Contains(strings.ToLower(u), "dofusdb") {
		return nil, fmt.Errorf("refusing DofusDB URL %q: DofusDB is PC/Unity data, not Dofus Touch", u)
	}

	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", "dofus-touch-companion/0.2a (Touch-only offline importer)")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", u, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("remote returned HTTP %d; stopping without bypass", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("remote returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	var gd data.GameData
	if err := json.Unmarshal(body, &gd); err != nil {
		return nil, fmt.Errorf("parse JSON from %s: %w", u, err)
	}
	if gd.ImportedAt == "" {
		gd.ImportedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if gd.Locale == "" && opts.Locale != "" {
		gd.Locale = opts.Locale
	}
	return &gd, nil
}

// Update fetches GameData from src, optionally merges existing monsters/zones/milestones,
// validates all Dofus Touch invariants, and atomically writes outPath.
func Update(ctx context.Context, src Source, opts FetchOptions, outPath string, mergeExisting bool) (*data.GameData, error) {
	if src == nil {
		return nil, fmt.Errorf("source cannot be nil")
	}
	if outPath == "" {
		outPath = data.DefaultPath()
	}
	gd, err := src.Fetch(ctx, opts)
	if err != nil {
		return nil, err
	}

	if mergeExisting {
		if existing, err := data.Load(outPath); err == nil && existing != nil {
			if len(gd.Monsters) == 0 {
				gd.Monsters = existing.Monsters
			}
			if len(gd.Zones) == 0 {
				gd.Zones = existing.Zones
			}
			if len(gd.Milestones) == 0 {
				gd.Milestones = existing.Milestones
			}
		}
	}

	if err := Validate(gd); err != nil {
		return nil, err
	}
	if err := data.Save(outPath, gd); err != nil {
		return nil, err
	}
	return gd, nil
}
