use std::fs;
use std::os::windows::process::CommandExt;
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use chrono::Local;
use serde::{Deserialize, Serialize};

use crate::{CoreError, Result};

pub const AVD_NAME: &str = "DofusTouch";
pub const GAME_PKG: &str = "com.ankama.dofustouch";

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PreflightCheck {
    pub id: String,
    pub label: String,
    pub ok: bool,
    pub detail: String,
    pub fix_steps: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PreflightReport {
    pub ok: bool,
    pub sdk: String,
    pub checks: Vec<PreflightCheck>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct EmuStatus {
    pub sdk: String,
    pub image: String,
    pub error: String,
    pub avd: bool,
    pub state: String, // stopped | booting | running | error
    pub installed: bool,
    pub screenshots: Vec<String>,
    pub cores: usize,
    pub ram_mb: i32,
}

pub fn find_sdk() -> Result<PathBuf> {
    let mut candidates: Vec<PathBuf> = Vec::new();
    if let Ok(v) = std::env::var("ANDROID_HOME") {
        if !v.trim().is_empty() {
            candidates.push(PathBuf::from(v));
        }
    }
    if let Ok(v) = std::env::var("ANDROID_SDK_ROOT") {
        if !v.trim().is_empty() {
            candidates.push(PathBuf::from(v));
        }
    }
    if let Ok(local) = std::env::var("LOCALAPPDATA") {
        if !local.trim().is_empty() {
            candidates.push(PathBuf::from(local).join("Android").join("Sdk"));
        }
    }
    for p in candidates {
        if emulator_bin(&p).is_file() {
            return Ok(p);
        }
    }
    Err(CoreError::Message(
        "Android SDK emulator not found: install Android Studio (SDK Manager > Android Emulator) or set ANDROID_HOME".into(),
    ))
}

pub fn find_avd_home() -> PathBuf {
    if let Ok(v) = std::env::var("ANDROID_AVD_HOME") {
        if !v.trim().is_empty() {
            return PathBuf::from(v);
        }
    }
    if let Ok(v) = std::env::var("ANDROID_USER_HOME") {
        if !v.trim().is_empty() {
            return PathBuf::from(v).join("avd");
        }
    }
    let home = std::env::var("USERPROFILE").unwrap_or_else(|_| ".".into());
    PathBuf::from(home).join(".android").join("avd")
}

pub fn adb_bin(sdk: &Path) -> PathBuf {
    sdk.join("platform-tools").join("adb.exe")
}

pub fn emulator_bin(sdk: &Path) -> PathBuf {
    sdk.join("emulator").join("emulator.exe")
}

pub fn parse_api_level(dir: &Path) -> i32 {
    for comp in dir.components() {
        let s = comp.as_os_str().to_string_lossy();
        if let Some(rest) = s.strip_prefix("android-") {
            if let Ok(n) = rest.parse::<i32>() {
                return n;
            }
        }
    }
    0
}

pub fn clamp_hardware(host_cores: usize, host_ram_mb: u64) -> (usize, i32) {
    let cores = if host_cores >= 4 {
        (host_cores / 2).clamp(2, 6)
    } else {
        2
    };
    let ram_mb = if host_ram_mb == 0 {
        6144
    } else {
        let raw = ((host_ram_mb * 3) / 8) as i32;
        (((raw + 256) / 512) * 512).clamp(2048, 6144)
    };
    (cores, ram_mb)
}

#[derive(Clone)]
pub struct EmuManager {
    pub sdk: Option<PathBuf>,
    pub avd_home: PathBuf,
    pub shots_dir: PathBuf,
    inner: Arc<Mutex<EmuInner>>,
}

#[derive(Default)]
struct EmuInner {
    child: Option<Child>,
    stopping: bool,
    boot_err: String,
}

impl EmuManager {
    pub fn new(sdk: Option<PathBuf>, avd_home: PathBuf, shots_dir: PathBuf) -> Self {
        Self {
            sdk,
            avd_home,
            shots_dir,
            inner: Arc::new(Mutex::new(EmuInner::default())),
        }
    }

    pub fn detect(shots_dir: PathBuf) -> Self {
        let sdk = find_sdk().ok();
        let avd_home = find_avd_home();
        Self::new(sdk, avd_home, shots_dir)
    }

    pub fn find_image(&self) -> Result<String> {
        let sdk = self
            .sdk
            .as_ref()
            .ok_or_else(|| CoreError::Message("Android SDK path is empty".into()))?;
        let sys_imgs = sdk.join("system-images");
        let Ok(entries) = fs::read_dir(&sys_imgs) else {
            return Err(CoreError::Message(
                "No Google Play x86_64 system image found in SDK system-images/".into(),
            ));
        };
        let mut found: Vec<(i32, PathBuf)> = Vec::new();
        for ent in entries.flatten() {
            let p = ent.path().join("google_apis_playstore").join("x86_64");
            if p.is_dir() {
                found.push((parse_api_level(&ent.path()), p));
            }
        }
        found.sort_by_key(|(api, _)| *api);
        let (_, best) = found.pop().ok_or_else(|| {
            CoreError::Message(
                "No Google Play x86_64 system image: install one in Android Studio (SDK Manager > SDK Platforms > Google Play Intel x86_64)".into(),
            )
        })?;
        let rel = best
            .strip_prefix(sdk)
            .map_err(|e| CoreError::Message(e.to_string()))?;
        Ok(rel.to_string_lossy().replace('\\', "/"))
    }

    pub fn preflight(&self) -> PreflightReport {
        let mut checks = Vec::new();

        let (sdk_ok, sdk_detail) = match &self.sdk {
            Some(p) if p.is_dir() => (true, p.display().to_string()),
            _ => (
                false,
                "Android SDK not found (set ANDROID_HOME or install Android Studio)".into(),
            ),
        };
        checks.push(PreflightCheck {
            id: "sdk".into(),
            label: "Android SDK".into(),
            ok: sdk_ok,
            detail: sdk_detail,
            fix_steps: "Install Android Studio and ensure SDK Platform-Tools & Emulator are installed.".into(),
        });

        let adb_ok = self.sdk.as_ref().is_some_and(|s| adb_bin(s).is_file());
        checks.push(PreflightCheck {
            id: "adb".into(),
            label: "Android Platform-Tools (adb)".into(),
            ok: adb_ok,
            detail: if adb_ok {
                "adb.exe found".into()
            } else {
                "adb.exe missing".into()
            },
            fix_steps: "Android Studio > SDK Manager > SDK Tools > check Android SDK Platform-Tools.".into(),
        });

        let emu_ok = self.sdk.as_ref().is_some_and(|s| emulator_bin(s).is_file());
        checks.push(PreflightCheck {
            id: "emulator".into(),
            label: "Android Emulator".into(),
            ok: emu_ok,
            detail: if emu_ok {
                "emulator.exe found".into()
            } else {
                "emulator.exe missing".into()
            },
            fix_steps: "Android Studio > SDK Manager > SDK Tools > check Android Emulator.".into(),
        });

        let (img_ok, img_detail) = match self.find_image() {
            Ok(img) => (true, img),
            Err(e) => (false, e.to_string()),
        };
        checks.push(PreflightCheck {
            id: "image".into(),
            label: "Google Play x86_64 System Image".into(),
            ok: img_ok,
            detail: img_detail,
            fix_steps: "Android Studio > SDK Manager > SDK Platforms > Show Package Details > Google Play Intel x86_64 Atom System Image.".into(),
        });

        let (whpx_ok, whpx_detail) = platform::check_whpx();
        checks.push(PreflightCheck {
            id: "whpx".into(),
            label: "Windows Hypervisor Platform (WHPX)".into(),
            ok: whpx_ok,
            detail: whpx_detail,
            fix_steps: "Enable CPU virtualization (SVM / VT-x) in BIOS and turn on 'Windows Hypervisor Platform' in Windows Features.".into(),
        });

        let ok = checks.iter().all(|c| c.ok);
        PreflightReport {
            ok,
            sdk: self
                .sdk
                .as_ref()
                .map(|p| p.display().to_string())
                .unwrap_or_default(),
            checks,
        }
    }

    pub fn avd_exists(&self) -> bool {
        self.avd_home.join(format!("{AVD_NAME}.ini")).is_file()
    }

    pub fn create_avd(&self) -> Result<()> {
        if self.avd_exists() {
            return Ok(());
        }
        let image = self.find_image()?;
        let (cores, ram_mb) =
            clamp_hardware(platform::host_cpu_cores(), platform::host_memory_mb());
        let dir = self.avd_home.join(format!("{AVD_NAME}.avd"));
        fs::create_dir_all(&dir)?;

        let api = image.split('/').nth(1).unwrap_or("android-36");
        let sysdir = image.replace('/', "\\");
        let config_ini = [
            format!("AvdId={AVD_NAME}"),
            "avd.ini.displayname=Dofus Touch".into(),
            "avd.ini.encoding=UTF-8".into(),
            "abi.type=x86_64".into(),
            "hw.cpu.arch=x86_64".into(),
            format!("hw.cpu.ncore={cores}"),
            format!("hw.ramSize={ram_mb}"),
            "vm.heapSize=512".into(),
            "disk.dataPartition.size=8G".into(),
            format!("image.sysdir.1={sysdir}\\"),
            "tag.id=google_apis_playstore".into(),
            "tag.display=Google Play".into(),
            "PlayStore.enabled=true".into(),
            format!("target={api}"),
            "hw.lcd.width=1920".into(),
            "hw.lcd.height=1080".into(),
            "hw.lcd.density=240".into(),
            "hw.initialOrientation=landscape".into(),
            "hw.gpu.enabled=yes".into(),
            "hw.gpu.mode=host".into(),
            "hw.keyboard=yes".into(),
            "hw.mainKeys=no".into(),
            "showDeviceFrame=no".into(),
            "fastboot.forceColdBoot=no".into(),
            String::new(),
        ]
        .join("\n");

        fs::write(dir.join("config.ini"), config_ini)?;
        let ini = format!(
            "avd.ini.encoding=UTF-8\npath={}\ntarget={api}\n",
            dir.display()
        );
        fs::write(self.avd_home.join(format!("{AVD_NAME}.ini")), ini)?;
        Ok(())
    }

    pub fn start(&self) -> Result<()> {
        let sdk = self
            .sdk
            .as_ref()
            .ok_or_else(|| CoreError::Message("Android SDK not found".into()))?
            .clone();

        {
            let mut inner = self
                .inner
                .lock()
                .map_err(|_| CoreError::Message("emu mutex poisoned".into()))?;
            if let Some(ref mut child) = inner.child {
                if child.try_wait()?.is_none() {
                    return Err(CoreError::Message("emulator already started".into()));
                }
                inner.child = None;
            }
            inner.stopping = false;
            inner.boot_err.clear();
        }

        if self.serial().is_some() {
            return Err(CoreError::Message("emulator is already running".into()));
        }

        self.create_avd()?;

        let child = Command::new(emulator_bin(&sdk))
            .args(["-avd", AVD_NAME])
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .spawn()?;

        let mut inner = self
            .inner
            .lock()
            .map_err(|_| CoreError::Message("emu mutex poisoned".into()))?;
        inner.child = Some(child);
        Ok(())
    }

    pub fn stop(&self) -> Result<()> {
        let pid = {
            let mut inner = self
                .inner
                .lock()
                .map_err(|_| CoreError::Message("emu mutex poisoned".into()))?;
            inner.stopping = true;
            inner.child.as_ref().map(|c| c.id())
        };

        if let Some(serial) = self.serial() {
            let _ = self.adb(&["-s", &serial, "emu", "kill"]);
        }

        let deadline = Instant::now() + Duration::from_secs(5);
        loop {
            let exited = {
                let mut inner = self
                    .inner
                    .lock()
                    .map_err(|_| CoreError::Message("emu mutex poisoned".into()))?;
                match inner.child.as_mut() {
                    Some(c) => match c.try_wait()? {
                        Some(_) => {
                            inner.child = None;
                            true
                        }
                        None => false,
                    },
                    None => true,
                }
            };
            if exited || Instant::now() >= deadline {
                break;
            }
            std::thread::sleep(Duration::from_millis(200));
        }

        if let Some(pid) = pid {
            let still_alive = {
                let mut inner = self
                    .inner
                    .lock()
                    .map_err(|_| CoreError::Message("emu mutex poisoned".into()))?;
                inner
                    .child
                    .as_mut()
                    .is_some_and(|c| c.try_wait().ok().flatten().is_none())
            };
            if still_alive {
                let _ = platform::kill_process_tree(pid);
                if let Ok(mut inner) = self.inner.lock() {
                    if let Some(ref mut c) = inner.child {
                        let _ = c.wait();
                    }
                    inner.child = None;
                }
            }
        }
        Ok(())
    }

    pub fn is_process_running(&self) -> bool {
        let Ok(mut inner) = self.inner.lock() else {
            return false;
        };
        match inner.child.as_mut() {
            Some(c) => match c.try_wait() {
                Ok(None) => true,
                _ => {
                    inner.child = None;
                    false
                }
            },
            None => false,
        }
    }

    fn adb(&self, args: &[&str]) -> Result<Vec<u8>> {
        let sdk = self
            .sdk
            .as_ref()
            .ok_or_else(|| CoreError::Message("Android SDK not found".into()))?;
        let out = Command::new(adb_bin(sdk))
            .args(args)
            .creation_flags(platform::CREATE_NO_WINDOW)
            .output()?;
        if !out.status.success() {
            let stderr = String::from_utf8_lossy(&out.stderr).trim().to_string();
            return Err(CoreError::Message(if stderr.is_empty() {
                format!("adb exited with {}", out.status)
            } else {
                stderr
            }));
        }
        Ok(out.stdout)
    }

    pub fn serial(&self) -> Option<String> {
        let out = self.adb(&["devices"]).ok()?;
        let text = String::from_utf8_lossy(&out);
        for line in text.lines().skip(1) {
            let parts: Vec<&str> = line.split_whitespace().collect();
            if parts.len() >= 2 && parts[0].starts_with("emulator-") && parts[1] == "device" {
                return Some(parts[0].to_string());
            }
        }
        None
    }

    pub fn boot_completed(&self, serial: &str) -> bool {
        self.adb(&["-s", serial, "shell", "getprop", "sys.boot_completed"])
            .ok()
            .is_some_and(|b| String::from_utf8_lossy(&b).trim() == "1")
    }

    pub fn is_game_installed(&self, serial: &str) -> bool {
        self.adb(&["-s", serial, "shell", "pm", "path", GAME_PKG])
            .ok()
            .is_some_and(|b| String::from_utf8_lossy(&b).contains("package:"))
    }

    pub fn status(&self) -> EmuStatus {
        let (cores, ram_mb) =
            clamp_hardware(platform::host_cpu_cores(), platform::host_memory_mb());
        let sdk = self
            .sdk
            .as_ref()
            .map(|p| p.display().to_string())
            .unwrap_or_default();
        let image = self.find_image().unwrap_or_default();
        let avd = self.avd_exists();

        let (state, installed) = if let Some(serial) = self.serial() {
            if self.boot_completed(&serial) {
                ("running".to_string(), self.is_game_installed(&serial))
            } else {
                ("booting".to_string(), false)
            }
        } else if self.is_process_running() {
            ("booting".to_string(), false)
        } else {
            ("stopped".to_string(), false)
        };

        let error = self
            .inner
            .lock()
            .map(|i| i.boot_err.clone())
            .unwrap_or_default();

        EmuStatus {
            sdk,
            image,
            error,
            avd,
            state,
            installed,
            screenshots: Vec::new(),
            cores,
            ram_mb,
        }
    }

    pub fn open_play_store(&self) -> Result<()> {
        let serial = self
            .serial()
            .ok_or_else(|| CoreError::Message("emulator is not running".into()))?;
        let uri = format!("market://details?id={GAME_PKG}");
        self.adb(&[
            "-s",
            &serial,
            "shell",
            "am",
            "start",
            "-a",
            "android.intent.action.VIEW",
            "-d",
            &uri,
        ])?;
        Ok(())
    }

    pub fn launch_game(&self) -> Result<()> {
        let serial = self
            .serial()
            .ok_or_else(|| CoreError::Message("emulator is not running".into()))?;
        let out = self.adb(&[
            "-s",
            &serial,
            "shell",
            "cmd",
            "package",
            "resolve-activity",
            "--brief",
            GAME_PKG,
        ])?;
        let activity = String::from_utf8_lossy(&out)
            .lines()
            .last()
            .map(str::trim)
            .unwrap_or("")
            .to_string();
        if activity.is_empty() || !activity.contains('/') {
            return Err(CoreError::Message(
                "Dofus Touch is not installed on the emulator yet".into(),
            ));
        }
        self.adb(&["-s", &serial, "shell", "am", "start", "-n", &activity])?;
        Ok(())
    }

    pub fn take_screenshot(&self, tag: &str) -> Result<String> {
        let serial = self
            .serial()
            .ok_or_else(|| CoreError::Message("emulator is not running".into()))?;
        fs::create_dir_all(&self.shots_dir)?;
        let png = self.adb(&["-s", &serial, "exec-out", "screencap", "-p"])?;
        if png.len() < 8 {
            return Err(CoreError::Message("empty screencap output".into()));
        }
        let stamp = Local::now().format("%Y%m%d_%H%M%S_%3f");
        let suffix = match tag.trim().to_lowercase().as_str() {
            "fight" => "_fight",
            "market" => "_market",
            _ => "",
        };
        let filename = format!("dofus_{stamp}{suffix}.png");
        fs::write(self.shots_dir.join(&filename), png)?;
        Ok(filename)
    }
}
