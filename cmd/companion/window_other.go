//go:build !windows && !linux

package main

type snapLayout struct {
	EmuX, EmuY, EmuW, EmuH int
	HudX, HudY, HudW, HudH int
}

func computeSnapLayout() snapLayout {
	return snapLayout{EmuX: 0, EmuY: 0, EmuW: 1280, EmuH: 900, HudX: 1280, HudY: 0, HudW: 460, HudH: 900}
}

func positionEmulatorWindow(x, y, w, h int) bool {
	return false
}

func isGameOrCompanionFocused() bool {
	return true
}
