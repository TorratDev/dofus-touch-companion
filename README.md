# Dofus Touch Companion

Play Dofus Touch on Windows or Linux through the stock Android SDK emulator, paired with a native Wails HUD (`cmd/companion`) and a headless CLI (`cmd/dofus`). Both share the pure-Go `internal/` core and SQLite persistence (`data/companion.db`).

See [docs/PLAN.md](docs/PLAN.md) for the full design and advisory-only rules (no macros, no bots, no packet/memory reading).

## Requirements

- **Windows**: Windows 10/11 with **Windows Hypervisor Platform (WHPX)** enabled (`CGO_ENABLED=0` supported end-to-end)
- **Linux**:
  - **KVM** enabled (`/dev/kvm` accessible; e.g. `sudo usermod -aG kvm $USER` and re-login)
  - For the Wails HUD (`cmd/companion`): CGO + GTK3 & WebKit2GTK dev packages (e.g. Ubuntu/Debian: `sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev`)
  - Optional desktop utilities: `wl-copy` (Wayland) or `xclip` (X11) for clipboard image copy; `wmctrl` / `xdotool` for X11 window snapping and focus detection
- Go 1.26+
- Node.js 20+ (for building the Svelte + TypeScript HUD frontend)
- Android SDK (via Android Studio) with:
  - Android Emulator
  - Android SDK Platform-Tools (`adb`)
  - A **Google Play Intel x86_64** system image (SDK Manager > SDK Platforms > Show Package Details)

The SDK is auto-detected via `ANDROID_HOME`, `ANDROID_SDK_ROOT`, `%LOCALAPPDATA%\Android\Sdk` (Windows), or `~/Android/Sdk` / `/opt/android-sdk` (Linux).

## Wails Native HUD (`cmd/companion`)

Build the Svelte + TypeScript frontend first:

```bash
cd cmd/companion/frontend
npm install
npm run build
cd ../../..
```

Run or build the native HUD (Wails v2 requires `-tags desktop,production`):

```powershell
# Windows (no CGO required)
go run -tags desktop,production ./cmd/companion
# or build a standalone binary (add -ldflags "-H windowsgui" to hide the console window):
go build -tags desktop,production -o companion.exe ./cmd/companion
```

```bash
# Linux (Ubuntu 24.04+ / WebKit2GTK 4.1)
go run -tags desktop,production,webkit2_41 ./cmd/companion
go build -tags desktop,production,webkit2_41 -o companion ./cmd/companion
```

Alternatively, with the Wails CLI installed:

```bash
cd cmd/companion
wails dev   # or: wails build
```

Features:
- **Startup preflight checklist** (`ANDROID_HOME`, `adb`, `emulator`, `x86_64` Play Store image, `WHPX` on Windows / `KVM` on Linux) with copyable setup steps if anything is missing.
- **Play tab**: Start/Stop emulator, open Play Store, launch Dofus Touch (`am start -n`), take screenshots, and auto-snap side-by-side. On first start, creates the `DofusTouch` AVD (landscape 1920x1080, adaptive up to **6 GB RAM / 6 cores**).
- **Prices, Economy, Fight, Plan, Build tabs** + **Profile / Settings drawer** (multi-character switcher sharing one server price book, HDV crop box, Ollama config, Always-on-Top pin, system tray, and focus-safe hotkeys defaulting to `Ctrl+Shift+F` / `Ctrl+Shift+M`).

## Headless CLI (`cmd/dofus`)

`cmd/dofus` has zero Wails or emulator dependencies and works standalone on both Windows and Linux:

```bash
go build -o dofus ./cmd/dofus   # or dofus.exe on Windows

./dofus data
./dofus profile create -name MyCra -class Cra -level 25 -server Talok
./dofus profile use MyCra
./dofus price set "Gobball Wool" 120
./dofus price list
./dofus craft
./dofus farm
./dofus plan
```

Global flags: `-db` (default `data/companion.db`), `-data` (default `data/touch.json`).

## Test

```bash
go test ./...
```
