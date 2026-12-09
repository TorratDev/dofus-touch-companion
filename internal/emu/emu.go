package emu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	AVDName        = "DofusTouch"
	GamePkg        = "com.ankama.dofustouch"
	defaultADBWait = 5 * time.Second
	maxStderrBytes = 4096
)

// PreflightCheck describes a single startup requirement for running the Android emulator.
type PreflightCheck struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	OK       bool   `json:"ok"`
	Detail   string `json:"detail"`
	FixSteps string `json:"fix_steps,omitempty"`
}

// PreflightReport summarizes all emulator prerequisites.
type PreflightReport struct {
	OK             bool             `json:"ok"`
	SDK            string           `json:"sdk"`
	SDKManager     string           `json:"sdkmanager,omitempty"`
	CanAutoInstall bool             `json:"can_auto_install"`
	Checks         []PreflightCheck `json:"checks"`
}

// Status describes the current emulator lifecycle and screenshot state.
type Status struct {
	SDK         string   `json:"sdk"`
	Image       string   `json:"image"`
	Error       string   `json:"error,omitempty"`
	AVD         bool     `json:"avd"`
	State       string   `json:"state"` // stopped | booting | running | error
	Installed   bool     `json:"installed"`
	Screenshots []string `json:"screenshots"`
	Cores       int      `json:"cores"`
	RAMMB       int      `json:"ram_mb"`
}

// StartOption configures how the emulator is launched.
type StartOption func(*startConfig)

type startConfig struct {
	hasWindowPos bool
	windowX      int
	windowY      int
}

// WithWindowPosition passes -window-x and -window-y to the emulator binary for side-by-side snapping.
func WithWindowPosition(x, y int) StartOption {
	return func(c *startConfig) {
		c.hasWindowPos = true
		c.windowX = x
		c.windowY = y
	}
}

type boundedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max <= 0 {
		return len(p), nil
	}
	if b.buf.Len()+len(p) > b.max {
		keep := b.max - len(p)
		if keep <= 0 {
			b.buf.Reset()
			p = p[len(p)-b.max:]
		} else {
			cur := b.buf.Bytes()
			b.buf.Reset()
			b.buf.Write(cur[len(cur)-keep:])
		}
	}
	b.buf.Write(p)
	return len(p), nil
}

func (b *boundedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(b.buf.String())
}

// Emu drives the stock Android SDK emulator. It never touches the game itself:
// only AVD setup, start/stop, opening the Play Store page, launching the app and
// player-requested screenshots.
type Emu struct {
	SDK        string // Android SDK root
	AVDHome    string // folder holding <name>.ini and <name>.avd
	ShotsDir   string
	ADBTimeout time.Duration

	// runner executes external commands (overridable in tests).
	runner func(ctx context.Context, name string, args ...string) ([]byte, error)

	mu        sync.Mutex
	exited    chan struct{} // closed when the emulator process we started exits
	proc      *os.Process
	stopping  bool
	bootErr   string
	cached    Status
	hasCached bool

	triggerCh chan struct{}
}

// New creates an Emu instance with sensible defaults.
func New(sdk, avdHome, shotsDir string) *Emu {
	return &Emu{
		SDK:        sdk,
		AVDHome:    avdHome,
		ShotsDir:   shotsDir,
		ADBTimeout: defaultADBWait,
		triggerCh:  make(chan struct{}, 1),
	}
}

func exeName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

func adbBin(sdk string) string {
	return filepath.Join(sdk, "platform-tools", exeName("adb"))
}

func emulatorBin(sdk string) string {
	return filepath.Join(sdk, "emulator", exeName("emulator"))
}

func defaultSDKCandidates() []string {
	candidates := []string{
		os.Getenv("ANDROID_HOME"),
		os.Getenv("ANDROID_SDK_ROOT"),
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			candidates = append(candidates, filepath.Join(local, "Android", "Sdk"))
		}
	case "darwin":
		if home != "" {
			candidates = append(candidates, filepath.Join(home, "Library", "Android", "sdk"))
		}
	default:
		if home != "" {
			candidates = append(candidates, filepath.Join(home, "Android", "Sdk"))
		}
		candidates = append(candidates, "/opt/android-sdk")
	}
	return candidates
}

// FindSDK locates the Android SDK root from environment variables or OS-specific defaults.
func FindSDK() (string, error) {
	for _, p := range defaultSDKCandidates() {
		if p == "" {
			continue
		}
		if _, err := os.Stat(emulatorBin(p)); err == nil {
			return p, nil
		}
	}
	return "", errors.New("Android SDK emulator not found: install Android Studio (SDK Manager > Android Emulator) or set ANDROID_HOME")
}

// FindAVDHome locates the Android AVD directory.
func FindAVDHome() string {
	if p := os.Getenv("ANDROID_AVD_HOME"); p != "" {
		return p
	}
	if p := os.Getenv("ANDROID_USER_HOME"); p != "" {
		return filepath.Join(p, "avd")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".android", "avd")
}

// ParseAPILevel extracts the numeric Android API level from a path segment like "android-36".
func ParseAPILevel(dir string) int {
	for _, part := range strings.Split(filepath.ToSlash(dir), "/") {
		if after, ok := strings.CutPrefix(part, "android-"); ok {
			if n, err := strconv.Atoi(after); err == nil {
				return n
			}
		}
	}
	return 0
}

// ClampHardware computes adaptive AVD CPU cores and RAM (MB), clamped up to 6 cores / 6144 MB.
func ClampHardware(hostCores int, hostRAMMB uint64) (cores int, ramMB int) {
	if hostCores >= 4 {
		cores = hostCores / 2
	} else {
		cores = 2
	}
	if cores < 2 {
		cores = 2
	}
	if cores > 6 {
		cores = 6
	}

	if hostRAMMB == 0 {
		ramMB = 6144
	} else {
		raw := int((hostRAMMB * 3) / 8)
		// Round to nearest 512 MB.
		ramMB = ((raw + 256) / 512) * 512
		if ramMB < 2048 {
			ramMB = 2048
		}
		if ramMB > 6144 {
			ramMB = 6144
		}
	}
	return cores, ramMB
}

// Image returns the newest Google Play x86_64 system image, relative to the SDK
// (e.g. system-images/android-36/google_apis_playstore/x86_64).
func (e *Emu) Image() (string, error) {
	if e.SDK == "" {
		return "", errors.New("Android SDK path is empty")
	}
	dirs, _ := filepath.Glob(filepath.Join(e.SDK, "system-images", "android-*", "google_apis_playstore", "x86_64"))
	if len(dirs) == 0 {
		return "", errors.New("no Google Play x86_64 system image: install one in Android Studio (SDK Manager > SDK Platforms > Google Play Intel x86_64 Atom System Image)")
	}
	sort.Slice(dirs, func(i, j int) bool {
		ai, aj := ParseAPILevel(dirs[i]), ParseAPILevel(dirs[j])
		if ai != aj {
			return ai < aj
		}
		return dirs[i] < dirs[j]
	})
	return filepath.Rel(e.SDK, dirs[len(dirs)-1])
}

// Preflight checks all prerequisites required to run the emulator and returns
// actionable, copyable Android Studio steps for any missing item.
func (e *Emu) Preflight() PreflightReport {
	sdk := e.SDK
	if sdk == "" {
		if found, err := FindSDK(); err == nil {
			sdk = found
			e.SDK = found
		}
	}

	var checks []PreflightCheck

	// 1. ANDROID_HOME / SDK root
	sdkOK := sdk != ""
	sdkDetail := sdk
	if !sdkOK {
		switch runtime.GOOS {
		case "windows":
			sdkDetail = "Not found in ANDROID_HOME, ANDROID_SDK_ROOT, or %LOCALAPPDATA%\\Android\\Sdk"
		case "darwin":
			sdkDetail = "Not found in ANDROID_HOME, ANDROID_SDK_ROOT, or ~/Library/Android/sdk"
		default:
			sdkDetail = "Not found in ANDROID_HOME, ANDROID_SDK_ROOT, or ~/Android/Sdk"
		}
	}
	checks = append(checks, PreflightCheck{
		ID:       "sdk",
		Label:    "Android SDK (ANDROID_HOME)",
		OK:       sdkOK,
		Detail:   sdkDetail,
		FixSteps: "1. Install Android Studio.\n2. Open Settings > Languages & Frameworks > Android SDK.\n3. Copy the Android SDK Location and set ANDROID_HOME to that path.",
	})

	// 2. adb
	adbPath := adbBin(sdk)
	_, adbErr := os.Stat(adbPath)
	adbOK := sdk != "" && adbErr == nil
	adbDetail := adbPath
	if !adbOK {
		adbDetail = "platform-tools/" + exeName("adb") + " not found"
	}
	checks = append(checks, PreflightCheck{
		ID:       "adb",
		Label:    "Android SDK Platform-Tools (adb)",
		OK:       adbOK,
		Detail:   adbDetail,
		FixSteps: "Android Studio > SDK Manager > SDK Tools > check 'Android SDK Platform-Tools' > Apply.",
	})

	// 3. emulator
	emuPath := emulatorBin(sdk)
	_, emuErr := os.Stat(emuPath)
	emuOK := sdk != "" && emuErr == nil
	emuDetail := emuPath
	if !emuOK {
		emuDetail = "emulator/" + exeName("emulator") + " not found"
	}
	checks = append(checks, PreflightCheck{
		ID:       "emulator",
		Label:    "Android Emulator",
		OK:       emuOK,
		Detail:   emuDetail,
		FixSteps: "Android Studio > SDK Manager > SDK Tools > check 'Android Emulator' > Apply.",
	})

	// 4. x86_64 Google Play system image
	img, imgErr := e.Image()
	imgOK := imgErr == nil
	imgDetail := filepath.ToSlash(img)
	if !imgOK {
		imgDetail = imgErr.Error()
	}
	checks = append(checks, PreflightCheck{
		ID:       "image",
		Label:    "Google Play x86_64 System Image",
		OK:       imgOK,
		Detail:   imgDetail,
		FixSteps: "Android Studio > SDK Manager > SDK Platforms > check 'Show Package Details' > expand latest Android API > check 'Google Play Intel x86_64 Atom System Image' > Apply.",
	})

	// 5. Hypervisor (WHPX on Windows, KVM on Linux)
	checks = append(checks, checkHypervisor())

	allOK := true
	for _, c := range checks {
		if !c.OK {
			allOK = false
			break
		}
	}

	rep := PreflightReport{
		OK:         allOK,
		SDK:        sdk,
		SDKManager: e.FindSDKManager(),
		Checks:     checks,
	}
	rep.CanAutoInstall = rep.SDKManager != "" && len(MissingSDKPackages(rep)) > 0
	return rep
}

// FindSDKManager locates Android SDK's sdkmanager CLI if installed.
func (e *Emu) FindSDKManager() string {
	bin := "sdkmanager"
	if runtime.GOOS == "windows" {
		bin = "sdkmanager.bat"
	}
	var candidates []string
	if e.SDK != "" {
		candidates = append(candidates,
			filepath.Join(e.SDK, "cmdline-tools", "latest", "bin", bin),
		)
		if matches, err := filepath.Glob(filepath.Join(e.SDK, "cmdline-tools", "*", "bin", bin)); err == nil {
			candidates = append(candidates, matches...)
		}
		candidates = append(candidates, filepath.Join(e.SDK, "tools", "bin", bin))
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	if p, err := exec.LookPath(bin); err == nil {
		return p
	}
	return ""
}

// MissingSDKPackages returns the Android sdkmanager package IDs for any missing
// SDK components (adb, emulator, or Google Play x86_64 system image).
func MissingSDKPackages(rep PreflightReport) []string {
	var pkgs []string
	for _, c := range rep.Checks {
		if c.OK {
			continue
		}
		switch c.ID {
		case "adb":
			pkgs = append(pkgs, "platform-tools")
		case "emulator":
			pkgs = append(pkgs, "emulator")
		case "image":
			pkgs = append(pkgs, "system-images;android-36;google_apis_playstore;x86_64")
		}
	}
	return pkgs
}

// InstallPrerequisites installs missing Android SDK emulator components via sdkmanager.
func (e *Emu) InstallPrerequisites(ctx context.Context) (string, error) {
	rep := e.Preflight()
	pkgs := MissingSDKPackages(rep)
	if len(pkgs) == 0 {
		return "All Android SDK emulator components are already installed.", nil
	}
	sdkMgr := e.FindSDKManager()
	if sdkMgr == "" {
		return "", errors.New("sdkmanager not found: install Android Studio or Android SDK Command-line Tools first")
	}

	var args []string
	if e.SDK != "" {
		args = append(args, "--sdk_root="+e.SDK)
	}
	args = append(args, "--install")
	args = append(args, pkgs...)

	var out []byte
	var err error
	if e.runner != nil {
		out, err = e.runner(ctx, sdkMgr, args...)
	} else {
		cmd := exec.CommandContext(ctx, sdkMgr, args...)
		cmd.Stdin = strings.NewReader(strings.Repeat("y\n", 16))
		out, err = cmd.CombinedOutput()
	}
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return "", fmt.Errorf("sdkmanager failed: %w: %s", err, msg)
		}
		return "", fmt.Errorf("sdkmanager failed: %w", err)
	}

	if e.SDK == "" {
		if found, err := FindSDK(); err == nil {
			e.SDK = found
		}
	}
	e.trigger()
	return "Installed: " + strings.Join(pkgs, ", "), nil
}

func (e *Emu) AVDExists() bool {
	if e.AVDHome == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(e.AVDHome, AVDName+".ini"))
	return err == nil
}

func avdConfig(image string, cores, ramMB int) string {
	api := strings.Split(filepath.ToSlash(image), "/")[1] // android-36
	return strings.Join([]string{
		"AvdId=" + AVDName,
		"avd.ini.displayname=Dofus Touch",
		"avd.ini.encoding=UTF-8",
		"abi.type=x86_64",
		"hw.cpu.arch=x86_64",
		"hw.cpu.ncore=" + strconv.Itoa(cores),
		"hw.ramSize=" + strconv.Itoa(ramMB),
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
	cores, ramMB := ClampHardware(runtime.NumCPU(), hostMemoryMB())
	dir := filepath.Join(e.AVDHome, AVDName+".avd")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "config.ini"), []byte(avdConfig(image, cores, ramMB)), 0o644); err != nil {
		return err
	}
	api := strings.Split(filepath.ToSlash(image), "/")[1]
	ini := fmt.Sprintf("avd.ini.encoding=UTF-8\npath=%s\ntarget=%s\n", dir, api)
	return os.WriteFile(filepath.Join(e.AVDHome, AVDName+".ini"), []byte(ini), 0o644)
}

func (e *Emu) trigger() {
	if e.triggerCh == nil {
		return
	}
	select {
	case e.triggerCh <- struct{}{}:
	default:
	}
}

// Start launches the DofusTouch AVD.
func (e *Emu) Start(opts ...StartOption) error {
	var cfg startConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	e.mu.Lock()
	if e.runningLocked() {
		e.mu.Unlock()
		return errors.New("emulator already started")
	}
	e.mu.Unlock()

	if s, _ := e.serial(); s != "" {
		return errors.New("emulator is already running")
	}
	if err := e.CreateAVD(); err != nil {
		return err
	}

	args := []string{"-avd", AVDName}
	if cfg.hasWindowPos {
		args = append(args, "-window-x", strconv.Itoa(cfg.windowX), "-window-y", strconv.Itoa(cfg.windowY))
	}

	cmd := exec.Command(emulatorBin(e.SDK), args...)
	configureEmulatorCmd(cmd)
	stderr := &boundedBuffer{max: maxStderrBytes}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		e.mu.Lock()
		e.bootErr = err.Error()
		e.mu.Unlock()
		e.trigger()
		return err
	}

	done := make(chan struct{})
	e.mu.Lock()
	e.exited = done
	e.proc = cmd.Process
	e.stopping = false
	e.bootErr = ""
	e.mu.Unlock()

	go func() {
		waitErr := cmd.Wait()
		e.mu.Lock()
		wasStopping := e.stopping
		if waitErr != nil && !wasStopping {
			msg := stderr.String()
			if msg == "" {
				msg = waitErr.Error()
			}
			e.bootErr = msg
		}
		e.proc = nil
		e.mu.Unlock()
		close(done)
		e.trigger()
	}()

	e.trigger()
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
	timeout := e.ADBTimeout
	if timeout <= 0 {
		timeout = defaultADBWait
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	adbPath := adbBin(e.SDK)
	if e.runner != nil {
		return e.runner(ctx, adbPath, args...)
	}

	cmd := exec.CommandContext(ctx, adbPath, args...)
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
	if e.SDK == "" && e.runner == nil {
		return "", ""
	}
	out, err := e.adb("devices")
	if err != nil {
		return "", ""
	}
	for s, st := range parseDevices(string(out)) {
		name, err := e.adb("-s", s, "emu", "avd", "name")
		if err == nil && strings.HasPrefix(strings.TrimSpace(string(name)), AVDName) {
			return s, st
		}
	}
	return "", ""
}

// pollStatus queries live emulator state via adb and filesystem.
func (e *Emu) pollStatus() Status {
	cores, ramMB := ClampHardware(runtime.NumCPU(), hostMemoryMB())
	st := Status{
		SDK:         e.SDK,
		AVD:         e.AVDExists(),
		State:       "stopped",
		Screenshots: []string{},
		Cores:       cores,
		RAMMB:       ramMB,
	}
	if img, err := e.Image(); err != nil {
		st.Error = err.Error()
	} else {
		st.Image = filepath.ToSlash(img)
	}

	e.mu.Lock()
	bootErr := e.bootErr
	isRunning := e.runningLocked()
	e.mu.Unlock()

	if s, state := e.serial(); s != "" {
		st.State = "booting"
		if state == "device" {
			if out, _ := e.adb("-s", s, "shell", "getprop", "sys.boot_completed"); strings.TrimSpace(string(out)) == "1" {
				st.State = "running"
				out, _ := e.adb("-s", s, "shell", "pm", "list", "packages", GamePkg)
				st.Installed = slices.Contains(strings.Fields(string(out)), "package:"+GamePkg)
			}
		}
	} else if isRunning {
		st.State = "booting"
	} else if bootErr != "" {
		st.State = "error"
		st.Error = bootErr
	}

	if e.ShotsDir != "" {
		shots, _ := filepath.Glob(filepath.Join(e.ShotsDir, "*.png"))
		sort.Sort(sort.Reverse(sort.StringSlice(shots)))
		for _, p := range shots {
			st.Screenshots = append(st.Screenshots, filepath.Base(p))
		}
	}
	return st
}

// Status returns the current emulator status (refreshing from adb).
func (e *Emu) Status() Status {
	st := e.pollStatus()
	e.mu.Lock()
	e.cached = st
	e.hasCached = true
	e.mu.Unlock()
	return st
}

// CachedStatus returns the last observed status without spawning adb,
// falling back to a single Status() poll if no cached value exists yet.
func (e *Emu) CachedStatus() Status {
	e.mu.Lock()
	if e.hasCached {
		st := e.cached
		e.mu.Unlock()
		return st
	}
	e.mu.Unlock()
	return e.Status()
}

// Watch runs a background state watcher until ctx is cancelled.
// It polls every 2s while booting and every 5s otherwise, waking immediately
// on Start/Stop/Screenshot, and invokes onChange only when Status changes.
func (e *Emu) Watch(ctx context.Context, onChange func(Status)) {
	var lastJSON []byte
	emit := func(st Status) {
		b, _ := json.Marshal(st)
		if bytes.Equal(b, lastJSON) {
			return
		}
		lastJSON = b
		if onChange != nil {
			onChange(st)
		}
	}

	st := e.Status()
	emit(st)

	for {
		interval := 5 * time.Second
		if st.State == "booting" {
			interval = 2 * time.Second
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-e.triggerCh:
			timer.Stop()
		case <-timer.C:
		}
		st = e.Status()
		emit(st)
	}
}

func (e *Emu) ready() (string, error) {
	s, state := e.serial()
	if s == "" || state != "device" {
		return "", errors.New("emulator is not running yet")
	}
	out, err := e.adb("-s", s, "shell", "getprop", "sys.boot_completed")
	if err != nil || strings.TrimSpace(string(out)) != "1" {
		return "", errors.New("emulator is still booting")
	}
	return s, nil
}

// Stop terminates the running emulator, falling back to killing the tracked
// process tree if adb has not attached yet (early boot abort).
func (e *Emu) Stop() error {
	e.mu.Lock()
	e.stopping = true
	proc := e.proc
	isRunning := e.runningLocked()
	e.mu.Unlock()

	s, _ := e.serial()
	if s != "" {
		if _, err := e.adb("-s", s, "emu", "kill"); err == nil {
			e.trigger()
			return nil
		} else if proc == nil && !isRunning {
			return err
		}
	}

	if proc != nil {
		if err := killProcessTree(proc.Pid); err != nil {
			if kerr := proc.Kill(); kerr != nil {
				return fmt.Errorf("failed to stop emulator process: %w", err)
			}
		}
		e.trigger()
		return nil
	}

	if s == "" {
		return errors.New("emulator is not running")
	}
	return errors.New("failed to stop emulator")
}

// OpenStore opens the game's Play Store page; the player installs it themselves.
func (e *Emu) OpenStore() error {
	s, err := e.ready()
	if err != nil {
		return err
	}
	_, err = e.adb("-s", s, "shell", "am", "start", "-a", "android.intent.action.VIEW", "-d", "market://details?id="+GamePkg)
	return err
}

func parseResolvedActivity(out string) (string, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.Contains(line, "/") && !strings.ContainsAny(line, " \t") {
			return line, nil
		}
	}
	return "", fmt.Errorf("could not resolve launcher activity from: %q", strings.TrimSpace(out))
}

// Play launches the game's main activity via `am start -n` using the resolved launcher activity.
func (e *Emu) Play() error {
	s, err := e.ready()
	if err != nil {
		return err
	}
	out, err := e.adb("-s", s, "shell", "cmd", "package", "resolve-activity", "--brief", "-c", "android.intent.category.LAUNCHER", GamePkg)
	if err != nil {
		return err
	}
	component, err := parseResolvedActivity(string(out))
	if err != nil {
		return err
	}
	_, err = e.adb("-s", s, "shell", "am", "start", "-n", component)
	return err
}

// Screenshot saves the current screen as a PNG and returns its file name.
func (e *Emu) Screenshot() (string, error) {
	return e.ScreenshotTagged("")
}

// ScreenshotTagged saves the current screen as a context-tagged PNG
// (YYYY-MM-DD_HH-MM-SS.mmm_<tag>.png or YYYY-MM-DD_HH-MM-SS.mmm.png if tag is empty)
// and returns its file name.
func (e *Emu) ScreenshotTagged(tag string) (string, error) {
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
	cleanTag := sanitizeScreenshotTag(tag)
	base := time.Now().Format("2006-01-02_15-04-05.000")
	name := base + ".png"
	if cleanTag != "" {
		name = base + "_" + cleanTag + ".png"
	}
	if err := os.WriteFile(filepath.Join(e.ShotsDir, name), png, 0o644); err != nil {
		return "", err
	}
	e.trigger()
	return name, nil
}

func sanitizeScreenshotTag(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range tag {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Shutdown optionally stops the emulator during application exit.
func (e *Emu) Shutdown(stopEmu bool) error {
	if !stopEmu {
		return nil
	}
	st := e.CachedStatus()
	if st.State == "stopped" || st.State == "error" {
		return nil
	}
	return e.Stop()
}

// HandleSignals listens for SIGINT/SIGTERM and runs onShutdown before returning.
func HandleSignals(ctx context.Context, onShutdown func()) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	select {
	case <-ctx.Done():
	case <-sigCh:
		if onShutdown != nil {
			onShutdown()
		}
	}
}
