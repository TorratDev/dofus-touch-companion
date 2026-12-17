use std::collections::HashMap;

use serde::{Deserialize, Serialize};

use crate::data::{BuildTemplate, GameData, Item};
use crate::economy::{PriceEntry, lot_mix_cost};
use crate::store::{GoalBuild, Profile};
use crate::vision::EquipmentExtraction;

pub const SLOTS: [&str; 16] = [
    "hat", "cape", "amulet", "ring1", "ring2", "belt", "boots", "weapon", "shield", "pet",
    "dofus1", "dofus2", "dofus3", "dofus4", "dofus5", "dofus6",
];

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct ShoppingLine {
    pub slot: String,
    pub item_name: String,
    pub owned: bool,
    pub buy_cost: i64,
    pub craft_cost: i64,
    pub best_mode: String, // owned | buy | craft | unpriced
    pub best_cost: i64,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct ShoppingList {
    pub lines: Vec<ShoppingLine>,
    pub total_remaining_kamas: i64,
    pub unpriced_count: usize,
}

pub fn price_my_build(
    build: &GoalBuild,
    gd: &GameData,
    prices: &HashMap<String, PriceEntry>,
) -> ShoppingList {
    let mut lines = Vec::new();
    let mut total_remaining = 0i64;
    let mut unpriced_count = 0usize;

    for slot in SLOTS {
        let Some(item_name) = build.slots.get(slot).map(|s| s.trim()).filter(|s| !s.is_empty()) else {
            continue;
        };
        let owned = build.owned_slots.get(slot).copied().unwrap_or(false);
        if owned {
            lines.push(ShoppingLine {
                slot: slot.into(),
                item_name: item_name.into(),
                owned: true,
                best_mode: "owned".into(),
                ..Default::default()
            });
            continue;
        }

        let buy_cost = prices
            .get(&item_name.to_lowercase())
            .map(|p| p.effective_unit)
            .unwrap_or(0);

        let craft_cost = gd
            .find_recipe(item_name)
            .and_then(|r| {
                let mut sum = 0i64;
                for ing in &r.ingredients {
                    let pe = prices.get(&ing.item_name.to_lowercase())?;
                    let c = lot_mix_cost(ing.qty, pe);
                    if c <= 0 {
                        return None;
                    }
                    sum += c;
                }
                Some(sum)
            })
            .unwrap_or(0);

        let override_mode = build.mode_overrides.get(slot).map(String::as_str);
        let (best_mode, best_cost) = match override_mode {
            Some("buy") if buy_cost > 0 => ("buy".into(), buy_cost),
            Some("craft") if craft_cost > 0 => ("craft".into(), craft_cost),
            _ => match (buy_cost > 0, craft_cost > 0) {
                (true, true) => {
                    if craft_cost < buy_cost {
                        ("craft".into(), craft_cost)
                    } else {
                        ("buy".into(), buy_cost)
                    }
                }
                (true, false) => ("buy".into(), buy_cost),
                (false, true) => ("craft".into(), craft_cost),
                (false, false) => ("unpriced".into(), 0),
            },
        };

        if best_mode == "unpriced" {
            unpriced_count += 1;
        } else {
            total_remaining += best_cost;
        }

        lines.push(ShoppingLine {
            slot: slot.into(),
            item_name: item_name.into(),
            owned: false,
            buy_cost,
            craft_cost,
            best_mode,
            best_cost,
        });
    }

    ShoppingList {
        lines,
        total_remaining_kamas: total_remaining,
        unpriced_count,
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct UpgradeCandidate {
    pub slot: String,
    pub item_name: String,
    pub level: i32,
    pub set_name: String,
    pub price: i64,
    pub score: i32,
    pub key_stats: String,
}

fn slot_matches(item_slot: &str, target_slot: &str) -> bool {
    let s = item_slot.trim().to_lowercase();
    match target_slot {
        "ring1" | "ring2" => s == "ring" || s == "ring1" || s == "ring2",
        "dofus1" | "dofus2" | "dofus3" | "dofus4" | "dofus5" | "dofus6" => {
            s == "dofus" || s == "trophy" || s.starts_with("dofus")
        }
        other => s == other,
    }
}

fn score_item(it: &Item) -> i32 {
    let mut s = it.level;
    for (k, v) in &it.stats {
        let kl = k.to_lowercase();
        if kl == "ap" || kl == "pa" {
            s += v * 120;
        } else if kl == "mp" || kl == "pm" {
            s += v * 90;
        } else if kl == "range" {
            s += v * 40;
        } else if kl == "vitality" || kl == "wisdom" || kl == "power" {
            s += *v;
        } else if kl == "strength" || kl == "intelligence" || kl == "chance" || kl == "agility" {
            s += v * 2;
        }
    }
    s
}

fn count_equipped_set_bonuses(build: &GoalBuild, gd: &GameData) -> i32 {
    let mut by_set: HashMap<String, i32> = HashMap::new();
    for name in build.slots.values() {
        if let Some(it) = gd.find_item(name) {
            if !it.set_name.is_empty() {
                *by_set.entry(it.set_name.to_lowercase()).or_insert(0) += 1;
            }
        }
    }
    by_set.values().filter(|&&count| count >= 2).count() as i32
}

pub fn find_upgrades(
    build: &GoalBuild,
    profile: &Profile,
    gd: &GameData,
    prices: &HashMap<String, PriceEntry>,
    limit_per_slot: usize,
) -> Vec<UpgradeCandidate> {
    let set_bonus_count = count_equipped_set_bonuses(build, gd);
    let mut out = Vec::new();

    for slot in SLOTS {
        let current_name = build.slots.get(slot).map(String::as_str).unwrap_or("");
        let mut candidates: Vec<UpgradeCandidate> = gd
            .items
            .iter()
            .filter(|it| it.item_type == "equipment" || it.item_type == "dofus")
            .filter(|it| slot_matches(&it.slot, slot))
            .filter(|it| it.level <= profile.level.max(1))
            .filter(|it| !it.name.eq_ignore_ascii_case(current_name))
            .filter(|it| {
                if let Some(ref cond) = it.conditions {
                    if cond.max_set_bonus > 0 && set_bonus_count > cond.max_set_bonus {
                        return false;
                    }
                }
                true
            })
            .filter_map(|it| {
                let price = prices
                    .get(&it.name.to_lowercase())
                    .map(|p| p.effective_unit)
                    .unwrap_or(0);
                if profile.budget_kamas > 0 && price > profile.budget_kamas {
                    return None;
                }
                let mut stats_parts: Vec<String> = it
                    .stats
                    .iter()
                    .take(4)
                    .map(|(k, v)| format!("{v} {k}"))
                    .collect();
                stats_parts.sort();
                Some(UpgradeCandidate {
                    slot: slot.into(),
                    item_name: it.name.clone(),
                    level: it.level,
                    set_name: it.set_name.clone(),
                    price,
                    score: score_item(it),
                    key_stats: stats_parts.join(", "),
                })
            })
            .collect();

        candidates.sort_by(|a, b| b.score.cmp(&a.score).then_with(|| a.price.cmp(&b.price)));
        candidates.truncate(limit_per_slot);
        out.extend(candidates);
    }

    out
}

pub fn build_from_template(profile_id: i64, tpl: &BuildTemplate) -> GoalBuild {
    GoalBuild {
        id: 0,
        profile_id,
        name: tpl.name.clone(),
        is_pinned: false,
        slots: tpl.slots.clone(),
        owned_slots: HashMap::new(),
        mode_overrides: HashMap::new(),
        updated_at: String::new(),
    }
}

pub fn slots_from_equipment_extraction(
    ext: &EquipmentExtraction,
    gd: &GameData,
) -> HashMap<String, String> {
    let mut slots = HashMap::new();
    for entry in &ext.slots {
        let s = entry.slot.trim().to_lowercase();
        if !SLOTS.contains(&s.as_str()) || entry.name.trim().is_empty() {
            continue;
        }
        let resolved = gd
            .find_item(&entry.name)
            .map(|it| it.name.clone())
            .unwrap_or_else(|| entry.name.trim().to_string());
        slots.insert(s, resolved);
    }
    slots
}
