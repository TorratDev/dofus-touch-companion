// Command launcher starts Dofus Touch in the Android SDK emulator and serves a
// small control panel on localhost.
package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os/exec"
	"path/filepath"
)

//go:embed index.html
var indexHTML []byte

func main() {
	addr := flag.String("addr", "127.0.0.1:8765", "control panel address (keep it on localhost)")
	shots := flag.String("shots", "screenshots", "folder for screenshots")
	noOpen := flag.Bool("no-open", false, "do not open the control panel window")
	flag.Parse()

	sdk, err := findSDK()
	if err != nil {
		log.Fatal(err)
	}
	abs, err := filepath.Abs(*shots)
	if err != nil {
		log.Fatal(err)
	}
	e := &Emu{SDK: sdk, AVDHome: findAVDHome(), ShotsDir: abs}

	url := "http://" + *addr
	log.Printf("control panel: %s", url)
	if !*noOpen {
		openWindow(url)
	}
	log.Fatal(http.ListenAndServe(*addr, routes(e, *addr)))
}

func routes(e *Emu, addr string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(e.Status())
	})
	mux.Handle("GET /shots/", http.StripPrefix("/shots/", http.FileServer(http.Dir(e.ShotsDir))))

	actions := map[string]func() (string, error){
		"start":      func() (string, error) { return "Emulator starting (first boot takes a few minutes)", e.Start() },
		"stop":       func() (string, error) { return "Emulator stopping", e.Stop() },
		"store":      func() (string, error) { return "Play Store page opened in the emulator", e.OpenStore() },
		"play":       func() (string, error) { return "Dofus Touch launching", e.Play() },
		"screenshot": func() (string, error) { n, err := e.Screenshot(); return "Saved " + n, err },
	}
	mux.HandleFunc("POST /api/{action}", func(w http.ResponseWriter, r *http.Request) {
		act, ok := actions[r.PathValue("action")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		msg, err := act()
		if err != nil {
			w.WriteHeader(http.StatusConflict)
			msg = err.Error()
		}
		json.NewEncoder(w).Encode(map[string]string{"message": msg})
	})
	return localOnly(addr, mux)
}

// localOnly rejects requests from other sites: a wrong Host blocks DNS rebinding,
// and a POST without our Origin blocks web pages from triggering actions.
func localOnly(addr string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr || (r.Method != http.MethodGet && r.Header.Get("Origin") != "http://"+addr) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// openWindow opens the panel as a chromeless Edge app window, or the default browser.
func openWindow(url string) {
	if err := exec.Command("cmd", "/c", "start", "", "msedge", "--app="+url, "--window-size=420,900").Run(); err != nil {
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	}
}
