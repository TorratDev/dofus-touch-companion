//go:build linux

package main

import "testing"

func TestParseWmctrlWorkArea(t *testing.T) {
	sample := "0  * DG: 2560x1440  VP: 0,0  WA: 0,27 2560x1413  Workspace 1\n1  - DG: 2560x1440  VP: N/A  WA: N/A  Workspace 2\n"
	x, y, w, h, ok := parseWmctrlWorkArea(sample)
	if !ok || x != 0 || y != 27 || w != 2560 || h != 1413 {
		t.Fatalf("parseWmctrlWorkArea = (%d,%d,%d,%d,%v)", x, y, w, h, ok)
	}
}

func TestParseXrandrPrimary(t *testing.T) {
	sample := "Screen 0: minimum 320 x 200, current 3840 x 1080, maximum 16384 x 16384\nHDMI-1 connected 1920x1080+1920+0 (normal left inverted right x axis y axis) 527mm x 296mm\nDP-1 connected primary 1920x1080+0+0 (normal left inverted right x axis y axis) 527mm x 296mm\n"
	x, y, w, h, ok := parseXrandrPrimary(sample)
	if !ok || x != 0 || y != 0 || w != 1920 || h != 1080 {
		t.Fatalf("parseXrandrPrimary = (%d,%d,%d,%d,%v)", x, y, w, h, ok)
	}
}

func TestParseXpropWindowName(t *testing.T) {
	sample := `_NET_WM_NAME(UTF8_STRING) = "Android Emulator - DofusTouch:5554"` + "\n"
	if got := parseXpropWindowName(sample); got != "Android Emulator - DofusTouch:5554" {
		t.Fatalf("parseXpropWindowName = %q", got)
	}
}
