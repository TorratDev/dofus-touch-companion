use gpui::{
    AnyElement, Context, InteractiveElement as _, IntoElement, ParentElement as _,
    StatefulInteractiveElement as _, Styled as _, div, prelude::FluentBuilder as _, px, rgb,
};
use gpui_component::button::{Button, ButtonVariants as _};
use gpui_component::{Sizable as _, h_flex, v_flex};

use crate::state::CompanionApp;
use crate::theme::{
    ACCENT, BG_ELEVATED, BORDER_SUBTLE, SEMANTIC_GREEN, TEXT_MUTED, TEXT_PRIMARY, divider_h,
    section_label,
};

pub fn render_plan(app: &CompanionApp, cx: &mut Context<CompanionApp>) -> AnyElement {
    v_flex()
        .gap(px(12.))
        .child(
            // Local Coach
            v_flex()
                .gap(px(8.))
                .child(
                    h_flex()
                        .justify_between()
                        .items_center()
                        .child(section_label("Local progression coach"))
                        .child(
                            Button::new("plan-ask-coach")
                                .primary()
                                .small()
                                .label(if app.coach_busy {
                                    "Thinking..."
                                } else {
                                    "Ask coach"
                                })
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.ask_local_coach(cx);
                                })),
                        ),
                )
                .when(!app.coach_reply.is_empty(), |el| {
                    el.child(
                        div()
                            .p(px(10.))
                            .rounded(px(4.))
                            .bg(rgb(BG_ELEVATED))
                            .border_1()
                            .border_color(rgb(BORDER_SUBTLE))
                            .text_size(px(12.))
                            .text_color(rgb(TEXT_PRIMARY))
                            .child(app.coach_reply.clone()),
                    )
                }),
        )
        .child(divider_h())
        .child(section_label("Milestones"))
        .children(app.milestones.iter().take(15).enumerate().map(|(mi, m)| {
            let pct = if m.total_count > 0 {
                (m.completed_count as f32 / m.total_count as f32).clamp(0.0, 1.0)
            } else {
                0.0
            };

            v_flex()
                .py(px(8.))
                .border_b_1()
                .border_color(rgb(BORDER_SUBTLE))
                .gap(px(6.))
                .child(
                    h_flex()
                        .justify_between()
                        .items_center()
                        .child(
                            div()
                                .text_size(px(13.))
                                .font_weight(gpui::FontWeight::MEDIUM)
                                .text_color(rgb(if m.active_for_level {
                                    ACCENT
                                } else {
                                    TEXT_PRIMARY
                                }))
                                .child(format!(
                                    "{} (Lv {}-{})",
                                    m.title, m.min_level, m.max_level
                                )),
                        )
                        .child(
                            div()
                                .text_size(px(11.))
                                .text_color(rgb(if m.completed_count == m.total_count {
                                    SEMANTIC_GREEN
                                } else {
                                    TEXT_MUTED
                                }))
                                .child(format!("{}/{}", m.completed_count, m.total_count)),
                        ),
                )
                .child(
                    // Thin 2px progress bar
                    div()
                        .w_full()
                        .h(px(2.))
                        .bg(rgb(BORDER_SUBTLE))
                        .child(
                            div()
                                .h_full()
                                .w(gpui::relative(pct))
                                .bg(rgb(if m.completed_count == m.total_count {
                                    SEMANTIC_GREEN
                                } else {
                                    ACCENT
                                })),
                        ),
                )
                .when(!m.description.is_empty(), |el| {
                    el.child(
                        div()
                            .text_size(px(11.))
                            .text_color(rgb(TEXT_MUTED))
                            .child(m.description.clone()),
                    )
                })
                .children(m.tasks.iter().enumerate().map(|(ti, t)| {
                    let mid = m.id.clone();
                    let tid = t.id.clone();
                    let next_done = !t.done;
                    h_flex()
                        .id(("task", mi * 100 + ti))
                        .gap(px(8.))
                        .items_center()
                        .cursor_pointer()
                        .on_click(cx.listener(move |this, _, _, cx| {
                            let _ = this.store.set_task_done(
                                this.active_profile.id,
                                &mid,
                                &tid,
                                next_done,
                            );
                            this.reload_domain_state();
                            cx.notify();
                        }))
                        .child(
                            div()
                                .text_size(px(12.))
                                .text_color(rgb(if t.done {
                                    SEMANTIC_GREEN
                                } else {
                                    TEXT_MUTED
                                }))
                                .child(if t.done { "[x]" } else { "[ ]" }),
                        )
                        .child(
                            div()
                                .text_size(px(12.))
                                .text_color(rgb(if t.done { TEXT_MUTED } else { TEXT_PRIMARY }))
                                .child(t.title.clone()),
                        )
                }))
        }))
        .into_any_element()
}
