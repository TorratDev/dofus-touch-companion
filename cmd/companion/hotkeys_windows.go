//go:build windows

package main

import (
	"context"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"dofus-touch-companion/internal/store"
)

const (
	wmHotkey   = 0x0312
	wmQuit     = 0x0012
	modAlt     = 0x0001
	modControl = 0x0002
	modShift   = 0x0004
	modNoRep   = 0x4000
)

var (
	procRegisterHotKey   = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey = user32.NewProc("UnregisterHotKey")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procPostThreadMsgW   = user32.NewProc("PostThreadMessageW")
	procGetCurrentThread = kernel32.NewProc("GetCurrentThreadId")
)

type winMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	PtX     int32
	PtY     int32
}

type hotkeyManager struct {
	mu       sync.Mutex
	threadID uint32
	cancel   context.CancelFunc
	onFire   func(kind string)
}

func newHotkeyManager(onFire func(kind string)) *hotkeyManager {
	return &hotkeyManager{onFire: onFire}
}

func (hm *hotkeyManager) Start(cfg store.HotkeyConfig) {
	hm.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	hm.mu.Lock()
	hm.cancel = cancel
	hm.mu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		tid, _, _ := procGetCurrentThread.Call()
		hm.mu.Lock()
		hm.threadID = uint32(tid)
		hm.mu.Unlock()

		if mod, vk, ok := parseHotkey(cfg.FightScreenshot); ok {
			procRegisterHotKey.Call(0, 1, uintptr(mod|modNoRep), uintptr(vk))
		}
		if mod, vk, ok := parseHotkey(cfg.MarketScreenshot); ok {
			procRegisterHotKey.Call(0, 2, uintptr(mod|modNoRep), uintptr(vk))
		}
		f9Registered := false
		if !strings.EqualFold(strings.TrimSpace(cfg.FightScreenshot), "F9") &&
			!strings.EqualFold(strings.TrimSpace(cfg.MarketScreenshot), "F9") {
			if mod, vk, ok := parseHotkey("F9"); ok {
				procRegisterHotKey.Call(0, 3, uintptr(mod|modNoRep), uintptr(vk))
				f9Registered = true
			}
		}
		defer func() {
			procUnregisterHotKey.Call(0, 1)
			procUnregisterHotKey.Call(0, 2)
			if f9Registered {
				procUnregisterHotKey.Call(0, 3)
			}
		}()

		var msg winMsg
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			if msg.Message == wmHotkey && isGameOrCompanionFocused() {
				switch msg.WParam {
				case 1, 3:
					if hm.onFire != nil {
						hm.onFire("fight")
					}
				case 2:
					if hm.onFire != nil {
						hm.onFire("market")
					}
				}
			}
		}
	}()
}

func (hm *hotkeyManager) Stop() {
	hm.mu.Lock()
	cancel := hm.cancel
	tid := hm.threadID
	hm.cancel = nil
	hm.threadID = 0
	hm.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if tid != 0 {
		procPostThreadMsgW.Call(uintptr(tid), wmQuit, 0, 0)
	}
}

func parseHotkey(spec string) (mod uint32, vk uint32, ok bool) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return 0, 0, false
	}
	parts := strings.Split(spec, "+")
	keyPart := strings.ToUpper(strings.TrimSpace(parts[len(parts)-1]))
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "ctrl", "control":
			mod |= modControl
		case "shift":
			mod |= modShift
		case "alt":
			mod |= modAlt
		}
	}
	if len(keyPart) == 1 && keyPart[0] >= 'A' && keyPart[0] <= 'Z' {
		return mod, uint32(keyPart[0]), true
	}
	if strings.HasPrefix(keyPart, "F") {
		if n, err := strconv.Atoi(keyPart[1:]); err == nil && n >= 1 && n <= 12 {
			return mod, uint32(0x70 + n - 1), true
		}
	}
	return 0, 0, false
}
