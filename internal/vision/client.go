package vision

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"dofus-touch-companion/internal/store"
)

const hdvSystemPrompt = `You are a Dofus Touch HDV (marketplace) OCR extractor.
Inspect the screenshot and return ONLY valid JSON matching the schema.
Rules:
- view_type:
  - "list": market item list showing item names and unit/starting prices.
  - "lot_detail": single item lot view showing x1, x10, and/or x100 lot prices.
  - "equipment_listings": equipment market table showing multiple listings of a gear item with individual prices.
- Prices must be plain integers in kamas (strip spaces, commas, dots, and "k"). Use 0 or omit if a lot tier is not shown.
- Do not invent items not visible in the screenshot.`

// Client provides zero-dependency Ollama and OpenAI-compatible vision inference.
type Client struct {
	cfg  store.OllamaConfig
	http *http.Client
}

// NewClient constructs a Vision Client with defaults applied.
func NewClient(cfg store.OllamaConfig, httpClient *http.Client) *Client {
	if strings.TrimSpace(cfg.Provider) == "" {
		cfg.Provider = "ollama"
	}
	if strings.TrimSpace(cfg.Endpoint) == "" {
		cfg.Endpoint = "http://127.0.0.1:11434"
	}
	if strings.TrimSpace(cfg.VisionModel) == "" {
		cfg.VisionModel = "qwen3-vl:8b"
	}
	if strings.TrimSpace(cfg.KeepAlive) == "" {
		cfg.KeepAlive = "2m"
	}
	if strings.TrimSpace(cfg.OpenAIEndpoint) == "" {
		cfg.OpenAIEndpoint = "https://api.openai.com/v1"
	}
	if strings.TrimSpace(cfg.OpenAIModel) == "" {
		cfg.OpenAIModel = "gpt-4o-mini"
	}
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	return &Client{cfg: cfg, http: httpClient}
}

// CheckHealth verifies Ollama connectivity & model availability (GET /api/tags)
// or OpenAI-compatible cloud configuration.
func (c *Client) CheckHealth(ctx context.Context) HealthStatus {
	provider := strings.ToLower(strings.TrimSpace(c.cfg.Provider))
	if provider == "openai" {
		if strings.TrimSpace(c.cfg.OpenAIAPIKey) == "" {
			return HealthStatus{
				OK:          false,
				Provider:    "openai",
				Endpoint:    c.cfg.OpenAIEndpoint,
				VisionModel: c.cfg.OpenAIModel,
				Message:     "OpenAI-compatible cloud provider selected, but API key is empty.",
			}
		}
		return HealthStatus{
			OK:             true,
			Provider:       "openai",
			Endpoint:       c.cfg.OpenAIEndpoint,
			VisionModel:    c.cfg.OpenAIModel,
			ModelInstalled: true,
			Message:        fmt.Sprintf("Cloud vision ready (%s).", c.cfg.OpenAIModel),
		}
	}

	endpoint := strings.TrimRight(c.cfg.Endpoint, "/")
	status := HealthStatus{
		Provider:    "ollama",
		Endpoint:    endpoint,
		VisionModel: c.cfg.VisionModel,
		PullCommand: "ollama pull " + c.cfg.VisionModel,
	}

	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/api/tags", nil)
	if err != nil {
		status.Message = fmt.Sprintf("Invalid Ollama endpoint: %v", err)
		return status
	}
	resp, err := c.http.Do(req)
	if err != nil {
		status.Message = fmt.Sprintf("Ollama unreachable at %s. Start Ollama and run `%s` (or `ollama pull qwen3-vl:4b` for low VRAM), or switch to OpenAI-compatible cloud fallback in Settings.", endpoint, status.PullCommand)
		return status
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		status.Message = fmt.Sprintf("Ollama /api/tags returned HTTP %d.", resp.StatusCode)
		return status
	}

	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&tags); err != nil {
		status.Message = fmt.Sprintf("Failed to parse Ollama /api/tags: %v", err)
		return status
	}

	want := strings.ToLower(strings.TrimSpace(c.cfg.VisionModel))
	for _, m := range tags.Models {
		status.AvailableModels = append(status.AvailableModels, m.Name)
		got := strings.ToLower(strings.TrimSpace(m.Name))
		if got == want || (!strings.Contains(want, ":") && strings.HasPrefix(got, want+":")) {
			status.ModelInstalled = true
		}
	}

	if !status.ModelInstalled {
		status.OK = false
		status.Message = fmt.Sprintf("Model %q not found in Ollama. Run `%s` (or `ollama pull qwen3-vl:4b` for low VRAM), or configure OpenAI-compatible cloud fallback in Settings.", c.cfg.VisionModel, status.PullCommand)
		return status
	}

	status.OK = true
	status.Message = fmt.Sprintf("Ollama ready (%s).", c.cfg.VisionModel)
	return status
}

const fightSystemPrompt = `You are a Dofus Touch combat & monster-group OCR extractor.
Inspect the screenshot (either a map mob-group tooltip or an in-fight combat timeline) and return ONLY valid JSON matching the schema.
Rules:
- view_type:
  - "mob_tooltip": hovering/tapping a monster group on the map showing monster names and levels.
  - "combat_timeline": active combat turn timeline or battlefield showing enemy monster names/levels.
  - "unknown": neither is clearly visible.
- Extract each enemy monster's exact visible name, level (0 if not shown), and count (default 1 if single or grouped per entry).
- Do NOT invent or guess monsters not visible in the screenshot.`

// Prewarm sends a 0-token request to Ollama to keep the vision model warm in memory.
func (c *Client) Prewarm(ctx context.Context) error {
	return c.PrewarmWithKeepAlive(ctx, "")
}

// PrewarmWithKeepAlive sends a 0-token request to Ollama with an optional keep_alive override (e.g. "10m").
func (c *Client) PrewarmWithKeepAlive(ctx context.Context, keepAliveOverride string) error {
	if strings.ToLower(strings.TrimSpace(c.cfg.Provider)) == "openai" {
		return nil
	}
	ka := strings.TrimSpace(keepAliveOverride)
	if ka == "" {
		ka = c.cfg.KeepAlive
	}
	payload := map[string]any{
		"model":      c.cfg.VisionModel,
		"messages":   []any{},
		"stream":     false,
		"keep_alive": ka,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.cfg.Endpoint, "/")+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("prewarm HTTP %d", resp.StatusCode)
	}
	return nil
}

// ExtractHDV crops pngBytes (if cropBox is active) and extracts structured HDV items.
func (c *Client) ExtractHDV(ctx context.Context, pngBytes []byte, cropBox store.HDVCropBox) (HDVExtraction, error) {
	start := time.Now()
	cropped, err := CropPNG(pngBytes, cropBox)
	if err != nil {
		return HDVExtraction{}, err
	}
	raw, model, provider, err := c.analyzeWithSchema(ctx, cropped, hdvSystemPrompt, "Extract all visible Dofus Touch HDV items and prices from this screenshot.", HDVJSONSchema)
	if err != nil {
		return HDVExtraction{}, err
	}

	var out HDVExtraction
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return HDVExtraction{}, fmt.Errorf("parse vision JSON: %w (raw=%s)", err, raw)
	}
	switch out.ViewType {
	case ViewList, ViewLotDetail, ViewEquipmentListings:
	default:
		return HDVExtraction{}, fmt.Errorf("invalid view_type %q from vision model", out.ViewType)
	}
	out.RawJSON = raw
	out.Model = model
	out.Provider = provider
	out.DurationMs = time.Since(start).Milliseconds()
	return out, nil
}

// ExtractFight extracts monster names, levels, and counts from a map mob-group tooltip or combat timeline screenshot.
func (c *Client) ExtractFight(ctx context.Context, pngBytes []byte, keepAliveOverride string) (FightExtraction, error) {
	start := time.Now()
	raw, model, provider, err := c.analyzeWithSchemaKeepAlive(
		ctx,
		pngBytes,
		fightSystemPrompt,
		"Extract all visible enemy monster names, levels, and counts from this Dofus Touch screenshot.",
		FightJSONSchema,
		keepAliveOverride,
	)
	if err != nil {
		return FightExtraction{}, err
	}

	var out FightExtraction
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return FightExtraction{}, fmt.Errorf("parse fight vision JSON: %w (raw=%s)", err, raw)
	}
	switch out.ViewType {
	case FightViewMobTooltip, FightViewCombatTimeline, FightViewUnknown:
	default:
		out.ViewType = FightViewUnknown
	}
	for i := range out.Monsters {
		if out.Monsters[i].Count <= 0 {
			out.Monsters[i].Count = 1
		}
	}
	ka := strings.TrimSpace(keepAliveOverride)
	if ka == "" {
		ka = c.cfg.KeepAlive
	}
	out.RawJSON = raw
	out.Model = model
	out.Provider = provider
	out.DurationMs = time.Since(start).Milliseconds()
	out.KeepAlive = ka
	return out, nil
}

// AnalyzeImage runs a general vision prompt (with optional JSON schema) for Fight Prep or Equipment import.
func (c *Client) AnalyzeImage(ctx context.Context, pngBytes []byte, prompt string, schema map[string]any) (string, error) {
	raw, _, _, err := c.analyzeWithSchema(ctx, pngBytes, "You are a Dofus Touch companion vision assistant.", prompt, schema)
	return raw, err
}

const equipmentSystemPrompt = `You are a Dofus Touch character equipment OCR extractor.
Inspect the equipment / inventory screenshot and return ONLY valid JSON matching the schema.
Rules:
- Extract each visible equipped item into its Dofus Touch slot:
  hat, cape, amulet, ring1, ring2, belt, boots, weapon, shield, pet, dofus1, dofus2, dofus3, dofus4, dofus5, dofus6.
- Use the exact visible item name; omit empty slots and do not invent items.`

// ExtractEquipment extracts equipped items from a Dofus Touch equipment screenshot.
func (c *Client) ExtractEquipment(ctx context.Context, pngBytes []byte) (EquipmentExtraction, error) {
	start := time.Now()
	raw, model, provider, err := c.analyzeWithSchema(
		ctx,
		pngBytes,
		equipmentSystemPrompt,
		"Extract all visible equipped items and their slots from this Dofus Touch equipment screenshot.",
		EquipmentJSONSchema,
	)
	if err != nil {
		return EquipmentExtraction{}, err
	}
	var out EquipmentExtraction
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return EquipmentExtraction{}, fmt.Errorf("parse equipment vision JSON: %w (raw=%s)", err, raw)
	}
	out.RawJSON = raw
	out.Model = model
	out.Provider = provider
	out.DurationMs = time.Since(start).Milliseconds()
	return out, nil
}

func (c *Client) analyzeWithSchema(ctx context.Context, pngBytes []byte, systemPrompt, userPrompt string, schema map[string]any) (raw string, model string, provider string, err error) {
	return c.analyzeWithSchemaKeepAlive(ctx, pngBytes, systemPrompt, userPrompt, schema, "")
}

func (c *Client) analyzeWithSchemaKeepAlive(ctx context.Context, pngBytes []byte, systemPrompt, userPrompt string, schema map[string]any, keepAliveOverride string) (raw string, model string, provider string, err error) {
	b64 := base64.StdEncoding.EncodeToString(pngBytes)
	if strings.ToLower(strings.TrimSpace(c.cfg.Provider)) == "openai" {
		raw, err = c.callOpenAICompat(ctx, b64, systemPrompt, userPrompt, schema, 0)
		return raw, c.cfg.OpenAIModel, "openai", err
	}
	raw, err = c.callOllama(ctx, b64, systemPrompt, userPrompt, schema, 0, keepAliveOverride)
	return raw, c.cfg.VisionModel, "ollama", err
}

// ChatText runs text-only inference reusing the configured vision model (e.g. qwen3-vl:8b)
// so no extra model download or VRAM swap is required.
func (c *Client) ChatText(ctx context.Context, systemPrompt, userPrompt string, temperature float64) (content string, model string, provider string, err error) {
	return c.ChatTextWithKeepAlive(ctx, systemPrompt, userPrompt, temperature, "")
}

// ChatTextWithKeepAlive runs text-only inference with an optional Ollama keep_alive override.
func (c *Client) ChatTextWithKeepAlive(ctx context.Context, systemPrompt, userPrompt string, temperature float64, keepAliveOverride string) (content string, model string, provider string, err error) {
	if strings.ToLower(strings.TrimSpace(c.cfg.Provider)) == "openai" {
		raw, err := c.callOpenAICompat(ctx, "", systemPrompt, userPrompt, nil, temperature)
		return raw, c.cfg.OpenAIModel, "openai", err
	}
	raw, err := c.callOllama(ctx, "", systemPrompt, userPrompt, nil, temperature, keepAliveOverride)
	return raw, c.cfg.VisionModel, "ollama", err
}

func (c *Client) callOllama(ctx context.Context, b64, systemPrompt, userPrompt string, schema map[string]any, temperature float64, keepAliveOverride string) (string, error) {
	ka := strings.TrimSpace(keepAliveOverride)
	if ka == "" {
		ka = c.cfg.KeepAlive
	}
	userMsg := map[string]any{"role": "user", "content": userPrompt}
	if b64 != "" {
		userMsg["images"] = []string{b64}
	}
	payload := map[string]any{
		"model":      c.cfg.VisionModel,
		"think":      false,
		"stream":     false,
		"keep_alive": ka,
		"options": map[string]any{
			"temperature": temperature,
			"num_ctx":     8192,
		},
		"messages": []map[string]any{
			{"role": "system", "content": systemPrompt},
			userMsg,
		},
	}
	if schema != nil {
		payload["format"] = schema
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.cfg.Endpoint, "/")+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("ollama request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("ollama HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed struct {
		DoneReason string `json:"done_reason"`
		Message    struct {
			Content  string `json:"content"`
			Thinking string `json:"thinking"`
		} `json:"message"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("decode ollama response: %w", err)
	}
	content := strings.TrimSpace(parsed.Message.Content)
	if content == "" && strings.TrimSpace(parsed.Message.Thinking) != "" {
		return "", fmt.Errorf("ollama model %q returned empty content (done_reason=%q) after consuming tokens in thinking; switch to a non-thinking instruct model such as qwen3-vl:8b-instruct", c.cfg.VisionModel, parsed.DoneReason)
	}
	return content, nil
}

func (c *Client) callOpenAICompat(ctx context.Context, b64, systemPrompt, userPrompt string, schema map[string]any, temperature float64) (string, error) {
	if strings.TrimSpace(c.cfg.OpenAIAPIKey) == "" {
		return "", fmt.Errorf("openai_api_key is required for cloud vision fallback")
	}
	userMsg := map[string]any{"role": "user", "content": userPrompt}
	if b64 != "" {
		userMsg = map[string]any{
			"role": "user",
			"content": []map[string]any{
				{"type": "text", "text": userPrompt},
				{"type": "image_url", "image_url": map[string]string{"url": "data:image/png;base64," + b64}},
			},
		}
	}
	payload := map[string]any{
		"model":       c.cfg.OpenAIModel,
		"temperature": temperature,
		"messages": []map[string]any{
			{"role": "system", "content": systemPrompt},
			userMsg,
		},
	}
	if schema != nil {
		payload["response_format"] = map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   "hdv_extraction",
				"strict": true,
				"schema": schema,
			},
		}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.cfg.OpenAIEndpoint, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.cfg.OpenAIAPIKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("openai-compat request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("openai-compat HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("decode openai-compat response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("openai-compat returned 0 choices")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}
