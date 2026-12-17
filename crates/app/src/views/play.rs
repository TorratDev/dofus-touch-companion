use core::vision::WarmupState;
use gpui::{
    AnyElement, Context, IntoElement, ParentElement as _, Styled as _, div,
    prelude::FluentBuilder as _, px, rgb,
};
use gpui_component::button::{Button, ButtonVariants as _};
use gpui_component::{Sizable as _, h_flex, v_flex};

use crate::state::CompanionApp;
use crate::theme::{
    BORDER_SUBTLE, SEMANTIC_AMBER, SEMANTIC_GREEN, SEMANTIC_RED, TEXT_MUTED, TEXT_PRIMARY,
    divider_h, section_label,
};

pub fn render_play(app: &CompanionApp, cx: &mut Context<CompanionApp>) -> AnyElement {
    let running = app.emu_status.state == "running";
    let booting = app.emu_status.state == "booting";
    let attached = app.embedded.is_some();

    let (primary_label, primary_id) = if running {
        if app.emu_status.installed {
            ("Launch Dofus Touch", "play-launch-game")
        } else {
            ("Open Play Store", "play-open-store")
        }
    } else if booting {
        ("Booting...", "play-booting")
    } else {
        ("Start emulator", "play-start-emu")
    };

    let (ai_color, ai_text) = match &app.warmup_state {
        WarmupState::Idle => (TEXT_MUTED, "Idle".to_string()),
        WarmupState::StartingService => (SEMANTIC_AMBER, "Starting ollama serve...".to_string()),
        WarmupState::WarmingModel => (SEMANTIC_AMBER, "Loading vision model into VRAM...".to_string()),
        WarmupState::Ready(m) => (SEMANTIC_GREEN, format!("Ready ({m})")),
        WarmupState::Error(e) => (SEMANTIC_RED, format!("Error: {e}")),
    };

    v_flex()
        .gap(px(14.))
        .child(
            // Primary contextual action + discrete secondary controls
            v_flex()
                .gap(px(8.))
                .child(
                    h_flex()
                        .gap(px(8.))
                        .items_center()
                        .child(
                            Button::new(primary_id)
                                .primary()
                                .small()
                                .label(primary_label)
                                .on_click(cx.listener(move |this, _, _, cx| {
                                    if running {
                                        if this.emu_status.installed {
                                            this.launch_game(cx);
                                        } else {
                                            this.open_play_store(cx);
                                        }
                                    } else if !booting {
                                        this.start_emulator(cx);
                                    }
                                })),
                        )
                        .child(
                            Button::new("play-attach-toggle")
                                .ghost()
                                .small()
                                .label(if attached { "Detach" } else { "Attach" })
                                .on_click(cx.listener(|this, _, window, cx| {
                                    this.toggle_attach(window, cx);
                                })),
                        )
                        .when(running || booting, |el| {
                            el.child(
                                Button::new("play-stop-emu")
                                    .ghost()
                                    .small()
                                    .label("Stop")
                                    .on_click(cx.listener(|this, _, _, cx| {
                                        this.stop_emulator(cx);
                                    })),
                            )
                        }),
                )
                .when(running, |el| {
                    el.child(
                        h_flex()
                            .gap(px(8.))
                            .child(
                                Button::new("play-screenshot")
                                    .ghost()
                                    .xsmall()
                                    .label("Screenshot")
                                    .on_click(cx.listener(|this, _, _, cx| {
                                        this.take_screenshot_only(cx);
                                    })),
                            )
                            .child(
                                Button::new("play-store-link")
                                    .ghost()
                                    .xsmall()
                                    .label("Play Store")
                                    .on_click(cx.listener(|this, _, _, cx| {
                                        this.open_play_store(cx);
                                    })),
                            ),
                    )
                })
                .child(
                    div()
                        .text_size(px(12.))
                        .text_color(rgb(TEXT_MUTED))
                        .child(format!(
                            "Emulator: {} · {} cores / {} MB RAM",
                            app.emu_status.state, app.emu_status.cores, app.emu_status.ram_mb
                        )),
                ),
        )
        .child(divider_h())
        .child(
            // Preflight section (collapses to 1 green line when all OK)
            v_flex()
                .gap(px(6.))
                .child(
                    h_flex()
                        .justify_between()
                        .items_center()
                        .child(section_label("System preflight"))
                        .child(
                            Button::new("play-recheck-preflight")
                                .ghost()
                                .xsmall()
                                .label("Recheck")
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.preflight = this.emu.preflight();
                                    cx.notify();
                                })),
                        ),
                )
                .when(app.preflight.ok, |el| {
                    el.child(
                        div()
                            .text_size(px(12.))
                            .text_color(rgb(SEMANTIC_GREEN))
                            .child("All prerequisites ready (SDK, adb, emulator, x86_64 image, WHPX)."),
                    )
                })
                .when(!app.preflight.ok, |el| {
                    el.child(v_flex().gap(px(6.)).children(
                        app.preflight.checks.iter().map(|c| {
                            v_flex()
                                .py(px(6.))
                                .border_b_1()
                                .border_color(rgb(BORDER_SUBTLE))
                                .gap(px(2.))
                                .child(
                                    h_flex()
                                        .justify_between()
                                        .child(
                                            div()
                                                .text_size(px(12.))
                                                .text_color(rgb(TEXT_PRIMARY))
                                                .child(c.label.clone()),
                                        )
                                        .child(
                                            div()
                                                .text_size(px(12.))
                                                .text_color(rgb(if c.ok {
                                                    SEMANTIC_GREEN
                                                } else {
                                                    SEMANTIC_RED
                                                }))
                                                .child(if c.ok { "OK" } else { "Missing" }),
                                        ),
                                )
                                .when(!c.ok, |el| {
                                    el.child(
                                        div()
                                            .text_size(px(11.))
                                            .text_color(rgb(TEXT_MUTED))
                                            .child(format!("{} — {}", c.detail, c.fix_steps)),
                                    )
                                })
                        }),
                    ))
                }),
        )
        .child(divider_h())
        .child(
            // Ollama live warmup section
            v_flex()
                .gap(px(6.))
                .child(
                    h_flex()
                        .justify_between()
                        .items_center()
                        .child(section_label("Local vision (Ollama)"))
                        .child(
                            Button::new("play-warmup-retry")
                                .ghost()
                                .xsmall()
                                .label("Warmup")
                                .on_click(cx.listener(|this, _, _, cx| {
                                    this.start_warmup_task(cx);
                                })),
                        ),
                )
                .child(
                    div()
                        .text_size(px(12.))
                        .text_color(rgb(ai_color))
                        .child(ai_text),
                )
                .child(
                    div()
                        .text_size(px(11.))
                        .text_color(rgb(TEXT_MUTED))
                        .child(format!(
                            "Endpoint: {} · keep_alive: {} · num_ctx: 8192",
                            app.settings.ollama.endpoint, app.settings.ollama.keep_alive
                        )),
                ),
        )
        .child(divider_h())
        .child(
            v_flex()
                .gap(px(4.))
                .child(section_label("Global hotkeys"))
                .child(
                    div()
                        .text_size(px(12.))
                        .text_color(rgb(TEXT_MUTED))
                        .child("Ctrl+Shift+F: Scan fight · Ctrl+Shift+M: Scan HDV · Ctrl+Shift+H: Toggle HUD"),
                ),
        )
        .into_any_element()
}
