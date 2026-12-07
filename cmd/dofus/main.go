// Command dofus provides a headless CLI for Dofus Touch progression, economy,
// farming ROI, and profile management over the shared internal/ core.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"dofus-touch-companion/internal/build"
	"dofus-touch-companion/internal/coach"
	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/economy"
	"dofus-touch-companion/internal/fight"
	"dofus-touch-companion/internal/importer"
	"dofus-touch-companion/internal/planner"
	"dofus-touch-companion/internal/profile"
	"dofus-touch-companion/internal/store"
	"dofus-touch-companion/internal/vision"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	root := flag.NewFlagSet("dofus", flag.ContinueOnError)
	root.SetOutput(io.Discard)
	dbPath := root.String("db", store.DefaultDBRelativePath, "path to companion.db")
	dataPath := root.String("data", data.DefaultPath(), "path to touch.json")
	if err := root.Parse(args); err != nil {
		return err
	}
	rest := root.Args()
	if len(rest) == 0 {
		printUsage(out)
		return nil
	}

	sub := rest[0]
	subArgs := rest[1:]

	if sub == "help" || sub == "-h" || sub == "--help" {
		printUsage(out)
		return nil
	}

	if sub == "data" {
		return runData(subArgs, *dataPath, out)
	}

	st, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer st.Close()

	profSvc := profile.NewService(st)
	econSvc := economy.NewService(st)
	planSvc := planner.NewService(st)
	coachSvc := coach.NewService(st, planSvc, econSvc)

	var gd *data.GameData
	loadData := func() (*data.GameData, error) {
		if gd != nil {
			return gd, nil
		}
		loaded, err := data.Load(*dataPath)
		if err != nil {
			return nil, err
		}
		gd = loaded
		return gd, nil
	}

	switch sub {
	case "profile":
		return runProfile(subArgs, profSvc, out)
	case "price":
		gdOpt, _ := loadData()
		return runPrice(subArgs, profSvc, econSvc, gdOpt, out)
	case "craft":
		loaded, err := loadData()
		if err != nil {
			return err
		}
		return runCraft(subArgs, profSvc, econSvc, loaded, out)
	case "farm":
		loaded, err := loadData()
		if err != nil {
			return err
		}
		return runFarm(subArgs, st, profSvc, econSvc, loaded, out)
	case "plan":
		loaded, err := loadData()
		if err != nil {
			return err
		}
		return runPlan(subArgs, *dataPath, profSvc, planSvc, loaded, out)
	case "coach":
		loaded, err := loadData()
		if err != nil {
			return err
		}
		return runCoach(subArgs, *dataPath, profSvc, coachSvc, loaded, out)
	case "fight":
		loaded, err := loadData()
		if err != nil {
			return err
		}
		return runFight(subArgs, *dataPath, st, profSvc, loaded, out)
	case "build":
		loaded, err := loadData()
		if err != nil {
			return err
		}
		return runBuild(subArgs, *dataPath, st, profSvc, loaded, out)
	case "vision":
		return runVision(subArgs, profSvc, out)
	default:
		return fmt.Errorf("unknown subcommand %q (run 'dofus help')", sub)
	}
}

func printUsage(out io.Writer) {
	fmt.Fprintln(out, `dofus — Dofus Touch Companion CLI

Usage:
  dofus [-db path] [-data path] <command> [args]

Commands:
  profile list|show|create|use|update   Manage character profiles
  price set <item> <kamas>              Record HDV price on active server
  price list                            Show server price book
  craft [-qty N] [-checklist]           Analyze lot-mix Craft ROI & shopping lists
  farm [list|log|sessions]            Rank Farm ROI spots or log/list sessions
  plan [-mode M] [-time 30|60|120]      Show deterministic 4-track Session Brief
  plan check|uncheck <id>               Toggle curated milestone completion
  coach [-snapshot] "<question>"        Ask on-demand local LLM coach (qwen3-vl:8b)
  fight search|card|scan|tactics        Fight prep assistant (quick-search, Fight Card, scan, tactics)
  build templates|template|import|scan|list|price|pin|own|mode|feed-hdv
                                        Price My Build shopping list & importers
  vision status                         Check Ollama / cloud vision readiness
  data [info|update|validate|enrich]    Manage offline Dofus Touch data`)
}

func runData(args []string, dataPath string, out io.Writer) error {
	sub := "info"
	subArgs := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		subArgs = args[1:]
	}

	switch sub {
	case "info":
		gd, err := data.Load(dataPath)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Game: %s %s (schema v%d, locale=%s, source=%s)\n", gd.Game, gd.GameVersion, gd.SchemaVersion, gd.Locale, gd.Source)
		fmt.Fprintf(out, "Items: %d | Recipes: %d | Sets: %d | Professions: %d | Monsters: %d | Zones: %d | Milestones: %d\n",
			len(gd.Items), len(gd.Recipes), len(gd.Sets), len(gd.Professions), len(gd.Monsters), len(gd.Zones), len(gd.Milestones))
		return nil

	case "validate":
		gd, err := data.Load(dataPath)
		if err != nil {
			return err
		}
		if err := importer.Validate(gd); err != nil {
			return err
		}
		fmt.Fprintf(out, "OK: %s passed Dofus Touch invariant validation (%d items, %d recipes)\n", dataPath, len(gd.Items), len(gd.Recipes))
		return nil

	case "update":
		fs := flag.NewFlagSet("data update", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		srcKind := fs.String("source", "seed", "data source: seed | file | url")
		inputPath := fs.String("input", "", "local JSON input path (for -source file)")
		srcURL := fs.String("url", "", "JSON snapshot URL (for -source url)")
		locale := fs.String("locale", "en", "dataset locale")
		outPath := fs.String("out", dataPath, "output touch.json path")
		merge := fs.Bool("merge", true, "preserve existing monsters/zones/milestones if absent in source")
		if err := fs.Parse(subArgs); err != nil {
			return err
		}

		var src importer.Source
		switch strings.ToLower(*srcKind) {
		case "seed":
			src = importer.TouchSeedSource{}
		case "file":
			src = importer.LocalJSONSource{}
		case "url":
			src = importer.HTTPJSONSource{}
		default:
			return fmt.Errorf("unknown -source %q (expected seed, file, or url)", *srcKind)
		}

		gd, err := importer.Update(context.Background(), src, importer.FetchOptions{
			Locale:    *locale,
			InputPath: *inputPath,
			URL:       *srcURL,
		}, *outPath, *merge)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Updated %s (game=%s, source=%s, items=%d, recipes=%d, sets=%d, professions=%d)\n",
			*outPath, gd.Game, gd.Source, len(gd.Items), len(gd.Recipes), len(gd.Sets), len(gd.Professions))
		return nil

	case "enrich":
		fs := flag.NewFlagSet("data enrich", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		from := fs.String("from", "encyclopedia", "enrichment source (encyclopedia)")
		only := fs.String("only", "image_url", "field to enrich: image_url | stats | set_name | drops")
		cacheDir := fs.String("cache", importer.DefaultCacheDir, "disk cache directory")
		limit := fs.Int("limit", 0, "max uncached items to fetch (0 = all)")
		refresh := fs.Bool("refresh", false, "bypass disk cache")
		if err := fs.Parse(subArgs); err != nil {
			return err
		}
		gd, err := data.Load(dataPath)
		if err != nil {
			return err
		}
		rep, err := importer.Enrich(context.Background(), gd, importer.EnrichOptions{
			From:     *from,
			Only:     *only,
			CacheDir: *cacheDir,
			Limit:    *limit,
			Refresh:  *refresh,
		})
		if err != nil {
			return err
		}
		if err := importer.Validate(gd); err != nil {
			return err
		}
		if err := data.Save(dataPath, gd); err != nil {
			return err
		}
		fmt.Fprintf(out, "Enriched %s (%s): cache_hits=%d fetched=%d updated=%d skipped=%d\n",
			dataPath, *only, rep.CacheHits, rep.Fetched, rep.Updated, rep.Skipped)
		return nil

	default:
		return fmt.Errorf("unknown data subcommand %q (expected info, update, validate, or enrich)", sub)
	}
}

func runProfile(args []string, svc *profile.Service, out io.Writer) error {
	if len(args) == 0 || args[0] == "show" {
		p, err := svc.Active()
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Active: %s (id=%d, class=%s, level=%d, server=%s, budget=%d, bonus_pack=%v)\n",
			p.Name, p.ID, p.Class, p.Level, p.Server, p.Budget, p.BonusPack)
		return nil
	}

	switch args[0] {
	case "list":
		all, err := svc.List()
		if err != nil {
			return err
		}
		active, _ := svc.Active()
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ACTIVE\tID\tNAME\tCLASS\tLEVEL\tSERVER\tBUDGET")
		for _, p := range all {
			mark := ""
			if p.ID == active.ID {
				mark = "*"
			}
			fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%d\t%s\t%d\n", mark, p.ID, p.Name, p.Class, p.Level, p.Server, p.Budget)
		}
		return tw.Flush()

	case "create":
		fs := flag.NewFlagSet("profile create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		name := fs.String("name", "", "character name")
		class := fs.String("class", "Cra", "character class")
		level := fs.Int("level", 1, "character level")
		server := fs.String("server", "Talok", "game server")
		budget := fs.Int64("budget", 0, "kamas budget")
		bonus := fs.Bool("bonus-pack", false, "Bonus Pack active")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		p, err := svc.Create(store.Profile{
			Name:      *name,
			Class:     *class,
			Level:     *level,
			Server:    *server,
			Budget:    *budget,
			BonusPack: *bonus,
		})
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Created profile %s (id=%d, server=%s)\n", p.Name, p.ID, p.Server)
		return nil

	case "use":
		if len(args) < 2 {
			return fmt.Errorf("usage: dofus profile use <name|id>")
		}
		target := args[1]
		var p store.Profile
		var err error
		if id, parseErr := strconv.ParseInt(target, 10, 64); parseErr == nil {
			p, err = svc.Switch(id)
		} else {
			p, err = svc.SwitchByName(target)
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Switched active profile to %s (id=%d, server=%s)\n", p.Name, p.ID, p.Server)
		return nil

	case "update":
		p, err := svc.Active()
		if err != nil {
			return err
		}
		fs := flag.NewFlagSet("profile update", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		level := fs.Int("level", p.Level, "character level")
		server := fs.String("server", p.Server, "game server")
		budget := fs.Int64("budget", p.Budget, "kamas budget")
		class := fs.String("class", p.Class, "character class")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		p.Level = *level
		p.Server = *server
		p.Budget = *budget
		p.Class = *class
		updated, err := svc.Update(p)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Updated %s (level=%d, server=%s, budget=%d)\n", updated.Name, updated.Level, updated.Server, updated.Budget)
		return nil

	default:
		return fmt.Errorf("unknown profile subcommand %q", args[0])
	}
}

func runPrice(args []string, profSvc *profile.Service, econSvc *economy.Service, gd *data.GameData, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: dofus price <set|list>")
	}
	active, err := profSvc.Active()
	if err != nil {
		return err
	}
	switch args[0] {
	case "set":
		fs := flag.NewFlagSet("price set", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		server := fs.String("server", active.Server, "server name")
		x10 := fs.Int64("x10", 0, "price for 10x")
		x100 := fs.Int64("x100", 0, "price for 100x")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		pos := fs.Args()
		if len(pos) < 2 {
			return fmt.Errorf("usage: dofus price set [-server S] <item> <kamas>")
		}
		itemName := strings.Join(pos[:len(pos)-1], " ")
		unit, err := strconv.ParseInt(pos[len(pos)-1], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid price %q: %w", pos[len(pos)-1], err)
		}
		obs, err := econSvc.SetPrice(*server, itemName, unit, *x10, *x100, gd)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Saved [%s] %s = %d kamas\n", obs.Server, obs.ItemName, obs.PriceUnit)
		return nil

	case "list":
		fs := flag.NewFlagSet("price list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		server := fs.String("server", active.Server, "server name")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		entries, err := econSvc.ListPrices(*server)
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			fmt.Fprintf(out, "No prices recorded on server %s.\n", *server)
			return nil
		}
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ITEM\tUNIT\tx10\tx100\tSTALE\tOBSERVED")
		for _, e := range entries {
			stale := ""
			if e.Stale {
				stale = "STALE"
			}
			fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%s\t%s\n", e.ItemName, e.PriceUnit, e.Price10, e.Price100, stale, e.ObservedAt)
		}
		return tw.Flush()

	default:
		return fmt.Errorf("unknown price subcommand %q", args[0])
	}
}

func runCraft(args []string, profSvc *profile.Service, econSvc *economy.Service, gd *data.GameData, out io.Writer) error {
	active, err := profSvc.Active()
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("craft", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	server := fs.String("server", active.Server, "server name")
	qty := fs.Int("qty", 1, "craft quantity (e.g. 1, 5, 10)")
	limit := fs.Int("limit", 20, "max rows")
	myProf := fs.Bool("my-professions", false, "filter to active profile professions")
	withinBudget := fs.Bool("within-budget", false, "filter to capital <= active profile budget")
	profession := fs.String("profession", "", "filter by profession name")
	shopping := fs.String("shopping", "", "print optimal x1/x10/x100 shopping list for recipe name")
	checklist := fs.Bool("checklist", false, "print prioritized missing/stale ingredients to price-check")
	if err := fs.Parse(args); err != nil {
		return err
	}

	prof := active
	prof.Server = *server

	if *checklist {
		items, err := econSvc.BuildPriceCheckChecklist(prof, gd)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			fmt.Fprintf(out, "All recipe ingredients and results on %s have fresh prices.\n", *server)
			return nil
		}
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "PRIORITY\tITEM\tSTATUS\tUSED_BY\tPROFESSIONS")
		for _, it := range items {
			prio := ""
			if it.Priority {
				prio = "*"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\n", prio, it.ItemName, it.Status, it.UsedByRecipes, strings.Join(it.Professions, ","))
		}
		return tw.Flush()
	}

	rows, err := econSvc.AnalyzeCraftsWithOptions(prof, gd, economy.CraftFilter{
		Qty:               *qty,
		OnlyMyProfessions: *myProf,
		WithinBudget:      *withinBudget,
		Profession:        *profession,
	})
	if err != nil {
		return err
	}

	if strings.TrimSpace(*shopping) != "" {
		target := strings.TrimSpace(strings.ToLower(*shopping))
		for _, r := range rows {
			if strings.ToLower(r.ResultName) == target {
				fmt.Fprintf(out, "%s x%d (%s, %s) · Capital: %d k · Breakeven/u: %d k · Net: %d k (%.1f%% ROI)\n",
					r.ResultName, r.Qty, r.Profession, r.ItemTag, r.CapitalRequired, r.BreakevenPrice, r.NetProfit, r.ROIPercent)
				tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
				fmt.Fprintln(tw, "INGREDIENT\tREQ\tx1\tx10\tx100\tLEFTOVER\tCOST\tFRESHNESS")
				for _, line := range r.ShoppingList {
					fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%d\t%d\t%s\n",
						line.ItemName, line.RequiredQty, line.Count1, line.Count10, line.Count100, line.LeftoverQty, line.Cost, line.Freshness)
				}
				return tw.Flush()
			}
		}
		return fmt.Errorf("recipe %q not found in filtered results", *shopping)
	}

	if len(rows) > *limit {
		rows = rows[:*limit]
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ITEM\tTAG\tPROF\tQTY\tCAPITAL\tBREAKEVEN\tSELL\tFEE(2%)\tNET\tROI%\tFRESH")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%.1f%%\t%s\n",
			r.ResultName, r.ItemTag, r.Profession, r.Qty, r.CapitalRequired, r.BreakevenPrice, r.SellPrice, r.ListingFee, r.NetProfit, r.ROIPercent, r.Freshness)
	}
	return tw.Flush()
}

func runVision(args []string, profSvc *profile.Service, out io.Writer) error {
	sub := "status"
	if len(args) > 0 {
		sub = args[0]
	}
	if sub != "status" {
		return fmt.Errorf("unknown vision subcommand %q (expected status)", sub)
	}
	cfg, err := profSvc.Settings()
	if err != nil {
		return err
	}
	st := vision.NewClient(cfg.Ollama, nil).CheckHealth(context.Background())
	fmt.Fprintf(out, "Provider: %s | Endpoint: %s | Model: %s | Ready: %v\n", st.Provider, st.Endpoint, st.VisionModel, st.OK)
	fmt.Fprintln(out, st.Message)
	return nil
}

func runFarm(args []string, st *store.Store, profSvc *profile.Service, econSvc *economy.Service, gd *data.GameData, out io.Writer) error {
	active, err := profSvc.Active()
	if err != nil {
		return err
	}
	if len(args) > 0 && args[0] == "log" {
		fs := flag.NewFlagSet("farm log", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		zone := fs.String("zone", "", "zone name or id")
		mins := fs.Int("min", 0, "duration in minutes")
		secs := fs.Int("sec", 0, "duration in seconds")
		fights := fs.Int("fights", 0, "fights completed")
		kamas := fs.Int64("kamas", 0, "kamas earned")
		xp := fs.Int64("xp", 0, "xp earned")
		notes := fs.String("notes", "", "session notes")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *zone == "" {
			return fmt.Errorf("usage: dofus farm log -zone <name> [-min <m>] [-sec <s>] [-fights <n>] [-kamas <k>] [-xp <x>]")
		}
		durSec := *secs
		if durSec <= 0 && *mins > 0 {
			durSec = *mins * 60
		}
		if durSec <= 0 {
			durSec = 30 * 60
		}
		zoneID := strings.ToLower(strings.ReplaceAll(*zone, " ", "-"))
		zoneName := *zone
		if gd != nil {
			if z, ok := gd.FindZone(*zone); ok {
				zoneID = z.ID
				zoneName = z.Name
			}
		}
		fsRec, err := st.AddFarmSession(store.FarmSession{
			ProfileID:   active.ID,
			ZoneID:      zoneID,
			ZoneName:    zoneName,
			DurationMin: *mins,
			DurationSec: durSec,
			FightsDone:  *fights,
			KamasEarned: *kamas,
			XPEarned:    *xp,
			Notes:       *notes,
		})
		if err != nil {
			return err
		}
		if fsRec.FightsDone > 0 && fsRec.DurationSec > 0 {
			fph := float64(fsRec.FightsDone) / (float64(fsRec.DurationSec) / 3600.0)
			fmt.Fprintf(out, "Logged %s (%ds, %d fights = %.1f fights/hr, %d kamas, %d XP)\n",
				fsRec.ZoneName, fsRec.DurationSec, fsRec.FightsDone, fph, fsRec.KamasEarned, fsRec.XPEarned)
		} else {
			fmt.Fprintf(out, "Logged %s (%d min, %d kamas, %d XP)\n", fsRec.ZoneName, fsRec.DurationMin, fsRec.KamasEarned, fsRec.XPEarned)
		}
		return nil
	}

	if len(args) > 0 && args[0] == "sessions" {
		sessions, err := st.ListFarmSessions(active.ID)
		if err != nil {
			return err
		}
		if len(sessions) == 0 {
			fmt.Fprintln(out, "No farm sessions recorded yet.")
			return nil
		}
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ZONE\tDURATION\tFIGHTS\tFIGHTS/HR\tKAMAS\tXP\tRECORDED")
		for _, ss := range sessions {
			fph := "-"
			if ss.FightsDone > 0 && ss.DurationSec > 0 {
				fph = fmt.Sprintf("%.1f", float64(ss.FightsDone)/(float64(ss.DurationSec)/3600.0))
			}
			fmt.Fprintf(tw, "%s\t%ds\t%d\t%s\t%d\t%d\t%s\n", ss.ZoneName, ss.DurationSec, ss.FightsDone, fph, ss.KamasEarned, ss.XPEarned, ss.RecordedAt)
		}
		return tw.Flush()
	}

	listArgs := args
	if len(args) > 0 && args[0] == "list" {
		listArgs = args[1:]
	}
	fs := flag.NewFlagSet("farm", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	zoneFilter := fs.String("zone", "", "show drop breakdown for a specific zone")
	if err := fs.Parse(listArgs); err != nil {
		return err
	}

	spots, err := econSvc.RankFarmSpots(active, gd)
	if err != nil {
		return err
	}

	if *zoneFilter != "" {
		q := strings.ToLower(strings.TrimSpace(*zoneFilter))
		for _, s := range spots {
			if strings.ToLower(s.ZoneID) == q || strings.ToLower(s.ZoneName) == q {
				fmt.Fprintf(out, "%s (%s) — %.1f kamas/fight × %.1f fights/hr (%s) = %d kamas/hr | %d XP/hr [source=%s, bonus_pack=%v]\n",
					s.ZoneName, s.LevelRange, s.ExpectedKamasPerFight, s.FightsPerHr, s.SpeedSource, s.KamasPerHr, s.XPPerHr, s.PriceSource, s.BonusPackApplied)
				tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
				fmt.Fprintln(tw, "MONSTER\tDROP\tBASE%\tEFF%\tHDV UNIT\tEXPECTED/KILL")
				for _, d := range s.Drops {
					priceStr := fmt.Sprintf("%d", d.UnitPrice)
					if d.MissingPrice {
						priceStr = "missing"
					}
					fmt.Fprintf(tw, "%s\t%s\t%.1f%%\t%.1f%%\t%s\t%.1f\n",
						d.MonsterName, d.ItemName, d.BaseRate*100, d.EffectiveRate*100, priceStr, d.ExpectedKamas)
				}
				return tw.Flush()
			}
		}
		return fmt.Errorf("zone %q not found", *zoneFilter)
	}

	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "MATCH\tZONE\tLEVELS\tKAMAS/FIGHT\tFIGHTS/HR\tKAMAS/HR\tXP/HR\tSOURCE")
	for _, s := range spots {
		mark := ""
		if s.InBracket {
			mark = "*"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%.1f\t%.1f\t%d\t%d\t%s/%s\n",
			mark, s.ZoneName, s.LevelRange, s.ExpectedKamasPerFight, s.FightsPerHr, s.KamasPerHr, s.XPPerHr, s.PriceSource, s.SpeedSource)
	}
	return tw.Flush()
}

func runPlan(args []string, dataPath string, profSvc *profile.Service, planSvc *planner.Service, gd *data.GameData, out io.Writer) error {
	active, err := profSvc.Active()
	if err != nil {
		return err
	}
	cat, catErr := planner.LoadCatalog(planner.DefaultCatalogPath(dataPath))

	if len(args) > 0 && (args[0] == "check" || args[0] == "uncheck") {
		isUncheck := args[0] == "uncheck"
		fs := flag.NewFlagSet("plan "+args[0], flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		undo := fs.Bool("undo", false, "mark milestone/task incomplete")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		completed := !isUncheck && !*undo
		pos := fs.Args()
		if len(pos) == 1 && cat != nil {
			m, ok := cat.FindMilestone(pos[0])
			if !ok {
				return fmt.Errorf("milestone %q not found in catalog", pos[0])
			}
			if err := planSvc.ToggleMilestone(active.ID, string(m.Track), m.ID, completed); err != nil {
				return err
			}
			fmt.Fprintf(out, "Updated %s (%s) completed=%v\n", m.ID, m.Track, completed)
			return nil
		}
		if len(pos) < 2 {
			return fmt.Errorf("usage: dofus plan %s [-undo] <milestone_id> [task_id]", args[0])
		}
		if err := planSvc.ToggleTask(active.ID, pos[0], pos[1], completed); err != nil {
			return err
		}
		fmt.Fprintf(out, "Updated %s/%s completed=%v\n", pos[0], pos[1], completed)
		return nil
	}

	if catErr != nil {
		// Fallback to legacy milestone view if catalog cannot be loaded.
		view, err := planSvc.BuildPlan(active, gd)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Character: %s (Level %d) — %s (%d levels to next bracket)\n",
			view.ProfileName, view.Level, view.MilestoneTitle, view.LevelsToNext)
		for _, t := range view.Tasks {
			box := "[ ]"
			if t.Completed {
				box = "[x]"
			}
			fmt.Fprintf(out, "  %s %s (%s) [%s/%s]\n", box, t.Title, t.Kind, view.MilestoneID, t.ID)
		}
		return nil
	}

	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	modeFlag := fs.String("mode", "balanced", "goal mode: balanced | rush_xp | make_kamas")
	timeFlag := fs.Int("time", 0, "session minutes: 30 | 60 | 120")
	trackFlag := fs.String("track", "all", "track filter: all | dofus_quests | touch_accelerators | daily_checklist | gear_breakpoints")
	if err := fs.Parse(args); err != nil {
		return err
	}

	brief, err := planSvc.BuildSessionBrief(active, gd, cat, planner.BriefOptions{
		GoalMode:   planner.NormalizeGoalMode(*modeFlag),
		SessionMin: *timeFlag,
	})
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "Session Brief — %s (Lv %d %s, %s) | mode=%s | %dm | %.2f ms\n",
		brief.ProfileName, brief.Level, brief.Class, strings.Join(brief.Elements, "/"),
		brief.GoalMode, brief.SessionMin, float64(brief.GeneratedInMicros)/1000.0)
	fmt.Fprintf(out, "Progress: %d/%d milestones completed (daily date %s)\n",
		brief.TotalCompleted, brief.TotalMilestones, brief.DailyDate)

	if brief.NextGearBreakpoint != nil {
		bp := brief.NextGearBreakpoint
		fmt.Fprintf(out, "Next Gear Breakpoint: %s | %s | est %d k | budget gap: %d k\n",
			bp.Title, bp.TargetAPMP, bp.LiveCost, bp.BudgetGap)
	}

	fmt.Fprintf(out, "\nRecommended for this %dm session (%dm total):\n", brief.SessionMin, brief.RecommendedMin)
	for i, r := range brief.Recommended {
		fmt.Fprintf(out, "  %d. [%s] %s (%dm, Lv %d-%d) — %s\n",
			i+1, r.ID, r.Title, r.EstMinutes, r.MinLevel, r.MaxLevel, r.Reason)
	}

	filterTrack := strings.ToLower(strings.TrimSpace(*trackFlag))
	for _, tr := range brief.Tracks {
		if filterTrack != "" && filterTrack != "all" && string(tr.ID) != filterTrack {
			continue
		}
		fmt.Fprintf(out, "\n== %s (%d/%d) ==\n", tr.Title, tr.CompletedCount, tr.TotalCount)
		for _, it := range tr.Items {
			box := "[ ]"
			if it.Completed {
				box = "[x]"
			}
			extra := fmt.Sprintf("Lv %d-%d, %dm", it.MinLevel, it.MaxLevel, it.EstMinutes)
			if it.Track == planner.TrackGearBreakpoints {
				extra = fmt.Sprintf("Lv %d, %s, est %d k, gap %d k", it.BreakpointLevel, it.TargetAPMP, it.LiveCost, it.BudgetGap)
			} else if it.AlmanaxOffering && it.LinkedItemName != "" {
				extra += fmt.Sprintf(", HDV %s=%d k (%s)", it.LinkedItemName, it.LinkedItemPrice, it.LinkedItemFreshness)
			}
			fmt.Fprintf(out, "  %s [%s] %s (%s)\n", box, it.ID, it.Title, extra)
		}
	}
	return nil
}

func runCoach(args []string, dataPath string, profSvc *profile.Service, coachSvc *coach.Service, gd *data.GameData, out io.Writer) error {
	fs := flag.NewFlagSet("coach", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	modeFlag := fs.String("mode", "balanced", "goal mode: balanced | rush_xp | make_kamas")
	timeFlag := fs.Int("time", 0, "session minutes: 30 | 60 | 120")
	snapshotOnly := fs.Bool("snapshot", false, "print grounded live JSON snapshot without calling LLM")
	if err := fs.Parse(args); err != nil {
		return err
	}

	active, err := profSvc.Active()
	if err != nil {
		return err
	}
	cat, err := planner.LoadCatalog(planner.DefaultCatalogPath(dataPath))
	if err != nil {
		return err
	}
	opts := planner.BriefOptions{
		GoalMode:   planner.NormalizeGoalMode(*modeFlag),
		SessionMin: *timeFlag,
	}

	if *snapshotOnly {
		snap, err := coachSvc.BuildSnapshot(active, gd, cat, opts)
		if err != nil {
			return err
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(snap)
	}

	question := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if question == "" {
		return fmt.Errorf("usage: dofus coach [-mode balanced|rush_xp|make_kamas] [-time 30|60|120] [-snapshot] \"<question>\"")
	}

	cfg, err := profSvc.Settings()
	if err != nil {
		return err
	}
	vc := vision.NewClient(cfg.Ollama, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	resp, err := coachSvc.Ask(ctx, vc, active, gd, cat, opts, question)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Coach (%s via %s, %d ms):\n%s\n", resp.Model, resp.Provider, resp.LatencyMs, resp.Answer)
	return nil
}

func runFight(args []string, dataPath string, st *store.Store, profSvc *profile.Service, gd *data.GameData, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: dofus fight search|card|scan|tactics ...")
	}
	tacticsPath := ""
	if strings.TrimSpace(dataPath) != "" {
		tacticsPath = filepath.Join(filepath.Dir(dataPath), "fight_tactics.json")
	}
	cat, err := fight.LoadCatalog(tacticsPath)
	if err != nil {
		return err
	}
	sub := args[0]
	rest := args[1:]

	switch sub {
	case "search":
		fs := flag.NewFlagSet("fight search", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		bossesOnly := fs.Bool("bosses", false, "only show dungeon bosses")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		q := strings.Join(fs.Args(), " ")
		results := fight.SearchMonsters(gd, cat, q, *bossesOnly, 20)
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tNAME\tLV\tBOSS\tZONE\tBADGES")
		for _, r := range results {
			boss := ""
			if r.IsBoss {
				boss = "BOSS"
			}
			fmt.Fprintf(tw, "%d\t%s\t%d\t%s\t%s\t%s\n", r.ID, r.Name, r.Level, boss, r.Zone, strings.Join(r.DangerBadges, ","))
		}
		return tw.Flush()

	case "card":
		if len(rest) == 0 {
			return fmt.Errorf("usage: dofus fight card <id-or-name...>")
		}
		active, err := profSvc.Active()
		if err != nil {
			return err
		}
		entries, err := resolveMonsterEntries(rest, gd)
		if err != nil {
			return err
		}
		notesList, _ := st.ListBossNotes()
		notesMap := make(map[int]store.BossNote, len(notesList))
		for _, n := range notesList {
			notesMap[n.BossID] = n
		}
		card := fight.BuildFightCard(active, gd, cat, entries, notesMap)
		printFightCard(out, card)
		return nil

	case "scan":
		fs := flag.NewFlagSet("fight scan", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		imgPath := fs.String("image", "", "path to fight PNG screenshot")
		dungeon := fs.Bool("dungeon", false, "use 10m keep_alive (Dungeon Mode)")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if strings.TrimSpace(*imgPath) == "" {
			return fmt.Errorf("usage: dofus fight scan -image <path> [-dungeon]")
		}
		pngBytes, err := os.ReadFile(*imgPath)
		if err != nil {
			return err
		}
		active, err := profSvc.Active()
		if err != nil {
			return err
		}
		cfg, err := profSvc.Settings()
		if err != nil {
			return err
		}
		vc := vision.NewClient(cfg.Ollama, nil)
		notesList, _ := st.ListBossNotes()
		notesMap := make(map[int]store.BossNote, len(notesList))
		for _, n := range notesList {
			notesMap[n.BossID] = n
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		res, err := fight.ScanFightScreenshot(ctx, vc, active, gd, cat, notesMap, pngBytes, *dungeon)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Scanned via %s (%s, %d ms, view=%s)\n", res.Model, res.Provider, res.DurationMs, res.ViewType)
		if len(res.Unmatched) > 0 {
			fmt.Fprintf(out, "Unmatched: %s\n", strings.Join(res.Unmatched, ", "))
		}
		printFightCard(out, res.Card)
		return nil

	case "tactics":
		fs := flag.NewFlagSet("fight tactics", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		question := fs.String("q", "", "optional tactical question")
		dungeon := fs.Bool("dungeon", false, "use 10m keep_alive (Dungeon Mode)")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if len(fs.Args()) == 0 {
			return fmt.Errorf("usage: dofus fight tactics [-q question] [-dungeon] <id-or-name...>")
		}
		active, err := profSvc.Active()
		if err != nil {
			return err
		}
		entries, err := resolveMonsterEntries(fs.Args(), gd)
		if err != nil {
			return err
		}
		notesList, _ := st.ListBossNotes()
		notesMap := make(map[int]store.BossNote, len(notesList))
		for _, n := range notesList {
			notesMap[n.BossID] = n
		}
		card := fight.BuildFightCard(active, gd, cat, entries, notesMap)
		cfg, err := profSvc.Settings()
		if err != nil {
			return err
		}
		vc := vision.NewClient(cfg.Ollama, nil)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		resp, err := fight.AskTactics(ctx, vc, card, *question, *dungeon)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Tactics (%s via %s, %d ms):\n%s\n", resp.Model, resp.Provider, resp.LatencyMs, resp.Answer)
		return nil

	default:
		return fmt.Errorf("unknown fight subcommand %q (expected search, card, scan, or tactics)", sub)
	}
}

func resolveMonsterEntries(tokens []string, gd *data.GameData) ([]fight.MonsterEntry, error) {
	entries := make([]fight.MonsterEntry, 0, len(tokens))
	for _, tok := range tokens {
		if id, err := strconv.Atoi(strings.TrimSpace(tok)); err == nil && id > 0 {
			entries = append(entries, fight.MonsterEntry{MonsterID: id, Count: 1})
			continue
		}
		m, _, ok := fight.MatchMonster(tok, 0, gd)
		if !ok {
			return nil, fmt.Errorf("monster %q not found in Touch dataset", tok)
		}
		entries = append(entries, fight.MonsterEntry{MonsterID: m.ID, Count: 1})
	}
	return entries, nil
}

func printFightCard(out io.Writer, card fight.FightCard) {
	fmt.Fprintf(out, "Fight Card for %s (%s Lv.%d, elements=%s) — Recommended: %s\n",
		card.ProfileName, card.ProfileClass, card.ProfileLevel,
		strings.Join(card.ProfileElements, ","), card.RecommendedElement)
	for _, mc := range card.Monsters {
		fmt.Fprintf(out, "\n%s (Lv.%d, HP:%d, AP:%d, MP:%d)", mc.Monster.Name, mc.Monster.Level, mc.Monster.HP, mc.Monster.AP, mc.Monster.MP)
		if len(mc.DangerBadges) > 0 {
			fmt.Fprintf(out, " [%s]", strings.Join(mc.DangerBadges, " | "))
		}
		fmt.Fprintln(out)
		for _, el := range mc.Elements {
			star := ""
			if el.ProfileMatch {
				star = "*"
			}
			fmt.Fprintf(out, "  %s%s:%d%%", el.Element, star, el.Resistance)
		}
		fmt.Fprintln(out)
		if mc.DeInvulnTrigger != "" {
			fmt.Fprintf(out, "  Trigger: %s\n", mc.DeInvulnTrigger)
		}
		for _, a := range mc.DungeonAchievements {
			fmt.Fprintf(out, "  Achievement [%s]: %s\n", a.Name, a.Tip)
		}
		if mc.PersonalNote != "" {
			fmt.Fprintf(out, "  Personal Note: %s\n", mc.PersonalNote)
		}
	}
}

func runBuild(args []string, dataPath string, st *store.Store, profSvc *profile.Service, gd *data.GameData, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: dofus build templates|template|import|scan|list|price|pin|own|mode|feed-hdv|upgrades ...")
	}
	active, err := profSvc.Active()
	if err != nil {
		return err
	}
	buildSvc := build.NewService(st)
	templatesPath := ""
	if strings.TrimSpace(dataPath) != "" {
		templatesPath = filepath.Join(filepath.Dir(dataPath), "build_templates.json")
	}

	sub := args[0]
	rest := args[1:]

	switch sub {
	case "templates":
		cat, err := build.LoadTemplates(templatesPath)
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tLEVEL\tNAME\tAP/MP\tROLE")
		for _, tpl := range cat.Templates {
			fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%s\n", tpl.ID, tpl.Level, tpl.Name, tpl.TargetAPMP, tpl.Role)
		}
		return tw.Flush()

	case "template":
		if len(rest) == 0 {
			return fmt.Errorf("usage: dofus build template <level|id> [-save] [-pin]")
		}
		query := rest[0]
		fs := flag.NewFlagSet("build template", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		saveFlag := fs.Bool("save", true, "save template as a GoalBuild")
		pinFlag := fs.Bool("pin", false, "pin as active GoalBuild")
		if err := fs.Parse(rest[1:]); err != nil {
			return err
		}
		cat, err := build.LoadTemplates(templatesPath)
		if err != nil {
			return err
		}
		tpl, ok := cat.FindTemplate(query)
		if !ok {
			return fmt.Errorf("build template %q not found", query)
		}
		gb := build.ToGoalBuild(tpl, active.ID)
		if *saveFlag || *pinFlag {
			gb, err = st.SaveGoalBuild(gb)
			if err != nil {
				return err
			}
			if *pinFlag {
				if err := st.PinGoalBuild(active.ID, gb.ID); err != nil {
					return err
				}
				gb.IsPinned = true
			}
		}
		list, err := buildSvc.PriceBuild(active, gd, gb)
		if err != nil {
			return err
		}
		printBuildShoppingList(out, list)
		return nil

	case "import":
		fs := flag.NewFlagSet("build import", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fileFlag := fs.String("file", "", "path to pasted build text file")
		textFlag := fs.String("text", "", "inline build text")
		nameFlag := fs.String("name", "", "build name")
		levelFlag := fs.Int("level", 0, "target level")
		saveFlag := fs.Bool("save", true, "save imported build")
		pinFlag := fs.Bool("pin", false, "pin as active GoalBuild")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		rawText := *textFlag
		if *fileFlag != "" {
			rawBytes, err := os.ReadFile(*fileFlag)
			if err != nil {
				return err
			}
			rawText = string(rawBytes)
		}
		if strings.TrimSpace(rawText) == "" {
			return fmt.Errorf("provide -file or -text")
		}
		res := build.ParseBuildText(rawText, gd)
		if strings.TrimSpace(*nameFlag) != "" {
			res.Name = strings.TrimSpace(*nameFlag)
		}
		if *levelFlag > 0 {
			res.TargetLevel = *levelFlag
		}
		gb := store.GoalBuild{
			ProfileID:     active.ID,
			Name:          res.Name,
			TargetLevel:   res.TargetLevel,
			Slots:         res.Slots,
			OwnedSlots:    map[string]bool{},
			ModeOverrides: map[string]string{},
		}
		if *saveFlag || *pinFlag {
			gb, err = st.SaveGoalBuild(gb)
			if err != nil {
				return err
			}
			if *pinFlag {
				if err := st.PinGoalBuild(active.ID, gb.ID); err != nil {
					return err
				}
				gb.IsPinned = true
			}
		}
		list, err := buildSvc.PriceBuild(active, gd, gb)
		if err != nil {
			return err
		}
		printBuildShoppingList(out, list)
		return nil

	case "scan":
		if len(rest) == 0 {
			return fmt.Errorf("usage: dofus build scan <screenshot.png> [-name <name>] [-level <n>] [-save] [-pin]")
		}
		shotPath := rest[0]
		fs := flag.NewFlagSet("build scan", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		nameFlag := fs.String("name", "", "build name")
		levelFlag := fs.Int("level", 0, "target level")
		saveFlag := fs.Bool("save", true, "save scanned build")
		pinFlag := fs.Bool("pin", false, "pin as active GoalBuild")
		if err := fs.Parse(rest[1:]); err != nil {
			return err
		}
		pngBytes, err := os.ReadFile(shotPath)
		if err != nil {
			return err
		}
		cfg, _ := st.GetAppSettings()
		vc := vision.NewClient(cfg.Ollama, nil)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		res, err := build.ImportFromScreenshot(ctx, vc, pngBytes, gd)
		if err != nil {
			return err
		}
		if strings.TrimSpace(*nameFlag) != "" {
			res.Name = strings.TrimSpace(*nameFlag)
		}
		if *levelFlag > 0 {
			res.TargetLevel = *levelFlag
		}
		gb := store.GoalBuild{
			ProfileID:     active.ID,
			Name:          res.Name,
			TargetLevel:   res.TargetLevel,
			Slots:         res.Slots,
			OwnedSlots:    map[string]bool{},
			ModeOverrides: map[string]string{},
		}
		if *saveFlag || *pinFlag {
			gb, err = st.SaveGoalBuild(gb)
			if err != nil {
				return err
			}
			if *pinFlag {
				if err := st.PinGoalBuild(active.ID, gb.ID); err != nil {
					return err
				}
				gb.IsPinned = true
			}
		}
		list, err := buildSvc.PriceBuild(active, gd, gb)
		if err != nil {
			return err
		}
		printBuildShoppingList(out, list)
		return nil

	case "list":
		builds, err := st.ListGoalBuilds(active.ID)
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tPINNED\tLEVEL\tSLOTS\tNAME")
		for _, b := range builds {
			pin := ""
			if b.IsPinned {
				pin = "*"
			}
			fmt.Fprintf(tw, "%d\t%s\t%d\t%d\t%s\n", b.ID, pin, b.TargetLevel, len(b.Slots), b.Name)
		}
		return tw.Flush()

	case "price":
		if len(rest) == 0 {
			return fmt.Errorf("usage: dofus build price <build_id>")
		}
		id, err := strconv.ParseInt(rest[0], 10, 64)
		if err != nil {
			return err
		}
		gb, ok, err := st.GetGoalBuild(active.ID, id)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("goal build %d not found", id)
		}
		list, err := buildSvc.PriceBuild(active, gd, gb)
		if err != nil {
			return err
		}
		printBuildShoppingList(out, list)
		return nil

	case "pin":
		if len(rest) == 0 {
			return fmt.Errorf("usage: dofus build pin <build_id>")
		}
		id, err := strconv.ParseInt(rest[0], 10, 64)
		if err != nil {
			return err
		}
		list, added, err := buildSvc.PinAndSync(active, gd, id)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Pinned build #%d %s (remaining=%d k, budget_gap=%d k, watchlist_added=%d)\n",
			list.BuildID, list.BuildName, list.RemainingCost, list.BudgetGap, len(added))
		return nil

	case "own":
		if len(rest) < 3 {
			return fmt.Errorf("usage: dofus build own <build_id> <slot> <true|false>")
		}
		id, err := strconv.ParseInt(rest[0], 10, 64)
		if err != nil {
			return err
		}
		slot := build.NormalizeSlot(rest[1])
		if slot == "" {
			return fmt.Errorf("unknown slot %q", rest[1])
		}
		owned, err := strconv.ParseBool(rest[2])
		if err != nil {
			return err
		}
		gb, ok, err := st.GetGoalBuild(active.ID, id)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("goal build %d not found", id)
		}
		if owned {
			gb.OwnedSlots[slot] = true
		} else {
			delete(gb.OwnedSlots, slot)
		}
		if _, err := st.SaveGoalBuild(gb); err != nil {
			return err
		}
		list, err := buildSvc.PriceBuild(active, gd, gb)
		if err != nil {
			return err
		}
		printBuildShoppingList(out, list)
		return nil

	case "mode":
		if len(rest) < 3 {
			return fmt.Errorf("usage: dofus build mode <build_id> <slot> <auto|buy|craft>")
		}
		id, err := strconv.ParseInt(rest[0], 10, 64)
		if err != nil {
			return err
		}
		slot := build.NormalizeSlot(rest[1])
		if slot == "" {
			return fmt.Errorf("unknown slot %q", rest[1])
		}
		mode := strings.ToLower(strings.TrimSpace(rest[2]))
		if mode != "auto" && mode != "buy" && mode != "craft" {
			return fmt.Errorf("mode must be auto, buy, or craft")
		}
		gb, ok, err := st.GetGoalBuild(active.ID, id)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("goal build %d not found", id)
		}
		if mode == "auto" {
			delete(gb.ModeOverrides, slot)
		} else {
			gb.ModeOverrides[slot] = mode
		}
		if _, err := st.SaveGoalBuild(gb); err != nil {
			return err
		}
		list, err := buildSvc.PriceBuild(active, gd, gb)
		if err != nil {
			return err
		}
		printBuildShoppingList(out, list)
		return nil

	case "feed-hdv":
		if len(rest) == 0 {
			return fmt.Errorf("usage: dofus build feed-hdv <build_id>")
		}
		id, err := strconv.ParseInt(rest[0], 10, 64)
		if err != nil {
			return err
		}
		gb, ok, err := st.GetGoalBuild(active.ID, id)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("goal build %d not found", id)
		}
		list, err := buildSvc.PriceBuild(active, gd, gb)
		if err != nil {
			return err
		}
		added, err := buildSvc.FeedMissingPricesToWatchlist(active.ID, list)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Added %d missing price(s) to %s HDV watchlist.\n", len(added), active.Name)
		return nil

	case "upgrades":
		if len(rest) == 0 {
			return fmt.Errorf("usage: dofus build upgrades <build_id> [-slot <slot>] [-budget <kamas>] [-limit <n>] [-include-unsafe]")
		}
		id, err := strconv.ParseInt(rest[0], 10, 64)
		if err != nil {
			return err
		}
		fs := flag.NewFlagSet("build upgrades", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		slotFlag := fs.String("slot", "", "filter to a single slot")
		budgetFlag := fs.Int64("budget", 0, "max budget in kamas (defaults to profile budget)")
		limitFlag := fs.Int("limit", 15, "max suggestions to display")
		unsafeFlag := fs.Bool("include-unsafe", false, "include suggestions with condition violations")
		if err := fs.Parse(rest[1:]); err != nil {
			return err
		}
		gb, ok, err := st.GetGoalBuild(active.ID, id)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("goal build %d not found", id)
		}
		report, err := buildSvc.FindUpgrades(active, gd, gb, build.UpgradeOptions{
			Slot:          *slotFlag,
			MaxBudget:     *budgetFlag,
			Limit:         *limitFlag,
			IncludeUnsafe: *unsafeFlag,
		})
		if err != nil {
			return err
		}
		printBuildUpgradeReport(out, report)
		return nil

	default:
		return fmt.Errorf("unknown build subcommand %q", sub)
	}
}

func printBuildUpgradeReport(out io.Writer, r build.UpgradeReport) {
	fmt.Fprintf(out, "Upgrades for Build #%d: %s (Lv.%d %s, budget=%d k, set_bonuses=%d, rejected=%d)\n",
		r.BuildID, r.BuildName, r.ProfileLevel, r.ProfileClass, r.Budget, r.CurrentEval.TotalSetBonusCount, r.RejectedCount)
	if len(r.CurrentEval.SetCounts) > 0 {
		var sets []string
		for name, cnt := range r.CurrentEval.SetCounts {
			sets = append(sets, fmt.Sprintf("%s (%dpc)", name, cnt))
		}
		fmt.Fprintf(out, "Active Sets: %s\n", strings.Join(sets, ", "))
	}
	for _, v := range r.CurrentViolations {
		fmt.Fprintf(out, "CURRENT VIOLATION [%s]: %s\n", v.Kind, v.Message)
	}
	if len(r.Suggestions) == 0 {
		fmt.Fprintln(out, "No matching single-slot upgrades found.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "SLOT\tCURRENT -> CANDIDATE\tCOST\tNET DELTA\tSCORE\tWARNINGS")
	for _, s := range r.Suggestions {
		cur := s.CurrentItem
		if cur == "" {
			cur = "(empty)"
		}
		costStr := fmt.Sprintf("%d k (%s)", s.Cost, s.CostSource)
		if s.MissingPrice {
			costStr = "unpriced"
		}
		var deltas []string
		for k, v := range s.NetStatDelta {
			deltas = append(deltas, fmt.Sprintf("%+d %s", v, k))
		}
		var notes []string
		notes = append(notes, s.Warnings...)
		for _, v := range s.Violations {
			notes = append(notes, v.Message)
		}
		fmt.Fprintf(tw, "%s\t%s -> %s\t%s\t%s\t%+.1f\t%s\n",
			s.Slot, cur, s.CandidateName, costStr, strings.Join(deltas, ", "), s.ScoreDelta, strings.Join(notes, "; "))
	}
	_ = tw.Flush()
}

func printBuildShoppingList(out io.Writer, list build.BuildShoppingList) {
	fmt.Fprintf(out, "Build #%d: %s (Lv.%d, pinned=%v) — Remaining: %d k | Budget Gap: %d k | Craft Savings: %d k\n",
		list.BuildID, list.BuildName, list.TargetLevel, list.IsPinned, list.RemainingCost, list.BudgetGap, list.CraftSavings)
	tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "SLOT\tITEM\tOWNED\tBUY_K\tCRAFT_K\tMODE")
	for _, s := range list.Slots {
		fmt.Fprintf(tw, "%s\t%s\t%v\t%d\t%d\t%s\n", s.Slot, s.ItemName, s.Owned, s.BuyPrice, s.CraftCost, s.EffectiveMode)
	}
	_ = tw.Flush()
	if len(list.CraftMaterials) > 0 {
		fmt.Fprintln(out, "\nConsolidated Craft Shopping List:")
		mtw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
		fmt.Fprintln(mtw, "MATERIAL\tQTY\t100x\t10x\t1x\tTOTAL_K")
		for _, m := range list.CraftMaterials {
			fmt.Fprintf(mtw, "%s\t%d\t%d\t%d\t%d\t%d\n", m.ItemName, m.TotalQty, m.LotMix.Count100, m.LotMix.Count10, m.LotMix.Count1, m.LotMix.TotalCost)
		}
		_ = mtw.Flush()
	}
}
