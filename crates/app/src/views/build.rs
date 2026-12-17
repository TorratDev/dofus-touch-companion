use core::build::{SLOTS, build_from_template};
use core::store::GoalBuild;
use gpui::{
    AnyElement, Context, InteractiveElement as _, IntoElement, ParentElement as _,
    StatefulInteractiveElement as _, Styled as _, div, prelude::FluentBuilder as _, px, rgb,
};
use gpui_component::button::{Button, ButtonVariants as _};
use gpui_component::input::Input;
use gpui_component::{Sizable as _, h_flex, v_flex};

use crate::state::{BuildSubTab, CompanionApp};
use crate::theme::{
    ACCENT, BG_ELEVATED, BG_SURFACE, BORDER_SUBTLE, SEMANTIC_AMBER, SEMANTIC_GREEN, TEXT_MUTED,
    TEXT_PRIMARY, divider_h, format_kamas, section_label,
};

pub fn render_build(app: &CompanionApp, cx: &mut Context<CompanionApp>) -> AnyElement {
    let active_b = app.active_build().cloned();

    v_flex()
        .gap(px(12.))
        .child(
            // Build selector + Create / Scan gear
            v_flex()
                .gap(px(8.))
                .child(
                    h_flex()
                        .gap(px(6.))
                        .child(div().flex_1().child(Input::new(&app.build_name_input).small()))
                        .child(
                            Button::new("build-create")
                                .ghost()
                                .small()
                                .label("New")
                                .on_click(cx.listener(|this, _, window, cx| {
                                    let name = this.build_name_input.read(cx).value().trim().to_string();
                                    let final_name = if name.is_empty() {
                                        format!("Build {}", this.builds.len() + 1)
                                    } else {
                                        name
                                    };
                                    if let Ok(saved) = this.store.save_build(GoalBuild {
                                        profile_id: this.active_profile.id,
                                        name: final_name,
                                        ..Default::default()
                                    }) {
                                        this.active_build_id = saved.id;
                                    }
                                    this.build_name_input.update(cx, |s, cx| s.set_value("", window, cx));
                                    this.reload_domain_state();
                                    cx.notify();
                                })),
                        )
                        .child(
                            Button::new("build-scan-gear")
                                .primary()
                                .small()
                                .label(if app.build_busy {
                                    "Scanning..."
                                } else {
                                    "Scan gear"
                                })
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.scan_equipment_into_active_build(cx);
                                })),
                        ),
                )
                .when(!app.builds.is_empty(), |el| {
                    el.child(
                        h_flex()
                            .gap(px(4.))
                            .flex_wrap()
                            .children(app.builds.iter().map(|b| {
                                let bid = b.id;
                                let selected = app.active_build_id == bid;
                                div()
                                    .id(("bsel", bid as usize))
                                    .px(px(8.))
                                    .py(px(3.))
                                    .rounded(px(4.))
                                    .cursor_pointer()
                                    .text_size(px(11.))
                                    .bg(rgb(if selected { BG_ELEVATED } else { BG_SURFACE }))
                                    .text_color(rgb(if selected { ACCENT } else { TEXT_MUTED }))
                                    .border_1()
                                    .border_color(rgb(BORDER_SUBTLE))
                                    .on_click(cx.listener(move |this, _, _, cx| {
                                        this.active_build_id = bid;
                                        this.reload_domain_state();
                                        cx.notify();
                                    }))
                                    .child(if b.is_pinned {
                                        format!("★ {}", b.name)
                                    } else {
                                        b.name.clone()
                                    })
                            })),
                    )
                }),
        )
        .child(
            // Segmented sub-tabs
            h_flex()
                .gap(px(4.))
                .children([
                    (BuildSubTab::Equipment, "Equipment"),
                    (BuildSubTab::Shopping, "Shopping"),
                    (BuildSubTab::Upgrades, "Upgrades"),
                    (BuildSubTab::Templates, "Templates"),
                ]
                .into_iter()
                .map(|(tab, label)| {
                    let active = app.build_tab == tab;
                    div()
                        .id(label)
                        .px(px(8.))
                        .py(px(4.))
                        .rounded(px(4.))
                        .cursor_pointer()
                        .text_size(px(12.))
                        .bg(rgb(if active { BG_ELEVATED } else { BG_SURFACE }))
                        .text_color(rgb(if active { ACCENT } else { TEXT_MUTED }))
                        .border_1()
                        .border_color(rgb(BORDER_SUBTLE))
                        .on_click(cx.listener(move |this, _, _, cx| {
                            this.build_tab = tab;
                            cx.notify();
                        }))
                        .child(label)
                })),
        )
        .child(divider_h())
        .child(match app.build_tab {
            BuildSubTab::Equipment => {
                if let Some(b) = active_b {
                    v_flex()
                        .gap(px(6.))
                        .child(
                            h_flex()
                                .justify_between()
                                .items_center()
                                .child(section_label(format!("16 slots · {}", b.name)))
                                .child(
                                    h_flex()
                                        .gap(px(6.))
                                        .child(
                                            Button::new("build-pin")
                                                .ghost()
                                                .xsmall()
                                                .label(if b.is_pinned { "Pinned" } else { "Pin" })
                                                .on_click(cx.listener({
                                                    let bid = b.id;
                                                    move |this, _, _, cx| {
                                                        let _ = this.store.pin_build(
                                                            this.active_profile.id,
                                                            bid,
                                                        );
                                                        this.reload_domain_state();
                                                        cx.notify();
                                                    }
                                                })),
                                        )
                                        .child(
                                            Button::new("build-delete")
                                                .ghost()
                                                .xsmall()
                                                .label("Delete")
                                                .on_click(cx.listener({
                                                    let bid = b.id;
                                                    move |this, _, _, cx| {
                                                        let _ = this.store.delete_build(bid);
                                                        this.active_build_id = 0;
                                                        this.reload_domain_state();
                                                        cx.notify();
                                                    }
                                                })),
                                        ),
                                ),
                        )
                        .children(SLOTS.into_iter().enumerate().map(|(i, slot)| {
                            let item_name = b
                                .slots
                                .get(slot)
                                .cloned()
                                .unwrap_or_else(|| "—".into());
                            let owned = b.owned_slots.get(slot).copied().unwrap_or(false);
                            let next_build = b.clone();
                            h_flex()
                                .id(("slot", i))
                                .py(px(5.))
                                .border_b_1()
                                .border_color(rgb(BORDER_SUBTLE))
                                .justify_between()
                                .items_center()
                                .child(
                                    h_flex()
                                        .gap(px(8.))
                                        .child(
                                            div()
                                                .w(px(62.))
                                                .text_size(px(11.))
                                                .text_color(rgb(TEXT_MUTED))
                                                .child(slot),
                                        )
                                        .child(
                                            div()
                                                .text_size(px(12.))
                                                .text_color(rgb(TEXT_PRIMARY))
                                                .child(item_name),
                                        ),
                                )
                                .child(
                                    Button::new(("slot-own", i))
                                        .ghost()
                                        .xsmall()
                                        .label(if owned { "Owned" } else { "Need" })
                                        .on_click(cx.listener(move |this, _, _, cx| {
                                            let mut updated = next_build.clone();
                                            updated.owned_slots.insert(slot.into(), !owned);
                                            let _ = this.store.save_build(updated);
                                            this.reload_domain_state();
                                            cx.notify();
                                        })),
                                )
                        }))
                        .into_any_element()
                } else {
                    div()
                        .text_size(px(12.))
                        .text_color(rgb(TEXT_MUTED))
                        .child("Create a build or apply a template to start.")
                        .into_any_element()
                }
            }
            BuildSubTab::Shopping => v_flex()
                .gap(px(6.))
                .child(
                    h_flex()
                        .justify_between()
                        .child(section_label("Remaining cost"))
                        .child(
                            div()
                                .text_size(px(13.))
                                .font_weight(gpui::FontWeight::SEMIBOLD)
                                .text_color(rgb(SEMANTIC_GREEN))
                                .child(format_kamas(app.shopping_list.total_remaining_kamas)),
                        ),
                )
                .when(app.shopping_list.unpriced_count > 0, |el| {
                    el.child(
                        div()
                            .text_size(px(11.))
                            .text_color(rgb(SEMANTIC_AMBER))
                            .child(format!(
                                "{} unpriced items (check Prices tab)",
                                app.shopping_list.unpriced_count
                            )),
                    )
                })
                .children(app.shopping_list.lines.iter().map(|l| {
                    h_flex()
                        .py(px(5.))
                        .border_b_1()
                        .border_color(rgb(BORDER_SUBTLE))
                        .justify_between()
                        .child(
                            div()
                                .text_size(px(12.))
                                .text_color(rgb(if l.owned { TEXT_MUTED } else { TEXT_PRIMARY }))
                                .child(format!("{}: {}", l.slot, l.item_name)),
                        )
                        .child(
                            div()
                                .text_size(px(12.))
                                .text_color(rgb(if l.owned {
                                    SEMANTIC_GREEN
                                } else if l.best_mode == "unpriced" {
                                    SEMANTIC_AMBER
                                } else {
                                    TEXT_PRIMARY
                                }))
                                .child(if l.owned {
                                    "Owned".into()
                                } else if l.best_mode == "unpriced" {
                                    "Unpriced".into()
                                } else {
                                    format!("{} ({})", format_kamas(l.best_cost), l.best_mode)
                                }),
                        )
                }))
                .into_any_element(),
            BuildSubTab::Upgrades => v_flex()
                .gap(px(6.))
                .children(app.upgrades.iter().take(24).map(|u| {
                    h_flex()
                        .py(px(5.))
                        .border_b_1()
                        .border_color(rgb(BORDER_SUBTLE))
                        .justify_between()
                        .child(
                            v_flex()
                                .child(
                                    div()
                                        .text_size(px(12.))
                                        .text_color(rgb(TEXT_PRIMARY))
                                        .child(format!("{} · {} (Lv {})", u.slot, u.item_name, u.level)),
                                )
                                .child(
                                    div()
                                        .text_size(px(11.))
                                        .text_color(rgb(TEXT_MUTED))
                                        .child(u.key_stats.clone()),
                                ),
                        )
                        .child(
                            div()
                                .text_size(px(12.))
                                .text_color(rgb(TEXT_MUTED))
                                .child(if u.price > 0 {
                                    format_kamas(u.price)
                                } else {
                                    "—".into()
                                }),
                        )
                }))
                .into_any_element(),
            BuildSubTab::Templates => v_flex()
                .gap(px(6.))
                .children(
                    app.catalogs
                        .build_templates
                        .templates
                        .iter()
                        .enumerate()
                        .map(|(i, tpl)| {
                            let tpl_clone = tpl.clone();
                            h_flex()
                                .py(px(6.))
                                .border_b_1()
                                .border_color(rgb(BORDER_SUBTLE))
                                .justify_between()
                                .items_center()
                                .child(
                                    v_flex()
                                        .child(
                                            div()
                                                .text_size(px(12.))
                                                .text_color(rgb(TEXT_PRIMARY))
                                                .child(format!("{} (Lv {})", tpl.name, tpl.level)),
                                        )
                                        .child(
                                            div()
                                                .text_size(px(11.))
                                                .text_color(rgb(TEXT_MUTED))
                                                .child(format!(
                                                    "{} · {}",
                                                    tpl.target_ap_mp, tpl.role
                                                )),
                                        ),
                                )
                                .child(
                                    Button::new(("tpl-apply", i))
                                        .ghost()
                                        .xsmall()
                                        .label("Apply")
                                        .on_click(cx.listener(move |this, _, _, cx| {
                                            let b = build_from_template(
                                                this.active_profile.id,
                                                &tpl_clone,
                                            );
                                            if let Ok(saved) = this.store.save_build(b) {
                                                this.active_build_id = saved.id;
                                            }
                                            this.build_tab = BuildSubTab::Equipment;
                                            this.reload_domain_state();
                                            cx.notify();
                                        })),
                                )
                        }),
                )
                .into_any_element(),
        })
        .into_any_element()
}
