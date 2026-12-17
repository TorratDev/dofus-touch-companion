use std::ffi::c_void;
use std::os::windows::process::CommandExt;
use std::process::Command;

use windows::Win32::System::LibraryLoader::{GetProcAddress, LoadLibraryW};
use windows::Win32::System::SystemInformation::{GlobalMemoryStatusEx, MEMORYSTATUSEX};
use windows::core::{PCSTR, w};

pub const CREATE_NO_WINDOW: u32 = 0x0800_0000;

/// Returns total physical RAM in MB, or 0 if unavailable.
pub fn host_memory_mb() -> u64 {
    let mut ms = MEMORYSTATUSEX {
        dwLength: std::mem::size_of::<MEMORYSTATUSEX>() as u32,
        ..Default::default()
    };
    unsafe {
        if GlobalMemoryStatusEx(&mut ms).is_ok() && ms.ullTotalPhys > 0 {
            return ms.ullTotalPhys / (1024 * 1024);
        }
    }
    0
}

/// Returns logical CPU core count.
pub fn host_cpu_cores() -> usize {
    std::thread::available_parallelism()
        .map(|n| n.get())
        .unwrap_or(4)
}

/// Checks Windows Hypervisor Platform (WHPX) availability via WinHvPlatform.dll.
pub fn check_whpx() -> (bool, String) {
    unsafe {
        let Ok(module) = LoadLibraryW(w!("WinHvPlatform.dll")) else {
            return (
                false,
                "WinHvPlatform.dll not available — enable Windows Hypervisor Platform in Windows Features".into(),
            );
        };
        let Some(proc) = GetProcAddress(module, PCSTR(c"WHvGetCapability".as_ptr() as *const u8))
        else {
            return (
                false,
                "WHvGetCapability not found in WinHvPlatform.dll".into(),
            );
        };
        type WhvGetCapabilityFn =
            unsafe extern "system" fn(u32, *mut c_void, u32, *mut u32) -> i32;
        let func: WhvGetCapabilityFn = std::mem::transmute(proc);
        let mut present: u32 = 0;
        let mut written: u32 = 0;
        let hr = func(
            0, // WHvCapabilityCodeHypervisorPresent
            &mut present as *mut u32 as *mut c_void,
            std::mem::size_of::<u32>() as u32,
            &mut written,
        );
        if hr != 0 {
            return (
                false,
                format!(
                    "WHvGetCapability returned 0x{:x} — enable Windows Hypervisor Platform",
                    hr as u32
                ),
            );
        }
        if present == 0 {
            return (
                false,
                "Hypervisor not present — enable Windows Hypervisor Platform and virtualization in BIOS".into(),
            );
        }
        (true, "Windows Hypervisor Platform (WHPX) enabled".into())
    }
}

/// Kills a process and its child tree on Windows without flashing a console window.
pub fn kill_process_tree(pid: u32) -> Result<(), String> {
    if pid == 0 {
        return Ok(());
    }
    let status = Command::new("taskkill")
        .args(["/F", "/T", "/PID", &pid.to_string()])
        .creation_flags(CREATE_NO_WINDOW)
        .status()
        .map_err(|e| format!("taskkill failed: {e}"))?;
    if !status.success() {
        return Err(format!("taskkill exited with {status}"));
    }
    Ok(())
}
