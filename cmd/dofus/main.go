// Command dofus provides a headless CLI for Dofus Touch progression, economy,
// farming ROI, and profile management over the shared internal/ core.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/economy"
	"dofus-touch-companion/internal/planner"
	"dofus-touch-companion/internal/profile"
	"dofus-touch-companion/internal/store"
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
		gd, err := data.Load(*dataPath)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Game: %s %s (schema v%d, locale=%s, source=%s)\n", gd.Game, gd.GameVersion, gd.SchemaVersion, gd.Locale, gd.Source)
		fmt.Fprintf(out, "Items: %d | Recipes: %d | Monsters: %d | Zones: %d | Milestones: %d\n",
			len(gd.Items), len(gd.Recipes), len(gd.Monsters), len(gd.Zones), len(gd.Milestones))
		return nil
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
		return runFarm(subArgs, st, profSvc, loaded, out)
	case "plan":
		loaded, err := loadData()
		if err != nil {
			return err
		}
		return runPlan(subArgs, profSvc, planSvc, loaded, out)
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
  craft                                 Analyze recipe craft profitability
  farm [list|log]                       Rank farming spots or log a session
  plan [check <milestone> <task>]       Show progression milestone & tasks
  data                                  Inspect data/touch.json metadata`)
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
	limit := fs.Int("limit", 20, "max rows")
	if err := fs.Parse(args); err != nil {
		return err
	}

	rows, err := econSvc.AnalyzeCrafts(*server, gd)
	if err != nil {
		return err
	}
	if len(rows) > *limit {
		rows = rows[:*limit]
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ITEM\tPROF\tCOST\tSELL\tFEE(2%)\tNET\tROI%\tMISSING")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%d\t%.1f%%\t%d\n",
			r.ResultName, r.Profession, r.IngredientCost, r.SellPrice, r.ListingFee, r.NetProfit, r.ROIPercent, r.MissingPrices)
	}
	return tw.Flush()
}

func runFarm(args []string, st *store.Store, profSvc *profile.Service, gd *data.GameData, out io.Writer) error {
	active, err := profSvc.Active()
	if err != nil {
		return err
	}
	if len(args) > 0 && args[0] == "log" {
		fs := flag.NewFlagSet("farm log", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		zone := fs.String("zone", "", "zone name")
		mins := fs.Int("min", 30, "duration in minutes")
		kamas := fs.Int64("kamas", 0, "kamas earned")
		xp := fs.Int64("xp", 0, "xp earned")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *zone == "" {
			return fmt.Errorf("usage: dofus farm log -zone <name> -min <m> -kamas <k> -xp <x>")
		}
		fsRec, err := st.AddFarmSession(store.FarmSession{
			ProfileID:   active.ID,
			ZoneID:      strings.ToLower(strings.ReplaceAll(*zone, " ", "-")),
			ZoneName:    *zone,
			DurationMin: *mins,
			KamasEarned: *kamas,
			XPEarned:    *xp,
		})
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Logged %s (%d min, %d kamas, %d XP)\n", fsRec.ZoneName, fsRec.DurationMin, fsRec.KamasEarned, fsRec.XPEarned)
		return nil
	}

	spots := economy.RankFarmSpots(active, gd)
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "MATCH\tZONE\tLEVELS\tKAMAS/HR\tXP/HR\tNOTES")
	for _, s := range spots {
		mark := ""
		if s.InBracket {
			mark = "*"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%d\t%s\n", mark, s.ZoneName, s.LevelRange, s.KamasPerHr, s.XPPerHr, s.Recommended)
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
