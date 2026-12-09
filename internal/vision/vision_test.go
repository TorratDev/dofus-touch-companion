package vision

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dofus-touch-companion/internal/store"
)

func makeTestPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 120, G: 180, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestCropPNG(t *testing.T) {
	raw := makeTestPNG(100, 80)

	// Zero width/height = full screenshot passthrough
	same, err := CropPNG(raw, store.HDVCropBox{})
	if err != nil {
		t.Fatalf("passthrough CropPNG: %v", err)
	}
	if !bytes.Equal(same, raw) {
		t.Fatalf("expected zero crop box to return original bytes")
	}

	// Valid crop box
	cropped, err := CropPNG(raw, store.HDVCropBox{X: 10, Y: 10, Width: 40, Height: 30})
	if err != nil {
		t.Fatalf("CropPNG: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(cropped))
	if err != nil {
		t.Fatalf("decode cropped: %v", err)
	}
	if decoded.Bounds().Dx() != 40 || decoded.Bounds().Dy() != 30 {
		t.Fatalf("expected 40x30 cropped image, got %dx%d", decoded.Bounds().Dx(), decoded.Bounds().Dy())
	}
}

func TestOllamaCheckHealthAndMissingModel(t *testing.T) {
	var models []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"models": models})
	}))
	defer srv.Close()

	// Missing model
	models = []map[string]any{{"name": "qwen2.5:7b"}}
	c := NewClient(store.OllamaConfig{Provider: "ollama", Endpoint: srv.URL, VisionModel: "qwen3-vl:8b"}, nil)
	st := c.CheckHealth(context.Background())
	if st.OK || st.ModelInstalled {
		t.Fatalf("expected missing model health check to fail, got %+v", st)
	}
	if !strings.Contains(st.PullCommand, "ollama pull qwen3-vl:8b") {
		t.Fatalf("expected pull instruction, got %+v", st)
	}

	// Installed model
	models = []map[string]any{{"name": "qwen3-vl:8b"}}
	st = c.CheckHealth(context.Background())
	if !st.OK || !st.ModelInstalled {
		t.Fatalf("expected installed model health check to pass, got %+v", st)
	}
}

func TestOllamaPrewarmAndExtractHDV(t *testing.T) {
	var sawPrewarm bool
	var capturedChat map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		msgs, _ := body["messages"].([]any)
		if len(msgs) == 0 {
			sawPrewarm = true
			_ = json.NewEncoder(w).Encode(map[string]any{"done": true})
			return
		}
		capturedChat = body
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": map[string]any{
				"content": `{"view_type":"lot_detail","items":[{"name":"Gobball Wool","price_1":120,"price_10":1100,"price_100":9500}]}`,
			},
		})
	}))
	defer srv.Close()

	c := NewClient(store.OllamaConfig{
		Provider:    "ollama",
		Endpoint:    srv.URL,
		VisionModel: "qwen3-vl:8b",
		KeepAlive:   "2m",
	}, nil)

	if err := c.Prewarm(context.Background()); err != nil {
		t.Fatalf("Prewarm: %v", err)
	}
	if !sawPrewarm {
		t.Fatalf("expected 0-token prewarm request")
	}

	res, err := c.ExtractHDV(context.Background(), makeTestPNG(64, 64), store.HDVCropBox{})
	if err != nil {
		t.Fatalf("ExtractHDV: %v", err)
	}
	if capturedChat["think"] != false {
		t.Fatalf("expected think: false, got %v", capturedChat["think"])
	}
	if capturedChat["keep_alive"] != "2m" {
		t.Fatalf("expected keep_alive: 2m, got %v", capturedChat["keep_alive"])
	}
	opts, _ := capturedChat["options"].(map[string]any)
	if opts["temperature"] != float64(0) {
		t.Fatalf("expected temperature: 0, got %v", opts["temperature"])
	}
	if capturedChat["format"] == nil {
		t.Fatalf("expected strict JSON schema in format")
	}
	if res.ViewType != ViewLotDetail || len(res.Items) != 1 || res.Items[0].Price100 != 9500 {
		t.Fatalf("unexpected extraction result: %+v", res)
	}
}

func TestOpenAICompatCloudFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{"view_type":"equipment_listings","items":[{"name":"Gobball Cape","unit_price":18500},{"name":"Gobball Cape","unit_price":21000}]}`,
					},
				},
			},
		})
	}))
	defer srv.Close()

	c := NewClient(store.OllamaConfig{
		Provider:       "openai",
		OpenAIEndpoint: srv.URL,
		OpenAIAPIKey:   "test-key",
		OpenAIModel:    "gpt-4o-mini",
	}, nil)

	st := c.CheckHealth(context.Background())
	if !st.OK || st.Provider != "openai" {
		t.Fatalf("expected openai health ok, got %+v", st)
	}

	res, err := c.ExtractHDV(context.Background(), makeTestPNG(32, 32), store.HDVCropBox{})
	if err != nil {
		t.Fatalf("ExtractHDV openai: %v", err)
	}
	if res.ViewType != ViewEquipmentListings || len(res.Items) != 2 {
		t.Fatalf("unexpected openai extraction: %+v", res)
	}
}

func TestChatTextReusesQwen3VLWithoutImages(t *testing.T) {
	var captured map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&captured)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": map[string]any{"content": "Focus on Cawwot Dofus next."},
		})
	}))
	defer srv.Close()

	c := NewClient(store.OllamaConfig{Endpoint: srv.URL}, nil)
	ans, model, provider, err := c.ChatText(context.Background(), "sys", "what next?", 0.2)
	if err != nil {
		t.Fatalf("ChatText: %v", err)
	}
	if model != "qwen3-vl:8b" || provider != "ollama" {
		t.Fatalf("expected qwen3-vl:8b / ollama, got %s / %s", model, provider)
	}
	if ans != "Focus on Cawwot Dofus next." {
		t.Fatalf("unexpected answer: %q", ans)
	}
	msgs, _ := captured["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(msgs))
	}
	userMsg, _ := msgs[1].(map[string]any)
	if _, hasImages := userMsg["images"]; hasImages {
		t.Fatalf("expected text-only message without images field, got %+v", userMsg)
	}
}

func TestChatTextOpenAICompat(t *testing.T) {
	var captured map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&captured)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": "Do Almanax today."}},
			},
		})
	}))
	defer srv.Close()

	c := NewClient(store.OllamaConfig{
		Provider:       "openai",
		OpenAIEndpoint: srv.URL,
		OpenAIAPIKey:   "key",
		OpenAIModel:    "gpt-4o-mini",
	}, nil)
	ans, model, provider, err := c.ChatText(context.Background(), "sys", "daily?", 0.1)
	if err != nil {
		t.Fatalf("ChatText openai: %v", err)
	}
	if model != "gpt-4o-mini" || provider != "openai" || ans != "Do Almanax today." {
		t.Fatalf("unexpected openai text response: %s / %s / %q", model, provider, ans)
	}
	msgs, _ := captured["messages"].([]any)
	userMsg, _ := msgs[1].(map[string]any)
	if _, ok := userMsg["content"].(string); !ok {
		t.Fatalf("expected string content for text-only openai message, got %T", userMsg["content"])
	}
}

func TestExtractFightDungeonKeepAliveAndThinkFalse(t *testing.T) {
	var captured map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&captured)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": map[string]any{
				"content": `{"view_type":"mob_tooltip","monsters":[{"name":"Ancestral Treechnid","level":110,"count":1,"confidence":0.95}]}`,
			},
		})
	}))
	defer srv.Close()

	c := NewClient(store.OllamaConfig{Endpoint: srv.URL, VisionModel: "qwen3-vl:8b", KeepAlive: "2m"}, nil)
	res, err := c.ExtractFight(context.Background(), []byte("\x89PNG\r\n\x1a\nfake"), "10m")
	if err != nil {
		t.Fatalf("ExtractFight: %v", err)
	}
	if captured["think"] != false {
		t.Fatalf("expected think=false, got %v", captured["think"])
	}
	if captured["keep_alive"] != "10m" {
		t.Fatalf("expected keep_alive=10m, got %v", captured["keep_alive"])
	}
	if captured["format"] == nil {
		t.Fatalf("expected FightJSONSchema format in Ollama request")
	}
	if res.ViewType != FightViewMobTooltip || len(res.Monsters) != 1 || res.Monsters[0].Name != "Ancestral Treechnid" || res.KeepAlive != "10m" {
		t.Fatalf("unexpected ExtractFight result: %+v", res)
	}
}

func TestExtractEquipmentOllamaAndOpenAI(t *testing.T) {
	ollamaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": map[string]any{
				"content": `{"slots":[{"slot":"hat","name":"Royal Gobball Headgear","confidence":0.95},{"slot":"cape","name":"Gobball Cape","confidence":0.91}]}`,
			},
		})
	}))
	defer ollamaSrv.Close()

	c := NewClient(store.OllamaConfig{Endpoint: ollamaSrv.URL}, nil)
	res, err := c.ExtractEquipment(context.Background(), makeTestPNG(32, 32))
	if err != nil {
		t.Fatalf("ExtractEquipment ollama: %v", err)
	}
	if res.Provider != "ollama" || len(res.Slots) != 2 || res.Slots[0].Name != "Royal Gobball Headgear" {
		t.Fatalf("unexpected ollama equipment extraction: %+v", res)
	}

	openaiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": `{"slots":[{"slot":"amulet","name":"Coco Blop Amulet"}]}`}},
			},
		})
	}))
	defer openaiSrv.Close()

	c2 := NewClient(store.OllamaConfig{
		Provider:       "openai",
		OpenAIEndpoint: openaiSrv.URL,
		OpenAIAPIKey:   "key",
		OpenAIModel:    "gpt-4o-mini",
	}, nil)
	res2, err := c2.ExtractEquipment(context.Background(), makeTestPNG(32, 32))
	if err != nil {
		t.Fatalf("ExtractEquipment openai: %v", err)
	}
	if res2.Provider != "openai" || len(res2.Slots) != 1 || res2.Slots[0].Slot != "amulet" {
		t.Fatalf("unexpected openai equipment extraction: %+v", res2)
	}
}

func TestNewClientDefaultTimeoutAndNumCtx(t *testing.T) {
	var captured map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&captured)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": map[string]any{
				"content": `{"view_type":"list","items":[]}`,
			},
		})
	}))
	defer srv.Close()

	c := NewClient(store.OllamaConfig{Endpoint: srv.URL, VisionModel: "qwen3-vl:8b"}, nil)
	if c.http.Timeout != 0 {
		t.Fatalf("expected default http.Client.Timeout == 0 so caller ctx controls timeout, got %v", c.http.Timeout)
	}

	if _, err := c.ExtractHDV(context.Background(), makeTestPNG(32, 32), store.HDVCropBox{}); err != nil {
		t.Fatalf("ExtractHDV: %v", err)
	}
	opts, _ := captured["options"].(map[string]any)
	if opts == nil || opts["num_ctx"] != float64(8192) {
		t.Fatalf("expected options.num_ctx=8192, got %#v", opts)
	}
}

func TestOllamaEmptyContentWithThinkingReturnsClearError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"done_reason": "length",
			"message": map[string]any{
				"content":  "",
				"thinking": "<think>\nAnalyzing screenshot...",
			},
		})
	}))
	defer srv.Close()

	c := NewClient(store.OllamaConfig{Endpoint: srv.URL, VisionModel: "qwen3-vl:8b"}, nil)
	_, err := c.ExtractHDV(context.Background(), makeTestPNG(32, 32), store.HDVCropBox{})
	if err == nil {
		t.Fatal("expected error when content is empty after thinking")
	}
	msg := err.Error()
	if !strings.Contains(msg, "thinking") || !strings.Contains(msg, "qwen3-vl:8b-instruct") {
		t.Fatalf("expected error mentioning thinking and qwen3-vl:8b-instruct, got: %s", msg)
	}
}
