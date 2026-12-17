use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};
use std::thread::JoinHandle;
use std::time::Duration;

use global_hotkey::hotkey::{Code, HotKey, Modifiers};
use global_hotkey::{GlobalHotKeyEvent, GlobalHotKeyManager};

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum HotkeyAction {
    FightScan,
    MarketScan,
    ToggleHud,
}

pub struct HotkeyManager {
    _manager: GlobalHotKeyManager,
    running: Arc<AtomicBool>,
    _thread: Option<JoinHandle<()>>,
}

impl HotkeyManager {
    /// Registers global hotkeys (`Ctrl+Shift+F`, `Ctrl+Shift+M`, `Ctrl+Shift+H`)
    /// and dispatches matching events to `on_action`.
    pub fn start(on_action: Arc<dyn Fn(HotkeyAction) + Send + Sync>) -> Result<Self, String> {
        let manager =
            GlobalHotKeyManager::new().map_err(|e| format!("init global hotkey manager: {e}"))?;

        let mods = Some(Modifiers::CONTROL | Modifiers::SHIFT);
        let fight_hk = HotKey::new(mods, Code::KeyF);
        let market_hk = HotKey::new(mods, Code::KeyM);
        let hud_hk = HotKey::new(mods, Code::KeyH);

        manager
            .register(fight_hk)
            .map_err(|e| format!("register Ctrl+Shift+F: {e}"))?;
        manager
            .register(market_hk)
            .map_err(|e| format!("register Ctrl+Shift+M: {e}"))?;
        manager
            .register(hud_hk)
            .map_err(|e| format!("register Ctrl+Shift+H: {e}"))?;

        let fight_id = fight_hk.id();
        let market_id = market_hk.id();
        let hud_id = hud_hk.id();

        let running = Arc::new(AtomicBool::new(true));
        let thread_running = running.clone();
        let thread = std::thread::spawn(move || {
            let rx = GlobalHotKeyEvent::receiver();
            while thread_running.load(Ordering::Relaxed) {
                if let Ok(event) = rx.recv_timeout(Duration::from_millis(200)) {
                    if event.state == global_hotkey::HotKeyState::Pressed {
                        if event.id == fight_id {
                            on_action(HotkeyAction::FightScan);
                        } else if event.id == market_id {
                            on_action(HotkeyAction::MarketScan);
                        } else if event.id == hud_id {
                            on_action(HotkeyAction::ToggleHud);
                        }
                    }
                }
            }
        });

        Ok(Self {
            _manager: manager,
            running,
            _thread: Some(thread),
        })
    }
}

impl Drop for HotkeyManager {
    fn drop(&mut self) {
        self.running.store(false, Ordering::Relaxed);
    }
}
