package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIEndToEnd(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "companion.db")
	dataPath := filepath.Join("..", "..", "data", "touch.json")

	runCmd := func(args ...string) string {
		t.Helper()
		var buf bytes.Buffer
		full := append([]string{"-db", dbPath, "-data", dataPath}, args...)
		if err := run(full, &buf); err != nil {
			t.Fatalf("run(%v) failed: %v", args, err)
		}
		return buf.String()
	}

	if out := runCmd("data"); !strings.Contains(out, "dofus-touch 3.14.3") {
		t.Fatalf("unexpected data output: %s", out)
	}
	if out := runCmd("profile", "create", "-name", "TestCra", "-class", "Cra", "-level", "25", "-server", "Talok"); !strings.Contains(out, "Created profile TestCra") {
		t.Fatalf("unexpected profile create output: %s", out)
	}
	if out := runCmd("profile", "use", "TestCra"); !strings.Contains(out, "Switched active profile to TestCra") {
		t.Fatalf("unexpected profile use output: %s", out)
	}
	if out := runCmd("price", "set", "Gobball Wool", "120"); !strings.Contains(out, "Gobball Wool = 120") {
		t.Fatalf("unexpected price set output: %s", out)
	}
	if out := runCmd("price", "list"); !strings.Contains(out, "Gobball Wool") {
		t.Fatalf("unexpected price list output: %s", out)
	}
	if out := runCmd("craft"); !strings.Contains(out, "Gobball Amulet") {
		t.Fatalf("unexpected craft output: %s", out)
	}
	if out := runCmd("farm"); !strings.Contains(out, "Gobball Corner") {
		t.Fatalf("unexpected farm output: %s", out)
	}
	if out := runCmd("farm", "log", "-zone", "Tainela / Gobball Corner", "-sec", "600", "-fights", "10", "-kamas", "5000"); !strings.Contains(out, "60.0 fights/hr") {
		t.Fatalf("unexpected farm log output: %s", out)
	}
	if out := runCmd("farm", "sessions"); !strings.Contains(out, "Gobball Corner") || !strings.Contains(out, "60.0") {
		t.Fatalf("unexpected farm sessions output: %s", out)
	}
	if out := runCmd("data", "validate"); !strings.Contains(out, "OK:") {
		t.Fatalf("unexpected data validate output: %s", out)
	}
	if out := runCmd("plan", "-mode", "rush_xp", "-time", "30"); !strings.Contains(out, "Session Brief") || !strings.Contains(out, "Silver Dofus") {
		t.Fatalf("unexpected plan output: %s", out)
	}
	if out := runCmd("plan", "check", "dq-silver-dofus"); !strings.Contains(out, "completed=true") {
		t.Fatalf("unexpected plan check output: %s", out)
	}
	if out := runCmd("coach", "-snapshot"); !strings.Contains(out, "TestCra") || !strings.Contains(out, "unchecked_milestones") {
		t.Fatalf("unexpected coach snapshot output: %s", out)
	}
	if out := runCmd("fight", "search", "-bosses", "gobball"); !strings.Contains(out, "Royal Gobball") {
		t.Fatalf("unexpected fight search output: %s", out)
	}
	if out := runCmd("fight", "card", "104"); !strings.Contains(out, "Ancestral Treechnid") || !strings.Contains(out, "fire") {
		t.Fatalf("unexpected fight card output: %s", out)
	}
	if out := runCmd("build", "templates"); !strings.Contains(out, "touch-lv60-blop-gelano") || !strings.Contains(out, "199") {
		t.Fatalf("unexpected build templates output: %s", out)
	}
	if out := runCmd("build", "template", "60", "-pin"); !strings.Contains(out, "Lv 60 Blop & Gelano Core") || !strings.Contains(out, "pinned=true") {
		t.Fatalf("unexpected build template 60 output: %s", out)
	}
	if out := runCmd("build", "list"); !strings.Contains(out, "Lv 60 Blop & Gelano Core") {
		t.Fatalf("unexpected build list output: %s", out)
	}
	if out := runCmd("build", "own", "1", "ring1", "true"); !strings.Contains(out, "ring1") {
		t.Fatalf("unexpected build own output: %s", out)
	}
	if out := runCmd("build", "feed-hdv", "1"); !strings.Contains(out, "HDV watchlist") {
		t.Fatalf("unexpected build feed-hdv output: %s", out)
	}
	if out := runCmd("build", "upgrades", "1"); !strings.Contains(out, "Upgrades for Build #1") {
		t.Fatalf("unexpected build upgrades output: %s", out)
	}
}
