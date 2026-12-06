//go:build windows

package main

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

const (
	wmDestroy     = 0x0002
	wmCommand     = 0x0111
	wmRButtonUp   = 0x0205
	wmLButtonUp   = 0x0202
	wmUserTray    = 0x0400 + 20
	nimAdd        = 0x00000000
	nimDelete     = 0x00000002
	nifMessage    = 0x00000001
	nifIcon       = 0x00000002
	nifTip        = 0x00000004
	mfString      = 0x00000000
	mfSeparator   = 0x00000800
	tpmRightAlign = 0x0008
	tpmBottomAlign = 0x0020
	idiApplication = 32512

	trayCmdShow       = 1001
	trayCmdTop        = 1002
	trayCmdScreenshot = 1003
	trayCmdQuit       = 1004
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	shell32                = syscall.NewLazyDLL("shell32.dll")
	procGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW   = user32.NewProc("RegisterClassExW")
	procCreateWindowExW    = user32.NewProc("CreateWindowExW")
	procDefWindowProcW     = user32.NewProc("DefWindowProcW")
	procDestroyWindow      = user32.NewProc("DestroyWindow")
	procPostMessageW       = user32.NewProc("PostMessageW")
	procPostQuitMessage    = user32.NewProc("PostQuitMessage")
	procDispatchMessageW   = user32.NewProc("DispatchMessageW")
	procTranslateMessage   = user32.NewProc("TranslateMessage")
	procLoadIconW          = user32.NewProc("LoadIconW")
	procCreatePopupMenu    = user32.NewProc("CreatePopupMenu")
	procAppendMenuW        = user32.NewProc("AppendMenuW")
	procTrackPopupMenu     = user32.NewProc("TrackPopupMenu")
	procDestroyMenu        = user32.NewProc("DestroyMenu")
	procGetCursorPos       = user32.NewProc("GetCursorPos")
	procSetForegroundWin   = user32.NewProc("SetForegroundWindow")
	procShellNotifyIconW   = shell32.NewProc("Shell_NotifyIconW")
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type winPoint struct {
	X, Y int32
}

type trayCallbacks struct {
	OnShow       func()
	OnToggleTop  func()
	OnScreenshot func()
	OnQuit       func()
}

type trayManager struct {
	mu   sync.Mutex
	hwnd uintptr
	cb   trayCallbacks
}

var globalTray *trayManager

func newTrayManager(cb trayCallbacks) *trayManager {
	tm := &trayManager{cb: cb}
	globalTray = tm
	return tm
}

func (tm *trayManager) Start() {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hInst, _, _ := procGetModuleHandleW.Call(0)
		className, _ := syscall.UTF16PtrFromString("DofusTouchCompanionTray")
		hIcon, _, _ := procLoadIconW.Call(0, uintptr(idiApplication))

		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			lpfnWndProc:   syscall.NewCallback(trayWndProc),
			hInstance:     hInst,
			lpszClassName: className,
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

		hwnd, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(className)), 0, 0, 0, 0, 0, 0, 0, hInst, 0)
		if hwnd == 0 {
			return
		}
		tm.mu.Lock()
		tm.hwnd = hwnd
		tm.mu.Unlock()

		var nid notifyIconDataW
		nid.cbSize = uint32(unsafe.Sizeof(nid))
		nid.hWnd = hwnd
		nid.uID = 1
		nid.uFlags = nifMessage | nifIcon | nifTip
		nid.uCallbackMessage = wmUserTray
		nid.hIcon = hIcon
		tip, _ := syscall.UTF16FromString("Dofus Touch Companion")
		copy(nid.szTip[:], tip)
		procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))

		var msg winMsg
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	}()
}

func (tm *trayManager) Stop() {
	tm.mu.Lock()
	hwnd := tm.hwnd
	tm.hwnd = 0
	tm.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmDestroy, 0, 0)
	}
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	tm := globalTray
	switch msg {
	case wmUserTray:
		if tm == nil {
			break
		}
		switch lParam {
		case wmLButtonUp:
			if tm.cb.OnShow != nil {
				go tm.cb.OnShow()
			}
		case wmRButtonUp:
			showTrayMenu(hwnd)
		}
		return 0
	case wmCommand:
		if tm == nil {
			break
		}
		switch wParam & 0xFFFF {
		case trayCmdShow:
			if tm.cb.OnShow != nil {
				go tm.cb.OnShow()
			}
		case trayCmdTop:
			if tm.cb.OnToggleTop != nil {
				go tm.cb.OnToggleTop()
			}
		case trayCmdScreenshot:
			if tm.cb.OnScreenshot != nil {
				go tm.cb.OnScreenshot()
			}
		case trayCmdQuit:
			if tm.cb.OnQuit != nil {
				go tm.cb.OnQuit()
			}
		}
		return 0
	case wmDestroy:
		procDestroyWindow.Call(hwnd)
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func showTrayMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	appendItem := func(id uintptr, label string) {
		p, _ := syscall.UTF16PtrFromString(label)
		procAppendMenuW.Call(menu, mfString, id, uintptr(unsafe.Pointer(p)))
	}
	appendItem(trayCmdShow, "Show / Focus HUD")
	appendItem(trayCmdTop, "Toggle Always on Top")
	appendItem(trayCmdScreenshot, "Take Screenshot")
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendItem(trayCmdQuit, "Quit")

	var pt winPoint
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWin.Call(hwnd)
	procTrackPopupMenu.Call(menu, tpmRightAlign|tpmBottomAlign, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
}
