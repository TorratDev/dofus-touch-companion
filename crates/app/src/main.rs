mod state;
mod theme;
mod views;

use std::sync::Arc;

use core::vision::WarmupState;
use gpui::{
    App, AppContext as _, Bounds, Context, InteractiveElement as _, IntoElement, ParentElement as _,
    Render, StatefulInteractiveElement as _, Styled as _, Window, WindowBounds, WindowOptions, div,
    prelude::FluentBuilder as _, px, rgb, size,
};
use gpui_component::button::{Button, ButtonVariants as _};
use gpui_component::{Root, Sizable as _, Theme, ThemeMode, h_flex, v_flex};

use state::{CompanionApp, Drawer, Tab};
use theme::{
    ACCENT, BG_CANVAS, BG_ELEVATED, BG_SURFACE, BORDER_SUBTLE, SEMANTIC_AMBER, SEMANTIC_GREEN,
    SEMANTIC_RED, TEXT_MUTED, TEXT_PRIMARY,
};

impl Render for CompanionApp {
    fn render(&mut self, window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let stage_bounds = self.compute_stage_bounds(window);
        self.sync_embedded_bounds(stage_bounds);

        let attached = self.embedded.is_some();
        let emu_running = self.emu_status.state == "running";
        let emu_booting = self.emu_status.state == "booting";

        let (emu_dot_color, emu_label) = if emu_running {
            (SEMANTIC_GREEN, "Emu: Running")
        } else if emu_booting {
            (SEMANTIC_AMBER, "Emu: Booting")
        } else {
            (TEXT_MUTED, "Emu: Stopped")
        };

        let (ai_color, ai_label) = match &self.warmup_state {
            WarmupState::Idle => (TEXT_MUTED, "AI: Idle".to_string()),
            WarmupState::StartingService => (SEMANTIC_AMBER, "AI: Starting".to_string()),
            WarmupState::WarmingModel => (SEMANTIC_AMBER, "AI: Warming".to_string()),
            WarmupState::Ready(_) => (SEMANTIC_GREEN, "AI: Ready".to_string()),
            WarmupState::Error(_) => (SEMANTIC_RED, "AI: Error".to_string()),
        };

        let panel_w = self.settings.panel_width.clamp(340.0, 720.0);

        v_flex()
            .size_full()
            .bg(rgb(BG_CANVAS))
            .text_color(rgb(TEXT_PRIMARY))
            .child(
                // Top bar (36px)
                h_flex()
                    .h(px(36.))
                    .w_full()
                    .px(px(12.))
                    .gap(px(10.))
                    .items_center()
                    .justify_between()
                    .bg(rgb(BG_SURFACE))
                    .border_b_1()
                    .border_color(rgb(BORDER_SUBTLE))
                    .child(
                        h_flex()
                            .gap(px(10.))
                            .items_center()
                            .child(
                                div()
                                    .id("top-profile")
                                    .cursor_pointer()
                                    .text_size(px(13.))
                                    .font_weight(gpui::FontWeight::MEDIUM)
                                    .on_click(cx.listener(|this, _, _, cx| {
                                        this.active_drawer = Some(Drawer::Settings);
                                        this.panel_open = true;
                                        cx.notify();
                                    }))
                                    .child(format!(
                                        "{} · {} Lv {} · {}",
                                        self.active_profile.name,
                                        self.active_profile.class,
                                        self.active_profile.level,
                                        self.active_profile.server
                                    )),
                            )
                            .when(!self.status_banner.is_empty(), |el| {
                                el.child(
                                    div()
                                        .text_size(px(11.))
                                        .text_color(rgb(TEXT_MUTED))
                                        .child(self.status_banner.clone()),
                                )
                            }),
                    )
                    .child(
                        h_flex()
                            .gap(px(10.))
                            .items_center()
                            .child(
                                div()
                                    .text_size(px(12.))
                                    .text_color(rgb(emu_dot_color))
                                    .child(emu_label),
                            )
                            .child(
                                div()
                                    .id("top-ai-status")
                                    .cursor_pointer()
                                    .text_size(px(12.))
                                    .text_color(rgb(ai_color))
                                    .on_click(cx.listener(|this, _, _, cx| {
                                        this.start_warmup_task(cx);
                                    }))
                                    .child(ai_label),
                            )
                            .child(
                                Button::new("top-pin")
                                    .ghost()
                                    .xsmall()
                                    .label(if self.settings.always_on_top {
                                        "Pin: ON"
                                    } else {
                                        "Pin"
                                    })
                                    .on_click(cx.listener(|this, _, _, cx| {
                                        this.toggle_always_on_top(cx);
                                    })),
                            )
                            .child(
                                Button::new("top-hud")
                                    .ghost()
                                    .xsmall()
                                    .label(if self.panel_open { "HUD: ON" } else { "HUD" })
                                    .on_click(cx.listener(|this, _, window, cx| {
                                        this.toggle_panel(window, cx);
                                    })),
                            ),
                    ),
            )
            .child(
                // Main body: Left 16:9 stage + Right HUD panel + Right icon rail
                h_flex()
                    .flex_1()
                    .w_full()
                    .min_h_0()
                    .child(
                        // Left stage (emulator HWND renders over this area when attached)
                        v_flex()
                            .flex_1()
                            .h_full()
                            .bg(rgb(BG_CANVAS))
                            .items_center()
                            .justify_center()
                            .when(!attached, |el| {
                                el.child(
                                    v_flex()
                                        .gap(px(10.))
                                        .items_center()
                                        .px(px(24.))
                                        .child(
                                            div()
                                                .text_size(px(15.))
                                                .font_weight(gpui::FontWeight::MEDIUM)
                                                .child("Dofus Touch Emulator"),
                                        )
                                        .child(
                                            div()
                                                .text_size(px(12.))
                                                .text_color(rgb(TEXT_MUTED))
                                                .child(if emu_running || emu_booting {
                                                    "Emulator is running — click Attach to embed it here."
                                                } else if self.preflight.ok {
                                                    "Prerequisites ready. Start the emulator to play inside this window."
                                                } else {
                                                    "Check System preflight in the Play tab to complete setup."
                                                }),
                                        )
                                        .child(
                                            Button::new("stage-primary-btn")
                                                .primary()
                                                .small()
                                                .label(if emu_running || emu_booting {
                                                    "Attach emulator"
                                                } else {
                                                    "Start emulator"
                                                })
                                                .on_click(cx.listener(
                                                    move |this, _, window, cx| {
                                                        if emu_running || emu_booting {
                                                            this.toggle_attach(window, cx);
                                                        } else {
                                                            this.start_emulator(cx);
                                                        }
                                                    },
                                                )),
                                        ),
                                )
                            }),
                    )
                    .when(self.panel_open, |el| {
                        el.child(
                            // Right HUD panel (strictly contained here to avoid Win32 airspace issues)
                            v_flex()
                                .w(px(panel_w))
                                .h_full()
                                .bg(rgb(BG_SURFACE))
                                .border_l_1()
                                .border_color(rgb(BORDER_SUBTLE))
                                .when(self.confirm_close_open, |panel| {
                                    panel.child(
                                        v_flex()
                                            .p(px(12.))
                                            .gap(px(8.))
                                            .bg(rgb(BG_ELEVATED))
                                            .border_b_1()
                                            .border_color(rgb(SEMANTIC_AMBER))
                                            .child(
                                                div()
                                                    .text_size(px(12.))
                                                    .font_weight(gpui::FontWeight::MEDIUM)
                                                    .child("Emulator is still running. Stop it and exit?"),
                                            )
                                            .child(
                                                h_flex()
                                                    .gap(px(8.))
                                                    .child(
                                                        Button::new("quit-stop-emu")
                                                            .primary()
                                                            .xsmall()
                                                            .label("Stop emulator & exit")
                                                            .on_click(cx.listener(
                                                                |this, _, _, cx| {
                                                                    this.confirm_quit(true, cx);
                                                                },
                                                            )),
                                                    )
                                                    .child(
                                                        Button::new("quit-keep-emu")
                                                            .ghost()
                                                            .xsmall()
                                                            .label("Exit only")
                                                            .on_click(cx.listener(
                                                                |this, _, _, cx| {
                                                                    this.confirm_quit(false, cx);
                                                                },
                                                            )),
                                                    )
                                                    .child(
                                                        Button::new("quit-cancel")
                                                            .ghost()
                                                            .xsmall()
                                                            .label("Cancel")
                                                            .on_click(cx.listener(
                                                                |this, _, _, cx| {
                                                                    this.confirm_close_open = false;
                                                                    cx.notify();
                                                                },
                                                            )),
                                                    ),
                                            ),
                                    )
                                })
                                .child(
                                    // Panel header
                                    h_flex()
                                        .px(px(14.))
                                        .py(px(10.))
                                        .border_b_1()
                                        .border_color(rgb(BORDER_SUBTLE))
                                        .justify_between()
                                        .items_center()
                                        .child(
                                            div()
                                                .text_size(px(16.))
                                                .font_weight(gpui::FontWeight::SEMIBOLD)
                                                .child(match self.active_drawer {
                                                    Some(Drawer::Captures) => "Captures",
                                                    Some(Drawer::Settings) => "Settings",
                                                    None => self.active_tab.title(),
                                                }),
                                        )
                                        .when(self.active_drawer.is_some(), |hdr| {
                                            hdr.child(
                                                Button::new("panel-close-drawer")
                                                    .ghost()
                                                    .xsmall()
                                                    .label("Close")
                                                    .on_click(cx.listener(|this, _, _, cx| {
                                                        this.active_drawer = None;
                                                        cx.notify();
                                                    })),
                                            )
                                        }),
                                )
                                .child(
                                    // Scrollable panel body
                                    div()
                                        .id("panel-scroll-body")
                                        .flex_1()
                                        .min_h_0()
                                        .overflow_y_scroll()
                                        .p(px(14.))
                                        .child(match self.active_drawer {
                                            Some(Drawer::Captures) => views::drawers::render_captures(self, cx),
                                            Some(Drawer::Settings) => views::drawers::render_settings(self, cx),
                                            None => match self.active_tab {
                                                Tab::Play => views::play::render_play(self, cx),
                                                Tab::Prices => views::prices::render_prices(self, cx),
                                                Tab::Economy => views::economy::render_economy(self, cx),
                                                Tab::Fight => views::fight::render_fight(self, cx),
                                                Tab::Plan => views::plan::render_plan(self, cx),
                                                Tab::Build => views::build::render_build(self, cx),
                                            },
                                        }),
                                ),
                        )
                    })
                    .child(
                        // Right icon rail (48px)
                        v_flex()
                            .w(px(48.))
                            .h_full()
                            .bg(rgb(BG_SURFACE))
                            .border_l_1()
                            .border_color(rgb(BORDER_SUBTLE))
                            .py(px(8.))
                            .justify_between()
                            .items_center()
                            .child(
                                v_flex()
                                    .gap(px(4.))
                                    .items_center()
                                    .children(Tab::ALL.into_iter().map(|tab| {
                                        let active =
                                            self.active_drawer.is_none() && self.active_tab == tab;
                                        div()
                                            .id(tab.title())
                                            .w(px(36.))
                                            .h(px(36.))
                                            .rounded(px(6.))
                                            .flex()
                                            .items_center()
                                            .justify_center()
                                            .cursor_pointer()
                                            .text_size(px(14.))
                                            .bg(rgb(if active { BG_ELEVATED } else { BG_SURFACE }))
                                            .text_color(rgb(if active {
                                                ACCENT
                                            } else {
                                                TEXT_MUTED
                                            }))
                                            .hover(|s| s.bg(rgb(BG_ELEVATED)))
                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                this.active_tab = tab;
                                                this.active_drawer = None;
                                                this.panel_open = true;
                                                cx.notify();
                                            }))
                                            .child(tab.rail_label())
                                    })),
                            )
                            .child(
                                v_flex()
                                    .gap(px(4.))
                                    .items_center()
                                    .children([
                                        (Drawer::Captures, "Captures", "📷"),
                                        (Drawer::Settings, "Settings", "⚙"),
                                    ]
                                    .into_iter()
                                    .map(|(drawer, name, icon)| {
                                        let active = self.active_drawer == Some(drawer);
                                        div()
                                            .id(name)
                                            .w(px(36.))
                                            .h(px(36.))
                                            .rounded(px(6.))
                                            .flex()
                                            .items_center()
                                            .justify_center()
                                            .cursor_pointer()
                                            .text_size(px(14.))
                                            .bg(rgb(if active {
                                                BG_ELEVATED
                                            } else {
                                                BG_SURFACE
                                            }))
                                            .text_color(rgb(if active {
                                                ACCENT
                                            } else {
                                                TEXT_MUTED
                                            }))
                                            .hover(|s| s.bg(rgb(BG_ELEVATED)))
                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                this.active_drawer =
                                                    if this.active_drawer == Some(drawer) {
                                                        None
                                                    } else {
                                                        Some(drawer)
                                                    };
                                                this.panel_open = true;
                                                cx.notify();
                                            }))
                                            .child(icon)
                                    })),
                            ),
                    ),
            )
    }
}

fn main() {
    let tokio_rt = Arc::new(
        tokio::runtime::Builder::new_multi_thread()
            .enable_all()
            .build()
            .expect("failed to start tokio runtime"),
    );

    gpui_platform::application()
        .with_quit_mode(gpui::QuitMode::LastWindowClosed)
        .run(move |cx: &mut App| {
            gpui_component::init(cx);
            Theme::change(ThemeMode::Dark, None, cx);

            let bounds = Bounds::centered(None, size(px(1360.), px(780.)), cx);
            let rt = tokio_rt.clone();
            let opening = cx.open_window(
                WindowOptions {
                    window_bounds: Some(WindowBounds::Windowed(bounds)),
                    titlebar: Some(gpui::TitlebarOptions {
                        title: Some("Dofus Touch Companion".into()),
                        ..Default::default()
                    }),
                    ..Default::default()
                },
                move |window, cx| {
                    let view = cx.new(|cx| CompanionApp::new(rt, window, cx));
                    cx.new(|cx| Root::new(view, window, cx))
                },
            );
            cx.spawn(async move |cx| {
                if let Err(err) = opening.await {
                    eprintln!("Failed to open GPUI window: {err:#}");
                    cx.update(|cx| cx.quit());
                }
            })
            .detach();
        });
}
