use std::collections::{HashMap, HashSet};
use std::path::PathBuf;
use std::sync::Arc;
use std::time::Duration;

use core::build::{
    ShoppingList, UpgradeCandidate, find_upgrades, price_my_build,
    slots_from_equipment_extraction,
};
use core::captures::{CaptureItem, CapturesManager, DEFAULT_MAX_UNPINNED};
use core::data::Catalogs;
use core::economy::{
    CraftAnalysis, FarmSpotRank, HdvStagedRow, PriceCheckItem, PriceEntry, analyze_crafts,
    build_price_map, list_price_entries, price_check_checklist, rank_farm_spots,
    stage_hdv_extraction,
};
use core::emu::{EmuManager, EmuStatus, PreflightReport};
use core::fight::{MonsterCard, cards_from_extraction, search_monsters};
use core::planner::{MilestoneView, ask_coach, build_coach_prompt, build_milestones};
use core::profile::ProfileService;
use core::store::{AppSettings, FarmSession, GoalBuild, Profile, Store};
use core::vision::{OllamaLifecycle, VisionClient, WarmupState};
use gpui::{AppContext as _, Context, Entity, SharedString, Window};
use gpui_component::input::InputState;
use platform::{EmbeddedWindow, HotkeyAction, HotkeyManager};
use raw_window_handle::{HasWindowHandle, RawWindowHandle};

#[derive(Clone, Copy, PartialEq, Eq)]
pub enum Tab {
    Play,
    Prices,
    Economy,
    Fight,
    Plan,
    Build,
}

impl Tab {
    pub const ALL: [Tab; 6] = [
        Tab::Play,
        Tab::Prices,
        Tab::Economy,
        Tab::Fight,
        Tab::Plan,
        Tab::Build,
    ];

    pub fn title(self) -> &'static str {
        match self {
            Tab::Play => "Play",
            Tab::Prices => "Prices",
            Tab::Economy => "Economy",
            Tab::Fight => "Fight",
            Tab::Plan => "Plan",
            Tab::Build => "Build",
        }
    }

    pub fn rail_label(self) -> &'static str {
        match self {
            Tab::Play => "▶",
            Tab::Prices => "$",
            Tab::Economy => "📊",
            Tab::Fight => "⚔",
            Tab::Plan => "🗺",
            Tab::Build => "🛡",
        }
    }
}

#[derive(Clone, Copy, PartialEq, Eq)]
pub enum Drawer {
    Captures,
    Settings,
}

#[derive(Clone, Copy, PartialEq, Eq)]
pub enum SettingsSubTab {
    Characters,
    Ollama,
    HudCrop,
}

#[derive(Clone, Copy, PartialEq, Eq)]
pub enum PriceFilter {
    All,
    Stale,
    Checklist,
}

#[derive(Clone, Copy, PartialEq, Eq)]
pub enum EconomySubTab {
    Craft,
    Farm,
}

#[derive(Clone, Copy, PartialEq, Eq)]
pub enum BuildSubTab {
    Equipment,
    Shopping,
    Upgrades,
    Templates,
}

pub struct CompanionApp {
    pub tokio_rt: Arc<tokio::runtime::Runtime>,
    pub catalogs: Arc<Catalogs>,
    pub store: Store,
    pub profiles_svc: ProfileService,
    pub emu: EmuManager,
    pub captures_mgr: CapturesManager,
    pub ollama_lifecycle: OllamaLifecycle,
    pub _hotkeys: Option<HotkeyManager>,

    pub host_hwnd: isize,
    pub embedded: Option<EmbeddedWindow>,
    pub last_stage_bounds: Option<(i32, i32, i32, i32)>,
    pub auto_attach_pending: bool,
    pub confirm_close_open: bool,

    // Core loaded state
    pub profiles: Vec<Profile>,
    pub active_profile: Profile,
    pub settings: AppSettings,
    pub preflight: PreflightReport,
    pub emu_status: EmuStatus,
    pub warmup_state: WarmupState,
    pub status_banner: SharedString,

    // Navigation & layout
    pub active_tab: Tab,
    pub active_drawer: Option<Drawer>,
    pub settings_subtab: SettingsSubTab,
    pub panel_open: bool,

    // Prices & HDV
    pub price_entries: Vec<PriceEntry>,
    pub price_checklist: Vec<PriceCheckItem>,
    pub price_filter: PriceFilter,
    pub hdv_staged: Vec<HdvStagedRow>,
    pub hdv_busy: bool,
    pub price_search_input: Entity<InputState>,
    pub manual_item_input: Entity<InputState>,
    pub manual_unit_input: Entity<InputState>,
    pub manual_x10_input: Entity<InputState>,
    pub manual_x100_input: Entity<InputState>,

    // Economy & Farm timer
    pub economy_tab: EconomySubTab,
    pub craft_only_professions: bool,
    pub craft_within_budget: bool,
    pub craft_results: Vec<CraftAnalysis>,
    pub farm_ranks: Vec<FarmSpotRank>,
    pub farm_sessions: Vec<FarmSession>,
    pub farm_timer_running: bool,
    pub farm_timer_secs: i64,
    pub farm_fights_done: i32,
    pub selected_farm_spot: String,

    // Fight
    pub dungeon_mode: bool,
    pub fight_busy: bool,
    pub fight_cards: Vec<MonsterCard>,
    pub boss_notes: HashMap<String, String>,
    pub fight_search_input: Entity<InputState>,
    pub boss_note_input: Entity<InputState>,
    pub selected_boss_id: String,

    // Plan & Coach
    pub milestones: Vec<MilestoneView>,
    pub done_tasks: HashSet<(String, String)>,
    pub coach_busy: bool,
    pub coach_reply: SharedString,

    // Build
    pub build_tab: BuildSubTab,
    pub builds: Vec<GoalBuild>,
    pub active_build_id: i64,
    pub shopping_list: ShoppingList,
    pub upgrades: Vec<UpgradeCandidate>,
    pub build_busy: bool,
    pub build_name_input: Entity<InputState>,

    // Captures & Settings inputs
    pub captures: Vec<CaptureItem>,
    pub char_name_input: Entity<InputState>,
    pub char_class_input: Entity<InputState>,
    pub char_level_input: Entity<InputState>,
    pub char_server_input: Entity<InputState>,
    pub char_budget_input: Entity<InputState>,
    pub ollama_endpoint_input: Entity<InputState>,
    pub ollama_model_input: Entity<InputState>,
    pub ollama_keepalive_input: Entity<InputState>,
    pub crop_x_input: Entity<InputState>,
    pub crop_y_input: Entity<InputState>,
    pub crop_w_input: Entity<InputState>,
    pub crop_h_input: Entity<InputState>,
}

impl CompanionApp {
    pub fn new(
        tokio_rt: Arc<tokio::runtime::Runtime>,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) -> Self {
        let data_dir = PathBuf::from("data");
        let catalogs = Arc::new(
            Catalogs::load_from_dir(&data_dir).unwrap_or_else(|e| {
                eprintln!("Warning: failed to load data catalogs: {e}");
                Catalogs {
                    game_data: Default::default(),
                    milestones: Default::default(),
                    build_templates: Default::default(),
                    class_guides: Default::default(),
                    fight_tactics: Default::default(),
                }
            }),
        );
        let store = Store::open(&data_dir.join("companion.db")).expect("open sqlite store");
        let profiles_svc = ProfileService::new(store.clone());
        let active_profile = profiles_svc.active_profile().unwrap_or_default();
        let profiles = profiles_svc.list_profiles().unwrap_or_default();
        let settings = profiles_svc.settings().unwrap_or_default();

        let shots_dir = PathBuf::from("screenshots");
        let emu = EmuManager::detect(shots_dir.clone());
        let captures_mgr = CapturesManager::new(shots_dir, store.clone());
        let _ = captures_mgr.prune(DEFAULT_MAX_UNPINNED);

        let preflight = emu.preflight();
        let emu_status = emu.status();
        let host_hwnd = extract_hwnd(window).unwrap_or(0);
        if settings.always_on_top && host_hwnd != 0 {
            platform::set_always_on_top(host_hwnd, true);
        }

        let ollama_lifecycle = OllamaLifecycle::new();

        // Hotkeys -> unbounded tokio channel -> GPUI loop
        let (hk_tx, mut hk_rx) = tokio::sync::mpsc::unbounded_channel::<HotkeyAction>();
        let hotkeys = HotkeyManager::start(Arc::new(move |action| {
            let _ = hk_tx.send(action);
        }))
        .ok();

        let mut app = Self {
            tokio_rt: tokio_rt.clone(),
            catalogs,
            store,
            profiles_svc,
            emu,
            captures_mgr,
            ollama_lifecycle,
            _hotkeys: hotkeys,
            host_hwnd,
            embedded: None,
            last_stage_bounds: None,
            auto_attach_pending: false,
            confirm_close_open: false,
            profiles,
            active_profile: active_profile.clone(),
            settings: settings.clone(),
            preflight,
            emu_status,
            warmup_state: WarmupState::Idle,
            status_banner: SharedString::default(),
            active_tab: Tab::Play,
            active_drawer: None,
            settings_subtab: SettingsSubTab::Characters,
            panel_open: true,
            price_entries: Vec::new(),
            price_checklist: Vec::new(),
            price_filter: PriceFilter::All,
            hdv_staged: Vec::new(),
            hdv_busy: false,
            price_search_input: cx.new(|cx| InputState::new(window, cx).placeholder("Filter items...")),
            manual_item_input: cx.new(|cx| InputState::new(window, cx).placeholder("Item name")),
            manual_unit_input: cx.new(|cx| InputState::new(window, cx).placeholder("Unit")),
            manual_x10_input: cx.new(|cx| InputState::new(window, cx).placeholder("x10")),
            manual_x100_input: cx.new(|cx| InputState::new(window, cx).placeholder("x100")),
            economy_tab: EconomySubTab::Craft,
            craft_only_professions: false,
            craft_within_budget: false,
            craft_results: Vec::new(),
            farm_ranks: Vec::new(),
            farm_sessions: Vec::new(),
            farm_timer_running: false,
            farm_timer_secs: 0,
            farm_fights_done: 0,
            selected_farm_spot: String::new(),
            dungeon_mode: false,
            fight_busy: false,
            fight_cards: Vec::new(),
            boss_notes: HashMap::new(),
            fight_search_input: cx.new(|cx| InputState::new(window, cx).placeholder("Search monster or zone...")),
            boss_note_input: cx.new(|cx| InputState::new(window, cx).placeholder("Personal tactic note for selected monster...")),
            selected_boss_id: String::new(),
            milestones: Vec::new(),
            done_tasks: HashSet::new(),
            coach_busy: false,
            coach_reply: SharedString::default(),
            build_tab: BuildSubTab::Equipment,
            builds: Vec::new(),
            active_build_id: 0,
            shopping_list: ShoppingList::default(),
            upgrades: Vec::new(),
            build_busy: false,
            build_name_input: cx.new(|cx| InputState::new(window, cx).placeholder("New build name")),
            captures: Vec::new(),
            char_name_input: cx.new(|cx| InputState::new(window, cx).placeholder("Name").default_value(&active_profile.name)),
            char_class_input: cx.new(|cx| InputState::new(window, cx).placeholder("Class").default_value(&active_profile.class)),
            char_level_input: cx.new(|cx| InputState::new(window, cx).placeholder("Level").default_value(active_profile.level.to_string())),
            char_server_input: cx.new(|cx| InputState::new(window, cx).placeholder("Server").default_value(&active_profile.server)),
            char_budget_input: cx.new(|cx| InputState::new(window, cx).placeholder("Budget kamas").default_value(active_profile.budget_kamas.to_string())),
            ollama_endpoint_input: cx.new(|cx| InputState::new(window, cx).placeholder("http://127.0.0.1:11434").default_value(&settings.ollama.endpoint)),
            ollama_model_input: cx.new(|cx| InputState::new(window, cx).placeholder("qwen3-vl:8b").default_value(&settings.ollama.vision_model)),
            ollama_keepalive_input: cx.new(|cx| InputState::new(window, cx).placeholder("10m").default_value(&settings.ollama.keep_alive)),
            crop_x_input: cx.new(|cx| InputState::new(window, cx).default_value(format!("{:.2}", settings.hdv_crop.x))),
            crop_y_input: cx.new(|cx| InputState::new(window, cx).default_value(format!("{:.2}", settings.hdv_crop.y))),
            crop_w_input: cx.new(|cx| InputState::new(window, cx).default_value(format!("{:.2}", settings.hdv_crop.w))),
            crop_h_input: cx.new(|cx| InputState::new(window, cx).default_value(format!("{:.2}", settings.hdv_crop.h))),
        };

        app.reload_domain_state();

        // Intercept window close when emulator is active
        let entity_for_close = cx.entity().clone();
        window.on_window_should_close(cx, move |_window, cx| {
            let emu_active = entity_for_close.read(cx).is_emu_active();
            if emu_active {
                entity_for_close.update(cx, |this, cx| {
                    this.confirm_close_open = true;
                    cx.notify();
                });
                false
            } else {
                true
            }
        });

        // 1. Background Ollama auto-start + warmup
        app.start_warmup_task(cx);

        // 2. Background Emulator status watcher + farm timer tick
        cx.spawn(async move |this, cx| {
            loop {
                cx.background_executor().timer(Duration::from_secs(1)).await;
                let ok = this.update(cx, |state, cx| {
                    if state.farm_timer_running {
                        state.farm_timer_secs += 1;
                        cx.notify();
                    }
                });
                if ok.is_err() {
                    break;
                }
            }
        })
        .detach();

        let emu_clone = app.emu.clone();
        let rt_emu = tokio_rt.clone();
        cx.spawn(async move |this, cx| {
            loop {
                let (tx, rx) = tokio::sync::oneshot::channel();
                let e = emu_clone.clone();
                rt_emu.spawn_blocking(move || {
                    let _ = tx.send(e.status());
                });
                if let Ok(st) = rx.await {
                    let res = this.update(cx, |state, cx| {
                        let changed = state.emu_status.state != st.state
                            || state.emu_status.installed != st.installed
                            || state.emu_status.error != st.error;
                        state.emu_status = st;
                        if state.auto_attach_pending
                            && state.embedded.is_none()
                            && (state.emu_status.state == "running"
                                || state.emu_status.state == "booting")
                        {
                            if let Some(child_hwnd) = platform::find_emulator_hwnd(state.host_hwnd)
                            {
                                if let Ok(emb) = platform::embed_window(state.host_hwnd, child_hwnd)
                                {
                                    state.embedded = Some(emb);
                                    state.last_stage_bounds = None;
                                    state.auto_attach_pending = false;
                                }
                            }
                        }
                        if changed {
                            cx.notify();
                        }
                    });
                    if res.is_err() {
                        break;
                    }
                }
                cx.background_executor().timer(Duration::from_secs(2)).await;
            }
        })
        .detach();

        // 3. Global hotkey listener loop
        cx.spawn(async move |this, cx| {
            while let Some(action) = hk_rx.recv().await {
                let res = this.update(cx, |state, cx| {
                    match action {
                        HotkeyAction::ToggleHud => {
                            state.panel_open = !state.panel_open;
                            state.last_stage_bounds = None;
                            cx.notify();
                        }
                        HotkeyAction::MarketScan => {
                            state.panel_open = true;
                            state.active_drawer = None;
                            state.active_tab = Tab::Prices;
                            state.capture_and_scan_hdv(cx);
                        }
                        HotkeyAction::FightScan => {
                            state.panel_open = true;
                            state.active_drawer = None;
                            state.active_tab = Tab::Fight;
                            state.capture_and_scan_fight(cx);
                        }
                    }
                });
                if res.is_err() {
                    break;
                }
            }
        })
        .detach();

        app
    }

    pub fn is_emu_active(&self) -> bool {
        self.embedded.is_some()
            || self.emu_status.state == "running"
            || self.emu_status.state == "booting"
    }

    pub fn reload_domain_state(&mut self) {
        let obs = self
            .store
            .latest_prices(&self.active_profile.server)
            .unwrap_or_default();
        self.price_entries = list_price_entries(&obs);
        let price_map = build_price_map(&obs);

        self.builds = self
            .store
            .list_builds(self.active_profile.id)
            .unwrap_or_default();
        if self.active_build_id == 0
            || !self.builds.iter().any(|b| b.id == self.active_build_id)
        {
            self.active_build_id = self.builds.first().map(|b| b.id).unwrap_or(0);
        }

        self.price_checklist =
            price_check_checklist(&self.catalogs.game_data, &price_map, &self.builds);
        self.craft_results = analyze_crafts(
            &self.catalogs.game_data,
            &price_map,
            &self.active_profile,
            1,
            self.craft_only_professions,
            self.craft_within_budget,
        );

        self.farm_sessions = self
            .store
            .list_farm_sessions(self.active_profile.id)
            .unwrap_or_default();
        self.farm_ranks = rank_farm_spots(
            &self.catalogs.game_data,
            &price_map,
            &self.active_profile,
            &self.farm_sessions,
        );
        if self.selected_farm_spot.is_empty() {
            if let Some(first) = self.farm_ranks.first() {
                self.selected_farm_spot = first.zone_id.clone();
            }
        }

        self.done_tasks = self
            .store
            .list_done_tasks(self.active_profile.id)
            .unwrap_or_default();
        self.milestones =
            build_milestones(&self.catalogs, &self.active_profile, &self.done_tasks);

        self.boss_notes = self
            .store
            .list_boss_notes(self.active_profile.id)
            .unwrap_or_default();
        if self.fight_cards.is_empty() {
            self.fight_cards = search_monsters("", &self.catalogs, &self.boss_notes, 15);
        }

        self.recompute_build_views(&price_map);
        self.captures = self.captures_mgr.list().unwrap_or_default();
    }

    pub fn recompute_build_views(&mut self, price_map: &HashMap<String, PriceEntry>) {
        if let Some(b) = self.active_build().cloned() {
            self.shopping_list = price_my_build(&b, &self.catalogs.game_data, price_map);
            self.upgrades = find_upgrades(
                &b,
                &self.active_profile,
                &self.catalogs.game_data,
                price_map,
                3,
            );
        } else {
            self.shopping_list = ShoppingList::default();
            self.upgrades.clear();
        }
    }

    pub fn active_build(&self) -> Option<&GoalBuild> {
        self.builds.iter().find(|b| b.id == self.active_build_id)
    }

    pub fn compute_stage_bounds(&self, window: &Window) -> (i32, i32, i32, i32) {
        let viewport = window.viewport_size();
        let scale = window.scale_factor();
        let top_h: f32 = 36.0;
        let right_w: f32 = if self.panel_open {
            self.settings.panel_width.clamp(340.0, 720.0) + 48.0
        } else {
            48.0
        };

        let vw: f32 = viewport.width.into();
        let vh: f32 = viewport.height.into();
        let stage_w = ((vw - right_w).max(0.0) * scale).round() as i32;
        let stage_h = ((vh - top_h).max(0.0) * scale).round() as i32;
        (0, (top_h * scale).round() as i32, stage_w, stage_h)
    }

    pub fn sync_embedded_bounds(&mut self, bounds: (i32, i32, i32, i32)) {
        if let Some(ref emb) = self.embedded {
            if self.last_stage_bounds != Some(bounds) {
                emb.set_bounds(bounds.0, bounds.1, bounds.2, bounds.3);
                self.last_stage_bounds = Some(bounds);
            }
        }
    }

    pub fn start_warmup_task(&mut self, cx: &mut Context<Self>) {
        let cfg = self.settings.ollama.clone();
        let lifecycle = self.ollama_lifecycle.clone();
        let (tx, mut rx) = tokio::sync::mpsc::unbounded_channel::<WarmupState>();

        self.tokio_rt.spawn(async move {
            let client = VisionClient::new(cfg);
            let _ = client
                .ensure_and_prewarm(&lifecycle, |st| {
                    let _ = tx.send(st);
                })
                .await;
        });

        cx.spawn(async move |this, cx| {
            while let Some(st) = rx.recv().await {
                let res = this.update(cx, |state, cx| {
                    state.warmup_state = st;
                    cx.notify();
                });
                if res.is_err() {
                    break;
                }
            }
        })
        .detach();
    }

    pub fn start_emulator(&mut self, cx: &mut Context<Self>) {
        let emu = self.emu.clone();
        self.auto_attach_pending = true;
        self.status_banner = "Starting Android Emulator...".into();
        let (tx, rx) = tokio::sync::oneshot::channel();
        self.tokio_rt.spawn_blocking(move || {
            let _ = tx.send(emu.start());
        });
        cx.spawn(async move |this, cx| {
            if let Ok(res) = rx.await {
                let _ = this.update(cx, |state, cx| {
                    match res {
                        Ok(()) => {
                            state.status_banner = "Emulator booting (will auto-embed)...".into();
                        }
                        Err(e) => {
                            state.auto_attach_pending = false;
                            state.status_banner = format!("Start failed: {e}").into();
                        }
                    }
                    cx.notify();
                });
            }
        })
        .detach();
        cx.notify();
    }

    pub fn stop_emulator(&mut self, cx: &mut Context<Self>) {
        if let Some(mut emb) = self.embedded.take() {
            emb.detach();
        }
        self.last_stage_bounds = None;
        self.auto_attach_pending = false;
        let emu = self.emu.clone();
        let (tx, rx) = tokio::sync::oneshot::channel();
        self.tokio_rt.spawn_blocking(move || {
            let _ = tx.send(emu.stop());
        });
        cx.spawn(async move |this, cx| {
            if let Ok(res) = rx.await {
                let _ = this.update(cx, |state, cx| {
                    state.emu_status = state.emu.status();
                    state.status_banner = match res {
                        Ok(()) => "Emulator stopped.".into(),
                        Err(e) => format!("Stop error: {e}").into(),
                    };
                    cx.notify();
                });
            }
        })
        .detach();
    }

    pub fn toggle_attach(&mut self, window: &Window, cx: &mut Context<Self>) {
        if let Some(mut emb) = self.embedded.take() {
            emb.detach();
            self.last_stage_bounds = None;
            self.status_banner = "Emulator detached.".into();
            cx.notify();
            return;
        }
        let Some(child) = platform::find_emulator_hwnd(self.host_hwnd) else {
            self.status_banner = "No visible Android Emulator window found.".into();
            cx.notify();
            return;
        };
        match platform::embed_window(self.host_hwnd, child) {
            Ok(emb) => {
                let b = self.compute_stage_bounds(window);
                emb.set_bounds(b.0, b.1, b.2, b.3);
                self.last_stage_bounds = Some(b);
                self.embedded = Some(emb);
                self.status_banner = "Emulator embedded.".into();
            }
            Err(e) => self.status_banner = format!("Attach failed: {e}").into(),
        }
        cx.notify();
    }

    pub fn launch_game(&mut self, cx: &mut Context<Self>) {
        let emu = self.emu.clone();
        let (tx, rx) = tokio::sync::oneshot::channel();
        self.tokio_rt.spawn_blocking(move || {
            let _ = tx.send(emu.launch_game());
        });
        cx.spawn(async move |this, cx| {
            if let Ok(res) = rx.await {
                let _ = this.update(cx, |state, cx| {
                    state.status_banner = match res {
                        Ok(()) => "Launched Dofus Touch.".into(),
                        Err(e) => format!("Launch failed: {e}").into(),
                    };
                    cx.notify();
                });
            }
        })
        .detach();
    }

    pub fn open_play_store(&mut self, cx: &mut Context<Self>) {
        let emu = self.emu.clone();
        let (tx, rx) = tokio::sync::oneshot::channel();
        self.tokio_rt.spawn_blocking(move || {
            let _ = tx.send(emu.open_play_store());
        });
        cx.spawn(async move |this, cx| {
            if let Ok(res) = rx.await {
                let _ = this.update(cx, |state, cx| {
                    state.status_banner = match res {
                        Ok(()) => "Opened Play Store.".into(),
                        Err(e) => format!("Play Store error: {e}").into(),
                    };
                    cx.notify();
                });
            }
        })
        .detach();
    }

    pub fn take_screenshot_only(&mut self, cx: &mut Context<Self>) {
        let emu = self.emu.clone();
        let (tx, rx) = tokio::sync::oneshot::channel();
        self.tokio_rt.spawn_blocking(move || {
            let _ = tx.send(emu.take_screenshot(""));
        });
        cx.spawn(async move |this, cx| {
            if let Ok(res) = rx.await {
                let _ = this.update(cx, |state, cx| {
                    match res {
                        Ok(name) => {
                            state.captures = state.captures_mgr.list().unwrap_or_default();
                            state.status_banner = format!("Saved {name}").into();
                        }
                        Err(e) => state.status_banner = format!("Screenshot failed: {e}").into(),
                    }
                    cx.notify();
                });
            }
        })
        .detach();
    }

    pub fn capture_and_scan_hdv(&mut self, cx: &mut Context<Self>) {
        if self.hdv_busy {
            return;
        }
        self.hdv_busy = true;
        self.status_banner = "Capturing & scanning HDV...".into();
        let emu = self.emu.clone();
        let cfg = self.settings.ollama.clone();
        let crop = self.settings.hdv_crop;
        let gd = self.catalogs.clone();

        let (tx, rx) = tokio::sync::oneshot::channel();
        self.tokio_rt.spawn(async move {
            let res: core::Result<Vec<HdvStagedRow>> = async {
                let shots_dir = emu.shots_dir.clone();
                let filename = tokio::task::spawn_blocking(move || emu.take_screenshot("market"))
                    .await
                    .map_err(|e| core::CoreError::Message(e.to_string()))??;
                let bytes = std::fs::read(shots_dir.join(&filename))?;
                let client = VisionClient::new(cfg);
                let ext = client.extract_hdv(&bytes, crop).await?;
                Ok(stage_hdv_extraction(&ext, &gd.game_data))
            }
            .await;
            let _ = tx.send(res);
        });

        cx.spawn(async move |this, cx| {
            if let Ok(res) = rx.await {
                let _ = this.update(cx, |state, cx| {
                    state.hdv_busy = false;
                    match res {
                        Ok(rows) => {
                            state.status_banner =
                                format!("HDV scan staged {} items.", rows.len()).into();
                            state.hdv_staged.extend(rows);
                            state.captures = state.captures_mgr.list().unwrap_or_default();
                        }
                        Err(e) => state.status_banner = format!("HDV scan error: {e}").into(),
                    }
                    cx.notify();
                });
            }
        })
        .detach();
        cx.notify();
    }

    pub fn capture_and_scan_fight(&mut self, cx: &mut Context<Self>) {
        if self.fight_busy {
            return;
        }
        self.fight_busy = true;
        self.status_banner = "Capturing & scanning fight...".into();
        let emu = self.emu.clone();
        let cfg = self.settings.ollama.clone();
        let ka = if self.dungeon_mode {
            Some("10m".to_string())
        } else {
            None
        };
        let catalogs = self.catalogs.clone();
        let notes = self.boss_notes.clone();

        let (tx, rx) = tokio::sync::oneshot::channel();
        self.tokio_rt.spawn(async move {
            let res: core::Result<Vec<MonsterCard>> = async {
                let shots_dir = emu.shots_dir.clone();
                let filename = tokio::task::spawn_blocking(move || emu.take_screenshot("fight"))
                    .await
                    .map_err(|e| core::CoreError::Message(e.to_string()))??;
                let bytes = std::fs::read(shots_dir.join(&filename))?;
                let client = VisionClient::new(cfg);
                let ext = client.extract_fight(&bytes, ka.as_deref()).await?;
                Ok(cards_from_extraction(&ext, &catalogs, &notes))
            }
            .await;
            let _ = tx.send(res);
        });

        cx.spawn(async move |this, cx| {
            if let Ok(res) = rx.await {
                let _ = this.update(cx, |state, cx| {
                    state.fight_busy = false;
                    match res {
                        Ok(cards) => {
                            state.status_banner =
                                format!("Detected {} enemies.", cards.len()).into();
                            state.fight_cards = cards;
                            state.captures = state.captures_mgr.list().unwrap_or_default();
                        }
                        Err(e) => state.status_banner = format!("Fight scan error: {e}").into(),
                    }
                    cx.notify();
                });
            }
        })
        .detach();
        cx.notify();
    }

    pub fn scan_equipment_into_active_build(&mut self, cx: &mut Context<Self>) {
        if self.build_busy {
            return;
        }
        self.build_busy = true;
        let emu = self.emu.clone();
        let cfg = self.settings.ollama.clone();
        let gd = self.catalogs.clone();

        let (tx, rx) = tokio::sync::oneshot::channel();
        self.tokio_rt.spawn(async move {
            let res: core::Result<HashMap<String, String>> = async {
                let shots_dir = emu.shots_dir.clone();
                let filename = tokio::task::spawn_blocking(move || emu.take_screenshot(""))
                    .await
                    .map_err(|e| core::CoreError::Message(e.to_string()))??;
                let bytes = std::fs::read(shots_dir.join(&filename))?;
                let client = VisionClient::new(cfg);
                let ext = client.extract_equipment(&bytes).await?;
                Ok(slots_from_equipment_extraction(&ext, &gd.game_data))
            }
            .await;
            let _ = tx.send(res);
        });

        cx.spawn(async move |this, cx| {
            if let Ok(res) = rx.await {
                let _ = this.update(cx, |state, cx| {
                    state.build_busy = false;
                    match res {
                        Ok(slots) => {
                            let mut b = state.active_build().cloned().unwrap_or_else(|| GoalBuild {
                                profile_id: state.active_profile.id,
                                name: "Scanned Gear".into(),
                                ..Default::default()
                            });
                            for (k, v) in slots {
                                b.slots.insert(k, v);
                            }
                            if let Ok(saved) = state.store.save_build(b) {
                                state.active_build_id = saved.id;
                            }
                            state.reload_domain_state();
                            state.status_banner = "Imported gear from screenshot.".into();
                        }
                        Err(e) => state.status_banner = format!("Gear scan error: {e}").into(),
                    }
                    cx.notify();
                });
            }
        })
        .detach();
        cx.notify();
    }

    pub fn ask_local_coach(&mut self, cx: &mut Context<Self>) {
        if self.coach_busy {
            return;
        }
        self.coach_busy = true;
        let prompt = build_coach_prompt(
            &self.active_profile,
            &self.milestones,
            &self.craft_results,
            &self.farm_ranks,
        );
        let cfg = self.settings.ollama.clone();
        let (tx, rx) = tokio::sync::oneshot::channel();
        self.tokio_rt.spawn(async move {
            let client = VisionClient::new(cfg);
            let _ = tx.send(ask_coach(&client, &prompt).await);
        });
        cx.spawn(async move |this, cx| {
            if let Ok(res) = rx.await {
                let _ = this.update(cx, |state, cx| {
                    state.coach_busy = false;
                    state.coach_reply = match res {
                        Ok(text) => text.into(),
                        Err(e) => format!("Coach error: {e}").into(),
                    };
                    cx.notify();
                });
            }
        })
        .detach();
        cx.notify();
    }

    pub fn toggle_always_on_top(&mut self, cx: &mut Context<Self>) {
        self.settings.always_on_top = !self.settings.always_on_top;
        platform::set_always_on_top(self.host_hwnd, self.settings.always_on_top);
        let _ = self.profiles_svc.save_settings(&self.settings);
        cx.notify();
    }

    pub fn toggle_panel(&mut self, window: &Window, cx: &mut Context<Self>) {
        self.panel_open = !self.panel_open;
        let b = self.compute_stage_bounds(window);
        self.sync_embedded_bounds(b);
        cx.notify();
    }

    pub fn adjust_panel_width(&mut self, delta: f32, window: &Window, cx: &mut Context<Self>) {
        self.settings.panel_width = (self.settings.panel_width + delta).clamp(340.0, 720.0);
        let _ = self.profiles_svc.save_settings(&self.settings);
        let b = self.compute_stage_bounds(window);
        self.sync_embedded_bounds(b);
        cx.notify();
    }

    pub fn confirm_quit(&mut self, stop_emu: bool, cx: &mut gpui::App) {
        self.confirm_close_open = false;
        if let Some(mut emb) = self.embedded.take() {
            emb.detach();
        }
        if stop_emu {
            let _ = self.emu.stop();
        }
        self.ollama_lifecycle.shutdown();
        cx.quit();
    }
}

impl Drop for CompanionApp {
    fn drop(&mut self) {
        if let Some(mut emb) = self.embedded.take() {
            emb.detach();
        }
        self.ollama_lifecycle.shutdown();
    }
}

fn extract_hwnd(window: &Window) -> Option<isize> {
    let handle = HasWindowHandle::window_handle(window).ok()?;
    match handle.as_raw() {
        RawWindowHandle::Win32(h) => Some(h.hwnd.get() as isize),
        _ => None,
    }
}
