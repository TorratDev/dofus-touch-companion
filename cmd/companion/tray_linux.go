//go:build linux

package main

import (
	"fmt"
	"os"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	sniPath      = "/StatusNotifierItem"
	sniMenuPath  = "/MenuBar"
	sniIface     = "org.kde.StatusNotifierItem"
	dbusMenuIfc  = "com.canonical.dbusmenu"
	watcherName  = "org.kde.StatusNotifierWatcher"
	watcherPath  = "/StatusNotifierWatcher"
	watcherIface = "org.kde.StatusNotifierWatcher"
)

const (
	linuxTrayShow       int32 = 1
	linuxTrayToggleTop  int32 = 2
	linuxTrayScreenshot int32 = 3
	linuxTraySep        int32 = 4
	linuxTrayQuit       int32 = 5
)

type trayCallbacks struct {
	OnShow       func()
	OnToggleTop  func()
	OnScreenshot func()
	OnQuit       func()
}

type trayManager struct {
	mu   sync.Mutex
	conn *dbus.Conn
	cb   trayCallbacks
}

func newTrayManager(cb trayCallbacks) *trayManager {
	return &trayManager{cb: cb}
}

func (tm *trayManager) Start() {
	go func() {
		conn, err := dbus.SessionBusPrivate()
		if err != nil {
			return
		}
		if err := conn.Auth(nil); err != nil {
			_ = conn.Close()
			return
		}
		if err := conn.Hello(); err != nil {
			_ = conn.Close()
			return
		}

		busName := fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())
		reply, err := conn.RequestName(busName, dbus.NameFlagDoNotQueue)
		if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
			_ = conn.Close()
			return
		}

		item := &sniItem{tm: tm}
		menu := &sniMenu{tm: tm}

		if err := conn.Export(item, sniPath, sniIface); err != nil {
			_ = conn.Close()
			return
		}
		if err := conn.Export(menu, sniMenuPath, dbusMenuIfc); err != nil {
			_ = conn.Close()
			return
		}

		itemProps := map[string]map[string]*prop.Prop{
			sniIface: {
				"Category":   {Value: "ApplicationStatus", Writable: false, Emit: prop.EmitTrue},
				"Id":         {Value: "dofus-touch-companion", Writable: false, Emit: prop.EmitTrue},
				"Title":      {Value: "Dofus Touch Companion", Writable: false, Emit: prop.EmitTrue},
				"Status":     {Value: "Active", Writable: false, Emit: prop.EmitTrue},
				"WindowId":   {Value: uint32(0), Writable: false, Emit: prop.EmitTrue},
				"IconName":   {Value: "applications-games", Writable: false, Emit: prop.EmitTrue},
				"ItemIsMenu": {Value: false, Writable: false, Emit: prop.EmitTrue},
				"Menu":       {Value: dbus.ObjectPath(sniMenuPath), Writable: false, Emit: prop.EmitTrue},
			},
		}
		propsSpec, err := prop.Export(conn, sniPath, itemProps)
		if err != nil {
			_ = conn.Close()
			return
		}
		menuProps := map[string]map[string]*prop.Prop{
			dbusMenuIfc: {
				"Version":       {Value: uint32(3), Writable: false, Emit: prop.EmitTrue},
				"TextDirection": {Value: "ltr", Writable: false, Emit: prop.EmitTrue},
				"Status":        {Value: "normal", Writable: false, Emit: prop.EmitTrue},
			},
		}
		menuPropsSpec, err := prop.Export(conn, sniMenuPath, menuProps)
		if err != nil {
			_ = conn.Close()
			return
		}

		_ = conn.Export(introspect.NewIntrospectable(&introspect.Node{
			Name: sniPath,
			Interfaces: []introspect.Interface{
				introspect.IntrospectData,
				prop.IntrospectData,
				{
					Name:       sniIface,
					Methods:    introspect.Methods(item),
					Properties: propsSpec.Introspection(sniIface),
				},
			},
		}), sniPath, "org.freedesktop.DBus.Introspectable")

		_ = conn.Export(introspect.NewIntrospectable(&introspect.Node{
			Name: sniMenuPath,
			Interfaces: []introspect.Interface{
				introspect.IntrospectData,
				prop.IntrospectData,
				{
					Name:       dbusMenuIfc,
					Methods:    introspect.Methods(menu),
					Properties: menuPropsSpec.Introspection(dbusMenuIfc),
				},
			},
		}), sniMenuPath, "org.freedesktop.DBus.Introspectable")

		tm.mu.Lock()
		tm.conn = conn
		tm.mu.Unlock()

		watcher := conn.Object(watcherName, watcherPath)
		_ = watcher.Call(watcherIface+".RegisterStatusNotifierItem", 0, busName).Err
	}()
}

func (tm *trayManager) Stop() {
	tm.mu.Lock()
	conn := tm.conn
	tm.conn = nil
	tm.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

type sniItem struct {
	tm *trayManager
}

func (s *sniItem) Activate(x, y int32) *dbus.Error {
	if s.tm.cb.OnShow != nil {
		go s.tm.cb.OnShow()
	}
	return nil
}

func (s *sniItem) SecondaryActivate(x, y int32) *dbus.Error {
	if s.tm.cb.OnToggleTop != nil {
		go s.tm.cb.OnToggleTop()
	}
	return nil
}

func (s *sniItem) ContextMenu(x, y int32) *dbus.Error {
	return nil
}

func (s *sniItem) Scroll(delta int32, orientation string) *dbus.Error {
	return nil
}

type dbusMenuLayoutItem struct {
	ID         int32
	Properties map[string]dbus.Variant
	Children   []dbus.Variant
}

type sniMenu struct {
	tm *trayManager
}

func makeMenuItem(id int32, props map[string]dbus.Variant) dbus.Variant {
	return dbus.MakeVariant(dbusMenuLayoutItem{
		ID:         id,
		Properties: props,
		Children:   []dbus.Variant{},
	})
}

func (m *sniMenu) GetLayout(parentID int32, recursionDepth int32, propertyNames []string) (uint32, dbusMenuLayoutItem, *dbus.Error) {
	if parentID != 0 {
		return 1, dbusMenuLayoutItem{ID: parentID, Properties: map[string]dbus.Variant{}, Children: []dbus.Variant{}}, nil
	}
	children := []dbus.Variant{
		makeMenuItem(linuxTrayShow, map[string]dbus.Variant{
			"label":   dbus.MakeVariant("Show / Focus HUD"),
			"enabled": dbus.MakeVariant(true),
			"visible": dbus.MakeVariant(true),
		}),
		makeMenuItem(linuxTrayToggleTop, map[string]dbus.Variant{
			"label":   dbus.MakeVariant("Toggle Always on Top"),
			"enabled": dbus.MakeVariant(true),
			"visible": dbus.MakeVariant(true),
		}),
		makeMenuItem(linuxTrayScreenshot, map[string]dbus.Variant{
			"label":   dbus.MakeVariant("Take Screenshot"),
			"enabled": dbus.MakeVariant(true),
			"visible": dbus.MakeVariant(true),
		}),
		makeMenuItem(linuxTraySep, map[string]dbus.Variant{
			"type":    dbus.MakeVariant("separator"),
			"visible": dbus.MakeVariant(true),
		}),
		makeMenuItem(linuxTrayQuit, map[string]dbus.Variant{
			"label":   dbus.MakeVariant("Quit"),
			"enabled": dbus.MakeVariant(true),
			"visible": dbus.MakeVariant(true),
		}),
	}
	root := dbusMenuLayoutItem{
		ID: 0,
		Properties: map[string]dbus.Variant{
			"children-display": dbus.MakeVariant("submenu"),
		},
		Children: children,
	}
	return 1, root, nil
}

func (m *sniMenu) GetGroupProperties(ids []int32, propertyNames []string) ([]struct {
	ID         int32
	Properties map[string]dbus.Variant
}, *dbus.Error) {
	return nil, nil
}

func (m *sniMenu) Event(id int32, eventID string, data dbus.Variant, timestamp uint32) *dbus.Error {
	if eventID != "clicked" {
		return nil
	}
	switch id {
	case linuxTrayShow:
		if m.tm.cb.OnShow != nil {
			go m.tm.cb.OnShow()
		}
	case linuxTrayToggleTop:
		if m.tm.cb.OnToggleTop != nil {
			go m.tm.cb.OnToggleTop()
		}
	case linuxTrayScreenshot:
		if m.tm.cb.OnScreenshot != nil {
			go m.tm.cb.OnScreenshot()
		}
	case linuxTrayQuit:
		if m.tm.cb.OnQuit != nil {
			go m.tm.cb.OnQuit()
		}
	}
	return nil
}

func (m *sniMenu) AboutToShow(id int32) (bool, *dbus.Error) {
	return false, nil
}
