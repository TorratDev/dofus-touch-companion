// Command dofus provides a headless CLI for Dofus Touch progression, economy,
// farming ROI, and profile management over the shared internal/ core.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/economy"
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
		return runPlan(subArgs, profSvc, planSvc, loaded, out)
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
  plan [check <milestone> <task>]       Show progression milestone & tasks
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

func runPlan(args []string, profSvc *profile.Service, planSvc *planner.Service, gd *data.GameData, out io.Writer) error {
	active, err := profSvc.Active()
	if err != nil {
		return err
	}
	if len(args) > 0 && args[0] == "check" {
		fs := flag.NewFlagSet("plan check", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		undo := fs.Bool("undo", false, "mark task incomplete")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		pos := fs.Args()
		if len(pos) < 2 {
			return fmt.Errorf("usage: dofus plan check [-undo] <milestone_id> <task_id>")
		}
		if err := planSvc.ToggleTask(active.ID, pos[0], pos[1], !*undo); err != nil {
			return err
		}
		fmt.Fprintf(out, "Updated %s/%s completed=%v\n", pos[0], pos[1], !*undo)
		return nil
	}

	view, err := planSvc.BuildPlan(active, gd)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Character: %s (Level %d) — %s (%d levels to next bracket)\n",
		view.ProfileName, view.Level, view.MilestoneTitle, view.LevelsToNext)
	if len(view.GearHints) > 0 {
		fmt.Fprintf(out, "Gear hints: %s\n", strings.Join(view.GearHints, ", "))
	}
	for _, t := range view.Tasks {
		box := "[ ]"
		if t.Completed {
			box = "[x]"
		}
		fmt.Fprintf(out, "  %s %s (%s) [%s/%s]\n", box, t.Title, t.Kind, view.MilestoneID, t.ID)
	}
	return nil
}
