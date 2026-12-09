//go:build linux

package main

import (
	"os/exec"
	"strconv"
	"strings"
)

type snapLayout struct {
	EmuX, EmuY, EmuW, EmuH int
	HudX, HudY, HudW, HudH int
}

func computeSnapLayout() snapLayout {
	workX, workY, workW, workH := 0, 0, 1920, 1080
	if out, err := exec.Command("wmctrl", "-d").Output(); err == nil {
		if x, y, w, h, ok := parseWmctrlWorkArea(string(out)); ok {
			workX, workY, workW, workH = x, y, w, h
		}
	} else if out, err := exec.Command("xrandr", "--current").Output(); err == nil {
		if x, y, w, h, ok := parseXrandrPrimary(string(out)); ok {
			workX, workY, workW, workH = x, y, w, h
		}
	}

	hudW := 460
	if workW < 1200 {
		hudW = 380
	}
	emuW := max(640, workW-hudW)
	return snapLayout{
		EmuX: workX,
		EmuY: workY,
		EmuW: emuW,
		EmuH: workH,
		HudX: workX + emuW,
		HudY: workY,
		HudW: hudW,
		HudH: workH,
	}
}

// parseWmctrlWorkArea parses the active desktop's work area from `wmctrl -d` output.
// Example line: "0  * DG: 1920x1080  VP: 0,0  WA: 0,27 1920x1053  Workspace 1"
func parseWmctrlWorkArea(out string) (x, y, w, h int, ok bool) {
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[1] != "*" {
			continue
		}
		for i := 2; i < len(fields)-2; i++ {
			if fields[i] != "WA:" {
				continue
			}
			xy := strings.Split(fields[i+1], ",")
			wh := strings.Split(fields[i+2], "x")
			if len(xy) != 2 || len(wh) != 2 {
				continue
			}
			px, err1 := strconv.Atoi(xy[0])
			py, err2 := strconv.Atoi(xy[1])
			pw, err3 := strconv.Atoi(wh[0])
			ph, err4 := strconv.Atoi(wh[1])
			if err1 == nil && err2 == nil && err3 == nil && err4 == nil && pw > 0 && ph > 0 {
				return px, py, pw, ph, true
			}
		}
	}
	return 0, 0, 0, 0, false
}

// parseXrandrPrimary parses the primary (or first connected) monitor geometry from `xrandr --current`.
func parseXrandrPrimary(out string) (x, y, w, h int, ok bool) {
	var fallback [4]int
	var hasFallback bool
	for line := range strings.SplitSeq(out, "\n") {
		if !strings.Contains(line, " connected ") {
			continue
		}
		isPrimary := strings.Contains(line, " primary ")
		for _, f := range strings.Fields(line) {
			if !strings.Contains(f, "x") || !strings.Contains(f, "+") {
				continue
			}
			plusParts := strings.Split(f, "+")
			if len(plusParts) != 3 {
				continue
			}
			wh := strings.Split(plusParts[0], "x")
			if len(wh) != 2 {
				continue
			}
			pw, err1 := strconv.Atoi(wh[0])
			ph, err2 := strconv.Atoi(wh[1])
			px, err3 := strconv.Atoi(plusParts[1])
			py, err4 := strconv.Atoi(plusParts[2])
			if err1 != nil || err2 != nil || err3 != nil || err4 != nil || pw <= 0 || ph <= 0 {
				continue
			}
			if isPrimary {
				return px, py, pw, ph, true
			}
			if !hasFallback {
				fallback = [4]int{px, py, pw, ph}
				hasFallback = true
			}
			break
		}
	}
	if hasFallback {
		return fallback[0], fallback[1], fallback[2], fallback[3], true
	}
	return 0, 0, 0, 0, false
}

func positionEmulatorWindow(x, y, w, h int) bool {
	if wmctrl, err := exec.LookPath("wmctrl"); err == nil {
		if out, err := exec.Command(wmctrl, "-l").Output(); err == nil {
			for line := range strings.SplitSeq(string(out), "\n") {
				fields := strings.Fields(line)
				if len(fields) < 4 {
					continue
				}
				winID := fields[0]
				title := strings.ToLower(strings.Join(fields[3:], " "))
				if strings.Contains(title, "android emulator") || strings.Contains(title, "dofustouch") {
					_ = exec.Command(wmctrl, "-i", "-r", winID, "-b", "remove,maximized_vert,maximized_horz").Run()
					geom := "0," + strconv.Itoa(x) + "," + strconv.Itoa(y) + "," + strconv.Itoa(w) + "," + strconv.Itoa(h)
					if err := exec.Command(wmctrl, "-i", "-r", winID, "-e", geom).Run(); err == nil {
						return true
					}
				}
			}
		}
	}

	if xdotool, err := exec.LookPath("xdotool"); err == nil {
		if out, err := exec.Command(xdotool, "search", "--name", "Android Emulator|DofusTouch").Output(); err == nil {
			for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
				winID := strings.TrimSpace(line)
				if winID == "" {
					continue
				}
				if err := exec.Command(xdotool, "windowmove", winID, strconv.Itoa(x), strconv.Itoa(y)).Run(); err == nil {
					_ = exec.Command(xdotool, "windowsize", winID, strconv.Itoa(w), strconv.Itoa(h)).Run()
					return true
				}
			}
		}
	}

	return false
}

func isGameOrCompanionFocused() bool {
	if xdotool, err := exec.LookPath("xdotool"); err == nil {
		if out, err := exec.Command(xdotool, "getactivewindow", "getwindowname").Output(); err == nil {
			title := strings.ToLower(strings.TrimSpace(string(out)))
			if title != "" {
				return matchesGameTitle(title)
			}
		}
	}

	if xprop, err := exec.LookPath("xprop"); err == nil {
		if out, err := exec.Command(xprop, "-root", "_NET_ACTIVE_WINDOW").Output(); err == nil {
			fields := strings.Fields(string(out))
			if len(fields) > 0 {
				winID := fields[len(fields)-1]
				if strings.HasPrefix(winID, "0x") && winID != "0x0" {
					if nameOut, err := exec.Command(xprop, "-id", winID, "_NET_WM_NAME", "WM_NAME").Output(); err == nil {
						if title := parseXpropWindowName(string(nameOut)); title != "" {
							return matchesGameTitle(strings.ToLower(title))
						}
					}
				}
			}
		}
	}

	return true
}

func matchesGameTitle(lowerTitle string) bool {
	return strings.Contains(lowerTitle, "dofustouch") ||
		strings.Contains(lowerTitle, "dofus touch") ||
		strings.Contains(lowerTitle, "android emulator")
}

func parseXpropWindowName(out string) string {
	for line := range strings.SplitSeq(out, "\n") {
		if _, after, ok := strings.Cut(line, " = "); ok {
			val := strings.TrimSpace(after)
			if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
				return val[1 : len(val)-1]
			}
		}
	}
	return ""
}
