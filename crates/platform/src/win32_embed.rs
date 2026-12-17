use std::ffi::c_void;
use windows::core::BOOL;
use windows::Win32::Foundation::{HWND, LPARAM};
use windows::Win32::UI::WindowsAndMessaging::{
    EnumWindows, GWL_EXSTYLE, GWL_STYLE, GetAncestor, GetWindowLongW, GetWindowTextW,
    HWND_NOTOPMOST, HWND_TOPMOST, IsWindowVisible, MoveWindow, GA_PARENT, SWP_FRAMECHANGED,
    SWP_NOACTIVATE, SWP_NOMOVE, SWP_NOSIZE, SWP_NOZORDER, SWP_SHOWWINDOW, SetParent,
    SetWindowLongW, SetWindowPos, WS_CAPTION, WS_CHILD, WS_MAXIMIZEBOX, WS_MINIMIZEBOX,
    WS_POPUP, WS_SYSMENU, WS_THICKFRAME, WS_VISIBLE,
};

fn hwnd_from_isize(raw: isize) -> HWND {
    HWND(raw as *mut c_void)
}

fn hwnd_to_isize(hwnd: HWND) -> isize {
    hwnd.0 as isize
}

/// Computes a centered 16:9 rectangle inside `(x, y, w, h)` in physical pixels.
pub fn fit_16_9(x: i32, y: i32, w: i32, h: i32) -> (i32, i32, i32, i32) {
    if w <= 0 || h <= 0 {
        return (x, y, 0, 0);
    }
    let w64 = w as i64;
    let h64 = h as i64;
    // Compare w/h against 16/9 using cross-multiplication: w*9 vs h*16
    if w64 * 9 > h64 * 16 {
        // Height-constrained
        let fit_w = ((h64 * 16) / 9) as i32;
        let offset_x = (w - fit_w) / 2;
        (x + offset_x, y, fit_w, h)
    } else {
        // Width-constrained
        let fit_h = ((w64 * 9) / 16) as i32;
        let offset_y = (h - fit_h) / 2;
        (x, y + offset_y, w, fit_h)
    }
}

struct EnumSearch {
    exclude_hwnd: isize,
    found: Option<isize>,
}

unsafe extern "system" fn enum_windows_cb(hwnd: HWND, lparam: LPARAM) -> BOOL {
    let search = unsafe { &mut *(lparam.0 as *mut EnumSearch) };
    let raw = hwnd_to_isize(hwnd);
    if raw == search.exclude_hwnd {
        return BOOL(1);
    }
    let visible = unsafe { IsWindowVisible(hwnd) };
    if !visible.as_bool() {
        return BOOL(1);
    }
    let mut buf = [0u16; 256];
    let len = unsafe { GetWindowTextW(hwnd, &mut buf) };
    if len <= 0 {
        return BOOL(1);
    }
    let title = String::from_utf16_lossy(&buf[..len as usize]);
    if title.contains("Android Emulator") || title.contains("DofusTouch") {
        search.found = Some(raw);
        return BOOL(0);
    }
    BOOL(1)
}

/// Finds a visible top-level Android Emulator / DofusTouch window, excluding `exclude_hwnd`.
pub fn find_emulator_hwnd(exclude_hwnd: isize) -> Option<isize> {
    let mut search = EnumSearch {
        exclude_hwnd,
        found: None,
    };
    let lparam = LPARAM(&mut search as *mut EnumSearch as isize);
    unsafe {
        let _ = EnumWindows(Some(enum_windows_cb), lparam);
    }
    search.found
}

/// Represents an external Win32 window temporarily reparented into our GPUI host window.
pub struct EmbeddedWindow {
    child_hwnd: isize,
    orig_style: i32,
    orig_ex_style: i32,
    orig_parent: isize,
    detached: bool,
}

impl EmbeddedWindow {
    pub fn child_hwnd(&self) -> isize {
        self.child_hwnd
    }

    /// Moves and resizes the embedded window to a centered 16:9 rect within `(x, y, w, h)` physical pixels.
    pub fn set_bounds(&self, x: i32, y: i32, w: i32, h: i32) {
        if self.detached || w <= 0 || h <= 0 {
            return;
        }
        let (fx, fy, fw, fh) = fit_16_9(x, y, w, h);
        unsafe {
            let _ = MoveWindow(hwnd_from_isize(self.child_hwnd), fx, fy, fw, fh, true);
        }
    }

    /// Restores the original parent and window styles so the emulator window is never orphaned.
    pub fn detach(&mut self) {
        if self.detached {
            return;
        }
        self.detached = true;
        let child = hwnd_from_isize(self.child_hwnd);
        let orig_parent = if self.orig_parent == 0 {
            None
        } else {
            Some(hwnd_from_isize(self.orig_parent))
        };
        unsafe {
            let _ = SetParent(child, orig_parent);
            SetWindowLongW(child, GWL_STYLE, self.orig_style);
            SetWindowLongW(child, GWL_EXSTYLE, self.orig_ex_style);
            let _ = SetWindowPos(
                child,
                None,
                0,
                0,
                0,
                0,
                SWP_FRAMECHANGED | SWP_NOMOVE | SWP_NOSIZE | SWP_NOZORDER | SWP_SHOWWINDOW,
            );
        }
    }
}

impl Drop for EmbeddedWindow {
    fn drop(&mut self) {
        self.detach();
    }
}

/// Reparents `child_hwnd` as a borderless `WS_CHILD` inside `parent_hwnd`.
pub fn embed_window(parent_hwnd: isize, child_hwnd: isize) -> Result<EmbeddedWindow, String> {
    if parent_hwnd == 0 || child_hwnd == 0 {
        return Err("invalid HWND (0)".into());
    }
    if parent_hwnd == child_hwnd {
        return Err("cannot embed window into itself".into());
    }
    let child = hwnd_from_isize(child_hwnd);
    let parent = hwnd_from_isize(parent_hwnd);

    let orig_style = unsafe { GetWindowLongW(child, GWL_STYLE) };
    let orig_ex_style = unsafe { GetWindowLongW(child, GWL_EXSTYLE) };
    let orig_parent_hwnd = unsafe { GetAncestor(child, GA_PARENT) };
    let orig_parent = hwnd_to_isize(orig_parent_hwnd);

    let strip = (WS_POPUP.0
        | WS_CAPTION.0
        | WS_THICKFRAME.0
        | WS_MINIMIZEBOX.0
        | WS_MAXIMIZEBOX.0
        | WS_SYSMENU.0) as i32;
    let new_style = (orig_style & !strip) | (WS_CHILD.0 | WS_VISIBLE.0) as i32;

    unsafe {
        if SetParent(child, Some(parent)).is_err() {
            return Err("SetParent failed".into());
        }
        SetWindowLongW(child, GWL_STYLE, new_style);
        let _ = SetWindowPos(
            child,
            None,
            0,
            0,
            0,
            0,
            SWP_FRAMECHANGED | SWP_NOMOVE | SWP_NOSIZE | SWP_NOZORDER | SWP_SHOWWINDOW,
        );
    }

    Ok(EmbeddedWindow {
        child_hwnd,
        orig_style,
        orig_ex_style,
        orig_parent,
        detached: false,
    })
}

/// Toggles HWND_TOPMOST / HWND_NOTOPMOST on `hwnd`.
pub fn set_always_on_top(hwnd: isize, on: bool) {
    if hwnd == 0 {
        return;
    }
    let insert_after = if on { HWND_TOPMOST } else { HWND_NOTOPMOST };
    unsafe {
        let _ = SetWindowPos(
            hwnd_from_isize(hwnd),
            Some(insert_after),
            0,
            0,
            0,
            0,
            SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE,
        );
    }
}

