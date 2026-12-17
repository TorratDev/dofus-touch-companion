use std::io::Cursor;
use std::os::windows::process::CommandExt;
use std::process::{Child, Command, Stdio};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use base64::Engine as _;
use image::ImageFormat;
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};

use crate::store::{HdvCropBox, OllamaConfig};
use crate::{CoreError, Result};

const HDV_SYSTEM_PROMPT: &str = r#"You are a Dofus Touch HDV (marketplace) OCR extractor.
Inspect the screenshot and return ONLY valid JSON matching the schema.
Rules:
- view_type:
  - "list": market item list showing item names and unit/starting prices.
  - "lot_detail": single item lot view showing x1, x10, and/or x100 lot prices.
  - "equipment_listings": equipment market table showing multiple listings of a gear item with individual prices.
- Prices must be plain integers in kamas (strip spaces, commas, dots, and "k"). Use 0 or omit if a lot tier is not shown.
- Do not invent items not visible in the screenshot."#;

const FIGHT_SYSTEM_PROMPT: &str = r#"You are a Dofus Touch combat & monster-group OCR extractor.
Inspect the screenshot (either a map mob-group tooltip or an in-fight combat timeline) and return ONLY valid JSON matching the schema.
Rules:
- view_type:
  - "mob_tooltip": hovering/tapping a monster group on the map showing monster names and levels.
  - "combat_timeline": active combat turn timeline or battlefield showing enemy monster names/levels.
  - "unknown": neither is clearly visible.
- Extract each enemy monster's exact visible name, level (0 if not shown), and count (default 1 if single or grouped per entry).
- Do NOT invent or guess monsters not visible in the screenshot."#;

const EQUIPMENT_SYSTEM_PROMPT: &str = r#"You are a Dofus Touch character equipment OCR extractor.
Inspect the equipment / inventory screenshot and return ONLY valid JSON matching the schema.
Rules:
- Extract each visible equipped item into its Dofus Touch slot:
  hat, cape, amulet, ring1, ring2, belt, boots, weapon, shield, pet, dofus1, dofus2, dofus3, dofus4, dofus5, dofus6.
- Use the exact visible item name; omit empty slots and do not invent items."#;

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub enum WarmupState {
    Idle,
    StartingService,
    WarmingModel,
    Ready(String),
    Error(String),
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct HealthStatus {
    pub ok: bool,
    pub endpoint: String,
    pub vision_model: String,
    pub model_installed: bool,
    pub available_models: Vec<String>,
    pub message: String,
    pub pull_command: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct HdvItem {
    pub name: String,
    pub level: i32,
    pub price_1: i64,
    pub price_10: i64,
    pub price_100: i64,
    pub unit_price: i64,
    pub confidence: f64,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct HdvExtraction {
    pub view_type: String,
    pub items: Vec<HdvItem>,
    pub raw_json: String,
    pub model: String,
    pub duration_ms: u128,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct FightDetectedMonster {
    pub name: String,
    pub level: i32,
    pub count: i32,
    pub confidence: f64,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct FightExtraction {
    pub view_type: String,
    pub monsters: Vec<FightDetectedMonster>,
    pub raw_json: String,
    pub model: String,
    pub duration_ms: u128,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct EquipmentSlotEntry {
    pub slot: String,
    pub name: String,
    pub confidence: f64,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct EquipmentExtraction {
    pub slots: Vec<EquipmentSlotEntry>,
    pub raw_json: String,
    pub model: String,
    pub duration_ms: u128,
}

fn hdv_json_schema() -> Value {
    json!({
        "type": "object",
        "properties": {
            "view_type": { "type": "string", "enum": ["list", "lot_detail", "equipment_listings"] },
            "items": {
                "type": "array",
                "items": {
                    "type": "object",
                    "properties": {
                        "name": { "type": "string" },
                        "level": { "type": "integer" },
                        "price_1": { "type": "integer" },
                        "price_10": { "type": "integer" },
                        "price_100": { "type": "integer" },
                        "unit_price": { "type": "integer" },
                        "confidence": { "type": "number" }
                    },
                    "required": ["name"]
                }
            }
        },
        "required": ["view_type", "items"]
    })
}

fn fight_json_schema() -> Value {
    json!({
        "type": "object",
        "properties": {
            "view_type": { "type": "string", "enum": ["mob_tooltip", "combat_timeline", "unknown"] },
            "monsters": {
                "type": "array",
                "items": {
                    "type": "object",
                    "properties": {
                        "name": { "type": "string" },
                        "level": { "type": "integer" },
                        "count": { "type": "integer" },
                        "confidence": { "type": "number" }
                    },
                    "required": ["name"]
                }
            }
        },
        "required": ["view_type", "monsters"]
    })
}

fn equipment_json_schema() -> Value {
    json!({
        "type": "object",
        "properties": {
            "slots": {
                "type": "array",
                "items": {
                    "type": "object",
                    "properties": {
                        "slot": {
                            "type": "string",
                            "enum": [
                                "hat", "cape", "amulet", "ring1", "ring2",
                                "belt", "boots", "weapon", "shield", "pet",
                                "dofus1", "dofus2", "dofus3", "dofus4", "dofus5", "dofus6"
                            ]
                        },
                        "name": { "type": "string" },
                        "confidence": { "type": "number" }
                    },
                    "required": ["slot", "name"]
                }
            }
        },
        "required": ["slots"]
    })
}

/// Tracks an `ollama serve` child process spawned by this application.
/// On drop/shutdown, kills ONLY the child process we spawned.
#[derive(Clone, Default)]
pub struct OllamaLifecycle {
    child: Arc<Mutex<Option<Child>>>,
}

impl OllamaLifecycle {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn spawn_serve(&self) -> Result<()> {
        let mut guard = self
            .child
            .lock()
            .map_err(|_| CoreError::Message("ollama lifecycle mutex poisoned".into()))?;
        if let Some(ref mut c) = *guard {
            if c.try_wait()?.is_none() {
                return Ok(());
            }
            *guard = None;
        }
        let child = Command::new("ollama")
            .arg("serve")
            .creation_flags(platform::CREATE_NO_WINDOW)
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .spawn()
            .map_err(|e| CoreError::Message(format!("failed to start `ollama serve`: {e}")))?;
        *guard = Some(child);
        Ok(())
    }

    pub fn shutdown(&self) {
        if let Ok(mut guard) = self.child.lock() {
            if let Some(mut child) = guard.take() {
                let _ = child.kill();
                let _ = child.wait();
            }
        }
    }
}

impl Drop for OllamaLifecycle {
    fn drop(&mut self) {
        if Arc::strong_count(&self.child) == 1 {
            self.shutdown();
        }
    }
}

pub fn is_local_endpoint(endpoint: &str) -> bool {
    let lower = endpoint.trim().to_lowercase();
    lower.contains("127.0.0.1") || lower.contains("localhost") || lower.contains("[::1]")
}

pub fn crop_png(png_bytes: &[u8], crop: HdvCropBox) -> Result<Vec<u8>> {
    if !crop.enabled || crop.w <= 0.0 || crop.h <= 0.0 {
        return Ok(png_bytes.to_vec());
    }
    let img = image::load_from_memory(png_bytes)?;
    let (iw, ih) = (img.width() as f64, img.height() as f64);
    let x = ((crop.x.clamp(0.0, 1.0)) * iw).round() as u32;
    let y = ((crop.y.clamp(0.0, 1.0)) * ih).round() as u32;
    let w = ((crop.w.clamp(0.05, 1.0)) * iw).round() as u32;
    let h = ((crop.h.clamp(0.05, 1.0)) * ih).round() as u32;

    let max_w = img.width().saturating_sub(x).max(1);
    let max_h = img.height().saturating_sub(y).max(1);
    let cropped = img.crop_imm(x.min(img.width().saturating_sub(1)), y.min(img.height().saturating_sub(1)), w.min(max_w), h.min(max_h));

    let mut out = Cursor::new(Vec::new());
    cropped.write_to(&mut out, ImageFormat::Png)?;
    Ok(out.into_inner())
}

#[derive(Clone)]
pub struct VisionClient {
    cfg: OllamaConfig,
    http: reqwest::Client,
}

impl VisionClient {
    pub fn new(mut cfg: OllamaConfig) -> Self {
        if cfg.endpoint.trim().is_empty() {
            cfg.endpoint = "http://127.0.0.1:11434".into();
        }
        if cfg.vision_model.trim().is_empty() {
            cfg.vision_model = "qwen3-vl:8b".into();
        }
        if cfg.keep_alive.trim().is_empty() {
            cfg.keep_alive = "10m".into();
        }
        let http = reqwest::Client::builder()
            .timeout(Duration::from_secs(120))
            .build()
            .unwrap_or_else(|_| reqwest::Client::new());
        Self { cfg, http }
    }

    fn endpoint(&self) -> &str {
        self.cfg.endpoint.trim_end_matches('/')
    }

    pub async fn check_health(&self) -> HealthStatus {
        let mut status = HealthStatus {
            ok: false,
            endpoint: self.endpoint().to_string(),
            vision_model: self.cfg.vision_model.clone(),
            pull_command: format!("ollama pull {}", self.cfg.vision_model),
            ..Default::default()
        };

        let url = format!("{}/api/tags", self.endpoint());
        let resp = match self
            .http
            .get(&url)
            .timeout(Duration::from_secs(5))
            .send()
            .await
        {
            Ok(r) => r,
            Err(_) => {
                status.message = format!(
                    "Ollama unreachable at {}. Start Ollama and run `{}`.",
                    status.endpoint, status.pull_command
                );
                return status;
            }
        };

        if !resp.status().is_success() {
            status.message = format!("Ollama /api/tags returned HTTP {}", resp.status());
            return status;
        }

        #[derive(Deserialize)]
        struct TagsResp {
            #[serde(default)]
            models: Vec<TagModel>,
        }
        #[derive(Deserialize)]
        struct TagModel {
            name: String,
        }

        let tags: TagsResp = match resp.json().await {
            Ok(t) => t,
            Err(e) => {
                status.message = format!("Failed to parse Ollama /api/tags: {e}");
                return status;
            }
        };

        let want = self.cfg.vision_model.trim().to_lowercase();
        for m in tags.models {
            let got = m.name.trim().to_lowercase();
            if got == want || (!want.contains(':') && got.starts_with(&format!("{want}:"))) {
                status.model_installed = true;
            }
            status.available_models.push(m.name);
        }

        if !status.model_installed {
            status.message = format!(
                "Model {:?} not found in Ollama. Run `{}`.",
                self.cfg.vision_model, status.pull_command
            );
            return status;
        }

        status.ok = true;
        status.message = format!("Ollama ready ({})", self.cfg.vision_model);
        status
    }

    /// Sends a 0-token request with `num_ctx: 8192` and `keep_alive` so Ollama loads the model into VRAM.
    pub async fn prewarm(&self, keep_alive_override: Option<&str>) -> Result<()> {
        let ka = keep_alive_override
            .map(str::trim)
            .filter(|s| !s.is_empty())
            .unwrap_or(&self.cfg.keep_alive);

        let payload = json!({
            "model": self.cfg.vision_model,
            "messages": [],
            "stream": false,
            "keep_alive": ka,
            "options": {
                "num_ctx": 8192
            }
        });

        let url = format!("{}/api/chat", self.endpoint());
        let resp = self
            .http
            .post(&url)
            .timeout(Duration::from_secs(90))
            .json(&payload)
            .send()
            .await?;

        if !resp.status().is_success() {
            return Err(CoreError::Message(format!(
                "prewarm HTTP {}",
                resp.status()
            )));
        }
        Ok(())
    }

    /// Ensures local `ollama serve` is running (if `auto_start` is enabled) and prewarms the vision model.
    pub async fn ensure_and_prewarm<F>(&self, lifecycle: &OllamaLifecycle, mut on_state: F) -> Result<()>
    where
        F: FnMut(WarmupState),
    {
        let mut health = self.check_health().await;
        if !health.ok && self.cfg.auto_start && is_local_endpoint(&self.cfg.endpoint) {
            // Check if unreachable vs missing model: spawn serve only if /api/tags didn't respond.
            let tags_url = format!("{}/api/tags", self.endpoint());
            let reachable = self
                .http
                .get(&tags_url)
                .timeout(Duration::from_secs(2))
                .send()
                .await
                .is_ok();
            if !reachable {
                on_state(WarmupState::StartingService);
                if let Err(e) = lifecycle.spawn_serve() {
                    let msg = e.to_string();
                    on_state(WarmupState::Error(msg.clone()));
                    return Err(CoreError::Message(msg));
                }
                let deadline = Instant::now() + Duration::from_secs(15);
                while Instant::now() < deadline {
                    tokio::time::sleep(Duration::from_millis(400)).await;
                    if self
                        .http
                        .get(&tags_url)
                        .timeout(Duration::from_secs(2))
                        .send()
                        .await
                        .is_ok()
                    {
                        break;
                    }
                }
                health = self.check_health().await;
            }
        }

        if !health.ok {
            on_state(WarmupState::Error(health.message.clone()));
            return Err(CoreError::Message(health.message));
        }

        on_state(WarmupState::WarmingModel);
        if let Err(e) = self.prewarm(None).await {
            let msg = e.to_string();
            on_state(WarmupState::Error(msg.clone()));
            return Err(CoreError::Message(msg));
        }

        on_state(WarmupState::Ready(self.cfg.vision_model.clone()));
        Ok(())
    }

    pub async fn extract_hdv(&self, png_bytes: &[u8], crop: HdvCropBox) -> Result<HdvExtraction> {
        let start = Instant::now();
        let cropped = crop_png(png_bytes, crop)?;
        let raw = self
            .call_ollama(
                Some(&cropped),
                HDV_SYSTEM_PROMPT,
                "Extract all visible Dofus Touch HDV items and prices from this screenshot.",
                Some(hdv_json_schema()),
                0.0,
                None,
            )
            .await?;

        let mut out: HdvExtraction = serde_json::from_str(&raw)?;
        out.raw_json = raw;
        out.model = self.cfg.vision_model.clone();
        out.duration_ms = start.elapsed().as_millis();
        Ok(out)
    }

    pub async fn extract_fight(
        &self,
        png_bytes: &[u8],
        keep_alive_override: Option<&str>,
    ) -> Result<FightExtraction> {
        let start = Instant::now();
        let raw = self
            .call_ollama(
                Some(png_bytes),
                FIGHT_SYSTEM_PROMPT,
                "Extract all visible enemy monster names, levels, and counts from this Dofus Touch screenshot.",
                Some(fight_json_schema()),
                0.0,
                keep_alive_override,
            )
            .await?;

        let mut out: FightExtraction = serde_json::from_str(&raw)?;
        for m in &mut out.monsters {
            if m.count <= 0 {
                m.count = 1;
            }
        }
        out.raw_json = raw;
        out.model = self.cfg.vision_model.clone();
        out.duration_ms = start.elapsed().as_millis();
        Ok(out)
    }

    pub async fn extract_equipment(&self, png_bytes: &[u8]) -> Result<EquipmentExtraction> {
        let start = Instant::now();
        let raw = self
            .call_ollama(
                Some(png_bytes),
                EQUIPMENT_SYSTEM_PROMPT,
                "Extract all visible equipped items and their slots from this Dofus Touch equipment screenshot.",
                Some(equipment_json_schema()),
                0.0,
                None,
            )
            .await?;

        let mut out: EquipmentExtraction = serde_json::from_str(&raw)?;
        out.raw_json = raw;
        out.model = self.cfg.vision_model.clone();
        out.duration_ms = start.elapsed().as_millis();
        Ok(out)
    }

    pub async fn chat_text(
        &self,
        system_prompt: &str,
        user_prompt: &str,
        temperature: f64,
        keep_alive_override: Option<&str>,
    ) -> Result<String> {
        self.call_ollama(
            None,
            system_prompt,
            user_prompt,
            None,
            temperature,
            keep_alive_override,
        )
        .await
    }

    async fn call_ollama(
        &self,
        png_bytes: Option<&[u8]>,
        system_prompt: &str,
        user_prompt: &str,
        schema: Option<Value>,
        temperature: f64,
        keep_alive_override: Option<&str>,
    ) -> Result<String> {
        let ka = keep_alive_override
            .map(str::trim)
            .filter(|s| !s.is_empty())
            .unwrap_or(&self.cfg.keep_alive);

        let mut user_msg = json!({
            "role": "user",
            "content": user_prompt,
        });
        if let Some(bytes) = png_bytes {
            let b64 = base64::engine::general_purpose::STANDARD.encode(bytes);
            user_msg["images"] = json!([b64]);
        }

        let mut payload = json!({
            "model": self.cfg.vision_model,
            "think": false,
            "stream": false,
            "keep_alive": ka,
            "options": {
                "temperature": temperature,
                "num_ctx": 8192
            },
            "messages": [
                { "role": "system", "content": system_prompt },
                user_msg
            ]
        });
        if let Some(s) = schema {
            payload["format"] = s;
        }

        let url = format!("{}/api/chat", self.endpoint());
        let resp = self.http.post(&url).json(&payload).send().await?;
        let status = resp.status();
        let text = resp.text().await?;
        if !status.is_success() {
            return Err(CoreError::Message(format!(
                "ollama HTTP {status}: {}",
                text.trim()
            )));
        }

        #[derive(Deserialize)]
        struct ChatResp {
            #[serde(default)]
            done_reason: String,
            #[serde(default)]
            message: ChatMessage,
        }
        #[derive(Default, Deserialize)]
        struct ChatMessage {
            #[serde(default)]
            content: String,
            #[serde(default)]
            thinking: String,
        }

        let parsed: ChatResp = serde_json::from_str(&text)?;
        let content = parsed.message.content.trim().to_string();
        if content.is_empty() && !parsed.message.thinking.trim().is_empty() {
            return Err(CoreError::Message(format!(
                "ollama model {:?} returned empty content (done_reason={:?}) after consuming tokens in thinking",
                self.cfg.vision_model, parsed.done_reason
            )));
        }
        Ok(content)
    }
}
