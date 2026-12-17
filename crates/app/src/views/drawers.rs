use core::store::Profile;
use gpui::{
    AnyElement, Context, InteractiveElement as _, IntoElement, ParentElement as _,
    StatefulInteractiveElement as _, Styled as _, div, prelude::FluentBuilder as _, px, relative,
    rgb,
};
use gpui_component::button::{Button, ButtonVariants as _};
use gpui_component::input::Input;
use gpui_component::{Sizable as _, h_flex, v_flex};

use crate::state::{CompanionApp, SettingsSubTab};
use crate::theme::{
    ACCENT, BG_CANVAS, BG_ELEVATED, BG_SURFACE, BORDER_SUBTLE, SEMANTIC_AMBER, TEXT_MUTED,
    TEXT_PRIMARY, divider_h, section_label,
};

pub fn render_captures(app: &CompanionApp, cx: &mut Context<CompanionApp>) -> AnyElement {
    v_flex()
        .gap(px(8.))
        .child(
            h_flex()
                .justify_between()
                .items_center()
                .child(section_label(format!(
                    "Screenshots ({})",
                    app.captures.len()
                )))
                .child(
                    Button::new("cap-refresh")
                        .ghost()
                        .xsmall()
                        .label("Refresh")
                        .on_click(cx.listener(|this, _, _, cx| {
                            this.captures = this.captures_mgr.list().unwrap_or_default();
                            cx.notify();
                        })),
                ),
        )
        .child(divider_h())
        .when(app.captures.is_empty(), |el| {
            el.child(
                div()
                    .text_size(px(12.))
                    .text_color(rgb(TEXT_MUTED))
                    .child("No screenshots saved yet."),
            )
        })
        .children(app.captures.iter().enumerate().map(|(i, c)| {
            let fname_pin = c.filename.clone();
            let fname_copy = c.path.clone();
            let fname_del = c.filename.clone();
            let next_pin = !c.pinned;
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
                                .child(c.filename.clone()),
                        )
                        .child(
                            div()
                                .text_size(px(11.))
                                .text_color(rgb(TEXT_MUTED))
                                .child(format!("{} · {}", c.tag, c.timestamp)),
                        ),
                )
                .child(
                    h_flex()
                        .gap(px(4.))
                        .child(
                            Button::new(("cap-pin", i))
                                .ghost()
                                .xsmall()
                                .label(if c.pinned { "Unpin" } else { "Pin" })
                                .on_click(cx.listener(move |this, _, _, cx| {
                                    let _ = this.captures_mgr.set_pinned(&fname_pin, next_pin);
                                    this.captures = this.captures_mgr.list().unwrap_or_default();
                                    cx.notify();
                                })),
                        )
                        .child(
                            Button::new(("cap-copy", i))
                                .ghost()
                                .xsmall()
                                .label("Copy")
                                .on_click(cx.listener(move |this, _, _, cx| {
                                    if let Ok(bytes) = std::fs::read(&fname_copy) {
                                        this.status_banner =
                                            match platform::copy_png_to_clipboard(&bytes) {
                                                Ok(()) => "Copied PNG to clipboard.".into(),
                                                Err(e) => format!("Clipboard error: {e}").into(),
                                            };
                                        cx.notify();
                                    }
                                })),
                        )
                        .child(
                            Button::new(("cap-del", i))
                                .ghost()
                                .xsmall()
                                .label("×")
                                .on_click(cx.listener(move |this, _, _, cx| {
                                    let _ = this.captures_mgr.delete(&fname_del);
                                    this.captures = this.captures_mgr.list().unwrap_or_default();
                                    cx.notify();
                                })),
                        ),
                )
        }))
        .into_any_element()
}

pub fn render_settings(app: &CompanionApp, cx: &mut Context<CompanionApp>) -> AnyElement {
    let crop = app.settings.hdv_crop;

    v_flex()
        .gap(px(12.))
        .child(
            h_flex()
                .gap(px(4.))
                .children([
                    (SettingsSubTab::Characters, "Characters"),
                    (SettingsSubTab::Ollama, "Ollama"),
                    (SettingsSubTab::HudCrop, "HUD & Crop"),
                ]
                .into_iter()
                .map(|(tab, label)| {
                    let active = app.settings_subtab == tab;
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
                            this.settings_subtab = tab;
                            cx.notify();
                        }))
                        .child(label)
                })),
        )
        .child(divider_h())
        .child(match app.settings_subtab {
            SettingsSubTab::Characters => v_flex()
                .gap(px(10.))
                .child(section_label("Switch character"))
                .children(app.profiles.iter().map(|p| {
                    let pid = p.id;
                    let active = p.id == app.active_profile.id;
                    h_flex()
                        .py(px(5.))
                        .border_b_1()
                        .border_color(rgb(BORDER_SUBTLE))
                        .justify_between()
                        .items_center()
                        .child(
                            div()
                                .text_size(px(12.))
                                .text_color(rgb(if active { ACCENT } else { TEXT_PRIMARY }))
                                .child(format!(
                                    "{} ({} Lv {} · {})",
                                    p.name, p.class, p.level, p.server
                                )),
                        )
                        .child(
                            h_flex()
                                .gap(px(4.))
                                .when(!active, |el| {
                                    el.child(
                                        Button::new(("prof-use", pid as usize))
                                            .ghost()
                                            .xsmall()
                                            .label("Use")
                                            .on_click(cx.listener(move |this, _, window, cx| {
                                                if let Ok(next) =
                                                    this.profiles_svc.switch_profile(pid)
                                                {
                                                    this.active_profile = next.clone();
                                                    this.profiles = this
                                                        .profiles_svc
                                                        .list_profiles()
                                                        .unwrap_or_default();
                                                    this.char_name_input.update(cx, |s, cx| {
                                                        s.set_value(&next.name, window, cx)
                                                    });
                                                    this.char_class_input.update(cx, |s, cx| {
                                                        s.set_value(&next.class, window, cx)
                                                    });
                                                    this.char_level_input.update(cx, |s, cx| {
                                                        s.set_value(
                                                            next.level.to_string(),
                                                            window,
                                                            cx,
                                                        )
                                                    });
                                                    this.char_server_input.update(cx, |s, cx| {
                                                        s.set_value(&next.server, window, cx)
                                                    });
                                                    this.char_budget_input.update(cx, |s, cx| {
                                                        s.set_value(
                                                            next.budget_kamas.to_string(),
                                                            window,
                                                            cx,
                                                        )
                                                    });
                                                    this.reload_domain_state();
                                                    cx.notify();
                                                }
                                            })),
                                    )
                                })
                                .when(app.profiles.len() > 1, |el| {
                                    el.child(
                                        Button::new(("prof-del", pid as usize))
                                            .ghost()
                                            .xsmall()
                                            .label("×")
                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                let _ = this.profiles_svc.delete_profile(pid);
                                                this.active_profile = this
                                                    .profiles_svc
                                                    .active_profile()
                                                    .unwrap_or_default();
                                                this.profiles = this
                                                    .profiles_svc
                                                    .list_profiles()
                                                    .unwrap_or_default();
                                                this.reload_domain_state();
                                                cx.notify();
                                            })),
                                    )
                                }),
                        )
                }))
                .child(divider_h())
                .child(section_label("Edit active / Create new"))
                .child(Input::new(&app.char_name_input).small())
                .child(
                    h_flex()
                        .gap(px(6.))
                        .child(div().flex_1().child(Input::new(&app.char_class_input).small()))
                        .child(div().w(px(80.)).child(Input::new(&app.char_level_input).small())),
                )
                .child(
                    h_flex()
                        .gap(px(6.))
                        .child(div().flex_1().child(Input::new(&app.char_server_input).small()))
                        .child(div().flex_1().child(Input::new(&app.char_budget_input).small())),
                )
                .child(
                    h_flex()
                        .gap(px(8.))
                        .child(
                            Button::new("prof-save-active")
                                .primary()
                                .small()
                                .label("Save active")
                                .on_click(cx.listener(|this, _, _, cx| {
                                    let mut p = this.active_profile.clone();
                                    p.name = this.char_name_input.read(cx).value().trim().to_string();
                                    p.class = this.char_class_input.read(cx).value().trim().to_string();
                                    p.level = this.char_level_input.read(cx).value().trim().parse().unwrap_or(1);
                                    p.server = this.char_server_input.read(cx).value().trim().to_string();
                                    p.budget_kamas = this.char_budget_input.read(cx).value().trim().parse().unwrap_or(0);
                                    if let Ok(saved) = this.profiles_svc.save_profile(p) {
                                        this.active_profile = saved;
                                        this.profiles = this.profiles_svc.list_profiles().unwrap_or_default();
                                        this.reload_domain_state();
                                        this.status_banner = "Saved profile.".into();
                                        cx.notify();
                                    }
                                })),
                        )
                        .child(
                            Button::new("prof-create-new")
                                .ghost()
                                .small()
                                .label("Create as new")
                                .on_click(cx.listener(|this, _, _, cx| {
                                    let p = Profile {
                                        id: 0,
                                        name: this.char_name_input.read(cx).value().trim().to_string(),
                                        class: this.char_class_input.read(cx).value().trim().to_string(),
                                        level: this.char_level_input.read(cx).value().trim().parse().unwrap_or(1),
                                        server: this.char_server_input.read(cx).value().trim().to_string(),
                                        budget_kamas: this.char_budget_input.read(cx).value().trim().parse().unwrap_or(0),
                                        is_active: true,
                                        ..Default::default()
                                    };
                                    if let Ok(saved) = this.profiles_svc.save_profile(p) {
                                        this.active_profile = saved;
                                        this.profiles = this.profiles_svc.list_profiles().unwrap_or_default();
                                        this.reload_domain_state();
                                        this.status_banner = "Created character.".into();
                                        cx.notify();
                                    }
                                })),
                        ),
                )
                .into_any_element(),
            SettingsSubTab::Ollama => v_flex()
                .gap(px(8.))
                .child(section_label("Endpoint"))
                .child(Input::new(&app.ollama_endpoint_input).small())
                .child(section_label("Vision model"))
                .child(Input::new(&app.ollama_model_input).small())
                .child(section_label("Keep-alive (e.g. 10m)"))
                .child(Input::new(&app.ollama_keepalive_input).small())
                .child(
                    h_flex()
                        .gap(px(8.))
                        .child(
                            Button::new("ollama-autostart-toggle")
                                .ghost()
                                .xsmall()
                                .label(if app.settings.ollama.auto_start {
                                    "Auto-start service: ON"
                                } else {
                                    "Auto-start service: OFF"
                                })
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.settings.ollama.auto_start = !this.settings.ollama.auto_start;
                                    let _ = this.profiles_svc.save_settings(&this.settings);
                                    cx.notify();
                                })),
                        ),
                )
                .child(
                    h_flex()
                        .gap(px(8.))
                        .child(
                            Button::new("ollama-save")
                                .primary()
                                .small()
                                .label("Save & warmup")
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.settings.ollama.endpoint = this.ollama_endpoint_input.read(cx).value().trim().to_string();
                                    this.settings.ollama.vision_model = this.ollama_model_input.read(cx).value().trim().to_string();
                                    this.settings.ollama.keep_alive = this.ollama_keepalive_input.read(cx).value().trim().to_string();
                                    let _ = this.profiles_svc.save_settings(&this.settings);
                                    this.start_warmup_task(cx);
                                    this.status_banner = "Saved Ollama settings.".into();
                                    cx.notify();
                                })),
                        ),
                )
                .into_any_element(),
            SettingsSubTab::HudCrop => v_flex()
                .gap(px(10.))
                .child(section_label("HUD panel width"))
                .child(
                    h_flex()
                        .gap(px(6.))
                        .items_center()
                        .child(
                            Button::new("hud-narrow")
                                .ghost()
                                .xsmall()
                                .label("-40px")
                                .on_click(cx.listener(|this, _, window, cx| {
                                    this.adjust_panel_width(-40.0, window, cx);
                                })),
                        )
                        .child(
                            div()
                                .text_size(px(12.))
                                .text_color(rgb(TEXT_PRIMARY))
                                .child(format!("{:.0} px", app.settings.panel_width)),
                        )
                        .child(
                            Button::new("hud-wide")
                                .ghost()
                                .xsmall()
                                .label("+40px")
                                .on_click(cx.listener(|this, _, window, cx| {
                                    this.adjust_panel_width(40.0, window, cx);
                                })),
                        ),
                )
                .child(divider_h())
                .child(
                    h_flex()
                        .justify_between()
                        .items_center()
                        .child(section_label("HDV crop box (normalized 0..1)"))
                        .child(
                            Button::new("crop-toggle")
                                .ghost()
                                .xsmall()
                                .label(if crop.enabled { "Enabled" } else { "Disabled" })
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.settings.hdv_crop.enabled = !this.settings.hdv_crop.enabled;
                                    let _ = this.profiles_svc.save_settings(&this.settings);
                                    cx.notify();
                                })),
                        ),
                )
                .child(
                    // Visual normalized 16:9 preview of the HDV crop box
                    div()
                        .w_full()
                        .h(px(140.))
                        .bg(rgb(BG_CANVAS))
                        .border_1()
                        .border_color(rgb(BORDER_SUBTLE))
                        .relative()
                        .child(
                            div()
                                .absolute()
                                .left(relative(crop.x.clamp(0.0, 0.95) as f32))
                                .top(relative(crop.y.clamp(0.0, 0.95) as f32))
                                .w(relative(crop.w.clamp(0.05, 1.0) as f32))
                                .h(relative(crop.h.clamp(0.05, 1.0) as f32))
                                .border_1()
                                .border_color(rgb(if crop.enabled {
                                    ACCENT
                                } else {
                                    SEMANTIC_AMBER
                                })),
                        ),
                )
                .child(
                    h_flex()
                        .gap(px(6.))
                        .child(div().flex_1().child(Input::new(&app.crop_x_input).small()))
                        .child(div().flex_1().child(Input::new(&app.crop_y_input).small()))
                        .child(div().flex_1().child(Input::new(&app.crop_w_input).small()))
                        .child(div().flex_1().child(Input::new(&app.crop_h_input).small())),
                )
                .child(
                    Button::new("crop-save")
                        .primary()
                        .small()
                        .label("Apply crop box")
                        .on_click(cx.listener(|this, _, _, cx| {
                            this.settings.hdv_crop.x = this.crop_x_input.read(cx).value().trim().parse().unwrap_or(0.05);
                            this.settings.hdv_crop.y = this.crop_y_input.read(cx).value().trim().parse().unwrap_or(0.12);
                            this.settings.hdv_crop.w = this.crop_w_input.read(cx).value().trim().parse().unwrap_or(0.90);
                            this.settings.hdv_crop.h = this.crop_h_input.read(cx).value().trim().parse().unwrap_or(0.80);
                            let _ = this.profiles_svc.save_settings(&this.settings);
                            this.status_banner = "Saved HDV crop box.".into();
                            cx.notify();
                        })),
                )
                .into_any_element(),
        })
        .into_any_element()
}
