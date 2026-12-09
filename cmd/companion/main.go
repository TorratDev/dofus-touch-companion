// Command companion runs the Wails native desktop HUD (Windows and Linux) for Dofus Touch.
package main

import (
	"embed"
	"flag"
	"log"
	"net/http"
	"path/filepath"
	"strings"

	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/emu"
	"dofus-touch-companion/internal/store"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	dbPath := flag.String("db", store.DefaultDBRelativePath, "path to companion.db")
	dataPath := flag.String("data", data.DefaultPath(), "path to touch.json")
	shots := flag.String("shots", "screenshots", "folder for screenshots")
	flag.Parse()

	absShots, err := filepath.Abs(*shots)
	if err != nil {
		absShots = *shots
	}

	// FindSDK may return an error when Android Studio / SDK is not installed;
	// never log.Fatal before opening the window so the preflight checklist UI can render.
	sdk, _ := emu.FindSDK()
	e := emu.New(sdk, emu.FindAVDHome(), absShots)

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open database %s: %v", *dbPath, err)
	}
	gd, _ := data.Load(*dataPath)

	app := NewApp(e, st, gd)
	shotHandler := http.StripPrefix("/shots/", http.FileServer(http.Dir(absShots)))

	err = wails.Run(&options.App{
		Title:     "Dofus Touch Companion",
		Width:     460,
		Height:    880,
		MinWidth:  380,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, "/shots/") && !strings.Contains(r.URL.Path, "..") {
					shotHandler.ServeHTTP(w, r)
					return
				}
				http.NotFound(w, r)
			}),
		},
		OnStartup:     app.startup,
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
		Bind: []any{
			app,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
