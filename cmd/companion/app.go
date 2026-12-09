package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dofus-touch-companion/internal/build"
	"dofus-touch-companion/internal/captures"
	"dofus-touch-companion/internal/coach"
	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/economy"
	"dofus-touch-companion/internal/emu"
	"dofus-touch-companion/internal/fight"
	"dofus-touch-companion/internal/planner"
	"dofus-touch-companion/internal/profile"
	"dofus-touch-companion/internal/store"
	"dofus-touch-companion/internal/vision"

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
	catalog  *planner.Catalog
	tactics  *fight.TacticsCatalog
	coach     *coach.Service
	builds      *build.Service
	templates   *build.TemplateCatalog
	classGuides *build.ClassGuideCatalog
	captures    *captures.Manager
	hdvQueue *economy.HDVQueue

	hotkeys *hotkeyManager
	tray    *trayManager

	mu          sync.Mutex
	allowClose  bool
	dungeonMode bool
	watchCancel context.CancelFunc
}

func NewApp(e *emu.Emu, st *store.Store, gd *data.GameData) *App {
	cat, _ := planner.LoadCatalog(planner.DefaultCatalogPath(""))
	tac, _ := fight.LoadCatalog(fight.DefaultCatalogPath(""))
	tpls, _ := build.LoadTemplates("")
	guides, _ := build.LoadClassGuides("")
	pl := planner.NewService(st)
	ec := economy.NewService(st)
	a := &App{
		emu:       e,
		store:     st,
		data:      gd,
		profiles:  profile.NewService(st),
		economy:   ec,
		planner:   pl,
		catalog:   cat,
		tactics:   tac,
		coach:     coach.NewService(st, pl, ec),
		builds:      build.NewService(st),
		templates:   tpls,
		classGuides: guides,
		captures:    captures.NewManager(e.ShotsDir, st),
	}
	a.hdvQueue = economy.NewHDVQueue(a.economy, func(snap economy.HDVQueueSnapshot) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "hdv:queue-updated", snap)
		}
	})
	a.hotkeys = newHotkeyManager(func(kind string) {
		tag := ""
		if kind == "fight" || kind == "market" {
			tag = kind
		}
		name, err := a.TakeScreenshotTagged(tag)
		if err == nil && kind == "market" && name != "" {
			_, _ = a.EnqueueHDVScreenshot(name)
		}
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "hotkey:triggered", map[string]any{
				"kind":       kind,
				"screenshot": name,
				"error":      errString(err),
			})
		}
		if err == nil && kind == "fight" && name != "" {
			go func(shot string) {
				res, scanErr := a.ScanFightScreenshot(shot, a.GetDungeonMode())
				if a.ctx != nil {
					runtime.EventsEmit(a.ctx, "fight:scanned", map[string]any{
						"screenshot": shot,
						"result":     res,
						"error":      errString(scanErr),
					})
				}
			}(name)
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
	if a.captures != nil {
		go func() {
			_, _ = a.captures.Prune(captures.DefaultMaxUnpinned)
		}()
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

func (a *App) InstallEmulator() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	return a.emu.InstallPrerequisites(ctx)
}

func (a *App) OpenAndroidStudioDownload() error {
	if a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx, "https://developer.android.com/studio")
	}
	return nil
}

func (a *App) EmuStatus() emu.Status {
	return a.emu.CachedStatus()
}

func (a *App) StartEmu(snap bool) error {
	var layout snapLayout
	if snap {
		layout = computeSnapLayout()
		if a.ctx != nil {
			runtime.WindowSetPosition(a.ctx, layout.HudX, layout.HudY)
			runtime.WindowSetSize(a.ctx, layout.HudW, layout.HudH)
		}
	}
	if err := a.emu.Start(); err != nil {
		return err
	}
	if snap {
		ctx := a.ctx
		go func() {
			deadline := time.Now().Add(15 * time.Second)
			ticker := time.NewTicker(500 * time.Millisecond)
			defer ticker.Stop()
			for time.Now().Before(deadline) {
				if positionEmulatorWindow(layout.EmuX, layout.EmuY, layout.EmuW, layout.EmuH) {
					return
				}
				if ctx != nil {
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
					}
				} else {
					<-ticker.C
				}
			}
		}()
	}
	return nil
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
	return a.TakeScreenshotTagged("")
}

func (a *App) TakeScreenshotTagged(tag string) (string, error) {
	name, err := a.emu.ScreenshotTagged(tag)
	if err != nil {
		return "", err
	}
	if a.captures != nil {
		_, _ = a.captures.Prune(captures.DefaultMaxUnpinned)
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "captures:updated", nil)
	}
	return name, nil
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

func (a *App) AnalyzeCraftsFiltered(qty int, onlyProfessions bool, withinBudget bool) ([]economy.CraftAnalysis, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return nil, err
	}
	return a.economy.AnalyzeCraftsWithOptions(p, a.data, economy.CraftFilter{
		Qty:               qty,
		OnlyMyProfessions: onlyProfessions,
		WithinBudget:      withinBudget,
	})
}

func (a *App) PriceCheckChecklist() ([]economy.PriceCheckItem, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return nil, err
	}
	return a.economy.BuildPriceCheckChecklist(p, a.data)
}

func (a *App) ListItems(query string) []data.Item {
	if a.data == nil {
		return []data.Item{}
	}
	q := strings.TrimSpace(strings.ToLower(query))
	out := make([]data.Item, 0, len(a.data.Items))
	for _, it := range a.data.Items {
		if q == "" || strings.Contains(strings.ToLower(it.Name), q) {
			out = append(out, it)
		}
	}
	return out
}

// --- Vision & Batch HDV Queue ---

func (a *App) visionClient() (*vision.Client, store.AppSettings) {
	cfg, _ := a.profiles.Settings()
	return vision.NewClient(cfg.Ollama, nil), cfg
}

func (a *App) VisionHealth() vision.HealthStatus {
	vc, _ := a.visionClient()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return vc.CheckHealth(ctx)
}

func (a *App) PrewarmVision() error {
	vc, _ := a.visionClient()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return vc.Prewarm(ctx)
}

func (a *App) boostNamesForProfile(p store.Profile) map[string]bool {
	boost := map[string]bool{}
	for _, w := range p.Watchlist {
		if t := strings.TrimSpace(strings.ToLower(w)); t != "" {
			boost[t] = true
		}
	}
	if a.data == nil || len(p.Professions) == 0 {
		return boost
	}
	profSet := map[string]bool{}
	for _, pr := range p.Professions {
		if t := strings.TrimSpace(strings.ToLower(pr)); t != "" {
			profSet[t] = true
		}
	}
	for _, r := range a.data.Recipes {
		if profSet[strings.ToLower(r.Profession)] {
			boost[strings.ToLower(r.ResultName)] = true
			for _, ing := range r.Ingredients {
				boost[strings.ToLower(ing.ItemName)] = true
			}
		}
	}
	return boost
}

func (a *App) CaptureHDVNow() (economy.HDVJob, error) {
	name, err := a.TakeScreenshot()
	if err != nil {
		return economy.HDVJob{}, err
	}
	return a.EnqueueHDVScreenshot(name)
}

func (a *App) EnqueueHDVScreenshot(filename string) (economy.HDVJob, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return economy.HDVJob{}, err
	}
	vc, cfg := a.visionClient()
	shotPath := filepath.Join(a.emu.ShotsDir, filepath.Base(filename))
	return a.hdvQueue.Enqueue(shotPath, filepath.Base(filename), p.Server, a.data, a.boostNamesForProfile(p), cfg.HDVCropBox, vc), nil
}

func (a *App) GetHDVQueue() economy.HDVQueueSnapshot {
	return a.hdvQueue.Snapshot()
}

func (a *App) UpdateHDVStagedRow(row economy.StagedRow) error {
	p, err := a.profiles.Active()
	if err != nil {
		return err
	}
	return a.hdvQueue.UpdateRow(p.Server, row)
}

func (a *App) CommitHDVQueue() (economy.CommitSummary, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return economy.CommitSummary{}, err
	}
	return a.hdvQueue.CommitSelected(p.Server, a.data)
}

func (a *App) ClearHDVQueue() {
	a.hdvQueue.Clear()
}

func (a *App) RankFarmSpots() ([]economy.FarmSpotRank, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return nil, err
	}
	return a.economy.RankFarmSpots(p, a.data)
}

func (a *App) LogFarmSession(zoneID, zoneName string, durationSec, fightsDone int, kamas, xp int64, notes string) (store.FarmSession, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return store.FarmSession{}, err
	}
	resolvedID := strings.TrimSpace(zoneID)
	resolvedName := strings.TrimSpace(zoneName)
	if a.data != nil {
		if z, ok := a.data.FindZone(resolvedID); ok {
			resolvedID = z.ID
			if resolvedName == "" {
				resolvedName = z.Name
			}
		} else if z, ok := a.data.FindZone(resolvedName); ok {
			resolvedID = z.ID
			resolvedName = z.Name
		}
	}
	if resolvedID == "" {
		resolvedID = strings.ToLower(strings.ReplaceAll(resolvedName, " ", "-"))
	}
	durMin := max(1, (durationSec+30)/60)
	return a.store.AddFarmSession(store.FarmSession{
		ProfileID:   p.ID,
		ZoneID:      resolvedID,
		ZoneName:    resolvedName,
		DurationMin: durMin,
		DurationSec: durationSec,
		FightsDone:  fightsDone,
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

func (a *App) ensureTactics() *fight.TacticsCatalog {
	if a.tactics != nil {
		return a.tactics
	}
	tac, err := fight.LoadCatalog(fight.DefaultCatalogPath(""))
	if err == nil {
		a.tactics = tac
	}
	return a.tactics
}

func (a *App) bossNotesMap() map[int]store.BossNote {
	list, err := a.store.ListBossNotes()
	if err != nil {
		return nil
	}
	out := make(map[int]store.BossNote, len(list))
	for _, n := range list {
		out[n.BossID] = n
	}
	return out
}

func (a *App) SearchFightMonsters(query string, bossesOnly bool) []fight.SearchResult {
	return fight.SearchMonsters(a.data, a.ensureTactics(), query, bossesOnly, 20)
}

func (a *App) BuildFightCard(monsterIDs []int) (fight.FightCard, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return fight.FightCard{}, err
	}
	entries := make([]fight.MonsterEntry, 0, len(monsterIDs))
	for _, id := range monsterIDs {
		entries = append(entries, fight.MonsterEntry{MonsterID: id, Count: 1})
	}
	return fight.BuildFightCard(p, a.data, a.ensureTactics(), entries, a.bossNotesMap()), nil
}

func (a *App) GetDungeonMode() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.dungeonMode
}

func (a *App) SetDungeonMode(enabled bool) (bool, error) {
	a.mu.Lock()
	a.dungeonMode = enabled
	a.mu.Unlock()
	if enabled {
		vc, _ := a.visionClient()
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			_ = vc.PrewarmWithKeepAlive(ctx, "10m")
		}()
	}
	return enabled, nil
}

func (a *App) ScanFightScreenshot(filename string, dungeonMode bool) (fight.FightScanResult, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return fight.FightScanResult{}, err
	}
	clean := filepath.Base(strings.TrimSpace(filename))
	if clean == "" || clean == "." || clean == ".." {
		return fight.FightScanResult{}, os.ErrInvalid
	}
	pngBytes, err := os.ReadFile(filepath.Join(a.emu.ShotsDir, clean))
	if err != nil {
		return fight.FightScanResult{}, err
	}
	vc, _ := a.visionClient()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return fight.ScanFightScreenshot(ctx, vc, p, a.data, a.ensureTactics(), a.bossNotesMap(), pngBytes, dungeonMode)
}

func (a *App) AskFightTactics(monsterIDs []int, question string) (fight.TacticsResponse, error) {
	card, err := a.BuildFightCard(monsterIDs)
	if err != nil {
		return fight.TacticsResponse{}, err
	}
	vc, _ := a.visionClient()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return fight.AskTactics(ctx, vc, card, question, a.GetDungeonMode())
}

// --- Captures Drawer ---

func (a *App) ListCaptures() ([]captures.CaptureItem, error) {
	if a.captures == nil {
		return []captures.CaptureItem{}, nil
	}
	return a.captures.List()
}

func (a *App) CopyCaptureToClipboard(filename string) error {
	clean := filepath.Base(strings.TrimSpace(filename))
	if clean == "" || clean == "." || clean == ".." {
		return os.ErrInvalid
	}
	return copyPNGToClipboard(filepath.Join(a.emu.ShotsDir, clean))
}

func (a *App) DeleteCapture(filename string) error {
	if a.captures == nil {
		return nil
	}
	if err := a.captures.Delete(filename); err != nil {
		return err
	}
	_ = a.emu.Status()
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "captures:updated", nil)
	}
	return nil
}

func (a *App) SetCapturePinned(filename string, pinned bool) error {
	if a.captures == nil {
		return nil
	}
	if err := a.captures.SetPinned(filename, pinned); err != nil {
		return err
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "captures:updated", nil)
	}
	return nil
}

func (a *App) PruneCaptures() ([]string, error) {
	if a.captures == nil {
		return nil, nil
	}
	pruned, err := a.captures.Prune(captures.DefaultMaxUnpinned)
	if err == nil && len(pruned) > 0 && a.ctx != nil {
		runtime.EventsEmit(a.ctx, "captures:updated", nil)
	}
	return pruned, err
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

func (a *App) ensureCatalog() (*planner.Catalog, error) {
	if a.catalog != nil {
		return a.catalog, nil
	}
	cat, err := planner.LoadCatalog(planner.DefaultCatalogPath(""))
	if err != nil {
		return nil, err
	}
	a.catalog = cat
	return cat, nil
}

func (a *App) GetSessionBrief(goalMode string, sessionMin int) (planner.SessionBrief, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return planner.SessionBrief{}, err
	}
	cat, err := a.ensureCatalog()
	if err != nil {
		return planner.SessionBrief{}, err
	}
	return a.planner.BuildSessionBrief(p, a.data, cat, planner.BriefOptions{
		GoalMode:   planner.NormalizeGoalMode(goalMode),
		SessionMin: sessionMin,
	})
}

func (a *App) ToggleCuratedMilestone(track, milestoneID string, completed bool) error {
	p, err := a.profiles.Active()
	if err != nil {
		return err
	}
	return a.planner.ToggleMilestone(p.ID, track, milestoneID, completed)
}

func (a *App) GetCoachSnapshot(goalMode string, sessionMin int) (coach.Snapshot, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return coach.Snapshot{}, err
	}
	cat, err := a.ensureCatalog()
	if err != nil {
		return coach.Snapshot{}, err
	}
	return a.coach.BuildSnapshot(p, a.data, cat, planner.BriefOptions{
		GoalMode:   planner.NormalizeGoalMode(goalMode),
		SessionMin: sessionMin,
	})
}

func (a *App) AskCoach(question, goalMode string, sessionMin int) (coach.Response, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return coach.Response{}, err
	}
	cat, err := a.ensureCatalog()
	if err != nil {
		return coach.Response{}, err
	}
	vc, _ := a.visionClient()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	return a.coach.Ask(ctx, vc, p, a.data, cat, planner.BriefOptions{
		GoalMode:   planner.NormalizeGoalMode(goalMode),
		SessionMin: sessionMin,
	}, question)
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

func (a *App) ensureTemplates() *build.TemplateCatalog {
	if a.templates == nil {
		a.templates, _ = build.LoadTemplates("")
	}
	return a.templates
}

func (a *App) ListBuildTemplates() []build.BuildTemplate {
	cat := a.ensureTemplates()
	if cat == nil {
		return []build.BuildTemplate{}
	}
	return cat.Templates
}

func (a *App) upsertGoalBuildByNameLevel(gb store.GoalBuild) (store.GoalBuild, error) {
	existing, err := a.store.ListGoalBuilds(gb.ProfileID)
	if err == nil {
		wantName := strings.TrimSpace(gb.Name)
		for _, ex := range existing {
			if strings.EqualFold(strings.TrimSpace(ex.Name), wantName) && ex.TargetLevel == gb.TargetLevel {
				return ex, nil
			}
		}
	}
	return a.store.SaveGoalBuild(gb)
}

func (a *App) ApplyBuildTemplate(templateIDOrLevel string, pin bool) (build.BuildShoppingList, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	cat := a.ensureTemplates()
	tpl, ok := cat.FindTemplate(templateIDOrLevel)
	if !ok {
		return build.BuildShoppingList{}, os.ErrNotExist
	}
	gb, err := a.upsertGoalBuildByNameLevel(build.ToGoalBuild(tpl, p.ID))
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	if pin {
		list, _, err := a.builds.PinAndSync(p, a.data, gb.ID)
		return list, err
	}
	return a.builds.PriceBuild(p, a.data, gb)
}

func (a *App) ensureClassGuides() (*build.ClassGuideCatalog, error) {
	if a.classGuides != nil {
		return a.classGuides, nil
	}
	cat, err := build.LoadClassGuides("")
	if err != nil {
		return nil, err
	}
	a.classGuides = cat
	return a.classGuides, nil
}

func (a *App) ListClassGuides() ([]build.ClassGuide, error) {
	cat, err := a.ensureClassGuides()
	if err != nil {
		return nil, err
	}
	return cat.Classes, nil
}

func (a *App) GetClassRoadmap(className, variationID string, currentLevel int) (build.ClassRoadmap, error) {
	cat, err := a.ensureClassGuides()
	if err != nil {
		return build.ClassRoadmap{}, err
	}
	if strings.TrimSpace(className) == "" || currentLevel <= 0 {
		if p, err := a.profiles.Active(); err == nil {
			if strings.TrimSpace(className) == "" {
				className = p.Class
			}
			if currentLevel <= 0 {
				currentLevel = p.Level
			}
		}
	}
	return cat.BuildRoadmap(className, variationID, currentLevel)
}

func (a *App) ApplyClassStageBuild(classID, variationID string, targetLevel int, pin bool) (build.BuildShoppingList, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	cat, err := a.ensureClassGuides()
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	rm, err := cat.BuildRoadmap(classID, variationID, p.Level)
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	var chosen *build.RoadmapStage
	for i := range rm.Stages {
		if rm.Stages[i].TargetLevel == targetLevel {
			chosen = &rm.Stages[i]
			break
		}
	}
	if chosen == nil {
		return build.BuildShoppingList{}, os.ErrNotExist
	}
	gb, err := a.upsertGoalBuildByNameLevel(build.StageToGoalBuild(rm.Class.Name, rm.Variation.Name, *chosen, p.ID))
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	if pin {
		list, _, err := a.builds.PinAndSync(p, a.data, gb.ID)
		return list, err
	}
	return a.builds.PriceBuild(p, a.data, gb)
}

func (a *App) ImportBuildText(name string, targetLevel int, rawText string, pin bool) (build.BuildShoppingList, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	res := build.ParseBuildText(rawText, a.data)
	if strings.TrimSpace(name) != "" {
		res.Name = strings.TrimSpace(name)
	}
	if targetLevel > 0 {
		res.TargetLevel = targetLevel
	}
	gb, err := a.upsertGoalBuildByNameLevel(store.GoalBuild{
		ProfileID:     p.ID,
		Name:          res.Name,
		TargetLevel:   res.TargetLevel,
		Slots:         res.Slots,
		OwnedSlots:    map[string]bool{},
		ModeOverrides: map[string]string{},
	})
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	if pin {
		list, _, err := a.builds.PinAndSync(p, a.data, gb.ID)
		return list, err
	}
	return a.builds.PriceBuild(p, a.data, gb)
}

func (a *App) ImportBuildFromScreenshot(filename, name string, targetLevel int, pin bool) (build.BuildShoppingList, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	shotPath := filepath.Join(a.emu.ShotsDir, filepath.Base(filename))
	pngBytes, err := os.ReadFile(shotPath)
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	vc, _ := a.visionClient()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res, err := build.ImportFromScreenshot(ctx, vc, pngBytes, a.data)
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	if strings.TrimSpace(name) != "" {
		res.Name = strings.TrimSpace(name)
	}
	if targetLevel > 0 {
		res.TargetLevel = targetLevel
	}
	gb, err := a.upsertGoalBuildByNameLevel(store.GoalBuild{
		ProfileID:     p.ID,
		Name:          res.Name,
		TargetLevel:   res.TargetLevel,
		Slots:         res.Slots,
		OwnedSlots:    map[string]bool{},
		ModeOverrides: map[string]string{},
	})
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	if pin {
		list, _, err := a.builds.PinAndSync(p, a.data, gb.ID)
		return list, err
	}
	return a.builds.PriceBuild(p, a.data, gb)
}

func (a *App) PriceGoalBuild(id int64) (build.BuildShoppingList, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	gb, ok, err := a.store.GetGoalBuild(p.ID, id)
	if err != nil || !ok {
		return build.BuildShoppingList{}, os.ErrNotExist
	}
	return a.builds.PriceBuild(p, a.data, gb)
}

func (a *App) PinGoalBuild(id int64) (build.BuildShoppingList, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	if id <= 0 {
		if err := a.store.PinGoalBuild(p.ID, 0); err != nil {
			return build.BuildShoppingList{}, err
		}
		return build.BuildShoppingList{}, nil
	}
	list, _, err := a.builds.PinAndSync(p, a.data, id)
	return list, err
}

func (a *App) ToggleBuildSlotOwned(buildID int64, slot string, owned bool) (build.BuildShoppingList, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	gb, ok, err := a.store.GetGoalBuild(p.ID, buildID)
	if err != nil || !ok {
		return build.BuildShoppingList{}, os.ErrNotExist
	}
	if owned {
		gb.OwnedSlots[slot] = true
	} else {
		delete(gb.OwnedSlots, slot)
	}
	gb, err = a.store.SaveGoalBuild(gb)
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	return a.builds.PriceBuild(p, a.data, gb)
}

func (a *App) SetBuildSlotMode(buildID int64, slot, mode string) (build.BuildShoppingList, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	gb, ok, err := a.store.GetGoalBuild(p.ID, buildID)
	if err != nil || !ok {
		return build.BuildShoppingList{}, os.ErrNotExist
	}
	if mode == "" || mode == "auto" {
		delete(gb.ModeOverrides, slot)
	} else {
		gb.ModeOverrides[slot] = mode
	}
	gb, err = a.store.SaveGoalBuild(gb)
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	return a.builds.PriceBuild(p, a.data, gb)
}

func (a *App) FeedBuildMissingToWatchlist(buildID int64) ([]string, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return nil, err
	}
	gb, ok, err := a.store.GetGoalBuild(p.ID, buildID)
	if err != nil || !ok {
		return nil, os.ErrNotExist
	}
	list, err := a.builds.PriceBuild(p, a.data, gb)
	if err != nil {
		return nil, err
	}
	return a.builds.FeedMissingPricesToWatchlist(p.ID, list)
}

func (a *App) FindBuildUpgrades(buildID int64, slot string, maxBudget int64, includeUnsafe bool) (build.UpgradeReport, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return build.UpgradeReport{}, err
	}
	gb, ok, err := a.store.GetGoalBuild(p.ID, buildID)
	if err != nil || !ok {
		return build.UpgradeReport{}, os.ErrNotExist
	}
	return a.builds.FindUpgrades(p, a.data, gb, build.UpgradeOptions{
		Slot:          slot,
		MaxBudget:     maxBudget,
		IncludeUnsafe: includeUnsafe,
	})
}

func (a *App) ApplyBuildUpgrade(buildID int64, slot, itemName string) (build.BuildShoppingList, error) {
	p, err := a.profiles.Active()
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	gb, ok, err := a.store.GetGoalBuild(p.ID, buildID)
	if err != nil || !ok {
		return build.BuildShoppingList{}, os.ErrNotExist
	}
	normSlot := build.NormalizeSlot(slot)
	if normSlot == "" {
		normSlot = slot
	}
	if gb.Slots == nil {
		gb.Slots = map[string]string{}
	}
	gb.Slots[normSlot] = itemName
	delete(gb.OwnedSlots, normSlot)
	gb, err = a.store.SaveGoalBuild(gb)
	if err != nil {
		return build.BuildShoppingList{}, err
	}
	return a.builds.PriceBuild(p, a.data, gb)
}
