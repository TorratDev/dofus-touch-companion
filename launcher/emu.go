package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	avdName = "DofusTouch"
	gamePkg = "com.ankama.dofustouch"
)

// Emu drives the stock Android SDK emulator. It never touches the game itself:
// only AVD setup, start/stop, opening the Play Store page, launching the app and
// player-requested screenshots.
type Emu struct {
	SDK      string // Android SDK root
	AVDHome  string // folder holding <name>.ini and <name>.avd
	ShotsDir string
	mu       sync.Mutex    // guards exited; HTTP handlers run concurrently
	exited   chan struct{} // closed when the emulator process we started exits
}

func findSDK() (string, error) {
	for _, p := range []string{
		os.Getenv("ANDROID_HOME"),
		os.Getenv("ANDROID_SDK_ROOT"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Android", "Sdk"),
	} {
		if p == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(p, "emulator", "emulator.exe")); err == nil {
			return p, nil
		}
	}
	return "", errors.New("Android SDK emulator not found: install Android Studio (SDK Manager > Android Emulator) or set ANDROID_HOME")
}

func findAVDHome() string {
	if p := os.Getenv("ANDROID_AVD_HOME"); p != "" {
		return p
	}
	if p := os.Getenv("ANDROID_USER_HOME"); p != "" {
		return filepath.Join(p, "avd")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".android", "avd")
}

// Image returns the newest Google Play x86_64 system image, relative to the SDK
// (e.g. system-images/android-36/google_apis_playstore/x86_64).
func (e *Emu) Image() (string, error) {
	dirs, _ := filepath.Glob(filepath.Join(e.SDK, "system-images", "android-*", "google_apis_playstore", "x86_64"))
	if len(dirs) == 0 {
		return "", errors.New("no Google Play x86_64 system image: install one in Android Studio (SDK Manager > SDK Platforms > Google Play Intel x86_64 Atom System Image)")
	}
	sort.Strings(dirs)
	return filepath.Rel(e.SDK, dirs[len(dirs)-1])
}

func (e *Emu) AVDExists() bool {
	_, err := os.Stat(filepath.Join(e.AVDHome, avdName+".ini"))
	return err == nil
}

// avdConfig is the config.ini for a landscape Play Store tablet. image is the
// SDK-relative system image dir.
func avdConfig(image string) string {
	api := strings.Split(filepath.ToSlash(image), "/")[1] // android-36
	return strings.Join([]string{
		"AvdId=" + avdName,
		"avd.ini.displayname=Dofus Touch",
		"avd.ini.encoding=UTF-8",
		"abi.type=x86_64",
		"hw.cpu.arch=x86_64",
		"hw.cpu.ncore=6",
		"hw.ramSize=6144", // 4 GB filled up and swapped in the E0 test
		"vm.heapSize=512",
		"disk.dataPartition.size=8G",
		"image.sysdir.1=" + filepath.FromSlash(image) + string(filepath.Separator),
		"tag.id=google_apis_playstore",
		"tag.display=Google Play",
		"PlayStore.enabled=true",
		"target=" + api,
		"hw.lcd.width=1920",
		"hw.lcd.height=1080",
		"hw.lcd.density=240",
		"hw.initialOrientation=landscape",
		"hw.gpu.enabled=yes",
		"hw.gpu.mode=host",
		"hw.keyboard=yes",
		"hw.mainKeys=no",
		"showDeviceFrame=no",
		"fastboot.forceColdBoot=no",
		"",
	}, "\n")
}

// CreateAVD writes the AVD files directly, so the SDK command-line tools (and Java)
// are not needed.
func (e *Emu) CreateAVD() error {
	if e.AVDExists() {
		return nil
	}
	image, err := e.Image()
	if err != nil {
		return err
	}
	dir := filepath.Join(e.AVDHome, avdName+".avd")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "config.ini"), []byte(avdConfig(image)), 0o644); err != nil {
		return err
	}
	api := strings.Split(filepath.ToSlash(image), "/")[1]
	ini := fmt.Sprintf("avd.ini.encoding=UTF-8\npath=%s\ntarget=%s\n", dir, api)
	return os.WriteFile(filepath.Join(e.AVDHome, avdName+".ini"), []byte(ini), 0o644)
}

func (e *Emu) Start() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.runningLocked() {
		return errors.New("emulator already started")
	}
	if s, _ := e.serial(); s != "" {
		return errors.New("emulator is already running")
	}
	if err := e.CreateAVD(); err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(e.SDK, "emulator", "emulator.exe"), "-avd", avdName)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	e.exited = done
	go func() { cmd.Wait(); close(done) }()
	return nil
}

func (e *Emu) running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.runningLocked()
}

func (e *Emu) runningLocked() bool {
	if e.exited == nil {
		return false
	}
	select {
	case <-e.exited:
		return false
	default:
		return true
	}
}

func (e *Emu) adb(args ...string) ([]byte, error) {
	cmd := exec.Command(filepath.Join(e.SDK, "platform-tools", "adb.exe"), args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && stderr.Len() > 0 {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, err
}

// parseDevices returns serial -> state for emulator entries of `adb devices`.
func parseDevices(out string) map[string]string {
	devs := map[string]string{}
	for line := range strings.SplitSeq(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.HasPrefix(f[0], "emulator-") {
			devs[f[0]] = f[1]
		}
	}
	return devs
}

// serial finds our emulator among adb devices by asking each for its AVD name.
func (e *Emu) serial() (serial, state string) {
	out, err := e.adb("devices")
	if err != nil {
		return "", ""
	}
	for s, st := range parseDevices(string(out)) {
		name, err := e.adb("-s", s, "emu", "avd", "name")
		if err == nil && strings.HasPrefix(strings.TrimSpace(string(name)), avdName) {
			return s, st
		}
	}
	return "", ""
}

type Status struct {
	SDK         string   `json:"sdk"`
	Image       string   `json:"image"`
	Error       string   `json:"error,omitempty"`
	AVD         bool     `json:"avd"`
	State       string   `json:"state"` // stopped | booting | running
	Installed   bool     `json:"installed"`
	Screenshots []string `json:"screenshots"`
}

func (e *Emu) Status() Status {
	st := Status{SDK: e.SDK, AVD: e.AVDExists(), State: "stopped"}
	if img, err := e.Image(); err != nil {
		st.Error = err.Error()
	} else {
		st.Image = filepath.ToSlash(img)
	}
	if s, state := e.serial(); s != "" {
		st.State = "booting"
		if state == "device" {
			if out, _ := e.adb("-s", s, "shell", "getprop", "sys.boot_completed"); strings.TrimSpace(string(out)) == "1" {
				st.State = "running"
				out, _ := e.adb("-s", s, "shell", "pm", "list", "packages", gamePkg)
				st.Installed = slices.Contains(strings.Fields(string(out)), "package:"+gamePkg)
			}
		}
	} else if e.running() {
		st.State = "booting"
	}
	shots, _ := filepath.Glob(filepath.Join(e.ShotsDir, "*.png"))
	sort.Sort(sort.Reverse(sort.StringSlice(shots)))
	st.Screenshots = []string{}
	for _, p := range shots {
		st.Screenshots = append(st.Screenshots, filepath.Base(p))
	}
	return st
}

func (e *Emu) ready() (string, error) {
	s, state := e.serial()
	if s == "" || state != "device" {
		return "", errors.New("emulator is not running yet")
	}
	return s, nil
}

func (e *Emu) Stop() error {
	s, _ := e.serial()
	if s == "" {
		return errors.New("emulator is not running")
	}
	_, err := e.adb("-s", s, "emu", "kill")
	return err
}

// OpenStore opens the game's Play Store page; the player installs it themselves.
func (e *Emu) OpenStore() error {
	s, err := e.ready()
	if err != nil {
		return err
	}
	_, err = e.adb("-s", s, "shell", "am", "start", "-a", "android.intent.action.VIEW", "-d", "market://details?id="+gamePkg)
	return err
}

// Play launches the game's main activity (one launcher intent, nothing else).
func (e *Emu) Play() error {
	s, err := e.ready()
	if err != nil {
		return err
	}
	_, err = e.adb("-s", s, "shell", "monkey", "-p", gamePkg, "-c", "android.intent.category.LAUNCHER", "1")
	return err
}

// Screenshot saves the current screen as a PNG and returns its file name.
func (e *Emu) Screenshot() (string, error) {
	s, err := e.ready()
	if err != nil {
		return "", err
	}
	png, err := e.adb("-s", s, "exec-out", "screencap", "-p")
	if err != nil {
		return "", err
	}
	if !bytes.HasPrefix(png, []byte("\x89PNG")) {
		return "", errors.New("screenshot failed: emulator did not return a PNG")
	}
	if err := os.MkdirAll(e.ShotsDir, 0o755); err != nil {
		return "", err
	}
	name := time.Now().Format("2006-01-02_15-04-05") + ".png"
	return name, os.WriteFile(filepath.Join(e.ShotsDir, name), png, 0o644)
}
