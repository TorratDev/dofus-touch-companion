package emu

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseDevices(t *testing.T) {
	out := "List of devices attached\r\nemulator-5554\tdevice\r\nemulator-5556\toffline\r\nR58M123\tdevice\r\n\r\n"
	got := parseDevices(out)
	if len(got) != 2 || got["emulator-5554"] != "device" || got["emulator-5556"] != "offline" {
		t.Fatalf("parseDevices = %v", got)
	}
}

func TestParseAPILevelAndNumericSorting(t *testing.T) {
	sdk, avd := t.TempDir(), t.TempDir()
	// android-9 must NOT sort after android-36 lexicographically
	for _, api := range []string{"android-9", "android-35", "android-36"} {
		if err := os.MkdirAll(filepath.Join(sdk, "system-images", api, "google_apis_playstore", "x86_64"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e := New(sdk, avd, "")
	img, err := e.Image()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(filepath.ToSlash(img), "android-36") {
		t.Fatalf("expected android-36, got %s", img)
	}
	if got := ParseAPILevel("system-images/android-36/google_apis_playstore/x86_64"); got != 36 {
		t.Fatalf("ParseAPILevel = %d, want 36", got)
	}
}

func TestClampHardware(t *testing.T) {
	cases := []struct {
		coresIn int
		ramIn   uint64
		cores   int
		ramMB   int
	}{
		{2, 4096, 2, 2048},
		{8, 16384, 4, 6144},
		{16, 32768, 6, 6144},
		{12, 8192, 6, 3072},
	}
	for _, c := range cases {
		cores, ram := ClampHardware(c.coresIn, c.ramIn)
		if cores != c.cores || ram != c.ramMB {
			t.Errorf("ClampHardware(%d, %d) = (%d, %d), want (%d, %d)", c.coresIn, c.ramIn, cores, ram, c.cores, c.ramMB)
		}
	}
}

func TestCreateAVD(t *testing.T) {
	sdk, avd := t.TempDir(), t.TempDir()
	for _, api := range []string{"android-35", "android-36"} {
		if err := os.MkdirAll(filepath.Join(sdk, "system-images", api, "google_apis_playstore", "x86_64"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e := New(sdk, avd, "")
	if err := e.CreateAVD(); err != nil {
		t.Fatal(err)
	}
	if !e.AVDExists() {
		t.Fatal("AVD not created")
	}
	cfg, _ := os.ReadFile(filepath.Join(avd, AVDName+".avd", "config.ini"))
	wantSysdir := "image.sysdir.1=" + filepath.FromSlash("system-images/android-36/google_apis_playstore/x86_64") + string(filepath.Separator)
	for _, want := range []string{
		wantSysdir,
		"target=android-36",
		"PlayStore.enabled=true",
	} {
		if !strings.Contains(string(cfg), want) {
			t.Errorf("config.ini missing %q", want)
		}
	}
	ini, _ := os.ReadFile(filepath.Join(avd, AVDName+".ini"))
	if !strings.Contains(string(ini), "path="+filepath.Join(avd, AVDName+".avd")) {
		t.Errorf("bad %s.ini: %s", AVDName, ini)
	}
}

func TestImageMissing(t *testing.T) {
	e := New(t.TempDir(), t.TempDir(), "")
	if err := e.CreateAVD(); err == nil {
		t.Fatal("expected error without a system image")
	}
}

func TestParseResolvedActivityAndPlay(t *testing.T) {
	out := "priority=0 preferredOrder=0 match=0x108000 specificIndex=-1 isDefault=true\ncom.ankama.dofustouch/com.ankama.dofustouch.MainActivity\n"
	comp, err := parseResolvedActivity(out)
	if err != nil {
		t.Fatal(err)
	}
	if comp != "com.ankama.dofustouch/com.ankama.dofustouch.MainActivity" {
		t.Fatalf("got %q", comp)
	}

	var calls [][]string
	e := New(t.TempDir(), t.TempDir(), "")
	e.runner = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, args)
		switch {
		case slices.Equal(args, []string{"devices"}):
			return []byte("List of devices attached\nemulator-5554\tdevice\n"), nil
		case slices.Equal(args, []string{"-s", "emulator-5554", "emu", "avd", "name"}):
			return []byte("DofusTouch\nOK\n"), nil
		case slices.Equal(args, []string{"-s", "emulator-5554", "shell", "getprop", "sys.boot_completed"}):
			return []byte("1\n"), nil
		case slices.Equal(args, []string{"-s", "emulator-5554", "shell", "cmd", "package", "resolve-activity", "--brief", "-c", "android.intent.category.LAUNCHER", GamePkg}):
			return []byte(out), nil
		case slices.Equal(args, []string{"-s", "emulator-5554", "shell", "am", "start", "-n", comp}):
			return []byte("Starting: Intent\n"), nil
		default:
			return nil, errors.New("unexpected command")
		}
	}
	if err := e.Play(); err != nil {
		t.Fatalf("Play failed: %v", err)
	}
	if len(calls) == 0 || !slices.Equal(calls[len(calls)-1], []string{"-s", "emulator-5554", "shell", "am", "start", "-n", comp}) {
		t.Fatalf("expected am start -n, got calls=%v", calls)
	}
}

func TestReadyRequiresBootCompleted(t *testing.T) {
	e := New(t.TempDir(), t.TempDir(), "")
	e.runner = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		switch {
		case slices.Equal(args, []string{"devices"}):
			return []byte("List of devices attached\nemulator-5554\tdevice\n"), nil
		case slices.Equal(args, []string{"-s", "emulator-5554", "emu", "avd", "name"}):
			return []byte("DofusTouch\n"), nil
		case slices.Equal(args, []string{"-s", "emulator-5554", "shell", "getprop", "sys.boot_completed"}):
			return []byte("0\n"), nil
		}
		return nil, nil
	}
	if _, err := e.ready(); err == nil {
		t.Fatal("expected ready() to fail when sys.boot_completed != 1")
	}
}

func TestStopEarlyBootFallback(t *testing.T) {
	// Spawn a harmless background process that sleeps, simulating an early-boot emulator without adb serial.
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("ping", "-n", "30", "127.0.0.1")
	} else {
		cmd = exec.Command("sleep", "30")
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		cmd.Wait()
		close(done)
	}()

	e := New(t.TempDir(), t.TempDir(), "")
	e.runner = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return []byte("List of devices attached\n"), nil
	}
	e.mu.Lock()
	e.proc = cmd.Process
	e.exited = done
	e.mu.Unlock()

	if err := e.Stop(); err != nil {
		t.Fatalf("Stop() failed: %v", err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("process was not terminated by Stop() fallback")
	}
}

func TestWatchAndBootErrorState(t *testing.T) {
	e := New(t.TempDir(), t.TempDir(), "")
	e.runner = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return []byte("List of devices attached\n"), nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	states := make(chan Status, 8)
	go e.Watch(ctx, func(st Status) {
		states <- st
	})

	first := <-states
	if first.State != "stopped" {
		t.Fatalf("expected initial state stopped, got %s", first.State)
	}

	e.mu.Lock()
	e.bootErr = "WHPX is not enabled"
	e.mu.Unlock()
	e.trigger()

	second := <-states
	if second.State != "error" || second.Error != "WHPX is not enabled" {
		t.Fatalf("expected error state with bootErr, got %+v", second)
	}
}

func TestPreflightMissingSDK(t *testing.T) {
	e := New("", t.TempDir(), "")
	// Ensure Preflight doesn't fail even if local machine has SDK or not; just verify structure.
	rep := e.Preflight()
	if len(rep.Checks) != 5 {
		t.Fatalf("expected 5 preflight checks, got %d", len(rep.Checks))
	}
	for _, c := range rep.Checks {
		if c.ID == "" || c.Label == "" || c.FixSteps == "" {
			t.Errorf("incomplete check: %+v", c)
		}
	}
	wantExe := "adb"
	if runtime.GOOS == "windows" {
		wantExe = "adb.exe"
	}
	if got := exeName("adb"); got != wantExe {
		t.Errorf("exeName(adb) = %q, want %q", got, wantExe)
	}
}

func TestScreenshotTaggedFilenames(t *testing.T) {
	shotsDir := t.TempDir()
	e := New(t.TempDir(), t.TempDir(), shotsDir)
	e.runner = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		joined := strings.Join(args, " ")
		switch {
		case joined == "devices":
			return []byte("List of devices attached\nemulator-5554\tdevice\n"), nil
		case strings.Contains(joined, "emu avd name"):
			return []byte(AVDName + "\nOK\n"), nil
		case strings.Contains(joined, "getprop sys.boot_completed"):
			return []byte("1\n"), nil
		case strings.Contains(joined, "screencap -p"):
			return []byte("\x89PNG\r\n\x1a\nfake"), nil
		default:
			return nil, nil
		}
	}

	fightName, err := e.ScreenshotTagged("fight")
	if err != nil {
		t.Fatalf("ScreenshotTagged(fight): %v", err)
	}
	if !strings.HasSuffix(fightName, "_fight.png") {
		t.Fatalf("expected _fight.png suffix, got %q", fightName)
	}
	if len(fightName) != len("2006-01-02_15-04-05.000_fight.png") {
		t.Fatalf("unexpected tagged filename format %q", fightName)
	}

	marketName, err := e.ScreenshotTagged("Market!")
	if err != nil {
		t.Fatalf("ScreenshotTagged(Market!): %v", err)
	}
	if !strings.HasSuffix(marketName, "_market.png") {
		t.Fatalf("expected _market.png suffix, got %q", marketName)
	}

	plainName, err := e.Screenshot()
	if err != nil {
		t.Fatalf("Screenshot(): %v", err)
	}
	if strings.Contains(plainName, "_fight") || strings.Contains(plainName, "_market") || !strings.HasSuffix(plainName, ".png") {
		t.Fatalf("expected plain timestamped .png, got %q", plainName)
	}
}

func TestMissingSDKPackagesAndInstallPrerequisites(t *testing.T) {
	rep := PreflightReport{
		Checks: []PreflightCheck{
			{ID: "sdk", OK: true},
			{ID: "adb", OK: false},
			{ID: "emulator", OK: false},
			{ID: "image", OK: false},
			{ID: "kvm", OK: true},
		},
	}
	pkgs := MissingSDKPackages(rep)
	want := []string{"platform-tools", "emulator", "system-images;android-36;google_apis_playstore;x86_64"}
	if !slices.Equal(pkgs, want) {
		t.Fatalf("MissingSDKPackages = %v, want %v", pkgs, want)
	}

	// Without sdkmanager, InstallPrerequisites should return a clear error.
	sdk := t.TempDir()
	eNoMgr := New(sdk, t.TempDir(), "")
	t.Setenv("PATH", t.TempDir())
	if _, err := eNoMgr.InstallPrerequisites(context.Background()); err == nil {
		t.Fatal("expected error when sdkmanager is missing")
	}

	// With a fake sdkmanager in cmdline-tools/latest/bin, InstallPrerequisites invokes it.
	binName := "sdkmanager"
	if runtime.GOOS == "windows" {
		binName = "sdkmanager.bat"
	}
	mgrDir := filepath.Join(sdk, "cmdline-tools", "latest", "bin")
	if err := os.MkdirAll(mgrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mgrPath := filepath.Join(mgrDir, binName)
	if err := os.WriteFile(mgrPath, []byte("echo ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	var gotBin string
	var gotArgs []string
	e := New(sdk, t.TempDir(), "")
	e.runner = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		gotBin = name
		gotArgs = args
		return []byte("done\n"), nil
	}
	msg, err := e.InstallPrerequisites(context.Background())
	if err != nil {
		t.Fatalf("InstallPrerequisites failed: %v", err)
	}
	if gotBin != mgrPath {
		t.Fatalf("runner binary = %q, want %q", gotBin, mgrPath)
	}
	if !slices.Contains(gotArgs, "--install") || !slices.Contains(gotArgs, "platform-tools") || !slices.Contains(gotArgs, "emulator") {
		t.Fatalf("unexpected sdkmanager args: %v", gotArgs)
	}
	if !strings.Contains(msg, "Installed:") {
		t.Fatalf("unexpected message: %q", msg)
	}
}
