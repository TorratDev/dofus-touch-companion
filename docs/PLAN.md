# Dofus Touch Companion — Plan

**Scope:** Dofus Touch only. No other games.

**Goal:** help a player reach level 200 efficiently, and give them a good way to play
Dofus Touch on a Windows PC.

**Hard rule (applies to every module, including the emulator):** advisory only. No bots,
no macros, no input automation, no packet interception, no memory reading, no client
modification. Ankama bans accounts for these. Any feature that sends input the player
did not press one-for-one, or reads game state from anything other than what the player
typed in or screenshotted, is out of scope.

---

## Two products, one repo

1. **Companion** — Go CLI (`dofus …`): planning, economy, farming, builds, fight prep.
2. **Emulator shell** — a Windows launcher that runs Dofus Touch in an Android
   emulator, with the companion beside it. Think BlueStacks without the macro engine.

They share the data layer and profile. The emulator is a separate track because it has
its own risks and can fail without affecting the companion.

---

## Companion modules

| # | Module | Status | Command |
|---|--------|--------|---------|
| 1 | Progression planner | MVP | `dofus plan` |
| 2 | Kamas economy | MVP | `dofus craft` |
| 3 | Farming ROI | MVP | `dofus farm` |
| 4 | Fight prep assistant | stub | `dofus fight` |
| 5 | Build optimizer | stub | `dofus build` |
| 6 | LLM coach | not started | `dofus coach` |

### 1. Progression planner
Shows the current milestone, its tasks, gear and levels to the next milestone.
Next: real quest/dungeon data, class-aware steps, budget and playtime from the profile.

### 2. Kamas economy
Cost, listing fee and net profit per craft.
Next: raw vs crafted comparison, profit per hour, price history (built from manual
price entries over time).

### 3. Farming ROI
Kamas and XP per hour per spot.
Next: Bonus Pack handling, XP vs kamas weighting from the profile.

### 4. Fight prep assistant
Boss and monster data, plus an LLM tactical prompt built from the player's notes or
screenshots. Screenshots are always taken by the player (hotkey in the emulator
shell is fine, automatic capture is not).

### 5. Build optimizer
Start narrow: best item per slot for class, level and budget. Add set bonuses and
AP/MP, resistance and PvE/PvP constraints later — the full search is combinatorial.

### 6. LLM coach
Summarizes profile + planner output and recommends the next step. Mostly a prompt
over data that already exists, so it ships as soon as real data does.

---

## Cross-cutting

- **Profile file:** class, level, server, budget, playtime. Every command reads it, so
  `-level`/`-class` flags become overrides, not requirements.
- **Data layer:** JSON under `data/`. A few thousand items load in memory instantly.
  Move to SQLite only if price history gets large.
- **DofusDB importer:** pulls real items, recipes and monsters. **Check DofusDB's
  terms before depending on it.**
- **Market prices:** there is no public price API, and reading them from the client
  breaks the hard rule. Prices come from the player:
  `dofus price set <item> <kamas>`, with a warning when a price is stale.

---

## Emulator shell

### What it is
A Windows app that installs, launches and frames an Android emulator running the
official, unmodified Dofus Touch from the Play Store, plus a side panel for the
companion.

### What we build vs reuse
Do **not** write an Android runtime or hypervisor. Reuse the AOSP Android Emulator
(QEMU-based, Apache 2.0, uses Windows Hypervisor Platform) with an x86_64 Google Play
system image, which includes ARM translation.

We build:
- Installer that fetches the SDK emulator and system image **on the user's machine**
  via Google's SDK manager (Google Play images may not be redistributed — never bundle
  them).
- Launcher: create/start the AVD with tuned flags (resolution, GPU mode, RAM).
- Window frame + companion side panel.
- Screenshot hotkey that hands the image to `dofus fight`.
- Optional 1:1 key-to-tap mapping (one key press = one tap at a fixed spot).

### Never build
Macros, key sequences, repeat/turbo, multi-instance sync, scripting, root, memory or
network inspection, APK patching. These are the BlueStacks features that get accounts
banned.

### Risks
- The game may detect emulators and refuse to run.
- Performance of Dofus Touch on the AOSP emulator on Windows is unknown — the E0
  spike answers this before anything else is built.
- Play Store sign-in inside the emulator is the user's own account; we never handle
  credentials.

---

## Roadmap

### Companion track
- **v0.1 (current):** `plan`, `craft`, `farm` over placeholder JSON.
- **v0.2:** DofusDB importer, profile file, manual price entry. Real data replaces
  placeholders.
- **v0.3:** class-aware planner + LLM coach.
- **v0.4:** fight prep assistant.
- **v0.5:** narrow build optimizer (per slot, under budget).

### Emulator track (runs in parallel)
- **E0 — spike: GO (2026-11-21).** Dofus Touch 3.14.3 (`com.ankama.dofustouch`) installs
  from the Play Store and runs on the Android 36 Google Play x86_64 image (emulator
  36.6, WHPX, host GPU; Ryzen 5 5600X, RTX 3060, 32 GB). No native ARM code, so no
  translation cost. 15 s in-game sample: median frame 32 ms (~30 fps), p90 57 ms,
  GPU p50 17 ms. The 4 GB guest was nearly full (~900 MB swapped). Raised to 6 GB /
  6 cores (now the launcher default): median 17 ms (~60 fps), p90 31 ms, p99 89 ms,
  GPU p50 13 ms, ~360 MB swapped, 1.3 GB free. Google sign-in: the passkey QR check fails (no Bluetooth in the
  emulator); "Try another way" works.
- **E1 (MVP done, `launcher/`):** detects an installed SDK and Play Store image, creates
  the AVD, start/stop, opens the Play Store page and launches the game. Still to do:
  download the SDK/image for users who don't have them.
- **E2 (MVP done):** control panel window + screenshot button saving to `screenshots/`.
  Still to do: global screenshot hotkey, companion panels once v0.2+ commands exist.
- **E3:** 1:1 key mapping.

If E0 is a no-go, drop the track and recommend an existing emulator in the docs; the
companion is unaffected.

---

## Open checks
- DofusDB terms of use.
- Market listing fee in Dofus Touch (currently assumed 2%).
- Bonus Pack effects on XP and drops.
- Audience: CLI is for developers. The emulator shell's side panel is the likely
  player-facing UI — decide before E2.
