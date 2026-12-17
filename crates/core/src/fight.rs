use std::collections::HashMap;

use serde::{Deserialize, Serialize};

use crate::data::{Catalogs, DungeonAchievement};
use crate::vision::FightExtraction;

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct MonsterCard {
    pub id: i64,
    pub name: String,
    pub level: i32,
    pub count: i32,
    pub is_boss: bool,
    pub zone: String,
    pub hp: i32,
    pub ap: i32,
    pub mp: i32,
    pub resistances: HashMap<String, i32>,
    pub notes: String,
    pub danger_badges: Vec<String>,
    pub de_invuln_trigger: String,
    pub dungeon_achievements: Vec<DungeonAchievement>,
    pub user_note: String,
    pub known: bool,
}

fn build_card_from_name(
    name: &str,
    detected_level: i32,
    count: i32,
    catalogs: &Catalogs,
    boss_notes: &HashMap<String, String>,
) -> MonsterCard {
    let q = name.trim().to_lowercase();
    let monster = catalogs
        .game_data
        .monsters
        .iter()
        .find(|m| m.name.to_lowercase() == q)
        .or_else(|| {
            catalogs
                .game_data
                .monsters
                .iter()
                .find(|m| m.name.to_lowercase().contains(&q) || q.contains(&m.name.to_lowercase()))
        });

    let tactic = catalogs
        .fight_tactics
        .entries
        .iter()
        .find(|t| t.monster_name.to_lowercase() == q)
        .or_else(|| {
            monster.and_then(|m| {
                catalogs
                    .fight_tactics
                    .entries
                    .iter()
                    .find(|t| t.monster_id == m.id)
            })
        });

    if let Some(m) = monster {
        let boss_key = m.id.to_string();
        let user_note = boss_notes
            .get(&boss_key)
            .or_else(|| boss_notes.get(&m.name))
            .cloned()
            .unwrap_or_default();

        return MonsterCard {
            id: m.id,
            name: m.name.clone(),
            level: if detected_level > 0 { detected_level } else { m.level },
            count: count.max(1),
            is_boss: m.is_boss,
            zone: m.zone.clone(),
            hp: m.hp,
            ap: m.ap,
            mp: m.mp,
            resistances: m.resistances.clone(),
            notes: m.notes.clone(),
            danger_badges: tactic.map(|t| t.danger_badges.clone()).unwrap_or_default(),
            de_invuln_trigger: tactic
                .map(|t| t.de_invuln_trigger.clone())
                .unwrap_or_default(),
            dungeon_achievements: tactic
                .map(|t| t.dungeon_achievements.clone())
                .unwrap_or_default(),
            user_note,
            known: true,
        };
    }

    MonsterCard {
        id: 0,
        name: name.trim().to_string(),
        level: detected_level,
        count: count.max(1),
        user_note: boss_notes.get(name.trim()).cloned().unwrap_or_default(),
        known: false,
        ..Default::default()
    }
}

pub fn search_monsters(
    query: &str,
    catalogs: &Catalogs,
    boss_notes: &HashMap<String, String>,
    limit: usize,
) -> Vec<MonsterCard> {
    let q = query.trim().to_lowercase();
    let mut out = Vec::new();
    for m in &catalogs.game_data.monsters {
        if !q.is_empty()
            && !m.name.to_lowercase().contains(&q)
            && !m.zone.to_lowercase().contains(&q)
        {
            continue;
        }
        out.push(build_card_from_name(&m.name, m.level, 1, catalogs, boss_notes));
        if out.len() >= limit {
            break;
        }
    }
    out
}

pub fn cards_from_extraction(
    ext: &FightExtraction,
    catalogs: &Catalogs,
    boss_notes: &HashMap<String, String>,
) -> Vec<MonsterCard> {
    ext.monsters
        .iter()
        .map(|m| build_card_from_name(&m.name, m.level, m.count, catalogs, boss_notes))
        .collect()
}
