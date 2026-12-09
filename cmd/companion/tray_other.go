//go:build !windows && !linux

package main

type trayCallbacks struct {
	OnShow       func()
	OnToggleTop  func()
	OnScreenshot func()
	OnQuit       func()
}

type trayManager struct{}

func newTrayManager(cb trayCallbacks) *trayManager { return &trayManager{} }
func (tm *trayManager) Start()                    {}
func (tm *trayManager) Stop()                     {}
