# Dofus Touch Companion

Play Dofus Touch on a Windows PC through the stock Android SDK emulator, paired with a native Wails HUD (`cmd/companion`) and a headless CLI (`cmd/dofus`). Both share the pure-Go `internal/` core and SQLite persistence (`data/companion.db`).

See [docs/PLAN.md](docs/PLAN.md) for the full design and advisory-only rules (no macros, no bots, no packet/memory reading).

## Requirements

- Windows 10/11 with **Windows Hypervisor Platform (WHPX)** enabled
- Go 1.26+ (`CGO_ENABLED=0` supported end-to-end)
- Node.js 20+ (for building the Svelte + TypeScript HUD frontend)
- Android SDK (via Android Studio) with:
  - Android Emulator
  - Android SDK Platform-Tools (`adb`)
  - A **Google Play Intel x86_64** system image (SDK Manager > SDK Platforms > Show Package Details)

The SDK is auto-detected via `ANDROID_HOME`, `ANDROID_SDK_ROOT`, or `%LOCALAPPDATA%\Android\Sdk`.

## Wails Native HUD (`cmd/companion`)

Build the Svelte + TypeScript frontend first:

```powershell
cd cmd/companion/frontend
npm install
npm run build
cd ../../..
```

Run or build the native Windows HUD (no CGO required; Wails v2 requires `-tags desktop,production`):

```powershell
go run -tags desktop,production ./cmd/companion
# or build a standalone binary (add -ldflags "-H windowsgui" to hide the console window):
go build -tags desktop,production -o companion.exe ./cmd/companion
```

Alternatively, with the Wails CLI installed:

```powershell
cd cmd/companion
wails dev   # or: wails build
```

Features:
- **Startup preflight checklist** (`ANDROID_HOME`, `adb`, `emulator`, `x86_64` Play Store image, `WHPX`) with copyable setup steps if anything is missing.
- **Play tab**: Start/Stop emulator, open Play Store, launch Dofus Touch (`am start -n`), take screenshots, and auto-snap side-by-side. On first start, creates the `DofusTouch` AVD (landscape 1920x1080, adaptive up to **6 GB RAM / 6 cores**).
- **Prices, Economy, Fight, Plan, Build tabs** + **Profile / Settings drawer** (multi-character switcher sharing one server price book, HDV crop box, Ollama config, Always-on-Top pin, system tray, and focus-safe hotkeys defaulting to `Ctrl+Shift+F` / `Ctrl+Shift+M`).

## Headless CLI (`cmd/dofus`)

`cmd/dofus` has zero Wails or emulator dependencies and works standalone:

```powershell
go build -o dofus.exe ./cmd/dofus

./dofus.exe data
./dofus.exe profile create -name MyCra -class Cra -level 25 -server Talok
./dofus.exe profile use MyCra
./dofus.exe price set "Gobball Wool" 120
./dofus.exe price list
./dofus.exe craft
./dofus.exe farm
./dofus.exe plan
```

Global flags: `-db` (default `data/companion.db`), `-data` (default `data/touch.json`).

## Test

```powershell
go test ./...
```
