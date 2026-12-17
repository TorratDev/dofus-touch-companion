#[cfg(windows)]
pub mod clipboard;
#[cfg(windows)]
pub mod hotkeys;
#[cfg(windows)]
pub mod sysinfo;
#[cfg(windows)]
pub mod win32_embed;

#[cfg(windows)]
pub use clipboard::copy_png_to_clipboard;
#[cfg(windows)]
pub use hotkeys::{HotkeyAction, HotkeyManager};
#[cfg(windows)]
pub use sysinfo::{CREATE_NO_WINDOW, check_whpx, host_cpu_cores, host_memory_mb, kill_process_tree};
#[cfg(windows)]
pub use win32_embed::{
    EmbeddedWindow, embed_window, find_emulator_hwnd, fit_16_9, set_always_on_top,
};
