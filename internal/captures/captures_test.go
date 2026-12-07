package captures

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type memPins struct {
	pins map[string]bool
}

func newMemPins() *memPins {
	return &memPins{pins: map[string]bool{}}
}

func (m *memPins) ListPinnedCaptures() ([]string, error) {
	out := make([]string, 0, len(m.pins))
	for k, v := range m.pins {
		if v {
			out = append(out, k)
		}
	}
	return out, nil
}

func (m *memPins) SetCapturePinned(filename string, pinned bool) error {
	if pinned {
		m.pins[filename] = true
	} else {
		delete(m.pins, filename)
	}
	return nil
}

func makeSyntheticPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y += 16 {
		for x := 0; x < w; x += 16 {
			img.SetRGBA(x, y, color.RGBA{R: 80, G: 160, B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
}

func TestParseTag(t *testing.T) {
	cases := map[string]string{
		"2026-12-07_08-00-00.123_fight.png":  "fight",
		"2026-12-07_08-00-00.123_market.png": "market",
		"2026-12-07_08-00-00.123.png":        "general",
	}
	for name, want := range cases {
		if got := ParseTag(name); got != want {
			t.Errorf("ParseTag(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestEnsureThumbResizesAndCaches(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir, newMemPins())
	name := "2026-12-07_08-10-00.000_fight.png"
	makeSyntheticPNG(t, filepath.Join(dir, name), 1920, 1080)

	dataURL, err := mgr.EnsureThumb(name)
	if err != nil {
		t.Fatalf("EnsureThumb: %v", err)
	}
	const prefix = "data:image/jpeg;base64,"
	if !strings.HasPrefix(dataURL, prefix) {
		t.Fatalf("expected jpeg data URL, got %q", dataURL[:min(30, len(dataURL))])
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, prefix))
	if err != nil {
		t.Fatalf("DecodeString: %v", err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("jpeg.DecodeConfig: %v", err)
	}
	if cfg.Width != ThumbMaxWidth || cfg.Height != 135 {
		t.Fatalf("expected resized 240x135, got %dx%d", cfg.Width, cfg.Height)
	}

	thumbPath := filepath.Join(dir, ThumbsSubdir, name+".jpg")
	info1, err := os.Stat(thumbPath)
	if err != nil {
		t.Fatalf("expected cached thumb on disk: %v", err)
	}

	time.Sleep(20 * time.Millisecond)
	dataURL2, err := mgr.EnsureThumb(name)
	if err != nil || dataURL2 != dataURL {
		t.Fatalf("expected cached EnsureThumb hit, err=%v", err)
	}
	info2, _ := os.Stat(thumbPath)
	if !info2.ModTime().Equal(info1.ModTime()) {
		t.Fatalf("expected cached thumb not to be rewritten")
	}
}

func TestPruneRespectsPinnedAndCap(t *testing.T) {
	dir := t.TempDir()
	pins := newMemPins()
	mgr := NewManager(dir, pins)

	// Create 35 captures: 01..35; pin 01 and 02 (oldest).
	for i := 1; i <= 35; i++ {
		name := fmt.Sprintf("2026-12-07_08-00-%02d.000_fight.png", i)
		makeSyntheticPNG(t, filepath.Join(dir, name), 320, 180)
		_, _ = mgr.EnsureThumb(name)
	}
	_ = mgr.SetPinned("2026-12-07_08-00-01.000_fight.png", true)
	_ = mgr.SetPinned("2026-12-07_08-00-02.000_fight.png", true)

	pruned, err := mgr.Prune(DefaultMaxUnpinned)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if len(pruned) != 3 {
		t.Fatalf("expected 3 pruned files (03, 04, 05), got %d: %v", len(pruned), pruned)
	}

	items, err := mgr.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 32 {
		t.Fatalf("expected 32 remaining items (2 pinned + 30 unpinned), got %d", len(items))
	}

	// Verify Delete removes file, thumb, and pin.
	if err := mgr.Delete("2026-12-07_08-00-01.000_fight.png"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "2026-12-07_08-00-01.000_fight.png")); !os.IsNotExist(err) {
		t.Fatalf("expected deleted PNG to be removed")
	}
	if _, err := os.Stat(filepath.Join(dir, ThumbsSubdir, "2026-12-07_08-00-01.000_fight.png.jpg")); !os.IsNotExist(err) {
		t.Fatalf("expected deleted thumb to be removed")
	}
	pinnedList, _ := pins.ListPinnedCaptures()
	if len(pinnedList) != 1 || pinnedList[0] != "2026-12-07_08-00-02.000_fight.png" {
		t.Fatalf("expected deleted capture to be unpinned, got %v", pinnedList)
	}
}
