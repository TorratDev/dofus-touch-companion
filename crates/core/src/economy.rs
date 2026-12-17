use std::collections::{HashMap, HashSet};

use chrono::{DateTime, Duration, Utc};
use serde::{Deserialize, Serialize};

use crate::data::GameData;
use crate::store::{FarmSession, GoalBuild, PriceObservation, Profile};
use crate::vision::HdvExtraction;

pub const HDV_LISTING_FEE_RATE: f64 = 0.02;
pub const STALE_HOURS: i64 = 72;

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct PriceEntry {
    pub item_id: i64,
    pub item_name: String,
    pub unit: i64,
    pub x10: i64,
    pub x100: i64,
    pub effective_unit: i64,
    pub source: String,
    pub observed_at: String,
    pub stale: bool,
}

pub fn effective_unit_price(unit: i64, x10: i64, x100: i64) -> i64 {
    let mut candidates = Vec::new();
    if unit > 0 {
        candidates.push(unit);
    }
    if x10 > 0 {
        candidates.push((x10 + 9) / 10);
    }
    if x100 > 0 {
        candidates.push((x100 + 99) / 100);
    }
    candidates.into_iter().min().unwrap_or(0)
}

pub fn is_stale(observed_at: &str) -> bool {
    let Ok(dt) = DateTime::parse_from_rfc3339(observed_at) else {
        return true;
    };
    Utc::now().signed_duration_since(dt.with_timezone(&Utc)) > Duration::hours(STALE_HOURS)
}

pub fn build_price_map(obs: &[PriceObservation]) -> HashMap<String, PriceEntry> {
    let mut out = HashMap::new();
    for p in obs {
        let eff = effective_unit_price(p.unit, p.x10, p.x100);
        out.insert(
            p.item_name.trim().to_lowercase(),
            PriceEntry {
                item_id: p.item_id,
                item_name: p.item_name.clone(),
                unit: p.unit,
                x10: p.x10,
                x100: p.x100,
                effective_unit: eff,
                source: p.source.clone(),
                observed_at: p.observed_at.clone(),
                stale: is_stale(&p.observed_at),
            },
        );
    }
    out
}

pub fn list_price_entries(obs: &[PriceObservation]) -> Vec<PriceEntry> {
    let mut entries: Vec<PriceEntry> = build_price_map(obs).into_values().collect();
    entries.sort_by(|a, b| a.item_name.to_lowercase().cmp(&b.item_name.to_lowercase()));
    entries
}

/// Optimal lot-mix cost for `qty` units using unit / x10 / x100 prices.
pub fn lot_mix_cost(qty: i32, p: &PriceEntry) -> i64 {
    if qty <= 0 {
        return 0;
    }
    let mut rem = qty as i64;
    let mut total = 0i64;
    if p.x100 > 0 && (p.unit <= 0 || p.x100 < p.unit * 100) {
        let lots100 = rem / 100;
        total += lots100 * p.x100;
        rem %= 100;
    }
    if p.x10 > 0 && (p.unit <= 0 || p.x10 < p.unit * 10) {
        let lots10 = rem / 10;
        total += lots10 * p.x10;
        rem %= 10;
    }
    if rem > 0 {
        if p.unit > 0 {
            total += rem * p.unit;
        } else if p.x10 > 0 {
            total += ((rem + 9) / 10) * p.x10;
        } else if p.x100 > 0 {
            total += ((rem + 99) / 100) * p.x100;
        } else {
            return 0;
        }
    }
    total
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct CraftAnalysis {
    pub result_id: i64,
    pub result_name: String,
    pub profession: String,
    pub level: i32,
    pub qty: i32,
    pub ingredient_cost: i64,
    pub sell_gross: i64,
    pub listing_fee: i64,
    pub net_profit: i64,
    pub margin_pct: f64,
    pub missing_prices: Vec<String>,
    pub stale: bool,
}

pub fn analyze_crafts(
    gd: &GameData,
    prices: &HashMap<String, PriceEntry>,
    profile: &Profile,
    qty: i32,
    only_professions: bool,
    within_budget: bool,
) -> Vec<CraftAnalysis> {
    let q = qty.max(1);
    let mut out = Vec::new();
    for r in &gd.recipes {
        if only_professions && !profile.professions.is_empty() {
            let prof_lv = profile
                .professions
                .iter()
                .find(|(k, _)| k.eq_ignore_ascii_case(&r.profession))
                .map(|(_, v)| *v)
                .unwrap_or(0);
            if prof_lv < r.level {
                continue;
            }
        }

        let mut ingredient_cost = 0i64;
        let mut missing = Vec::new();
        let mut any_stale = false;

        for ing in &r.ingredients {
            let key = ing.item_name.trim().to_lowercase();
            match prices.get(&key) {
                Some(pe) if pe.effective_unit > 0 => {
                    let cost = lot_mix_cost(ing.qty * q, pe);
                    if cost == 0 {
                        missing.push(ing.item_name.clone());
                    } else {
                        ingredient_cost += cost;
                        any_stale |= pe.stale;
                    }
                }
                _ => missing.push(ing.item_name.clone()),
            }
        }

        if within_budget && profile.budget_kamas > 0 && ingredient_cost > profile.budget_kamas {
            continue;
        }

        let res_key = r.result_name.trim().to_lowercase();
        let sell_gross = match prices.get(&res_key) {
            Some(pe) if pe.effective_unit > 0 => {
                any_stale |= pe.stale;
                pe.effective_unit * (q as i64)
            }
            _ => {
                missing.push(r.result_name.clone());
                0
            }
        };

        let listing_fee = ((sell_gross as f64) * HDV_LISTING_FEE_RATE).round() as i64;
        let net_profit = if missing.is_empty() {
            sell_gross - listing_fee - ingredient_cost
        } else {
            0
        };
        let margin_pct = if missing.is_empty() && ingredient_cost > 0 {
            (net_profit as f64 / ingredient_cost as f64) * 100.0
        } else {
            0.0
        };

        out.push(CraftAnalysis {
            result_id: r.result_id,
            result_name: r.result_name.clone(),
            profession: r.profession.clone(),
            level: r.level,
            qty: q,
            ingredient_cost,
            sell_gross,
            listing_fee,
            net_profit,
            margin_pct,
            missing_prices: missing,
            stale: any_stale,
        });
    }

    out.sort_by(|a, b| {
        a.missing_prices
            .is_empty()
            .cmp(&b.missing_prices.is_empty())
            .reverse()
            .then_with(|| b.net_profit.cmp(&a.net_profit))
    });
    out
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PriceCheckItem {
    pub item_name: String,
    pub status: String, // missing | stale
    pub reason: String,
}

pub fn price_check_checklist(
    gd: &GameData,
    prices: &HashMap<String, PriceEntry>,
    builds: &[GoalBuild],
) -> Vec<PriceCheckItem> {
    let mut seen = HashSet::new();
    let mut out = Vec::new();

    let mut check_name = |name: &str, reason: &str| {
        let trimmed = name.trim();
        if trimmed.is_empty() {
            return;
        }
        let key = trimmed.to_lowercase();
        if !seen.insert(key.clone()) {
            return;
        }
        match prices.get(&key) {
            None => out.push(PriceCheckItem {
                item_name: trimmed.to_string(),
                status: "missing".into(),
                reason: reason.to_string(),
            }),
            Some(pe) if pe.effective_unit <= 0 => out.push(PriceCheckItem {
                item_name: trimmed.to_string(),
                status: "missing".into(),
                reason: reason.to_string(),
            }),
            Some(pe) if pe.stale => out.push(PriceCheckItem {
                item_name: trimmed.to_string(),
                status: "stale".into(),
                reason: reason.to_string(),
            }),
            _ => {}
        }
    };

    for b in builds {
        for (slot, item) in &b.slots {
            if !b.owned_slots.get(slot).copied().unwrap_or(false) {
                check_name(item, &format!("Build: {}", b.name));
            }
        }
    }
    for r in &gd.recipes {
        check_name(&r.result_name, "Recipe output");
        for ing in &r.ingredients {
            check_name(&ing.item_name, "Recipe ingredient");
        }
    }

    out.sort_by(|a, b| a.status.cmp(&b.status).then_with(|| a.item_name.cmp(&b.item_name)));
    out
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct FarmSpotRank {
    pub zone_id: String,
    pub zone_name: String,
    pub min_level: i32,
    pub max_level: i32,
    pub kamas_per_hr: i64,
    pub xp_per_hr: i64,
    pub key_drops: Vec<String>,
    pub logged_sessions: usize,
    pub score: f64,
}

pub fn rank_farm_spots(
    gd: &GameData,
    prices: &HashMap<String, PriceEntry>,
    profile: &Profile,
    sessions: &[FarmSession],
) -> Vec<FarmSpotRank> {
    let mut by_spot: HashMap<String, Vec<&FarmSession>> = HashMap::new();
    for s in sessions {
        by_spot.entry(s.spot_id.clone()).or_default().push(s);
    }

    let mut out = Vec::new();
    for z in &gd.zones {
        let spot_sessions = by_spot.get(&z.id);
        let logged_count = spot_sessions.map(|v| v.len()).unwrap_or(0);
        let (kamas_hr, xp_hr) = if let Some(sess) = spot_sessions {
            let total_sec: i64 = sess.iter().map(|s| s.duration_sec).sum();
            if total_sec >= 60 {
                let total_k: i64 = sess.iter().map(|s| s.kamas_earned).sum();
                let total_x: i64 = sess.iter().map(|s| s.xp_earned).sum();
                let hrs = total_sec as f64 / 3600.0;
                ((total_k as f64 / hrs) as i64, (total_x as f64 / hrs) as i64)
            } else {
                (z.base_kamas_hr, z.base_xp_hr)
            }
        } else {
            (z.base_kamas_hr, z.base_xp_hr)
        };

        let drop_bonus: i64 = z
            .key_drops
            .iter()
            .filter_map(|d| prices.get(&d.to_lowercase()))
            .map(|pe| pe.effective_unit * 4)
            .sum();

        let lv = profile.level.max(1);
        let level_fit = if lv >= z.min_level && lv <= z.max_level {
            1.25
        } else {
            let dist = if lv < z.min_level {
                (z.min_level - lv) as f64
            } else {
                (lv - z.max_level) as f64
            };
            (1.0 - (dist / 80.0)).max(0.25)
        };

        let eff_kamas = kamas_hr + drop_bonus;
        let score = ((eff_kamas as f64) + (xp_hr as f64 * 0.05)) * level_fit;

        out.push(FarmSpotRank {
            zone_id: z.id.clone(),
            zone_name: z.name.clone(),
            min_level: z.min_level,
            max_level: z.max_level,
            kamas_per_hr: eff_kamas,
            xp_per_hr: xp_hr,
            key_drops: z.key_drops.clone(),
            logged_sessions: logged_count,
            score,
        });
    }

    out.sort_by(|a, b| b.score.total_cmp(&a.score));
    out
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct HdvStagedRow {
    pub raw_name: String,
    pub matched_name: String,
    pub matched_id: i64,
    pub unit: i64,
    pub x10: i64,
    pub x100: i64,
    pub match_kind: String, // exact | fuzzy | unmatched
}

pub fn stage_hdv_extraction(ext: &HdvExtraction, gd: &GameData) -> Vec<HdvStagedRow> {
    let mut out = Vec::new();
    for item in &ext.items {
        let q = item.name.trim().to_lowercase();
        let (matched_name, matched_id, match_kind) = if q.is_empty() {
            (String::new(), 0, "unmatched".to_string())
        } else if let Some(exact) = gd.items.iter().find(|it| it.name.to_lowercase() == q) {
            (exact.name.clone(), exact.id, "exact".to_string())
        } else if let Some(sub) = gd
            .items
            .iter()
            .find(|it| it.name.to_lowercase().contains(&q) || q.contains(&it.name.to_lowercase()))
        {
            (sub.name.clone(), sub.id, "fuzzy".to_string())
        } else {
            (item.name.clone(), 0, "unmatched".to_string())
        };

        let unit = if item.price_1 > 0 {
            item.price_1
        } else {
            item.unit_price
        };

        out.push(HdvStagedRow {
            raw_name: item.name.clone(),
            matched_name,
            matched_id,
            unit,
            x10: item.price_10,
            x100: item.price_100,
            match_kind,
        });
    }
    out
}
