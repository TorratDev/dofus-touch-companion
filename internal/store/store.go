package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const DefaultDBRelativePath = "data/companion.db"

const (
	SettingActiveProfileID = "active_profile_id"
	SettingHDVCropBox      = "hdv_crop_box"
	SettingHotkeys         = "hotkeys"
	SettingOllamaConfig    = "ollama_config"
	SettingAlwaysOnTop     = "always_on_top"
	SettingPinnedCaptures  = "pinned_captures"
)

// Profile represents a Dofus Touch character profile.
type Profile struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Class       string   `json:"class"`
	Elements    []string `json:"elements"`
	Level       int      `json:"level"`
	Server      string   `json:"server"`
	Budget      int64    `json:"budget"`
	Playtime    int      `json:"playtime"` // minutes per day
	Professions []string `json:"professions"`
	Wisdom      int      `json:"wisdom"`
	Prospection int      `json:"prospection"`
	BonusPack   bool     `json:"bonus_pack"`
	Locale      string   `json:"locale"`
	Watchlist   []string `json:"watchlist"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

// PriceObservation records a manual or OCR-captured HDV price observation on a server.
type PriceObservation struct {
	ID         int64  `json:"id"`
	Server     string `json:"server"`
	ItemID     int    `json:"item_id"`
	ItemName   string `json:"item_name"`
	PriceUnit  int64  `json:"price_unit"`
	Price10    int64  `json:"price_10"`
	Price100   int64  `json:"price_100"`
	Source     string `json:"source"`
	ObservedAt string `json:"observed_at"`
}

// FarmSession records a player-logged farming session.
type FarmSession struct {
	ID          int64  `json:"id"`
	ProfileID   int64  `json:"profile_id"`
	ZoneID      string `json:"zone_id"`
	ZoneName    string `json:"zone_name"`
	DurationMin int    `json:"duration_min"`
	DurationSec int    `json:"duration_sec"`
	FightsDone  int    `json:"fights_done"`
	KamasEarned int64  `json:"kamas_earned"`
	XPEarned    int64  `json:"xp_earned"`
	Notes       string `json:"notes"`
	RecordedAt  string `json:"recorded_at"`
}

// BossNote stores player tactical notes and an optional screenshot for a boss.
type BossNote struct {
	ID             int64  `json:"id"`
	BossID         int    `json:"boss_id"`
	BossName       string `json:"boss_name"`
	Notes          string `json:"notes"`
	ScreenshotPath string `json:"screenshot_path"`
	UpdatedAt      string `json:"updated_at"`
}

// MilestoneCheck stores completion state of a milestone task for a profile.
type MilestoneCheck struct {
	ProfileID   int64  `json:"profile_id"`
	MilestoneID string `json:"milestone_id"`
	TaskID      string `json:"task_id"`
	Completed   bool   `json:"completed"`
	UpdatedAt   string `json:"updated_at"`
}

// GoalBuild stores a target gear set for a profile.
type GoalBuild struct {
	ID            int64             `json:"id"`
	ProfileID     int64             `json:"profile_id"`
	Name          string            `json:"name"`
	TargetLevel   int               `json:"target_level"`
	Slots         map[string]string `json:"slots"`
	OwnedSlots    map[string]bool   `json:"owned_slots"`
	ModeOverrides map[string]string `json:"mode_overrides"`
	IsPinned      bool              `json:"is_pinned"`
	Notes         string            `json:"notes"`
	CreatedAt     string            `json:"created_at"`
	UpdatedAt     string            `json:"updated_at"`
}

// HDVCropBox defines normalized or pixel crop coordinates for future HDV OCR.
type HDVCropBox struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// HotkeyConfig configures global focus-safe hotkeys.
type HotkeyConfig struct {
	FightScreenshot  string `json:"fight_screenshot"`
	MarketScreenshot string `json:"market_screenshot"`
}

// OllamaConfig configures local Ollama and optional OpenAI-compatible cloud vision/LLM settings.
type OllamaConfig struct {
	Provider       string `json:"provider,omitempty"` // "ollama" (default) | "openai"
	Endpoint       string `json:"endpoint"`
	Model          string `json:"model"`
	VisionModel    string `json:"vision_model"`
	KeepAlive      string `json:"keep_alive,omitempty"`
	OpenAIEndpoint string `json:"openai_endpoint,omitempty"`
	OpenAIAPIKey   string `json:"openai_api_key,omitempty"`
	OpenAIModel    string `json:"openai_model,omitempty"`
	Enabled        bool   `json:"enabled"`
}

// AppSettings aggregates typed settings persisted in the settings table.
type AppSettings struct {
	ActiveProfileID int64        `json:"active_profile_id"`
	HDVCropBox      HDVCropBox   `json:"hdv_crop_box"`
	Hotkeys         HotkeyConfig `json:"hotkeys"`
	Ollama          OllamaConfig `json:"ollama"`
	AlwaysOnTop     bool         `json:"always_on_top"`
}

// Store wraps pure-Go SQLite persistence for companion.db.
type Store struct {
	db *sql.DB
}

// Open opens (and migrates) a SQLite database at path. Use ":memory:" for in-memory tests.
func Open(path string) (*Store, error) {
	if path == "" {
		path = filepath.FromSlash(DefaultDBRelativePath)
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if dir := filepath.Dir(path); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create db directory: %w", err)
			}
		}
	}
	dsn := path
	if path != ":memory:" {
		dsn = path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}
	if path == ":memory:" {
		_, _ = db.Exec(`PRAGMA foreign_keys = ON;`)
	}
	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func marshalStringSlice(v []string) string {
	if v == nil {
		v = []string{}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func unmarshalStringSlice(raw string) []string {
	if raw == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func scanProfile(row interface{ Scan(...any) error }) (Profile, error) {
	var p Profile
	var elementsRaw, profsRaw, watchlistRaw string
	var bonusInt int
	err := row.Scan(
		&p.ID, &p.Name, &p.Class, &elementsRaw, &p.Level, &p.Server, &p.Budget,
		&p.Playtime, &profsRaw, &p.Wisdom, &p.Prospection, &bonusInt, &p.Locale,
		&watchlistRaw, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return Profile{}, err
	}
	p.Elements = unmarshalStringSlice(elementsRaw)
	p.Professions = unmarshalStringSlice(profsRaw)
	p.Watchlist = unmarshalStringSlice(watchlistRaw)
	p.BonusPack = bonusInt != 0
	return p, nil
}

// CreateProfile inserts a new character profile and returns it with its assigned ID.
func (s *Store) CreateProfile(p Profile) (Profile, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return Profile{}, errors.New("profile name is required")
	}
	if p.Class == "" {
		p.Class = "Cra"
	}
	if p.Level <= 0 {
		p.Level = 1
	}
	if p.Server == "" {
		p.Server = "Talok"
	}
	if p.Playtime <= 0 {
		p.Playtime = 60
	}
	if p.Prospection <= 0 {
		p.Prospection = 100
	}
	if p.Locale == "" {
		p.Locale = "en"
	}
	now := nowUTC()
	p.CreatedAt = now
	p.UpdatedAt = now
	bonus := 0
	if p.BonusPack {
		bonus = 1
	}

	res, err := s.db.Exec(
		`INSERT INTO profiles (name, class, elements, level, server, budget, playtime, professions, wisdom, prospection, bonus_pack, locale, watchlist, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Name, p.Class, marshalStringSlice(p.Elements), p.Level, p.Server, p.Budget,
		p.Playtime, marshalStringSlice(p.Professions), p.Wisdom, p.Prospection, bonus,
		p.Locale, marshalStringSlice(p.Watchlist), p.CreatedAt, p.UpdatedAt,
	)
	if err != nil {
		return Profile{}, fmt.Errorf("create profile: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Profile{}, err
	}
	p.ID = id
	return p, nil
}

// UpdateProfile updates an existing character profile by ID.
func (s *Store) UpdateProfile(p Profile) (Profile, error) {
	if p.ID <= 0 {
		return Profile{}, errors.New("profile id is required")
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return Profile{}, errors.New("profile name is required")
	}
	p.UpdatedAt = nowUTC()
	bonus := 0
	if p.BonusPack {
		bonus = 1
	}
	res, err := s.db.Exec(
		`UPDATE profiles SET name=?, class=?, elements=?, level=?, server=?, budget=?, playtime=?, professions=?, wisdom=?, prospection=?, bonus_pack=?, locale=?, watchlist=?, updated_at=? WHERE id=?`,
		p.Name, p.Class, marshalStringSlice(p.Elements), p.Level, p.Server, p.Budget,
		p.Playtime, marshalStringSlice(p.Professions), p.Wisdom, p.Prospection, bonus,
		p.Locale, marshalStringSlice(p.Watchlist), p.UpdatedAt, p.ID,
	)
	if err != nil {
		return Profile{}, fmt.Errorf("update profile: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return Profile{}, sql.ErrNoRows
	}
	return s.GetProfile(p.ID)
}

// DeleteProfile deletes a profile by ID.
func (s *Store) DeleteProfile(id int64) error {
	_, err := s.db.Exec(`DELETE FROM profiles WHERE id = ?`, id)
	return err
}

// GetProfile fetches a profile by ID.
func (s *Store) GetProfile(id int64) (Profile, error) {
	row := s.db.QueryRow(`SELECT id, name, class, elements, level, server, budget, playtime, professions, wisdom, prospection, bonus_pack, locale, watchlist, created_at, updated_at FROM profiles WHERE id = ?`, id)
	return scanProfile(row)
}

// GetProfileByName fetches a profile by case-insensitive name.
func (s *Store) GetProfileByName(name string) (Profile, error) {
	row := s.db.QueryRow(`SELECT id, name, class, elements, level, server, budget, playtime, professions, wisdom, prospection, bonus_pack, locale, watchlist, created_at, updated_at FROM profiles WHERE LOWER(name) = LOWER(?)`, strings.TrimSpace(name))
	return scanProfile(row)
}

// ListProfiles returns all character profiles ordered by ID.
func (s *Store) ListProfiles() ([]Profile, error) {
	rows, err := s.db.Query(`SELECT id, name, class, elements, level, server, budget, playtime, professions, wisdom, prospection, bonus_pack, locale, watchlist, created_at, updated_at FROM profiles ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Profile{}
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetActiveProfile sets the active_profile_id setting after verifying the profile exists.
func (s *Store) SetActiveProfile(id int64) error {
	if _, err := s.GetProfile(id); err != nil {
		return fmt.Errorf("profile %d not found: %w", id, err)
	}
	return s.SetSetting(SettingActiveProfileID, strconv.FormatInt(id, 10))
}

// ActiveProfile returns the active profile, falling back to the first profile if unset.
func (s *Store) ActiveProfile() (Profile, error) {
	raw, ok, err := s.GetSetting(SettingActiveProfileID)
	if err != nil {
		return Profile{}, err
	}
	if ok {
		if id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && id > 0 {
			if p, err := s.GetProfile(id); err == nil {
				return p, nil
			}
		}
	}
	all, err := s.ListProfiles()
	if err != nil {
		return Profile{}, err
	}
	if len(all) == 0 {
		return Profile{}, sql.ErrNoRows
	}
	_ = s.SetActiveProfile(all[0].ID)
	return all[0], nil
}

// AddPriceObservation records a price observation for an item on a server.
func (s *Store) AddPriceObservation(obs PriceObservation) (PriceObservation, error) {
	obs.Server = strings.TrimSpace(obs.Server)
	obs.ItemName = strings.TrimSpace(obs.ItemName)
	if obs.Server == "" {
		return PriceObservation{}, errors.New("server is required")
	}
	if obs.ItemName == "" {
		return PriceObservation{}, errors.New("item_name is required")
	}
	if obs.Source == "" {
		obs.Source = "manual"
	}
	if obs.ObservedAt == "" {
		obs.ObservedAt = nowUTC()
	}
	res, err := s.db.Exec(
		`INSERT INTO price_observations (server, item_id, item_name, price_unit, price_10, price_100, source, observed_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		obs.Server, obs.ItemID, obs.ItemName, obs.PriceUnit, obs.Price10, obs.Price100, obs.Source, obs.ObservedAt,
	)
	if err != nil {
		return PriceObservation{}, fmt.Errorf("add price observation: %w", err)
	}
	id, _ := res.LastInsertId()
	obs.ID = id
	return obs, nil
}

// LatestPrices returns the most recent price observation per item on the given server.
func (s *Store) LatestPrices(server string) ([]PriceObservation, error) {
	rows, err := s.db.Query(
		`SELECT p.id, p.server, p.item_id, p.item_name, p.price_unit, p.price_10, p.price_100, p.source, p.observed_at
		 FROM price_observations p
		 INNER JOIN (
		   SELECT LOWER(item_name) AS norm_name, MAX(id) AS max_id
		   FROM price_observations
		   WHERE LOWER(server) = LOWER(?)
		   GROUP BY LOWER(item_name)
		 ) latest ON p.id = latest.max_id
		 ORDER BY p.item_name ASC`,
		strings.TrimSpace(server),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PriceObservation{}
	for rows.Next() {
		var o PriceObservation
		if err := rows.Scan(&o.ID, &o.Server, &o.ItemID, &o.ItemName, &o.PriceUnit, &o.Price10, &o.Price100, &o.Source, &o.ObservedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// AddFarmSession logs a farming session for a profile.
func (s *Store) AddFarmSession(fs FarmSession) (FarmSession, error) {
	if fs.ProfileID <= 0 {
		return FarmSession{}, errors.New("profile_id is required")
	}
	if fs.DurationSec <= 0 && fs.DurationMin > 0 {
		fs.DurationSec = fs.DurationMin * 60
	}
	if fs.DurationMin <= 0 && fs.DurationSec > 0 {
		fs.DurationMin = max(1, (fs.DurationSec+30)/60)
	}
	if fs.RecordedAt == "" {
		fs.RecordedAt = nowUTC()
	}
	res, err := s.db.Exec(
		`INSERT INTO farm_sessions (profile_id, zone_id, zone_name, duration_min, duration_sec, fights_done, kamas_earned, xp_earned, notes, recorded_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		fs.ProfileID, fs.ZoneID, fs.ZoneName, fs.DurationMin, fs.DurationSec, fs.FightsDone, fs.KamasEarned, fs.XPEarned, fs.Notes, fs.RecordedAt,
	)
	if err != nil {
		return FarmSession{}, err
	}
	fs.ID, _ = res.LastInsertId()
	return fs, nil
}

// ListFarmSessions lists recent farm sessions for a profile.
func (s *Store) ListFarmSessions(profileID int64) ([]FarmSession, error) {
	rows, err := s.db.Query(
		`SELECT id, profile_id, zone_id, zone_name, duration_min, duration_sec, fights_done, kamas_earned, xp_earned, notes, recorded_at
		 FROM farm_sessions WHERE profile_id = ? ORDER BY id DESC`,
		profileID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FarmSession{}
	for rows.Next() {
		var fs FarmSession
		if err := rows.Scan(&fs.ID, &fs.ProfileID, &fs.ZoneID, &fs.ZoneName, &fs.DurationMin, &fs.DurationSec, &fs.FightsDone, &fs.KamasEarned, &fs.XPEarned, &fs.Notes, &fs.RecordedAt); err != nil {
			return nil, err
		}
		if fs.DurationSec == 0 && fs.DurationMin > 0 {
			fs.DurationSec = fs.DurationMin * 60
		}
		out = append(out, fs)
	}
	return out, rows.Err()
}

// UpsertBossNote creates or updates a boss tactical note.
func (s *Store) UpsertBossNote(b BossNote) (BossNote, error) {
	if b.BossID <= 0 {
		return BossNote{}, errors.New("boss_id is required")
	}
	b.UpdatedAt = nowUTC()
	_, err := s.db.Exec(
		`INSERT INTO boss_notes (boss_id, boss_name, notes, screenshot_path, updated_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(boss_id) DO UPDATE SET
		   boss_name=excluded.boss_name,
		   notes=excluded.notes,
		   screenshot_path=excluded.screenshot_path,
		   updated_at=excluded.updated_at`,
		b.BossID, b.BossName, b.Notes, b.ScreenshotPath, b.UpdatedAt,
	)
	if err != nil {
		return BossNote{}, err
	}
	row := s.db.QueryRow(`SELECT id, boss_id, boss_name, notes, screenshot_path, updated_at FROM boss_notes WHERE boss_id = ?`, b.BossID)
	var out BossNote
	if err := row.Scan(&out.ID, &out.BossID, &out.BossName, &out.Notes, &out.ScreenshotPath, &out.UpdatedAt); err != nil {
		return BossNote{}, err
	}
	return out, nil
}

// ListBossNotes returns all saved boss notes.
func (s *Store) ListBossNotes() ([]BossNote, error) {
	rows, err := s.db.Query(`SELECT id, boss_id, boss_name, notes, screenshot_path, updated_at FROM boss_notes ORDER BY boss_id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BossNote{}
	for rows.Next() {
		var b BossNote
		if err := rows.Scan(&b.ID, &b.BossID, &b.BossName, &b.Notes, &b.ScreenshotPath, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// SetMilestoneCheck persists whether a milestone task is completed for a profile.
func (s *Store) SetMilestoneCheck(profileID int64, milestoneID, taskID string, completed bool) error {
	val := 0
	if completed {
		val = 1
	}
	_, err := s.db.Exec(
		`INSERT INTO milestone_checks (profile_id, milestone_id, task_id, completed, updated_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(profile_id, milestone_id, task_id) DO UPDATE SET
		   completed=excluded.completed,
		   updated_at=excluded.updated_at`,
		profileID, milestoneID, taskID, val, nowUTC(),
	)
	return err
}

// ListMilestoneChecks returns all milestone checks for a profile.
func (s *Store) ListMilestoneChecks(profileID int64) ([]MilestoneCheck, error) {
	rows, err := s.db.Query(
		`SELECT profile_id, milestone_id, task_id, completed, updated_at FROM milestone_checks WHERE profile_id = ?`,
		profileID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MilestoneCheck{}
	for rows.Next() {
		var mc MilestoneCheck
		var comp int
		if err := rows.Scan(&mc.ProfileID, &mc.MilestoneID, &mc.TaskID, &comp, &mc.UpdatedAt); err != nil {
			return nil, err
		}
		mc.Completed = comp != 0
		out = append(out, mc)
	}
	return out, rows.Err()
}

// SaveGoalBuild inserts or updates a goal build.
func (s *Store) SaveGoalBuild(gb GoalBuild) (GoalBuild, error) {
	if gb.ProfileID <= 0 {
		return GoalBuild{}, errors.New("profile_id is required")
	}
	if strings.TrimSpace(gb.Name) == "" {
		return GoalBuild{}, errors.New("build name is required")
	}
	if gb.Slots == nil {
		gb.Slots = map[string]string{}
	}
	if gb.OwnedSlots == nil {
		gb.OwnedSlots = map[string]bool{}
	}
	if gb.ModeOverrides == nil {
		gb.ModeOverrides = map[string]string{}
	}
	slotsRaw, _ := json.Marshal(gb.Slots)
	ownedRaw, _ := json.Marshal(gb.OwnedSlots)
	modesRaw, _ := json.Marshal(gb.ModeOverrides)
	pinnedInt := 0
	if gb.IsPinned {
		pinnedInt = 1
	}
	now := nowUTC()
	gb.UpdatedAt = now
	if gb.ID == 0 {
		gb.CreatedAt = now
		res, err := s.db.Exec(
			`INSERT INTO goal_builds (profile_id, name, target_level, slots_json, owned_slots_json, mode_overrides_json, is_pinned, notes, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			gb.ProfileID, gb.Name, gb.TargetLevel, string(slotsRaw), string(ownedRaw), string(modesRaw), pinnedInt, gb.Notes, gb.CreatedAt, gb.UpdatedAt,
		)
		if err != nil {
			return GoalBuild{}, err
		}
		gb.ID, _ = res.LastInsertId()
		return gb, nil
	}
	_, err := s.db.Exec(
		`UPDATE goal_builds SET name=?, target_level=?, slots_json=?, owned_slots_json=?, mode_overrides_json=?, is_pinned=?, notes=?, updated_at=? WHERE id=? AND profile_id=?`,
		gb.Name, gb.TargetLevel, string(slotsRaw), string(ownedRaw), string(modesRaw), pinnedInt, gb.Notes, gb.UpdatedAt, gb.ID, gb.ProfileID,
	)
	return gb, err
}

func scanGoalBuild(scanner interface{ Scan(dest ...any) error }) (GoalBuild, error) {
	var gb GoalBuild
	var slotsRaw, ownedRaw, modesRaw string
	var pinnedInt int
	if err := scanner.Scan(
		&gb.ID, &gb.ProfileID, &gb.Name, &gb.TargetLevel,
		&slotsRaw, &ownedRaw, &modesRaw, &pinnedInt,
		&gb.Notes, &gb.CreatedAt, &gb.UpdatedAt,
	); err != nil {
		return GoalBuild{}, err
	}
	_ = json.Unmarshal([]byte(slotsRaw), &gb.Slots)
	if gb.Slots == nil {
		gb.Slots = map[string]string{}
	}
	_ = json.Unmarshal([]byte(ownedRaw), &gb.OwnedSlots)
	if gb.OwnedSlots == nil {
		gb.OwnedSlots = map[string]bool{}
	}
	_ = json.Unmarshal([]byte(modesRaw), &gb.ModeOverrides)
	if gb.ModeOverrides == nil {
		gb.ModeOverrides = map[string]string{}
	}
	gb.IsPinned = pinnedInt != 0
	return gb, nil
}

// ListGoalBuilds returns all goal builds for a profile.
func (s *Store) ListGoalBuilds(profileID int64) ([]GoalBuild, error) {
	rows, err := s.db.Query(
		`SELECT id, profile_id, name, target_level, slots_json, owned_slots_json, mode_overrides_json, is_pinned, notes, created_at, updated_at
		 FROM goal_builds WHERE profile_id = ? ORDER BY is_pinned DESC, id DESC`,
		profileID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GoalBuild{}
	for rows.Next() {
		gb, err := scanGoalBuild(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, gb)
	}
	return out, rows.Err()
}

// GetGoalBuild returns a single goal build by profile and build ID.
func (s *Store) GetGoalBuild(profileID, id int64) (GoalBuild, bool, error) {
	row := s.db.QueryRow(
		`SELECT id, profile_id, name, target_level, slots_json, owned_slots_json, mode_overrides_json, is_pinned, notes, created_at, updated_at
		 FROM goal_builds WHERE profile_id = ? AND id = ?`,
		profileID, id,
	)
	gb, err := scanGoalBuild(row)
	if errors.Is(err, sql.ErrNoRows) {
		return GoalBuild{}, false, nil
	}
	if err != nil {
		return GoalBuild{}, false, err
	}
	return gb, true, nil
}

// GetPinnedGoalBuild returns the currently pinned goal build for a profile, if any.
func (s *Store) GetPinnedGoalBuild(profileID int64) (GoalBuild, bool, error) {
	row := s.db.QueryRow(
		`SELECT id, profile_id, name, target_level, slots_json, owned_slots_json, mode_overrides_json, is_pinned, notes, created_at, updated_at
		 FROM goal_builds WHERE profile_id = ? AND is_pinned = 1 ORDER BY id DESC LIMIT 1`,
		profileID,
	)
	gb, err := scanGoalBuild(row)
	if errors.Is(err, sql.ErrNoRows) {
		return GoalBuild{}, false, nil
	}
	if err != nil {
		return GoalBuild{}, false, err
	}
	return gb, true, nil
}

// PinGoalBuild marks a single goal build as active/pinned for a profile (or unpins all when buildID <= 0).
func (s *Store) PinGoalBuild(profileID, buildID int64) error {
	if profileID <= 0 {
		return errors.New("profile_id is required")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE goal_builds SET is_pinned = 0 WHERE profile_id = ?`, profileID); err != nil {
		_ = tx.Rollback()
		return err
	}
	if buildID > 0 {
		res, err := tx.Exec(
			`UPDATE goal_builds SET is_pinned = 1, updated_at = ? WHERE id = ? AND profile_id = ?`,
			nowUTC(), buildID, profileID,
		)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			_ = tx.Rollback()
			return fmt.Errorf("goal build %d not found for profile %d", buildID, profileID)
		}
	}
	return tx.Commit()
}

// AddToWatchlist appends missing item names to a profile's HDV watchlist (case-insensitive deduplicated)
// and returns the newly added item names.
func (s *Store) AddToWatchlist(profileID int64, items []string) ([]string, error) {
	p, err := s.GetProfile(profileID)
	if err != nil {
		return nil, err
	}
	existing := make(map[string]bool, len(p.Watchlist))
	for _, w := range p.Watchlist {
		if key := strings.ToLower(strings.TrimSpace(w)); key != "" {
			existing[key] = true
		}
	}
	var added []string
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if existing[key] {
			continue
		}
		existing[key] = true
		p.Watchlist = append(p.Watchlist, trimmed)
		added = append(added, trimmed)
	}
	if len(added) == 0 {
		return []string{}, nil
	}
	if _, err := s.UpdateProfile(p); err != nil {
		return nil, err
	}
	return added, nil
}

// DeleteGoalBuild removes a goal build by ID.
func (s *Store) DeleteGoalBuild(id int64) error {
	_, err := s.db.Exec(`DELETE FROM goal_builds WHERE id = ?`, id)
	return err
}

// GetSetting retrieves a raw string setting.
func (s *Store) GetSetting(key string) (string, bool, error) {
	var val string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return val, true, nil
}

// SetSetting stores a raw string setting.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`,
		key, value, nowUTC(),
	)
	return err
}

// GetAppSettings loads typed application settings with defaults.
func (s *Store) GetAppSettings() (AppSettings, error) {
	cfg := AppSettings{
		Hotkeys: HotkeyConfig{
			FightScreenshot:  "Ctrl+Shift+F",
			MarketScreenshot: "Ctrl+Shift+M",
		},
		Ollama: OllamaConfig{
			Provider:       "ollama",
			Endpoint:       "http://127.0.0.1:11434",
			Model:          "qwen2.5:7b",
			VisionModel:    "qwen3-vl:8b",
			KeepAlive:      "2m",
			OpenAIEndpoint: "https://api.openai.com/v1",
			OpenAIModel:    "gpt-4o-mini",
		},
	}

	if v, ok, err := s.GetSetting(SettingActiveProfileID); err == nil && ok {
		cfg.ActiveProfileID, _ = strconv.ParseInt(v, 10, 64)
	}
	if v, ok, err := s.GetSetting(SettingHDVCropBox); err == nil && ok {
		_ = json.Unmarshal([]byte(v), &cfg.HDVCropBox)
	}
	if v, ok, err := s.GetSetting(SettingHotkeys); err == nil && ok {
		_ = json.Unmarshal([]byte(v), &cfg.Hotkeys)
	}
	if v, ok, err := s.GetSetting(SettingOllamaConfig); err == nil && ok {
		_ = json.Unmarshal([]byte(v), &cfg.Ollama)
	}
	if v, ok, err := s.GetSetting(SettingAlwaysOnTop); err == nil && ok {
		cfg.AlwaysOnTop = v == "true" || v == "1"
	}
	return cfg, nil
}

// SaveAppSettings persists typed application settings.
func (s *Store) SaveAppSettings(cfg AppSettings) error {
	if cfg.ActiveProfileID > 0 {
		if err := s.SetSetting(SettingActiveProfileID, strconv.FormatInt(cfg.ActiveProfileID, 10)); err != nil {
			return err
		}
	}
	if b, err := json.Marshal(cfg.HDVCropBox); err == nil {
		if err := s.SetSetting(SettingHDVCropBox, string(b)); err != nil {
			return err
		}
	}
	if b, err := json.Marshal(cfg.Hotkeys); err == nil {
		if err := s.SetSetting(SettingHotkeys, string(b)); err != nil {
			return err
		}
	}
	if b, err := json.Marshal(cfg.Ollama); err == nil {
		if err := s.SetSetting(SettingOllamaConfig, string(b)); err != nil {
			return err
		}
	}
	topVal := "false"
	if cfg.AlwaysOnTop {
		topVal = "true"
	}
	return s.SetSetting(SettingAlwaysOnTop, topVal)
}

// ListPinnedCaptures returns the sorted list of pinned capture filenames.
func (s *Store) ListPinnedCaptures() ([]string, error) {
	raw, ok, err := s.GetSetting(SettingPinnedCaptures)
	if err != nil {
		return nil, err
	}
	if !ok || strings.TrimSpace(raw) == "" {
		return []string{}, nil
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return []string{}, nil
	}
	seen := make(map[string]bool, len(list))
	out := make([]string, 0, len(list))
	for _, name := range list {
		name = filepath.Base(strings.TrimSpace(name))
		if name == "" || name == "." || name == ".." || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out, nil
}

// SetCapturePinned adds or removes a capture filename from the pinned captures set.
func (s *Store) SetCapturePinned(filename string, pinned bool) error {
	name := filepath.Base(strings.TrimSpace(filename))
	if name == "" || name == "." || name == ".." {
		return errors.New("capture filename is required")
	}
	current, err := s.ListPinnedCaptures()
	if err != nil {
		return err
	}
	set := make(map[string]bool, len(current)+1)
	for _, item := range current {
		set[item] = true
	}
	if pinned {
		set[name] = true
	} else {
		delete(set, name)
	}
	updated := make([]string, 0, len(set))
	for item := range set {
		updated = append(updated, item)
	}
	sortStrings(updated)
	b, err := json.Marshal(updated)
	if err != nil {
		return err
	}
	return s.SetSetting(SettingPinnedCaptures, string(b))
}

func sortStrings(ss []string) {
	for i := 1; i < len(ss); i++ {
		for j := i; j > 0 && ss[j] < ss[j-1]; j-- {
			ss[j], ss[j-1] = ss[j-1], ss[j]
		}
	}
}
