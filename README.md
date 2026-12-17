# Dofus Touch Companion

Play Dofus Touch on Windows through the stock Android SDK emulator embedded directly inside a native **Rust + GPUI** desktop application (`companion.exe`), with SQLite persistence (`data/companion.db`) and local **Ollama** vision/coaching.

See [docs/PLAN.md](docs/PLAN.md) for the advisory-only rules (no macros, no bots, no packet/memory reading).

## Requirements

- **Windows 10/11** with **Windows Hypervisor Platform (WHPX)** enabled and DirectX 12 GPU drivers
- **Rust** (`stable-x86_64-pc-windows-msvc`) + Visual Studio Build Tools (C++ desktop workload)
- **Android SDK** (via Android Studio) with:
  - Android Emulator
  - Android SDK Platform-Tools (`adb`)
  - A **Google Play Intel x86_64** system image
- **Ollama** (local, optional for vision OCR & coach): auto-started (`ollama serve`) and prewarmed in the background (`num_ctx: 8192`) on app launch

## Build & Run

```powershell
# Development run
cargo run -p app

# Release binary (target\release\companion.exe)
cargo build --release -p app
```

## Workspace Layout

- `crates/core`: Domain logic, SQLite store (`rusqlite` bundled), JSON catalog loaders (`data/*.json`), Android emulator manager, Ollama vision/warmup client, economy, fight prep, progression planner, and build optimizer.
- `crates/platform`: Windows-only Win32 integrations (`SetParent` emulator embedding, `Always-on-Top`, global hotkeys, clipboard PNG, WHPX/memory sysinfo).
- `crates/app`: Unified GPUI + `gpui-component` application (`companion.exe`).

## Global Hotkeys

- `Ctrl+Shift+F`: Capture & scan fight (`Fight` tab)
- `Ctrl+Shift+M`: Capture & scan HDV (`Prices` tab)
- `Ctrl+Shift+H`: Collapse / expand right HUD panel
