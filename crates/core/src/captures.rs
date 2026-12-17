use std::collections::HashSet;
use std::fs;
use std::path::{Path, PathBuf};
use std::time::SystemTime;

use chrono::{DateTime, Local};
use serde::{Deserialize, Serialize};

use crate::store::Store;
use crate::{CoreError, Result};

pub const DEFAULT_MAX_UNPINNED: usize = 30;
pub const THUMB_MAX_WIDTH: u32 = 240;
pub const THUMBS_SUBDIR: &str = ".thumbs";

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct CaptureItem {
    pub filename: String,
    pub path: PathBuf,
    pub thumb_path: PathBuf,
    pub tag: String, // fight | market | general
    pub timestamp: String,
    pub size_bytes: u64,
    pub pinned: bool,
}

pub fn parse_tag(filename: &str) -> &'static str {
    let lower = filename.to_lowercase();
    if lower.ends_with("_fight.png") {
        "fight"
    } else if lower.ends_with("_market.png") {
        "market"
    } else {
        "general"
    }
}

fn validate_filename(filename: &str) -> Result<String> {
    let trimmed = filename.trim();
    let base = Path::new(trimmed)
        .file_name()
        .and_then(|s| s.to_str())
        .unwrap_or("");
    if base.is_empty() || base != trimmed || !base.to_lowercase().ends_with(".png") {
        return Err(CoreError::Message(format!(
            "invalid capture filename {filename:?}"
        )));
    }
    Ok(base.to_string())
}

#[derive(Clone)]
pub struct CapturesManager {
    pub shots_dir: PathBuf,
    store: Store,
}

impl CapturesManager {
    pub fn new(shots_dir: PathBuf, store: Store) -> Self {
        Self { shots_dir, store }
    }

    pub fn list(&self) -> Result<Vec<CaptureItem>> {
        if !self.shots_dir.is_dir() {
            return Ok(Vec::new());
        }
        let pinned: HashSet<String> = self
            .store
            .list_pinned_captures()
            .unwrap_or_default()
            .into_iter()
            .collect();

        struct Entry {
            name: String,
            path: PathBuf,
            mod_time: SystemTime,
            size: u64,
        }

        let mut files = Vec::new();
        for ent in fs::read_dir(&self.shots_dir)?.flatten() {
            let path = ent.path();
            if !path.is_file() {
                continue;
            }
            let name = ent.file_name().to_string_lossy().to_string();
            if !name.to_lowercase().ends_with(".png") {
                continue;
            }
            let meta = ent.metadata()?;
            let mod_time = meta.modified().unwrap_or(SystemTime::UNIX_EPOCH);
            files.push(Entry {
                name,
                path,
                mod_time,
                size: meta.len(),
            });
        }

        files.sort_by(|a, b| b.mod_time.cmp(&a.mod_time).then_with(|| b.name.cmp(&a.name)));

        let mut out = Vec::with_capacity(files.len());
        for f in files {
            let thumb_path = self.ensure_thumb(&f.name, &f.path).unwrap_or_else(|_| f.path.clone());
            let dt: DateTime<Local> = f.mod_time.into();
            out.push(CaptureItem {
                tag: parse_tag(&f.name).to_string(),
                pinned: pinned.contains(&f.name),
                filename: f.name,
                path: f.path,
                thumb_path,
                timestamp: dt.format("%Y-%m-%d %H:%M:%S").to_string(),
                size_bytes: f.size,
            });
        }
        Ok(out)
    }

    pub fn set_pinned(&self, filename: &str, pinned: bool) -> Result<()> {
        let clean = validate_filename(filename)?;
        self.store
            .set_capture_pinned(&clean, parse_tag(&clean), pinned)
    }

    pub fn delete(&self, filename: &str) -> Result<()> {
        let clean = validate_filename(filename)?;
        let full = self.shots_dir.join(&clean);
        if full.exists() {
            fs::remove_file(full)?;
        }
        let thumb = self.thumb_path(&clean);
        if thumb.exists() {
            let _ = fs::remove_file(thumb);
        }
        let _ = self.store.delete_capture_meta(&clean);
        Ok(())
    }

    pub fn prune(&self, max_unpinned: usize) -> Result<usize> {
        let items = self.list()?;
        let mut unpinned_count = 0usize;
        let mut removed = 0usize;
        for item in items {
            if item.pinned {
                continue;
            }
            unpinned_count += 1;
            if unpinned_count > max_unpinned && self.delete(&item.filename).is_ok() {
                removed += 1;
            }
        }
        Ok(removed)
    }

    fn thumb_path(&self, filename: &str) -> PathBuf {
        let stem = filename.strip_suffix(".png").unwrap_or(filename);
        self.shots_dir
            .join(THUMBS_SUBDIR)
            .join(format!("{stem}.jpg"))
    }

    fn ensure_thumb(&self, filename: &str, src: &Path) -> Result<PathBuf> {
        let dst = self.thumb_path(filename);
        if dst.is_file() {
            return Ok(dst);
        }
        if let Some(parent) = dst.parent() {
            fs::create_dir_all(parent)?;
        }
        let img = image::open(src)?;
        let thumb = if img.width() > THUMB_MAX_WIDTH {
            let h = ((img.height() as f64) * (THUMB_MAX_WIDTH as f64 / img.width() as f64))
                .round()
                .max(1.0) as u32;
            img.thumbnail(THUMB_MAX_WIDTH, h)
        } else {
            img
        };
        thumb.to_rgb8().save(&dst)?;
        Ok(dst)
    }
}
