use std::collections::HashSet;

use serde::{Deserialize, Serialize};

use crate::Result;
use crate::data::Catalogs;
use crate::economy::{CraftAnalysis, FarmSpotRank};
use crate::store::Profile;
use crate::vision::VisionClient;

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct TaskView {
    pub id: String,
    pub title: String,
    pub kind: String,
    pub done: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct MilestoneView {
    pub id: String,
    pub track: String,
    pub title: String,
    pub description: String,
    pub min_level: i32,
    pub max_level: i32,
    pub est_minutes: i32,
    pub rewards: Vec<String>,
    pub tasks: Vec<TaskView>,
    pub completed_count: usize,
    pub total_count: usize,
    pub active_for_level: bool,
}

pub fn build_milestones(
    catalogs: &Catalogs,
    profile: &Profile,
    done_tasks: &HashSet<(String, String)>,
) -> Vec<MilestoneView> {
    let mut out = Vec::new();
    let lv = profile.level.max(1);

    for m in &catalogs.milestones.milestones {
        let mut tasks = Vec::new();
        if let Some(gm) = catalogs.game_data.milestones.iter().find(|g| g.id == m.id) {
            for t in &gm.tasks {
                tasks.push(TaskView {
                    id: t.id.clone(),
                    title: t.title.clone(),
                    kind: t.kind.clone(),
                    done: done_tasks.contains(&(m.id.clone(), t.id.clone())),
                });
            }
        }
        if tasks.is_empty() {
            let tid = "complete".to_string();
            tasks.push(TaskView {
                id: tid.clone(),
                title: format!("Complete {}", m.title),
                kind: m.track.clone(),
                done: done_tasks.contains(&(m.id.clone(), tid)),
            });
        }
        let completed_count = tasks.iter().filter(|t| t.done).count();
        let total_count = tasks.len();
        out.push(MilestoneView {
            id: m.id.clone(),
            track: m.track.clone(),
            title: m.title.clone(),
            description: m.description.clone(),
            min_level: m.min_level,
            max_level: m.max_level,
            est_minutes: m.est_minutes,
            rewards: m.rewards.clone(),
            tasks,
            completed_count,
            total_count,
            active_for_level: lv >= m.min_level && lv <= m.max_level,
        });
    }

    for gm in &catalogs.game_data.milestones {
        if out.iter().any(|existing| existing.id == gm.id) {
            continue;
        }
        let tasks: Vec<TaskView> = gm
            .tasks
            .iter()
            .map(|t| TaskView {
                id: t.id.clone(),
                title: t.title.clone(),
                kind: t.kind.clone(),
                done: done_tasks.contains(&(gm.id.clone(), t.id.clone())),
            })
            .collect();
        let completed_count = tasks.iter().filter(|t| t.done).count();
        let total_count = tasks.len();
        out.push(MilestoneView {
            id: gm.id.clone(),
            track: "progression".into(),
            title: gm.title.clone(),
            description: gm.gear_hints.join(", "),
            min_level: gm.min_level,
            max_level: gm.max_level,
            est_minutes: 30,
            rewards: Vec::new(),
            tasks,
            completed_count,
            total_count,
            active_for_level: lv >= gm.min_level && lv <= gm.max_level,
        });
    }

    out.sort_by(|a, b| {
        b.active_for_level
            .cmp(&a.active_for_level)
            .then_with(|| a.min_level.cmp(&b.min_level))
    });
    out
}

pub fn build_coach_prompt(
    profile: &Profile,
    milestones: &[MilestoneView],
    top_crafts: &[CraftAnalysis],
    top_farms: &[FarmSpotRank],
) -> String {
    let active_ms: Vec<String> = milestones
        .iter()
        .filter(|m| m.active_for_level || m.completed_count < m.total_count)
        .take(3)
        .map(|m| {
            format!(
                "- {} (Lv {}-{}, {}/{} tasks)",
                m.title, m.min_level, m.max_level, m.completed_count, m.total_count
            )
        })
        .collect();

    let crafts: Vec<String> = top_crafts
        .iter()
        .filter(|c| c.missing_prices.is_empty() && c.net_profit > 0)
        .take(3)
        .map(|c| format!("- {} (+{} kamas, {:.0}% margin)", c.result_name, c.net_profit, c.margin_pct))
        .collect();

    let farms: Vec<String> = top_farms
        .iter()
        .take(3)
        .map(|f| format!("- {} ({} k/h, {} xp/h)", f.zone_name, f.kamas_per_hr, f.xp_per_hr))
        .collect();

    format!(
        "Player: {} ({} Lv {}, server {}, budget {} kamas, {} min/day)\n\
         Next milestones:\n{}\n\
         Top profitable crafts:\n{}\n\
         Top farm spots:\n{}\n\n\
         Give a concise, actionable 3-step plan for today's session (XP, kamas, and next milestone).",
        profile.name,
        profile.class,
        profile.level,
        profile.server,
        profile.budget_kamas,
        profile.playtime_min,
        if active_ms.is_empty() { "None".into() } else { active_ms.join("\n") },
        if crafts.is_empty() { "No priced crafts yet".into() } else { crafts.join("\n") },
        if farms.is_empty() { "None".into() } else { farms.join("\n") },
    )
}

pub async fn ask_coach(client: &VisionClient, prompt: &str) -> Result<String> {
    let sys = "You are a concise Dofus Touch progression coach. Give practical, direct advice in plain text.";
    client.chat_text(sys, prompt, 0.3, None).await
}
