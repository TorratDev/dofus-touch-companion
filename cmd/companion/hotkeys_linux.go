//go:build linux && cgo

package main

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <poll.h>
#include <stdint.h>
#include <stdlib.h>
#include <unistd.h>

typedef void* (*xopen_fn)(const char*);
typedef int (*xclose_fn)(void*);
typedef unsigned long (*xroot_fn)(void*);
typedef unsigned long (*xstrkeysym_fn)(const char*);
typedef int (*xkeysymtocode_fn)(void*, unsigned long);
typedef int (*xgrabkey_fn)(void*, int, unsigned int, unsigned long, int, int, int);
typedef int (*xungrabkey_fn)(void*, int, unsigned int, unsigned long);
typedef int (*xflush_fn)(void*);
typedef int (*xpending_fn)(void*);
typedef int (*xnextevent_fn)(void*, void*);
typedef int (*xconnnum_fn)(void*);
typedef int (*xerrhandler_t)(void*, void*);
typedef void* (*xseterrhandler_fn)(xerrhandler_t);

typedef struct {
	void* lib;
	void* dpy;
	unsigned long root;
	int wake_r;
	int wake_w;
	xclose_fn XCloseDisplay;
	xstrkeysym_fn XStringToKeysym;
	xkeysymtocode_fn XKeysymToKeycode;
	xgrabkey_fn XGrabKey;
	xungrabkey_fn XUngrabKey;
	xflush_fn XFlush;
	xpending_fn XPending;
	xnextevent_fn XNextEvent;
	xconnnum_fn XConnectionNumber;
} dt_x11_ctx;

// XKeyEvent / XEvent layout on 64-bit Linux (192 bytes max XEvent size).
typedef struct {
	int type;
	unsigned long serial;
	int send_event;
	void* display;
	unsigned long window;
	unsigned long root;
	unsigned long subwindow;
	unsigned long time;
	int x, y;
	int x_root, y_root;
	unsigned int state;
	unsigned int keycode;
	int same_screen;
	char pad[96];
} dt_xkeyevent;

static int dt_x11_ignore_err(void* dpy, void* ev) {
	return 0;
}

static dt_x11_ctx* dt_x11_open(void) {
	void* lib = dlopen("libX11.so.6", RTLD_LAZY);
	if (!lib) {
		return NULL;
	}
	xopen_fn open_fn = (xopen_fn)dlsym(lib, "XOpenDisplay");
	xroot_fn root_fn = (xroot_fn)dlsym(lib, "XDefaultRootWindow");
	xseterrhandler_fn set_err = (xseterrhandler_fn)dlsym(lib, "XSetErrorHandler");
	if (!open_fn || !root_fn) {
		dlclose(lib);
		return NULL;
	}
	if (set_err) {
		set_err(dt_x11_ignore_err);
	}
	void* dpy = open_fn(NULL);
	if (!dpy) {
		dlclose(lib);
		return NULL;
	}

	int fds[2];
	if (pipe(fds) != 0) {
		xclose_fn close_fn = (xclose_fn)dlsym(lib, "XCloseDisplay");
		if (close_fn) close_fn(dpy);
		dlclose(lib);
		return NULL;
	}

	dt_x11_ctx* ctx = (dt_x11_ctx*)calloc(1, sizeof(dt_x11_ctx));
	ctx->lib = lib;
	ctx->dpy = dpy;
	ctx->root = root_fn(dpy);
	ctx->wake_r = fds[0];
	ctx->wake_w = fds[1];
	ctx->XCloseDisplay = (xclose_fn)dlsym(lib, "XCloseDisplay");
	ctx->XStringToKeysym = (xstrkeysym_fn)dlsym(lib, "XStringToKeysym");
	ctx->XKeysymToKeycode = (xkeysymtocode_fn)dlsym(lib, "XKeysymToKeycode");
	ctx->XGrabKey = (xgrabkey_fn)dlsym(lib, "XGrabKey");
	ctx->XUngrabKey = (xungrabkey_fn)dlsym(lib, "XUngrabKey");
	ctx->XFlush = (xflush_fn)dlsym(lib, "XFlush");
	ctx->XPending = (xpending_fn)dlsym(lib, "XPending");
	ctx->XNextEvent = (xnextevent_fn)dlsym(lib, "XNextEvent");
	ctx->XConnectionNumber = (xconnnum_fn)dlsym(lib, "XConnectionNumber");
	return ctx;
}

static int dt_x11_keycode(dt_x11_ctx* ctx, const char* name) {
	if (!ctx || !ctx->XStringToKeysym || !ctx->XKeysymToKeycode) return 0;
	unsigned long sym = ctx->XStringToKeysym(name);
	if (sym == 0) return 0;
	return ctx->XKeysymToKeycode(ctx->dpy, sym);
}

static void dt_x11_grab(dt_x11_ctx* ctx, int keycode, unsigned int mods) {
	if (!ctx || !ctx->XGrabKey || keycode == 0) return;
	unsigned int locks[4] = {0, 2, 16, 18}; // None, LockMask, Mod2Mask (NumLock), Both
	for (int i = 0; i < 4; i++) {
		ctx->XGrabKey(ctx->dpy, keycode, mods | locks[i], ctx->root, 1, 1, 1);
	}
	if (ctx->XFlush) ctx->XFlush(ctx->dpy);
}

static void dt_x11_ungrab(dt_x11_ctx* ctx, int keycode, unsigned int mods) {
	if (!ctx || !ctx->XUngrabKey || keycode == 0) return;
	unsigned int locks[4] = {0, 2, 16, 18};
	for (int i = 0; i < 4; i++) {
		ctx->XUngrabKey(ctx->dpy, keycode, mods | locks[i], ctx->root);
	}
	if (ctx->XFlush) ctx->XFlush(ctx->dpy);
}

// Returns: 1 = key event, 0 = wakeup/stop, -1 = error
static int dt_x11_next_key(dt_x11_ctx* ctx, unsigned int* out_keycode, unsigned int* out_state) {
	if (!ctx || !ctx->XPending || !ctx->XNextEvent || !ctx->XConnectionNumber) return -1;
	int xfd = ctx->XConnectionNumber(ctx->dpy);
	for (;;) {
		while (ctx->XPending(ctx->dpy) > 0) {
			dt_xkeyevent ev;
			ctx->XNextEvent(ctx->dpy, &ev);
			if (ev.type == 2) { // KeyPress
				*out_keycode = ev.keycode;
				*out_state = ev.state;
				return 1;
			}
		}
		struct pollfd pfd[2];
		pfd[0].fd = xfd;
		pfd[0].events = POLLIN;
		pfd[0].revents = 0;
		pfd[1].fd = ctx->wake_r;
		pfd[1].events = POLLIN;
		pfd[1].revents = 0;
		int rc = poll(pfd, 2, -1);
		if (rc < 0) return -1;
		if (pfd[1].revents & POLLIN) return 0;
	}
}

static void dt_x11_wake(int wake_w) {
	if (wake_w >= 0) {
		char b = 1;
		ssize_t ignored = write(wake_w, &b, 1);
		(void)ignored;
	}
}

static void dt_x11_close(dt_x11_ctx* ctx) {
	if (!ctx) return;
	if (ctx->wake_r >= 0) close(ctx->wake_r);
	if (ctx->wake_w >= 0) close(ctx->wake_w);
	if (ctx->XCloseDisplay && ctx->dpy) ctx->XCloseDisplay(ctx->dpy);
	if (ctx->lib) dlclose(ctx->lib);
	free(ctx);
}
*/
import "C"

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"dofus-touch-companion/internal/store"
)

const (
	x11ShiftMask   uint = 1 << 0
	x11ControlMask uint = 1 << 2
	x11Mod1Mask    uint = 1 << 3
	x11RelevantMod uint = x11ShiftMask | x11ControlMask | x11Mod1Mask
)

type grabbedBinding struct {
	keycode int
	mods    uint
	kind    string
}

type hotkeyManager struct {
	mu     sync.Mutex
	wakeW  int
	done   chan struct{}
	onFire func(kind string)
}

func newHotkeyManager(onFire func(kind string)) *hotkeyManager {
	return &hotkeyManager{wakeW: -1, onFire: onFire}
}

func (hm *hotkeyManager) Start(cfg store.HotkeyConfig) {
	hm.Stop()
	if os.Getenv("DISPLAY") == "" {
		return
	}

	ctx := C.dt_x11_open()
	if ctx == nil {
		return
	}

	var bindings []grabbedBinding
	addBinding := func(spec, kind string) {
		mods, keysym, ok := parseX11Hotkey(spec)
		if !ok {
			return
		}
		csym := C.CString(keysym)
		kc := int(C.dt_x11_keycode(ctx, csym))
		C.free(unsafe.Pointer(csym))
		if kc == 0 {
			return
		}
		C.dt_x11_grab(ctx, C.int(kc), C.uint(mods))
		bindings = append(bindings, grabbedBinding{keycode: kc, mods: mods, kind: kind})
	}

	addBinding(cfg.FightScreenshot, "fight")
	addBinding(cfg.MarketScreenshot, "market")
	if !strings.EqualFold(strings.TrimSpace(cfg.FightScreenshot), "F9") &&
		!strings.EqualFold(strings.TrimSpace(cfg.MarketScreenshot), "F9") {
		addBinding("F9", "fight")
	}

	if len(bindings) == 0 {
		C.dt_x11_close(ctx)
		return
	}

	done := make(chan struct{})
	hm.mu.Lock()
	hm.wakeW = int(ctx.wake_w)
	hm.done = done
	hm.mu.Unlock()

	go func() {
		defer close(done)
		defer func() {
			for _, b := range bindings {
				C.dt_x11_ungrab(ctx, C.int(b.keycode), C.uint(b.mods))
			}
			C.dt_x11_close(ctx)
		}()

		for {
			var kc, state C.uint
			rc := C.dt_x11_next_key(ctx, &kc, &state)
			if rc <= 0 {
				return
			}
			cleanMods := uint(state) & x11RelevantMod
			for _, b := range bindings {
				if b.keycode == int(kc) && b.mods == cleanMods {
					if isGameOrCompanionFocused() && hm.onFire != nil {
						go hm.onFire(b.kind)
					}
					break
				}
			}
		}
	}()
}

func (hm *hotkeyManager) Stop() {
	hm.mu.Lock()
	wakeW := hm.wakeW
	done := hm.done
	hm.wakeW = -1
	hm.done = nil
	hm.mu.Unlock()

	if wakeW >= 0 {
		C.dt_x11_wake(C.int(wakeW))
	}
	if done != nil {
		<-done
	}
}

func parseX11Hotkey(spec string) (mods uint, keysym string, ok bool) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return 0, "", false
	}
	parts := strings.Split(spec, "+")
	keyPart := strings.ToUpper(strings.TrimSpace(parts[len(parts)-1]))
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "ctrl", "control":
			mods |= x11ControlMask
		case "shift":
			mods |= x11ShiftMask
		case "alt":
			mods |= x11Mod1Mask
		}
	}
	if len(keyPart) == 1 && keyPart[0] >= 'A' && keyPart[0] <= 'Z' {
		return mods, strings.ToLower(keyPart), true
	}
	if strings.HasPrefix(keyPart, "F") {
		if n, err := strconv.Atoi(keyPart[1:]); err == nil && n >= 1 && n <= 12 {
			return mods, "F" + strconv.Itoa(n), true
		}
	}
	return 0, "", false
}
