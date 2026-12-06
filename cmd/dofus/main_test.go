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
	if out := runCmd("plan"); !strings.Contains(out, "Early Sets & Silver Dofus") {
		t.Fatalf("unexpected plan output: %s", out)
	}
}
