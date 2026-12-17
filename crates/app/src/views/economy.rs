use gpui::{
    AnyElement, Context, InteractiveElement as _, IntoElement, ParentElement as _,
    StatefulInteractiveElement as _, Styled as _, div, px, rgb,
};
use gpui_component::button::{Button, ButtonVariants as _};
use gpui_component::{Sizable as _, h_flex, v_flex};

use crate::state::{CompanionApp, EconomySubTab};
use crate::theme::{
    ACCENT, BG_ELEVATED, BG_SURFACE, BORDER_SUBTLE, SEMANTIC_GREEN, SEMANTIC_RED, TEXT_MUTED,
    TEXT_PRIMARY, divider_h, format_kamas, section_label,
};

pub fn render_economy(app: &CompanionApp, cx: &mut Context<CompanionApp>) -> AnyElement {
    let mins = app.farm_timer_secs / 60;
    let secs = app.farm_timer_secs % 60;

    v_flex()
        .gap(px(12.))
        .child(
            // Segmented control: Craft | Farm
            h_flex()
                .gap(px(4.))
                .children([
                    (EconomySubTab::Craft, "Craft ROI"),
                    (EconomySubTab::Farm, "Farm ROI"),
                ]
                .into_iter()
                .map(|(tab, label)| {
                    let active = app.economy_tab == tab;
                    div()
                        .id(label)
                        .px(px(10.))
                        .py(px(4.))
                        .rounded(px(4.))
                        .cursor_pointer()
                        .text_size(px(12.))
                        .bg(rgb(if active { BG_ELEVATED } else { BG_SURFACE }))
                        .text_color(rgb(if active { ACCENT } else { TEXT_MUTED }))
                        .border_1()
                        .border_color(rgb(BORDER_SUBTLE))
                        .on_click(cx.listener(move |this, _, _, cx| {
                            this.economy_tab = tab;
                            cx.notify();
                        }))
                        .child(label)
                })),
        )
        .child(if app.economy_tab == EconomySubTab::Craft {
            v_flex()
                .gap(px(10.))
                .child(
                    h_flex()
                        .gap(px(6.))
                        .child(
                            Button::new("econ-filter-prof")
                                .ghost()
                                .xsmall()
                                .label(if app.craft_only_professions {
                                    "My professions: ON"
                                } else {
                                    "My professions"
                                })
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.craft_only_professions = !this.craft_only_professions;
                                    this.reload_domain_state();
                                    cx.notify();
                                })),
                        )
                        .child(
                            Button::new("econ-filter-budget")
                                .ghost()
                                .xsmall()
                                .label(if app.craft_within_budget {
                                    "Within budget: ON"
                                } else {
                                    "Within budget"
                                })
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.craft_within_budget = !this.craft_within_budget;
                                    this.reload_domain_state();
                                    cx.notify();
                                })),
                        ),
                )
                .child(divider_h())
                .children(app.craft_results.iter().take(40).map(|c| {
                    let has_missing = !c.missing_prices.is_empty();
                    let profit_color = if has_missing {
                        TEXT_MUTED
                    } else if c.net_profit >= 0 {
                        SEMANTIC_GREEN
                    } else {
                        SEMANTIC_RED
                    };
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
                                        .child(c.result_name.clone()),
                                )
                                .child(
                                    div()
                                        .text_size(px(11.))
                                        .text_color(rgb(TEXT_MUTED))
                                        .child(format!(
                                            "{} Lv {} · Cost {}",
                                            c.profession,
                                            c.level,
                                            format_kamas(c.ingredient_cost)
                                        )),
                                ),
                        )
                        .child(
                            div()
                                .text_size(px(12.))
                                .text_color(rgb(profit_color))
                                .child(if has_missing {
                                    format!("Missing {}", c.missing_prices.len())
                                } else {
                                    format!(
                                        "{} ({:.0}%)",
                                        format_kamas(c.net_profit),
                                        c.margin_pct
                                    )
                                }),
                        )
                }))
                .into_any_element()
        } else {
            v_flex()
                .gap(px(10.))
                .child(
                    // Compact session timer bar
                    v_flex()
                        .gap(px(6.))
                        .py(px(8.))
                        .border_t_1()
                        .border_b_1()
                        .border_color(rgb(BORDER_SUBTLE))
                        .child(
                            h_flex()
                                .justify_between()
                                .items_center()
                                .child(section_label(format!(
                                    "Session timer · {:02}:{:02} · {} fights",
                                    mins, secs, app.farm_fights_done
                                )))
                                .child(
                                    h_flex()
                                        .gap(px(6.))
                                        .child(
                                            Button::new("farm-timer-toggle")
                                                .primary()
                                                .xsmall()
                                                .label(if app.farm_timer_running {
                                                    "Pause"
                                                } else {
                                                    "Start"
                                                })
                                                .on_click(cx.listener(|this, _, _, cx| {
                                                    this.farm_timer_running =
                                                        !this.farm_timer_running;
                                                    cx.notify();
                                                })),
                                        )
                                        .child(
                                            Button::new("farm-add-fight")
                                                .ghost()
                                                .xsmall()
                                                .label("+1 fight")
                                                .on_click(cx.listener(|this, _, _, cx| {
                                                    this.farm_fights_done += 1;
                                                    cx.notify();
                                                })),
                                        )
                                        .child(
                                            Button::new("farm-save-session")
                                                .ghost()
                                                .xsmall()
                                                .label("Save")
                                                .on_click(cx.listener(|this, _, _, cx| {
                                                    if this.farm_timer_secs > 0
                                                        && !this.selected_farm_spot.is_empty()
                                                    {
                                                        let _ = this.store.add_farm_session(
                                                            this.active_profile.id,
                                                            &this.selected_farm_spot,
                                                            this.farm_timer_secs,
                                                            this.farm_fights_done,
                                                            0,
                                                            0,
                                                        );
                                                        this.farm_timer_running = false;
                                                        this.farm_timer_secs = 0;
                                                        this.farm_fights_done = 0;
                                                        this.reload_domain_state();
                                                        this.status_banner =
                                                            "Saved farm session.".into();
                                                        cx.notify();
                                                    }
                                                })),
                                        ),
                                ),
                        ),
                )
                .children(app.farm_ranks.iter().enumerate().map(|(i, f)| {
                    let selected = app.selected_farm_spot == f.zone_id;
                    let zid = f.zone_id.clone();
                    h_flex()
                        .id(("farm-spot", i))
                        .py(px(6.))
                        .px(px(6.))
                        .border_b_1()
                        .border_color(rgb(BORDER_SUBTLE))
                        .bg(rgb(if selected { BG_ELEVATED } else { BG_SURFACE }))
                        .justify_between()
                        .items_center()
                        .cursor_pointer()
                        .on_click(cx.listener(move |this, _, _, cx| {
                            this.selected_farm_spot = zid.clone();
                            cx.notify();
                        }))
                        .child(
                            v_flex()
                                .child(
                                    div()
                                        .text_size(px(12.))
                                        .text_color(rgb(if selected { ACCENT } else { TEXT_PRIMARY }))
                                        .child(f.zone_name.clone()),
                                )
                                .child(
                                    div()
                                        .text_size(px(11.))
                                        .text_color(rgb(TEXT_MUTED))
                                        .child(format!(
                                            "Lv {}-{} · {}",
                                            f.min_level,
                                            f.max_level,
                                            f.key_drops.join(", ")
                                        )),
                                ),
                        )
                        .child(
                            v_flex()
                                .items_end()
                                .child(
                                    div()
                                        .text_size(px(12.))
                                        .text_color(rgb(SEMANTIC_GREEN))
                                        .child(format!("{}/h", format_kamas(f.kamas_per_hr))),
                                )
                                .child(
                                    div()
                                        .text_size(px(11.))
                                        .text_color(rgb(TEXT_MUTED))
                                        .child(format!("{} xp/h", f.xp_per_hr)),
                                ),
                        )
                }))
                .into_any_element()
        })
        .into_any_element()
}
