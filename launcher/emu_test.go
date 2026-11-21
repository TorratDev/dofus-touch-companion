package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDevices(t *testing.T) {
	out := "List of devices attached\r\nemulator-5554\tdevice\r\nemulator-5556\toffline\r\nR58M123\tdevice\r\n\r\n"
	got := parseDevices(out)
	if len(got) != 2 || got["emulator-5554"] != "device" || got["emulator-5556"] != "offline" {
		t.Fatalf("parseDevices = %v", got)
	}
}

func TestCreateAVD(t *testing.T) {
	sdk, avd := t.TempDir(), t.TempDir()
	for _, api := range []string{"android-35", "android-36"} {
		os.MkdirAll(filepath.Join(sdk, "system-images", api, "google_apis_playstore", "x86_64"), 0o755)
	}
	e := &Emu{SDK: sdk, AVDHome: avd}
	if err := e.CreateAVD(); err != nil {
		t.Fatal(err)
	}
	if !e.AVDExists() {
		t.Fatal("AVD not created")
	}
	cfg, _ := os.ReadFile(filepath.Join(avd, avdName+".avd", "config.ini"))
	for _, want := range []string{
		`image.sysdir.1=system-images\android-36\google_apis_playstore\x86_64\`,
		"target=android-36",
		"PlayStore.enabled=true",
	} {
		if !strings.Contains(string(cfg), want) {
			t.Errorf("config.ini missing %q", want)
		}
	}
	ini, _ := os.ReadFile(filepath.Join(avd, avdName+".ini"))
	if !strings.Contains(string(ini), "path="+filepath.Join(avd, avdName+".avd")) {
		t.Errorf("bad %s.ini: %s", avdName, ini)
	}
}

func TestImageMissing(t *testing.T) {
	e := &Emu{SDK: t.TempDir(), AVDHome: t.TempDir()}
	if err := e.CreateAVD(); err == nil {
		t.Fatal("expected error without a system image")
	}
}

func TestLocalOnly(t *testing.T) {
	const addr = "127.0.0.1:8765"
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	h := localOnly(addr, ok)
	cases := []struct {
		method, host, origin string
		want                 int
	}{
		{"GET", addr, "", 200},
		{"GET", "evil.example:8765", "", 403},
		{"POST", addr, "http://" + addr, 200},
		{"POST", addr, "https://evil.example", 403},
		{"POST", addr, "", 403},
	}
	for _, c := range cases {
		r := httptest.NewRequest(c.method, "/api/start", nil)
		r.Host = c.host
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s host=%s origin=%q: got %d, want %d", c.method, c.host, c.origin, w.Code, c.want)
		}
	}
}
