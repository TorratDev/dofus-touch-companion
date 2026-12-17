use std::collections::{HashMap, HashSet};
use std::fs;
use std::path::Path;
use std::sync::{Arc, Mutex};

use chrono::Utc;
use rusqlite::{Connection, OptionalExtension, params};
use serde::{Deserialize, Serialize};

use crate::{CoreError, Result};

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Profile {
    pub id: i64,
    pub name: String,
    pub class: String,
    pub level: i32,
    pub server: String,
    pub budget_kamas: i64,
    pub playtime_min: i32,
    pub professions: HashMap<String, i32>,
    pub is_active: bool,
    pub created_at: String,
}

impl Default for Profile {
    fn default() -> Self {
        Self {
            id: 0,
            name: "Adventurer".into(),
            class: "Cra".into(),
            level: 1,
            server: "Talok".into(),
            budget_kamas: 0,
            playtime_min: 60,
            professions: HashMap::new(),
            is_active: true,
            created_at: String::new(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default)]
pub struct OllamaConfig {
    pub endpoint: String,
    pub vision_model: String,
    pub keep_alive: String,
    pub auto_start: bool,
}

impl Default for OllamaConfig {
    fn default() -> Self {
        Self {
            endpoint: "http://127.0.0.1:11434".into(),
            vision_model: "qwen3-vl:8b".into(),
            keep_alive: "10m".into(),
            auto_start: true,
        }
    }
}

#[derive(Debug, Clone, Copy, Serialize, Deserialize)]
#[serde(default)]
pub struct HdvCropBox {
    pub x: f64,
    pub y: f64,
    pub w: f64,
    pub h: f64,
    pub enabled: bool,
}

impl Default for HdvCropBox {
    fn default() -> Self {
        Self {
            x: 0.05,
            y: 0.12,
            w: 0.90,
            h: 0.80,
            enabled: false,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default)]
pub struct AppSettings {
    pub ollama: OllamaConfig,
    pub hdv_crop: HdvCropBox,
    pub always_on_top: bool,
    pub panel_width: f32,
}

impl Default for AppSettings {
    fn default() -> Self {
        Self {
            ollama: OllamaConfig::default(),
            hdv_crop: HdvCropBox::default(),
            always_on_top: false,
            panel_width: 420.0,
        }
    }
}

#[derive(Clone)]
pub struct Store {
    conn: Arc<Mutex<Connection>>,
}

impl Store {
    pub fn open(path: &Path) -> Result<Self> {
        if let Some(parent) = path.parent() {
            if !parent.as_os_str().is_empty() {
                fs::create_dir_all(parent)?;
            }
        }
        let conn = Connection::open(path)?;
        conn.execute_batch(
            "PRAGMA journal_mode = WAL;
             PRAGMA foreign_keys = ON;",
        )?;
        Self::init_schema(&conn)?;
        Ok(Self {
            conn: Arc::new(Mutex::new(conn)),
        })
    }

    fn init_schema(conn: &Connection) -> Result<()> {
        conn.execute_batch(
            "CREATE TABLE IF NOT EXISTS profiles (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                name TEXT NOT NULL UNIQUE,
                class TEXT NOT NULL,
                level INTEGER NOT NULL DEFAULT 1,
                server TEXT NOT NULL DEFAULT 'Talok',
                budget_kamas INTEGER NOT NULL DEFAULT 0,
                playtime_min INTEGER NOT NULL DEFAULT 60,
                professions_json TEXT NOT NULL DEFAULT '{}',
                is_active INTEGER NOT NULL DEFAULT 0,
                created_at TEXT NOT NULL
            );

            CREATE TABLE IF NOT EXISTS prices (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                server TEXT NOT NULL,
                item_id INTEGER NOT NULL DEFAULT 0,
                item_name TEXT NOT NULL,
                unit INTEGER NOT NULL DEFAULT 0,
                x10 INTEGER NOT NULL DEFAULT 0,
                x100 INTEGER NOT NULL DEFAULT 0,
                source TEXT NOT NULL DEFAULT 'manual',
                observed_at TEXT NOT NULL
            );
            CREATE INDEX IF NOT EXISTS idx_prices_lookup
                ON prices(server, item_name, observed_at DESC);

            CREATE TABLE IF NOT EXISTS builds (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                profile_id INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
                name TEXT NOT NULL,
                is_pinned INTEGER NOT NULL DEFAULT 0,
                slots_json TEXT NOT NULL DEFAULT '{}',
                owned_slots_json TEXT NOT NULL DEFAULT '{}',
                mode_overrides_json TEXT NOT NULL DEFAULT '{}',
                updated_at TEXT NOT NULL
            );

            CREATE TABLE IF NOT EXISTS farm_sessions (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                profile_id INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
                spot_id TEXT NOT NULL,
                duration_sec INTEGER NOT NULL DEFAULT 0,
                fights_done INTEGER NOT NULL DEFAULT 0,
                kamas_earned INTEGER NOT NULL DEFAULT 0,
                xp_earned INTEGER NOT NULL DEFAULT 0,
                created_at TEXT NOT NULL
            );

            CREATE TABLE IF NOT EXISTS progress (
                profile_id INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
                milestone_id TEXT NOT NULL,
                task_id TEXT NOT NULL,
                done_at TEXT NOT NULL,
                PRIMARY KEY(profile_id, milestone_id, task_id)
            );

            CREATE TABLE IF NOT EXISTS boss_notes (
                profile_id INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
                boss_id TEXT NOT NULL,
                note TEXT NOT NULL,
                updated_at TEXT NOT NULL,
                PRIMARY KEY(profile_id, boss_id)
            );

            CREATE TABLE IF NOT EXISTS captures (
                filename TEXT PRIMARY KEY,
                tag TEXT NOT NULL DEFAULT 'general',
                pinned INTEGER NOT NULL DEFAULT 0,
                created_at TEXT NOT NULL
            );

            CREATE TABLE IF NOT EXISTS settings (
                key TEXT PRIMARY KEY,
                value_json TEXT NOT NULL
            );",
        )?;
        Ok(())
    }

    fn lock(&self) -> Result<std::sync::MutexGuard<'_, Connection>> {
        self.conn
            .lock()
            .map_err(|_| CoreError::Message("sqlite mutex poisoned".into()))
    }

    pub fn list_profiles(&self) -> Result<Vec<Profile>> {
        let conn = self.lock()?;
        let mut stmt = conn.prepare(
            "SELECT id, name, class, level, server, budget_kamas, playtime_min,
                    professions_json, is_active, created_at
             FROM profiles
             ORDER BY is_active DESC, id ASC",
        )?;
        let rows = stmt.query_map([], |row| {
            let prof_json: String = row.get(7)?;
            let professions: HashMap<String, i32> =
                serde_json::from_str(&prof_json).unwrap_or_default();
            let active_i: i64 = row.get(8)?;
            Ok(Profile {
                id: row.get(0)?,
                name: row.get(1)?,
                class: row.get(2)?,
                level: row.get(3)?,
                server: row.get(4)?,
                budget_kamas: row.get(5)?,
                playtime_min: row.get(6)?,
                professions,
                is_active: active_i != 0,
                created_at: row.get(9)?,
            })
        })?;
        let mut out = Vec::new();
        for r in rows {
            out.push(r?);
        }
        Ok(out)
    }

    pub fn active_profile(&self) -> Result<Option<Profile>> {
        let profiles = self.list_profiles()?;
        Ok(profiles
            .iter()
            .find(|p| p.is_active)
            .cloned()
            .or_else(|| profiles.into_iter().next()))
    }

    pub fn save_profile(&self, mut p: Profile) -> Result<Profile> {
        let conn = self.lock()?;
        let prof_json = serde_json::to_string(&p.professions)?;
        let now = Utc::now().to_rfc3339();
        if p.id <= 0 {
            let count: i64 =
                conn.query_row("SELECT COUNT(1) FROM profiles", [], |r| r.get(0))?;
            if count == 0 {
                p.is_active = true;
            }
            if p.is_active {
                conn.execute("UPDATE profiles SET is_active = 0", [])?;
            }
            conn.execute(
                "INSERT INTO profiles
                    (name, class, level, server, budget_kamas, playtime_min, professions_json, is_active, created_at)
                 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9)",
                params![
                    p.name,
                    p.class,
                    p.level,
                    p.server,
                    p.budget_kamas,
                    p.playtime_min,
                    prof_json,
                    if p.is_active { 1 } else { 0 },
                    now,
                ],
            )?;
            p.id = conn.last_insert_rowid();
            p.created_at = now;
        } else {
            if p.is_active {
                conn.execute("UPDATE profiles SET is_active = 0", [])?;
            }
            conn.execute(
                "UPDATE profiles
                 SET name = ?1, class = ?2, level = ?3, server = ?4,
                     budget_kamas = ?5, playtime_min = ?6, professions_json = ?7, is_active = ?8
                 WHERE id = ?9",
                params![
                    p.name,
                    p.class,
                    p.level,
                    p.server,
                    p.budget_kamas,
                    p.playtime_min,
                    prof_json,
                    if p.is_active { 1 } else { 0 },
                    p.id,
                ],
            )?;
        }
        Ok(p)
    }

    pub fn switch_profile(&self, id: i64) -> Result<Profile> {
        {
            let conn = self.lock()?;
            conn.execute("UPDATE profiles SET is_active = 0", [])?;
            let changed = conn.execute(
                "UPDATE profiles SET is_active = 1 WHERE id = ?1",
                params![id],
            )?;
            if changed == 0 {
                return Err(CoreError::Message(format!("profile {id} not found")));
            }
        }
        self.active_profile()?
            .ok_or_else(|| CoreError::Message("no active profile".into()))
    }

    pub fn delete_profile(&self, id: i64) -> Result<()> {
        let conn = self.lock()?;
        conn.execute("DELETE FROM profiles WHERE id = ?1", params![id])?;
        Ok(())
    }

    pub fn get_settings(&self) -> Result<AppSettings> {
        let conn = self.lock()?;
        let raw: Option<String> = conn
            .query_row(
                "SELECT value_json FROM settings WHERE key = 'app'",
                [],
                |r| r.get(0),
            )
            .optional()?;
        match raw {
            Some(json) => Ok(serde_json::from_str(&json)?),
            None => Ok(AppSettings::default()),
        }
    }

    pub fn save_settings(&self, cfg: &AppSettings) -> Result<()> {
        let conn = self.lock()?;
        let json = serde_json::to_string(cfg)?;
        conn.execute(
            "INSERT INTO settings (key, value_json) VALUES ('app', ?1)
             ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json",
            params![json],
        )?;
        Ok(())
    }

    pub fn list_pinned_captures(&self) -> Result<Vec<String>> {
        let conn = self.lock()?;
        let mut stmt = conn.prepare("SELECT filename FROM captures WHERE pinned != 0")?;
        let rows = stmt.query_map([], |r| r.get::<_, String>(0))?;
        let mut out = Vec::new();
        for r in rows {
            out.push(r?);
        }
        Ok(out)
    }

    pub fn set_capture_pinned(&self, filename: &str, tag: &str, pinned: bool) -> Result<()> {
        let conn = self.lock()?;
        let now = Utc::now().to_rfc3339();
        conn.execute(
            "INSERT INTO captures (filename, tag, pinned, created_at)
             VALUES (?1, ?2, ?3, ?4)
             ON CONFLICT(filename) DO UPDATE SET pinned = excluded.pinned",
            params![filename, tag, if pinned { 1 } else { 0 }, now],
        )?;
        Ok(())
    }

    pub fn delete_capture_meta(&self, filename: &str) -> Result<()> {
        let conn = self.lock()?;
        conn.execute(
            "DELETE FROM captures WHERE filename = ?1",
            params![filename],
        )?;
        Ok(())
    }

    pub fn set_price(
        &self,
        server: &str,
        item_id: i64,
        item_name: &str,
        unit: i64,
        x10: i64,
        x100: i64,
        source: &str,
    ) -> Result<PriceObservation> {
        let conn = self.lock()?;
        let now = Utc::now().to_rfc3339();
        conn.execute(
            "INSERT INTO prices (server, item_id, item_name, unit, x10, x100, source, observed_at)
             VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)",
            params![server, item_id, item_name, unit, x10, x100, source, now],
        )?;
        Ok(PriceObservation {
            id: conn.last_insert_rowid(),
            server: server.to_string(),
            item_id,
            item_name: item_name.to_string(),
            unit,
            x10,
            x100,
            source: source.to_string(),
            observed_at: now,
        })
    }

    pub fn latest_prices(&self, server: &str) -> Result<Vec<PriceObservation>> {
        let conn = self.lock()?;
        let mut stmt = conn.prepare(
            "SELECT p.id, p.server, p.item_id, p.item_name, p.unit, p.x10, p.x100, p.source, p.observed_at
             FROM prices p
             INNER JOIN (
                 SELECT LOWER(item_name) AS lname, MAX(id) AS max_id
                 FROM prices
                 WHERE LOWER(server) = LOWER(?1)
                 GROUP BY LOWER(item_name)
             ) latest ON p.id = latest.max_id
             ORDER BY p.item_name ASC",
        )?;
        let rows = stmt.query_map(params![server], |row| {
            Ok(PriceObservation {
                id: row.get(0)?,
                server: row.get(1)?,
                item_id: row.get(2)?,
                item_name: row.get(3)?,
                unit: row.get(4)?,
                x10: row.get(5)?,
                x100: row.get(6)?,
                source: row.get(7)?,
                observed_at: row.get(8)?,
            })
        })?;
        let mut out = Vec::new();
        for r in rows {
            out.push(r?);
        }
        Ok(out)
    }

    pub fn add_farm_session(
        &self,
        profile_id: i64,
        spot_id: &str,
        duration_sec: i64,
        fights_done: i32,
        kamas_earned: i64,
        xp_earned: i64,
    ) -> Result<FarmSession> {
        let conn = self.lock()?;
        let now = Utc::now().to_rfc3339();
        conn.execute(
            "INSERT INTO farm_sessions (profile_id, spot_id, duration_sec, fights_done, kamas_earned, xp_earned, created_at)
             VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7)",
            params![profile_id, spot_id, duration_sec, fights_done, kamas_earned, xp_earned, now],
        )?;
        Ok(FarmSession {
            id: conn.last_insert_rowid(),
            profile_id,
            spot_id: spot_id.to_string(),
            duration_sec,
            fights_done,
            kamas_earned,
            xp_earned,
            created_at: now,
        })
    }

    pub fn list_farm_sessions(&self, profile_id: i64) -> Result<Vec<FarmSession>> {
        let conn = self.lock()?;
        let mut stmt = conn.prepare(
            "SELECT id, profile_id, spot_id, duration_sec, fights_done, kamas_earned, xp_earned, created_at
             FROM farm_sessions
             WHERE profile_id = ?1
             ORDER BY id DESC",
        )?;
        let rows = stmt.query_map(params![profile_id], |row| {
            Ok(FarmSession {
                id: row.get(0)?,
                profile_id: row.get(1)?,
                spot_id: row.get(2)?,
                duration_sec: row.get(3)?,
                fights_done: row.get(4)?,
                kamas_earned: row.get(5)?,
                xp_earned: row.get(6)?,
                created_at: row.get(7)?,
            })
        })?;
        let mut out = Vec::new();
        for r in rows {
            out.push(r?);
        }
        Ok(out)
    }

    pub fn list_done_tasks(&self, profile_id: i64) -> Result<HashSet<(String, String)>> {
        let conn = self.lock()?;
        let mut stmt =
            conn.prepare("SELECT milestone_id, task_id FROM progress WHERE profile_id = ?1")?;
        let rows = stmt.query_map(params![profile_id], |r| {
            Ok((r.get::<_, String>(0)?, r.get::<_, String>(1)?))
        })?;
        let mut out = HashSet::new();
        for r in rows {
            out.insert(r?);
        }
        Ok(out)
    }

    pub fn set_task_done(
        &self,
        profile_id: i64,
        milestone_id: &str,
        task_id: &str,
        done: bool,
    ) -> Result<()> {
        let conn = self.lock()?;
        if done {
            let now = Utc::now().to_rfc3339();
            conn.execute(
                "INSERT INTO progress (profile_id, milestone_id, task_id, done_at)
                 VALUES (?1, ?2, ?3, ?4)
                 ON CONFLICT(profile_id, milestone_id, task_id) DO UPDATE SET done_at = excluded.done_at",
                params![profile_id, milestone_id, task_id, now],
            )?;
        } else {
            conn.execute(
                "DELETE FROM progress WHERE profile_id = ?1 AND milestone_id = ?2 AND task_id = ?3",
                params![profile_id, milestone_id, task_id],
            )?;
        }
        Ok(())
    }

    pub fn list_boss_notes(&self, profile_id: i64) -> Result<HashMap<String, String>> {
        let conn = self.lock()?;
        let mut stmt =
            conn.prepare("SELECT boss_id, note FROM boss_notes WHERE profile_id = ?1")?;
        let rows = stmt.query_map(params![profile_id], |r| {
            Ok((r.get::<_, String>(0)?, r.get::<_, String>(1)?))
        })?;
        let mut out = HashMap::new();
        for r in rows {
            let (k, v) = r?;
            out.insert(k, v);
        }
        Ok(out)
    }

    pub fn save_boss_note(&self, profile_id: i64, boss_id: &str, note: &str) -> Result<()> {
        let conn = self.lock()?;
        let now = Utc::now().to_rfc3339();
        conn.execute(
            "INSERT INTO boss_notes (profile_id, boss_id, note, updated_at)
             VALUES (?1, ?2, ?3, ?4)
             ON CONFLICT(profile_id, boss_id) DO UPDATE SET note = excluded.note, updated_at = excluded.updated_at",
            params![profile_id, boss_id, note, now],
        )?;
        Ok(())
    }

    pub fn list_builds(&self, profile_id: i64) -> Result<Vec<GoalBuild>> {
        let conn = self.lock()?;
        let mut stmt = conn.prepare(
            "SELECT id, profile_id, name, is_pinned, slots_json, owned_slots_json, mode_overrides_json, updated_at
             FROM builds
             WHERE profile_id = ?1
             ORDER BY is_pinned DESC, id DESC",
        )?;
        let rows = stmt.query_map(params![profile_id], |row| {
            let slots_s: String = row.get(4)?;
            let owned_s: String = row.get(5)?;
            let mode_s: String = row.get(6)?;
            Ok(GoalBuild {
                id: row.get(0)?,
                profile_id: row.get(1)?,
                name: row.get(2)?,
                is_pinned: row.get::<_, i64>(3)? != 0,
                slots: serde_json::from_str(&slots_s).unwrap_or_default(),
                owned_slots: serde_json::from_str(&owned_s).unwrap_or_default(),
                mode_overrides: serde_json::from_str(&mode_s).unwrap_or_default(),
                updated_at: row.get(7)?,
            })
        })?;
        let mut out = Vec::new();
        for r in rows {
            out.push(r?);
        }
        Ok(out)
    }

    pub fn save_build(&self, mut b: GoalBuild) -> Result<GoalBuild> {
        let conn = self.lock()?;
        let now = Utc::now().to_rfc3339();
        let slots_s = serde_json::to_string(&b.slots)?;
        let owned_s = serde_json::to_string(&b.owned_slots)?;
        let mode_s = serde_json::to_string(&b.mode_overrides)?;
        if b.is_pinned {
            conn.execute(
                "UPDATE builds SET is_pinned = 0 WHERE profile_id = ?1",
                params![b.profile_id],
            )?;
        }
        if b.id <= 0 {
            conn.execute(
                "INSERT INTO builds (profile_id, name, is_pinned, slots_json, owned_slots_json, mode_overrides_json, updated_at)
                 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7)",
                params![
                    b.profile_id,
                    b.name,
                    if b.is_pinned { 1 } else { 0 },
                    slots_s,
                    owned_s,
                    mode_s,
                    now
                ],
            )?;
            b.id = conn.last_insert_rowid();
        } else {
            conn.execute(
                "UPDATE builds
                 SET name = ?1, is_pinned = ?2, slots_json = ?3, owned_slots_json = ?4, mode_overrides_json = ?5, updated_at = ?6
                 WHERE id = ?7",
                params![
                    b.name,
                    if b.is_pinned { 1 } else { 0 },
                    slots_s,
                    owned_s,
                    mode_s,
                    now,
                    b.id
                ],
            )?;
        }
        b.updated_at = now;
        Ok(b)
    }

    pub fn delete_build(&self, id: i64) -> Result<()> {
        let conn = self.lock()?;
        conn.execute("DELETE FROM builds WHERE id = ?1", params![id])?;
        Ok(())
    }

    pub fn pin_build(&self, profile_id: i64, build_id: i64) -> Result<()> {
        let conn = self.lock()?;
        conn.execute(
            "UPDATE builds SET is_pinned = 0 WHERE profile_id = ?1",
            params![profile_id],
        )?;
        conn.execute(
            "UPDATE builds SET is_pinned = 1 WHERE id = ?1 AND profile_id = ?2",
            params![build_id, profile_id],
        )?;
        Ok(())
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct PriceObservation {
    pub id: i64,
    pub server: String,
    pub item_id: i64,
    pub item_name: String,
    pub unit: i64,
    pub x10: i64,
    pub x100: i64,
    pub source: String,
    pub observed_at: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct FarmSession {
    pub id: i64,
    pub profile_id: i64,
    pub spot_id: String,
    pub duration_sec: i64,
    pub fights_done: i32,
    pub kamas_earned: i64,
    pub xp_earned: i64,
    pub created_at: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct GoalBuild {
    pub id: i64,
    pub profile_id: i64,
    pub name: String,
    pub is_pinned: bool,
    pub slots: HashMap<String, String>,
    pub owned_slots: HashMap<String, bool>,
    pub mode_overrides: HashMap<String, String>,
    pub updated_at: String,
}
