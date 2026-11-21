# Dofus Touch Companion

Play Dofus Touch on a Windows PC through the Android SDK emulator, with a small
control panel beside it. See [docs/PLAN.md](docs/PLAN.md) for the full plan.

## Requirements

- Windows 10/11 with Windows Hypervisor Platform enabled
- Go 1.25+
- Android SDK (install via Android Studio) with:
  - Android Emulator
  - Android SDK Platform-Tools
  - A **Google Play Intel x86_64** system image (SDK Manager > SDK Platforms > show package details)

The SDK is found via `ANDROID_HOME`, `ANDROID_SDK_ROOT`, or `%LOCALAPPDATA%\Android\Sdk`.

## Run

```powershell
go run ./launcher
```

This opens the control panel (an Edge app window at http://127.0.0.1:8765).

1. **Start**: creates the `DofusTouch` device on first run (landscape 1920×1080, 4 GB RAM)
   and boots it. The first boot takes a few minutes.
2. **Install from Play Store**: opens the game's store page. Sign in with your own Google
   account and install it in the emulator.
3. **Play Dofus Touch**: launches the game.
4. **Take screenshot**: saves the screen to `screenshots/` for fight prep.

Flags: `-addr` (panel address), `-shots` (screenshot folder), `-no-open` (don't open the window).

## Test

```powershell
go test ./...
```
