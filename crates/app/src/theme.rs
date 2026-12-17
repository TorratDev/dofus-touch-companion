use gpui::{AnyElement, IntoElement, ParentElement as _, Styled as _, div, px, rgb};

// Zed/Linear minimal dark palette
pub const BG_CANVAS: u32 = 0x0D0F12;
pub const BG_SURFACE: u32 = 0x13161B;
pub const BG_ELEVATED: u32 = 0x1B2028;
pub const BORDER_SUBTLE: u32 = 0x242A34;
pub const TEXT_PRIMARY: u32 = 0xF2F4F8;
pub const TEXT_MUTED: u32 = 0x95A0B0;
pub const ACCENT: u32 = 0x4C8DFF;
pub const SEMANTIC_GREEN: u32 = 0x2FB36D;
pub const SEMANTIC_AMBER: u32 = 0xE5A93C;
pub const SEMANTIC_RED: u32 = 0xE55353;

pub fn divider_h() -> AnyElement {
    div()
        .w_full()
        .h(px(1.))
        .bg(rgb(BORDER_SUBTLE))
        .into_any_element()
}

pub fn format_kamas(n: i64) -> String {
    let neg = n < 0;
    let abs = n.unsigned_abs().to_string();
    let mut out = String::with_capacity(abs.len() + abs.len() / 3 + 2);
    for (i, ch) in abs.chars().rev().enumerate() {
        if i > 0 && i % 3 == 0 {
            out.push(' ');
        }
        out.push(ch);
    }
    let formatted: String = out.chars().rev().collect();
    if neg {
        format!("-{formatted} k")
    } else {
        format!("{formatted} k")
    }
}

pub fn section_label(text: impl Into<gpui::SharedString>) -> AnyElement {
    div()
        .text_size(px(12.))
        .font_weight(gpui::FontWeight::MEDIUM)
        .text_color(rgb(TEXT_MUTED))
        .child(text.into())
        .into_any_element()
}
