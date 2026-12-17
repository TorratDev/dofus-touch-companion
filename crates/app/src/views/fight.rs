use core::fight::search_monsters;
use gpui::{
    AnyElement, Context, InteractiveElement as _, IntoElement, ParentElement as _,
    StatefulInteractiveElement as _, Styled as _, div, prelude::FluentBuilder as _, px, rgb,
};
use gpui_component::button::{Button, ButtonVariants as _};
use gpui_component::input::Input;
use gpui_component::{Sizable as _, h_flex, v_flex};

use crate::state::CompanionApp;
use crate::theme::{
    ACCENT, BG_ELEVATED, BG_SURFACE, BORDER_SUBTLE, SEMANTIC_AMBER, SEMANTIC_RED, TEXT_MUTED,
    TEXT_PRIMARY, divider_h, section_label,
};

pub fn render_fight(app: &CompanionApp, cx: &mut Context<CompanionApp>) -> AnyElement {
    v_flex()
        .gap(px(12.))
        .child(
            h_flex()
                .justify_between()
                .items_center()
                .child(
                    Button::new("fight-scan")
                        .primary()
                        .small()
                        .label(if app.fight_busy {
                            "Scanning fight..."
                        } else {
                            "Scan fight"
                        })
                        .on_click(cx.listener(|this, _, _, cx| {
                            this.capture_and_scan_fight(cx);
                        })),
                )
                .child(
                    h_flex()
                        .gap(px(8.))
                        .items_center()
                        .child(
                            Button::new("fight-dungeon-mode")
                                .ghost()
                                .xsmall()
                                .label(if app.dungeon_mode {
                                    "Dungeon mode: ON"
                                } else {
                                    "Dungeon mode"
                                })
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.dungeon_mode = !this.dungeon_mode;
                                    if this.dungeon_mode {
                                        let cfg = this.settings.ollama.clone();
                                        this.tokio_rt.spawn(async move {
                                            let client = core::vision::VisionClient::new(cfg);
                                            let _ = client.prewarm(Some("10m")).await;
                                        });
                                    }
                                    cx.notify();
                                })),
                        )
                        .child(
                            div()
                                .text_size(px(11.))
                                .text_color(rgb(TEXT_MUTED))
                                .child("Ctrl+Shift+F"),
                        ),
                ),
        )
        .child(
            h_flex()
                .gap(px(6.))
                .child(div().flex_1().child(Input::new(&app.fight_search_input).small()))
                .child(
                    Button::new("fight-search-btn")
                        .ghost()
                        .small()
                        .label("Search")
                        .on_click(cx.listener(|this, _, _, cx| {
                            let q = this.fight_search_input.read(cx).value().to_string();
                            this.fight_cards =
                                search_monsters(&q, &this.catalogs, &this.boss_notes, 20);
                            cx.notify();
                        })),
                ),
        )
        .child(divider_h())
        .children(app.fight_cards.iter().enumerate().map(|(i, m)| {
            let boss_key = if m.id > 0 {
                m.id.to_string()
            } else {
                m.name.clone()
            };
            let selected = app.selected_boss_id == boss_key;
            let note_val = m.user_note.clone();
            let mut res_parts: Vec<String> = m
                .resistances
                .iter()
                .map(|(k, v)| format!("{k}:{v}%"))
                .collect();
            res_parts.sort();

            v_flex()
                .id(("mob", i))
                .py(px(8.))
                .px(px(6.))
                .border_b_1()
                .border_color(rgb(BORDER_SUBTLE))
                .bg(rgb(if selected { BG_ELEVATED } else { BG_SURFACE }))
                .gap(px(4.))
                .cursor_pointer()
                .on_click(cx.listener(move |this, _, window, cx| {
                    this.selected_boss_id = boss_key.clone();
                    this.boss_note_input
                        .update(cx, |s, cx| s.set_value(&note_val, window, cx));
                    cx.notify();
                }))
                .child(
                    h_flex()
                        .justify_between()
                        .items_center()
                        .child(
                            div()
                                .text_size(px(13.))
                                .font_weight(gpui::FontWeight::MEDIUM)
                                .text_color(rgb(if m.is_boss {
                                    SEMANTIC_AMBER
                                } else if selected {
                                    ACCENT
                                } else {
                                    TEXT_PRIMARY
                                }))
                                .child(format!("{}x {} (Lv {})", m.count, m.name, m.level)),
                        )
                        .when(!m.danger_badges.is_empty(), |el| {
                            el.child(
                                div()
                                    .text_size(px(11.))
                                    .text_color(rgb(SEMANTIC_RED))
                                    .child(m.danger_badges.join(" · ")),
                            )
                        }),
                )
                .when(m.known, |el| {
                    el.child(
                        div()
                            .text_size(px(11.))
                            .text_color(rgb(TEXT_MUTED))
                            .child(format!(
                                "HP {} · {} AP / {} MP · {}",
                                m.hp,
                                m.ap,
                                m.mp,
                                res_parts.join(" ")
                            )),
                    )
                })
                .when(!m.de_invuln_trigger.is_empty(), |el| {
                    el.child(
                        div()
                            .text_size(px(12.))
                            .text_color(rgb(TEXT_PRIMARY))
                            .child(m.de_invuln_trigger.clone()),
                    )
                })
                .when(!m.notes.is_empty() && m.de_invuln_trigger.is_empty(), |el| {
                    el.child(
                        div()
                            .text_size(px(12.))
                            .text_color(rgb(TEXT_MUTED))
                            .child(m.notes.clone()),
                    )
                })
                .when(!m.user_note.is_empty(), |el| {
                    el.child(
                        div()
                            .text_size(px(11.))
                            .text_color(rgb(ACCENT))
                            .child(format!("Note: {}", m.user_note)),
                    )
                })
        }))
        .when(!app.selected_boss_id.is_empty(), |el| {
            el.child(divider_h()).child(
                v_flex()
                    .gap(px(6.))
                    .child(section_label("Personal boss note"))
                    .child(Input::new(&app.boss_note_input).small())
                    .child(
                        Button::new("fight-save-note")
                            .ghost()
                            .xsmall()
                            .label("Save note")
                            .on_click(cx.listener(|this, _, _, cx| {
                                let note = this.boss_note_input.read(cx).value().to_string();
                                let bid = this.selected_boss_id.clone();
                                let _ = this.store.save_boss_note(
                                    this.active_profile.id,
                                    &bid,
                                    &note,
                                );
                                this.boss_notes.insert(bid, note);
                                let q = this.fight_search_input.read(cx).value().to_string();
                                this.fight_cards =
                                    search_monsters(&q, &this.catalogs, &this.boss_notes, 20);
                                this.status_banner = "Saved boss note.".into();
                                cx.notify();
                            })),
                    ),
            )
        })
        .into_any_element()
}
