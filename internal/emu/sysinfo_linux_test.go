//go:build linux

package emu

import "testing"

func TestParseMeminfoMB(t *testing.T) {
	sample := "MemTotal:       16384000 kB\nMemFree:         1234567 kB\n"
	if got := parseMeminfoMB(sample); got != 16000 {
		t.Fatalf("parseMeminfoMB = %d, want 16000", got)
	}
	if got := parseMeminfoMB("unrelated\n"); got != 0 {
		t.Fatalf("parseMeminfoMB(empty) = %d, want 0", got)
	}
}
