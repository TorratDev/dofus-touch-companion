use gpui::{
    AnyElement, Context, InteractiveElement as _, IntoElement, ParentElement as _,
    StatefulInteractiveElement as _, Styled as _, div, prelude::FluentBuilder as _, px, rgb,
};
use gpui_component::button::{Button, ButtonVariants as _};
use gpui_component::input::Input;
use gpui_component::{Sizable as _, h_flex, v_flex};

use crate::state::{CompanionApp, PriceFilter};
use crate::theme::{
    ACCENT, BG_ELEVATED, BG_SURFACE, BORDER_SUBTLE, SEMANTIC_AMBER, SEMANTIC_RED, TEXT_MUTED,
    TEXT_PRIMARY, divider_h, format_kamas, section_label,
};

pub fn render_prices(app: &CompanionApp, cx: &mut Context<CompanionApp>) -> AnyElement {
    let query = app.price_search_input.read(cx).value().trim().to_lowercase();

    v_flex()
        .gap(px(12.))
        .child(
            // Primary CTA + shortcut hint
            h_flex()
                .justify_between()
                .items_center()
                .child(
                    Button::new("prices-capture-hdv")
                        .primary()
                        .small()
                        .label(if app.hdv_busy {
                            "Scanning HDV..."
                        } else {
                            "Capture HDV"
                        })
                        .on_click(cx.listener(|this, _, _, cx| {
                            this.capture_and_scan_hdv(cx);
                        })),
                )
                .child(
                    div()
                        .text_size(px(11.))
                        .text_color(rgb(TEXT_MUTED))
                        .child("Hotkey: Ctrl+Shift+M"),
                ),
        )
        .when(!app.hdv_staged.is_empty(), |el| {
            el.child(divider_h()).child(
                v_flex()
                    .gap(px(6.))
                    .child(
                        h_flex()
                            .justify_between()
                            .items_center()
                            .child(section_label(format!(
                                "Staged HDV scan ({})",
                                app.hdv_staged.len()
                            )))
                            .child(
                                h_flex()
                                    .gap(px(6.))
                                    .child(
                                        Button::new("hdv-commit")
                                            .primary()
                                            .xsmall()
                                            .label("Commit all")
                                            .on_click(cx.listener(|this, _, _, cx| {
                                                let rows = std::mem::take(&mut this.hdv_staged);
                                                let server = this.active_profile.server.clone();
                                                let mut count = 0usize;
                                                for r in rows {
                                                    let name = if r.matched_name.is_empty() {
                                                        r.raw_name
                                                    } else {
                                                        r.matched_name
                                                    };
                                                    if !name.is_empty()
                                                        && (r.unit > 0 || r.x10 > 0 || r.x100 > 0)
                                                    {
                                                        let _ = this.store.set_price(
                                                            &server,
                                                            r.matched_id,
                                                            &name,
                                                            r.unit,
                                                            r.x10,
                                                            r.x100,
                                                            "vision",
                                                        );
                                                        count += 1;
                                                    }
                                                }
                                                this.reload_domain_state();
                                                this.status_banner =
                                                    format!("Committed {count} HDV prices.").into();
                                                cx.notify();
                                            })),
                                    )
                                    .child(
                                        Button::new("hdv-clear")
                                            .ghost()
                                            .xsmall()
                                            .label("Clear")
                                            .on_click(cx.listener(|this, _, _, cx| {
                                                this.hdv_staged.clear();
                                                cx.notify();
                                            })),
                                    ),
                            ),
                    )
                    .children(app.hdv_staged.iter().enumerate().map(|(idx, row)| {
                        h_flex()
                            .py(px(4.))
                            .border_b_1()
                            .border_color(rgb(BORDER_SUBTLE))
                            .justify_between()
                            .items_center()
                            .child(
                                div()
                                    .text_size(px(12.))
                                    .text_color(rgb(TEXT_PRIMARY))
                                    .child(if row.matched_name.is_empty() {
                                        row.raw_name.clone()
                                    } else {
                                        row.matched_name.clone()
                                    }),
                            )
                            .child(
                                h_flex()
                                    .gap(px(8.))
                                    .items_center()
                                    .child(
                                        div()
                                            .text_size(px(11.))
                                            .text_color(rgb(TEXT_MUTED))
                                            .child(format!(
                                                "x1:{} x10:{} x100:{}",
                                                row.unit, row.x10, row.x100
                                            )),
                                    )
                                    .child(
                                        Button::new(("hdv-drop", idx))
                                            .ghost()
                                            .xsmall()
                                            .label("×")
                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                if idx < this.hdv_staged.len() {
                                                    this.hdv_staged.remove(idx);
                                                    cx.notify();
                                                }
                                            })),
                                    ),
                            )
                    })),
            )
        })
        .child(divider_h())
        .child(
            // Quick manual price entry
            v_flex()
                .gap(px(6.))
                .child(section_label("Quick price entry"))
                .child(Input::new(&app.manual_item_input).small())
                .child(
                    h_flex()
                        .gap(px(6.))
                        .child(div().flex_1().child(Input::new(&app.manual_unit_input).small()))
                        .child(div().flex_1().child(Input::new(&app.manual_x10_input).small()))
                        .child(div().flex_1().child(Input::new(&app.manual_x100_input).small()))
                        .child(
                            Button::new("prices-manual-save")
                                .ghost()
                                .small()
                                .label("Save")
                                .on_click(cx.listener(|this, _, window, cx| {
                                    let name = this
                                        .manual_item_input
                                        .read(cx)
                                        .value()
                                        .trim()
                                        .to_string();
                                    if name.is_empty() {
                                        return;
                                    }
                                    let unit: i64 = this
                                        .manual_unit_input
                                        .read(cx)
                                        .value()
                                        .trim()
                                        .parse()
                                        .unwrap_or(0);
                                    let x10: i64 = this
                                        .manual_x10_input
                                        .read(cx)
                                        .value()
                                        .trim()
                                        .parse()
                                        .unwrap_or(0);
                                    let x100: i64 = this
                                        .manual_x100_input
                                        .read(cx)
                                        .value()
                                        .trim()
                                        .parse()
                                        .unwrap_or(0);
                                    let resolved = this
                                        .catalogs
                                        .game_data
                                        .find_item(&name)
                                        .map(|it| (it.id, it.name.clone()))
                                        .unwrap_or((0, name));
                                    let _ = this.store.set_price(
                                        &this.active_profile.server,
                                        resolved.0,
                                        &resolved.1,
                                        unit,
                                        x10,
                                        x100,
                                        "manual",
                                    );
                                    this.manual_item_input.update(cx, |s, cx| s.set_value("", window, cx));
                                    this.manual_unit_input.update(cx, |s, cx| s.set_value("", window, cx));
                                    this.manual_x10_input.update(cx, |s, cx| s.set_value("", window, cx));
                                    this.manual_x100_input.update(cx, |s, cx| s.set_value("", window, cx));
                                    this.reload_domain_state();
                                    this.status_banner = format!("Saved price for {}", resolved.1).into();
                                    cx.notify();
                                })),
                        ),
                ),
        )
        .child(divider_h())
        .child(
            // Segmented filter + Search
            v_flex()
                .gap(px(8.))
                .child(
                    h_flex()
                        .gap(px(4.))
                        .children([
                            (PriceFilter::All, "All"),
                            (PriceFilter::Stale, "Stale"),
                            (PriceFilter::Checklist, "Checklist"),
                        ]
                        .into_iter()
                        .map(|(f, label)| {
                            let active = app.price_filter == f;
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
                                    this.price_filter = f;
                                    cx.notify();
                                }))
                                .child(label)
                        })),
                )
                .child(Input::new(&app.price_search_input).small()),
        )
        .child(
            // Price list or Checklist
            if app.price_filter == PriceFilter::Checklist {
                let items: Vec<_> = app
                    .price_checklist
                    .iter()
                    .filter(|c| query.is_empty() || c.item_name.to_lowercase().contains(&query))
                    .take(50)
                    .cloned()
                    .collect();
                v_flex()
                    .children(items.into_iter().enumerate().map(|(i, c)| {
                        let name_for_fill = c.item_name.clone();
                        h_flex()
                            .id(("chk", i))
                            .py(px(6.))
                            .border_b_1()
                            .border_color(rgb(BORDER_SUBTLE))
                            .justify_between()
                            .cursor_pointer()
                            .hover(|s| s.bg(rgb(BG_ELEVATED)))
                            .on_click(cx.listener(move |this, _, window, cx| {
                                this.manual_item_input
                                    .update(cx, |s, cx| s.set_value(&name_for_fill, window, cx));
                                cx.notify();
                            }))
                            .child(
                                v_flex()
                                    .child(
                                        div()
                                            .text_size(px(12.))
                                            .text_color(rgb(TEXT_PRIMARY))
                                            .child(c.item_name),
                                    )
                                    .child(
                                        div()
                                            .text_size(px(11.))
                                            .text_color(rgb(TEXT_MUTED))
                                            .child(c.reason),
                                    ),
                            )
                            .child(
                                div()
                                    .text_size(px(11.))
                                    .text_color(rgb(if c.status == "missing" {
                                        SEMANTIC_RED
                                    } else {
                                        SEMANTIC_AMBER
                                    }))
                                    .child(c.status),
                            )
                    }))
                    .into_any_element()
            } else {
                let entries: Vec<_> = app
                    .price_entries
                    .iter()
                    .filter(|e| app.price_filter != PriceFilter::Stale || e.stale)
                    .filter(|e| query.is_empty() || e.item_name.to_lowercase().contains(&query))
                    .take(80)
                    .cloned()
                    .collect();

                if entries.is_empty() {
                    div()
                        .text_size(px(12.))
                        .text_color(rgb(TEXT_MUTED))
                        .child("No prices recorded for this server yet.")
                        .into_any_element()
                } else {
                    v_flex()
                        .children(entries.into_iter().enumerate().map(|(i, e)| {
                            let name_for_fill = e.item_name.clone();
                            h_flex()
                                .id(("price-row", i))
                                .py(px(6.))
                                .border_b_1()
                                .border_color(rgb(BORDER_SUBTLE))
                                .justify_between()
                                .cursor_pointer()
                                .hover(|s| s.bg(rgb(BG_ELEVATED)))
                                .on_click(cx.listener(move |this, _, window, cx| {
                                    this.manual_item_input
                                        .update(cx, |s, cx| s.set_value(&name_for_fill, window, cx));
                                    cx.notify();
                                }))
                                .child(
                                    div()
                                        .text_size(px(12.))
                                        .text_color(rgb(TEXT_PRIMARY))
                                        .child(e.item_name),
                                )
                                .child(
                                    h_flex()
                                        .gap(px(8.))
                                        .child(
                                            div()
                                                .text_size(px(12.))
                                                .text_color(rgb(if e.stale {
                                                    SEMANTIC_AMBER
                                                } else {
                                                    TEXT_PRIMARY
                                                }))
                                                .child(format_kamas(e.effective_unit)),
                                        ),
                                )
                        }))
                        .into_any_element()
                }
            },
        )
        .into_any_element()
}
