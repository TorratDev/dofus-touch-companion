package store

import (
	"database/sql"
	"fmt"
)

type migration struct {
	version int
	name    string
	sql     string
}

var migrations = []migration{
	{
		version: 1,
		name:    "initial_schema",
		sql: `
CREATE TABLE IF NOT EXISTS profiles (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	name          TEXT NOT NULL UNIQUE,
	class         TEXT NOT NULL DEFAULT 'Cra',
	elements      TEXT NOT NULL DEFAULT '[]',
	level         INTEGER NOT NULL DEFAULT 1,
	server        TEXT NOT NULL DEFAULT 'Talok',
	budget        INTEGER NOT NULL DEFAULT 0,
	playtime      INTEGER NOT NULL DEFAULT 60,
	professions   TEXT NOT NULL DEFAULT '[]',
	wisdom        INTEGER NOT NULL DEFAULT 0,
	prospection   INTEGER NOT NULL DEFAULT 100,
	bonus_pack    INTEGER NOT NULL DEFAULT 0,
	locale        TEXT NOT NULL DEFAULT 'en',
	watchlist     TEXT NOT NULL DEFAULT '[]',
	created_at    TEXT NOT NULL,
	updated_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS price_observations (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	server      TEXT NOT NULL,
	item_id     INTEGER NOT NULL DEFAULT 0,
	item_name   TEXT NOT NULL,
	price_unit  INTEGER NOT NULL DEFAULT 0,
	price_10    INTEGER NOT NULL DEFAULT 0,
	price_100   INTEGER NOT NULL DEFAULT 0,
	source      TEXT NOT NULL DEFAULT 'manual',
	observed_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_price_obs_server_item
	ON price_observations(server, item_id, item_name, observed_at DESC);

CREATE TABLE IF NOT EXISTS farm_sessions (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	profile_id   INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
	zone_id      TEXT NOT NULL,
	zone_name    TEXT NOT NULL,
	duration_min INTEGER NOT NULL,
	kamas_earned INTEGER NOT NULL DEFAULT 0,
	xp_earned    INTEGER NOT NULL DEFAULT 0,
	notes        TEXT NOT NULL DEFAULT '',
	recorded_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS boss_notes (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	boss_id         INTEGER NOT NULL UNIQUE,
	boss_name       TEXT NOT NULL,
	notes           TEXT NOT NULL DEFAULT '',
	screenshot_path TEXT NOT NULL DEFAULT '',
	updated_at      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS milestone_checks (
	profile_id   INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
	milestone_id TEXT NOT NULL,
	task_id      TEXT NOT NULL,
	completed    INTEGER NOT NULL DEFAULT 0,
	updated_at   TEXT NOT NULL,
	PRIMARY KEY (profile_id, milestone_id, task_id)
);

CREATE TABLE IF NOT EXISTS goal_builds (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	profile_id   INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
	name         TEXT NOT NULL,
	target_level INTEGER NOT NULL DEFAULT 200,
	slots_json   TEXT NOT NULL DEFAULT '{}',
	notes        TEXT NOT NULL DEFAULT '',
	created_at   TEXT NOT NULL,
	updated_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
	key        TEXT PRIMARY KEY,
	value      TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
`,
	},
	{
		version: 2,
		name:    "farm_sessions_fights_and_duration_sec",
		sql: `
ALTER TABLE farm_sessions ADD COLUMN duration_sec INTEGER NOT NULL DEFAULT 0;
ALTER TABLE farm_sessions ADD COLUMN fights_done INTEGER NOT NULL DEFAULT 0;
`,
	},
	{
		version: 3,
		name:    "goal_builds_pin_owned_modes",
		sql: `
ALTER TABLE goal_builds ADD COLUMN is_pinned INTEGER NOT NULL DEFAULT 0;
ALTER TABLE goal_builds ADD COLUMN owned_slots_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE goal_builds ADD COLUMN mode_overrides_json TEXT NOT NULL DEFAULT '{}';
`,
	},
}

func migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL);`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	for _, m := range migrations {
		var count int
		if err := db.QueryRow(`SELECT COUNT(1) FROM schema_migrations WHERE version = ?`, m.version).Scan(&count); err != nil {
			return fmt.Errorf("check migration %d: %w", m.version, err)
		}
		if count > 0 {
			continue
		}

		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", m.version, err)
		}
		if _, err := tx.Exec(m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("exec migration %d (%s): %w", m.version, m.name, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, datetime('now'))`, m.version, m.name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.version, err)
		}
	}
	return nil
}
