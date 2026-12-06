//go:build windows

package main

import (
	"strings"
	"syscall"
	"unsafe"
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	procSystemParametersInfo = user32.NewProc("SystemParametersInfoW")
	procEnumWindows          = user32.NewProc("EnumWindows")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
	procSetWindowPos         = user32.NewProc("SetWindowPos")
	procGetForegroundWindow  = user32.NewProc("GetForegroundWindow")
)

const (
	spiGetWorkArea = 0x0030
	swpNoZOrder    = 0x0004
	swpNoActivate  = 0x0010
)

type snapLayout struct {
	EmuX, EmuY, EmuW, EmuH int
	HudX, HudY, HudW, HudH int
}

func computeSnapLayout() snapLayout {
	var r winRect
	ret, _, _ := procSystemParametersInfo.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0)
	if ret == 0 {
		return snapLayout{EmuX: 0, EmuY: 0, EmuW: 1280, EmuH: 900, HudX: 1280, HudY: 0, HudW: 480, HudH: 900}
	}
	workW := int(r.Right - r.Left)
	workH := int(r.Bottom - r.Top)
	hudW := 460
	if workW < 1200 {
		hudW = 380
	}
	emuW := max(640, workW-hudW)
	return snapLayout{
		EmuX: int(r.Left),
		EmuY: int(r.Top),
		EmuW: emuW,
		EmuH: workH,
		HudX: int(r.Left) + emuW,
		HudY: int(r.Top),
		HudW: hudW,
		HudH: workH,
	}
}

func getWindowTitle(hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func positionEmulatorWindow(x, y, w, h int) bool {
	var found bool
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		title := getWindowTitle(hwnd)
		if strings.Contains(title, "Android Emulator") || strings.Contains(title, "DofusTouch") {
			procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoZOrder|swpNoActivate)
			found = true
			return 0
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return found
}

func isGameOrCompanionFocused() bool {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return false
	}
	title := strings.ToLower(getWindowTitle(hwnd))
	return strings.Contains(title, "dofustouch") ||
		strings.Contains(title, "dofus touch") ||
		strings.Contains(title, "android emulator")
}
