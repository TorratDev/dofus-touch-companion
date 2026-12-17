use std::collections::HashMap;
use std::fs;
use std::path::Path;

use serde::{Deserialize, Serialize};

use crate::{CoreError, Result};

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct GameData {
    pub game: String,
    pub game_version: String,
    pub source: String,
    pub imported_at: String,
    pub locale: String,
    pub schema_version: i32,
    pub items: Vec<Item>,
    pub recipes: Vec<Recipe>,
    pub sets: Vec<ItemSet>,
    pub professions: Vec<Profession>,
    pub monsters: Vec<Monster>,
    pub zones: Vec<Zone>,
    pub milestones: Vec<Milestone>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct ItemSet {
    pub id: i64,
    pub name: String,
    pub level: i32,
    pub item_ids: Vec<i64>,
    pub bonuses: HashMap<String, HashMap<String, i32>>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Profession {
    pub id: i64,
    pub name: String,
    pub category: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct ItemConditions {
    pub max_set_bonus: i32,
    pub min_stats: HashMap<String, i32>,
    pub max_stats: HashMap<String, i32>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Item {
    pub id: i64,
    pub name: String,
    #[serde(rename = "type")]
    pub item_type: String,
    pub level: i32,
    pub slot: String,
    pub set_name: String,
    pub stats: HashMap<String, i32>,
    pub conditions: Option<ItemConditions>,
    pub image_url: String,
    pub description: String,
    pub class_restrictions: Vec<String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct RecipeIngredient {
    pub item_id: i64,
    pub item_name: String,
    pub qty: i32,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Recipe {
    pub result_id: i64,
    pub result_name: String,
    pub profession: String,
    pub level: i32,
    pub ingredients: Vec<RecipeIngredient>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct MonsterDrop {
    pub item_id: i64,
    pub item_name: String,
    pub base_rate: f64,
    pub pp_threshold: i32,
    pub max_per_fight: i32,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Monster {
    pub id: i64,
    pub name: String,
    pub level: i32,
    pub is_boss: bool,
    pub zone: String,
    pub zone_id: String,
    pub sub_areas: Vec<String>,
    pub hp: i32,
    pub ap: i32,
    pub mp: i32,
    pub resistances: HashMap<String, i32>,
    pub drops: Vec<MonsterDrop>,
    pub notes: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Zone {
    pub id: String,
    pub name: String,
    pub sub_areas: Vec<String>,
    pub min_level: i32,
    pub max_level: i32,
    pub base_kamas_hr: i64,
    pub base_xp_hr: i64,
    pub avg_group_size: f64,
    pub default_fights_per_hr: f64,
    pub key_drops: Vec<String>,
    pub recommended: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct MilestoneTask {
    pub id: String,
    pub title: String,
    pub kind: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Milestone {
    pub id: String,
    pub title: String,
    pub min_level: i32,
    pub max_level: i32,
    pub gear_hints: Vec<String>,
    pub tasks: Vec<MilestoneTask>,
}

impl GameData {
    pub fn load(path: &Path) -> Result<Self> {
        let raw = fs::read_to_string(path)?;
        let gd: GameData = serde_json::from_str(&raw)?;
        if gd.game != "dofus-touch" {
            return Err(CoreError::Message(format!(
                "unexpected game {:?} (expected \"dofus-touch\")",
                gd.game
            )));
        }
        Ok(gd)
    }

    pub fn find_item(&self, query: &str) -> Option<&Item> {
        let q = query.trim().to_lowercase();
        if q.is_empty() {
            return None;
        }
        self.items
            .iter()
            .find(|it| it.name.to_lowercase() == q || it.id.to_string() == q)
    }

    pub fn find_recipe(&self, query: &str) -> Option<&Recipe> {
        let q = query.trim().to_lowercase();
        if q.is_empty() {
            return None;
        }
        self.recipes
            .iter()
            .find(|r| r.result_name.to_lowercase() == q || r.result_id.to_string() == q)
    }

    pub fn find_zone(&self, query: &str) -> Option<&Zone> {
        let q = query.trim().to_lowercase();
        if q.is_empty() {
            return None;
        }
        self.zones
            .iter()
            .find(|z| z.id.to_lowercase() == q || z.name.to_lowercase() == q)
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct MilestonesCatalog {
    pub game: String,
    pub schema_version: i32,
    pub version: String,
    pub milestones: Vec<CatalogMilestone>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct CatalogMilestone {
    pub id: String,
    pub track: String,
    pub title: String,
    pub description: String,
    pub min_level: i32,
    pub max_level: i32,
    pub est_minutes: i32,
    pub xp_weight: f64,
    pub kamas_weight: f64,
    pub priority: i32,
    pub tags: Vec<String>,
    pub rewards: Vec<String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct BuildTemplatesCatalog {
    pub game: String,
    pub schema_version: i32,
    pub templates: Vec<BuildTemplate>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct BuildTemplate {
    pub id: String,
    pub name: String,
    pub level: i32,
    pub role: String,
    pub elements: Vec<String>,
    pub target_ap_mp: String,
    pub notes: String,
    pub slots: HashMap<String, String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct ClassGuidesCatalog {
    pub game: String,
    pub schema_version: i32,
    pub element_tracks: HashMap<String, Vec<serde_json::Value>>,
    pub classes: Vec<serde_json::Value>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct FightTacticsCatalog {
    pub game: String,
    pub schema_version: i32,
    pub entries: Vec<FightTacticEntry>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct FightTacticEntry {
    pub monster_id: i64,
    pub monster_name: String,
    pub danger_badges: Vec<String>,
    pub de_invuln_trigger: String,
    pub dungeon_achievements: Vec<DungeonAchievement>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct DungeonAchievement {
    pub name: String,
    pub tip: String,
}

#[derive(Debug, Clone)]
pub struct Catalogs {
    pub game_data: GameData,
    pub milestones: MilestonesCatalog,
    pub build_templates: BuildTemplatesCatalog,
    pub class_guides: ClassGuidesCatalog,
    pub fight_tactics: FightTacticsCatalog,
}

impl Catalogs {
    pub fn load_from_dir(dir: &Path) -> Result<Self> {
        let game_data = GameData::load(&dir.join("touch.json"))?;
        let milestones: MilestonesCatalog =
            serde_json::from_str(&fs::read_to_string(dir.join("milestones.json"))?)?;
        let build_templates: BuildTemplatesCatalog =
            serde_json::from_str(&fs::read_to_string(dir.join("build_templates.json"))?)?;
        let class_guides: ClassGuidesCatalog =
            serde_json::from_str(&fs::read_to_string(dir.join("class_guides.json"))?)?;
        let fight_tactics: FightTacticsCatalog =
            serde_json::from_str(&fs::read_to_string(dir.join("fight_tactics.json"))?)?;

        Ok(Self {
            game_data,
            milestones,
            build_templates,
            class_guides,
            fight_tactics,
        })
    }
}
