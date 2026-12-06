package main

import (
	"context"
	"path/filepath"
	"sync"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/economy"
	"dofus-touch-companion/internal/emu"
	"dofus-touch-companion/internal/planner"
	"dofus-touch-companion/internal/profile"
	"dofus-touch-companion/internal/store"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App exposes backend state and operations to the Wails Svelte frontend.
type App struct {
	ctx      context.Context
	emu      *emu.Emu
	store    *store.Store
	data     *data.GameData
	profiles *profile.Service
	economy  *economy.Service
	planner  *planner.Service

	hotkeys *hotkeyManager
	tray    *trayManager

	mu          sync.Mutex
	allowClose  bool
	watchCancel context.CancelFunc
}

func NewApp(e *emu.Emu, st *store.Store, gd *data.GameData) *App {
	a := &App{
		emu:      e,
		store:    st,
		data:     gd,
		profiles: profile.NewService(st),
		economy:  economy.NewService(st),
		planner:  planner.NewService(st),
	}
	a.hotkeys = newHotkeyManager(func(kind string) {
		name, err := a.TakeScreenshot()
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "hotkey:triggered", map[string]any{
				"kind":       kind,
				"screenshot": name,
				"error":      errString(err),
			})
		}
	})
	a.tray = newTrayManager(trayCallbacks{
		OnShow: func() {
			if a.ctx != nil {
				runtime.WindowShow(a.ctx)
				runtime.WindowUnminimise(a.ctx)
			}
		},
		OnToggleTop: func() {
			cfg, err := a.profiles.Settings()
			if err == nil {
				_ = a.SetAlwaysOnTop(!cfg.AlwaysOnTop)
			}
		},
		OnScreenshot: func() {
			_, _ = a.TakeScreenshot()
		},
		OnQuit: func() {
			if a.ctx != nil {
				runtime.Quit(a.ctx)
			}
		},
	})
	return a
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	watchCtx, cancel := context.WithCancel(ctx)
	a.mu.Lock()
	a.watchCancel = cancel
	a.mu.Unlock()

	go a.emu.Watch(watchCtx, func(st emu.Status) {
		runtime.EventsEmit(ctx, "emu:status", st)
	})

	if cfg, err := a.profiles.Settings(); err == nil {
		runtime.WindowSetAlwaysOnTop(ctx, cfg.AlwaysOnTop)
		a.hotkeys.Start(cfg.Hotkeys)
	}
	a.tray.Start()
}

func (a *App) beforeClose(ctx context.Context) (prevent bool) {
	a.mu.Lock()
	allow := a.allowClose
	a.mu.Unlock()
	if allow {
		return false
	}

	st := a.emu.CachedStatus()
	if st.State == "running" || st.State == "booting" {
		runtime.EventsEmit(ctx, "app:confirm-close", st)
		return true
	}
	return false
}

func (a *App) shutdown(ctx context.Context) {
	a.mu.Lock()
	cancel := a.watchCancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.hotkeys.Stop()
	a.tray.Stop()
	if a.store != nil {
		_ = a.store.Close()
	}
}

// ConfirmQuit completes application shutdown, optionally stopping the running emulator.
func (a *App) ConfirmQuit(stopEmu bool) {
	if stopEmu {
		_ = a.emu.Shutdown(true)
	}
	a.mu.Lock()
	a.allowClose = true
	a.mu.Unlock()
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}

// --- Emulator & Preflight ---

func (a *App) Preflight() emu.PreflightReport {
	return a.emu.Preflight()
}

func (a *App) EmuStatus() emu.Status {
	return a.emu.CachedStatus()
}

func (a *App) StartEmu(snap bool) error {
	var opts []emu.StartOption
	if snap {
		layout := computeSnapLayout()
		opts = append(opts, emu.WithWindowPosition(layout.EmuX, layout.EmuY))
		if a.ctx != nil {
			runtime.WindowSetPosition(a.ctx, layout.HudX, layout.HudY)
			runtime.WindowSetSize(a.ctx, layout.HudW, layout.HudH)
		}
	}
	return a.emu.Start(opts...)
}

func (a *App) StopEmu() error {
	return a.emu.Stop()
}

func (a *App) OpenStore() error {
	return a.emu.OpenStore()
}

func (a *App) PlayGame() error {
	return a.emu.Play()
}

func (a *App) TakeScreenshot() (string, error) {
	return a.emu.Screenshot()
}

func (a *App) SnapWindows() bool {
	layout := computeSnapLayout()
	if a.ctx != nil {
		runtime.WindowSetPosition(a.ctx, layout.HudX, layout.HudY)
		runtime.WindowSetSize(a.ctx, layout.HudW, layout.HudH)
	}
	return positionEmulatorWindow(layout.EmuX, layout.EmuY, layout.EmuW, layout.EmuH)
}

// --- Profiles & Settings ---

func (a *App) ListProfiles() ([]store.Profile, error) {
	return a.profiles.List()
}

func (a *App) ActiveProfile() (store.Profile, error) {
	return a.profiles.Active()
}

func (a *App) SwitchProfile(id int64) (store.Profile, error) {
	return a.profiles.Switch(id)
}

func (a *App) SaveProfile(p store.Profile) (store.Profile, error) {
	if p.ID == 0 {
		created, err := a.profiles.Create(p)
		if err != nil {
			return store.Profile{}, err
		}
		_, _ = a.profiles.Switch(created.ID)
		return created, nil
	}
	return a.profiles.Update(p)
}

func (a *App) DeleteProfile(id int64) error {
	return a.profiles.Delete(id)
}

func (a *App) GetSettings() (store.AppSettings, error) {
	return a.profiles.Settings()
}

func (a *App) SaveSettings(cfg store.AppSettings) error {
	if err := a.profiles.SaveSettings(cfg); err != nil {
		return err
	}
	if a.ctx != nil {
		runtime.WindowSetAlwaysOnTop(a.ctx, cfg.AlwaysOnTop)
	}
	a.hotkeys.Start(cfg.Hotkeys)
	return nil
}

func (a *App) SetAlwaysOnTop(on bool) error {
	cfg, err := a.profiles.Settings()
	if err != nil {
		return err
	}
	cfg.AlwaysOnTop = on
	if err := a.profiles.SaveSettings(cfg); err != nil {
		return err
	}
	if a.ctx != nil {
		runtime.WindowSetAlwaysOnTop(a.ctx, on)
		runtime.EventsEmit(a.ctx, "settings:updated", cfg)
	}
	return nil
}

// --- Prices & Economy ---

func (a *App) ListPrices() ([]economy.PriceEntry, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return nil, err
	}
	return a.economy.ListPrices(p.Server)
}

func (a *App) SetPrice(itemName string, unit, x10, x100 int64) (store.PriceObservation, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return store.PriceObservation{}, err
	}
	return a.economy.SetPrice(p.Server, itemName, unit, x10, x100, a.data)
}

func (a *App) AnalyzeCrafts() ([]economy.CraftAnalysis, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return nil, err
	}
	return a.economy.AnalyzeCrafts(p.Server, a.data)
}

func (a *App) RankFarmSpots() ([]economy.FarmSpotRank, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return nil, err
	}
	return economy.RankFarmSpots(p, a.data), nil
}

func (a *App) LogFarmSession(zoneName string, durationMin int, kamas, xp int64, notes string) (store.FarmSession, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return store.FarmSession{}, err
	}
	return a.store.AddFarmSession(store.FarmSession{
		ProfileID:   p.ID,
		ZoneID:      filepath.Base(zoneName),
		ZoneName:    zoneName,
		DurationMin: durationMin,
		KamasEarned: kamas,
		XPEarned:    xp,
		Notes:       notes,
	})
}

func (a *App) ListFarmSessions() ([]store.FarmSession, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return nil, err
	}
	return a.store.ListFarmSessions(p.ID)
}

// --- Fight Prep ---

func (a *App) ListBosses() []data.Monster {
	if a.data == nil {
		return []data.Monster{}
	}
	return a.data.Monsters
}

func (a *App) ListBossNotes() ([]store.BossNote, error) {
	return a.store.ListBossNotes()
}

func (a *App) SaveBossNote(note store.BossNote) (store.BossNote, error) {
	return a.store.UpsertBossNote(note)
}

// --- Plan ---

func (a *App) GetPlan() (planner.PlanView, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return planner.PlanView{}, err
	}
	return a.planner.BuildPlan(p, a.data)
}

func (a *App) ToggleMilestoneTask(milestoneID, taskID string, completed bool) error {
	p, err := a.profiles.Active()
	if err != nil {
		return err
	}
	return a.planner.ToggleTask(p.ID, milestoneID, taskID, completed)
}

// --- Build ---

func (a *App) ListGoalBuilds() ([]store.GoalBuild, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return nil, err
	}
	return a.store.ListGoalBuilds(p.ID)
}

func (a *App) SaveGoalBuild(gb store.GoalBuild) (store.GoalBuild, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return store.GoalBuild{}, err
	}
	gb.ProfileID = p.ID
	return a.store.SaveGoalBuild(gb)
}

func (a *App) DeleteGoalBuild(id int64) error {
	return a.store.DeleteGoalBuild(id)
}
