//go:build !windows && !(linux && cgo)

package main

import "dofus-touch-companion/internal/store"

type hotkeyManager struct{}

func newHotkeyManager(onFire func(kind string)) *hotkeyManager { return &hotkeyManager{} }
func (hm *hotkeyManager) Start(cfg store.HotkeyConfig)        {}
func (hm *hotkeyManager) Stop()                               {}
