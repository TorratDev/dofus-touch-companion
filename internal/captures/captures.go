package captures

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	DefaultMaxUnpinned = 30
	ThumbMaxWidth      = 240
	ThumbsSubdir       = ".thumbs"
)

// PinStore persists which capture filenames are pinned against auto-pruning.
type PinStore interface {
	ListPinnedCaptures() ([]string, error)
	SetCapturePinned(filename string, pinned bool) error
}

// CaptureItem describes a single screenshot in ShotsDir with its cached thumbnail.
type CaptureItem struct {
	Filename     string `json:"filename"`
	Tag          string `json:"tag"` // fight | market | general
	Timestamp    string `json:"timestamp"`
	SizeBytes    int64  `json:"size_bytes"`
	Pinned       bool   `json:"pinned"`
	ThumbDataURL string `json:"thumb_data_url"`
}

// Manager handles context-tagged captures, resized thumbnail caching, pinning, and auto-prune.
type Manager struct {
	ShotsDir string
	Pins     PinStore
}

// NewManager creates a Manager for the given screenshots directory and optional PinStore.
func NewManager(shotsDir string, pins PinStore) *Manager {
	return &Manager{
		ShotsDir: shotsDir,
		Pins:     pins,
	}
}

// ParseTag returns the context tag ("fight", "market", or "general") from a capture filename.
func ParseTag(filename string) string {
	lower := strings.ToLower(filepath.Base(filename))
	switch {
	case strings.HasSuffix(lower, "_fight.png"):
		return "fight"
	case strings.HasSuffix(lower, "_market.png"):
		return "market"
	default:
		return "general"
	}
}

func validateFilename(filename string) (string, error) {
	clean := filepath.Base(strings.TrimSpace(filename))
	if clean == "" || clean == "." || clean == ".." || clean != strings.TrimSpace(filename) {
		return "", fmt.Errorf("invalid capture filename %q", filename)
	}
	if !strings.HasSuffix(strings.ToLower(clean), ".png") {
		return "", fmt.Errorf("capture must be a .png file: %q", filename)
	}
	return clean, nil
}

func (m *Manager) pinnedSet() map[string]bool {
	out := map[string]bool{}
	if m.Pins == nil {
		return out
	}
	list, err := m.Pins.ListPinnedCaptures()
	if err != nil {
		return out
	}
	for _, name := range list {
		out[filepath.Base(name)] = true
	}
	return out
}

// List scans ShotsDir for top-level PNGs, sorts newest-first, and attaches cached thumbnails.
func (m *Manager) List() ([]CaptureItem, error) {
	if strings.TrimSpace(m.ShotsDir) == "" {
		return []CaptureItem{}, nil
	}
	entries, err := os.ReadDir(m.ShotsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []CaptureItem{}, nil
		}
		return nil, err
	}

	pinned := m.pinnedSet()
	type fileEntry struct {
		name    string
		modTime time.Time
		size    int64
	}
	var files []fileEntry
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".png") {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		files = append(files, fileEntry{
			name:    name,
			modTime: info.ModTime(),
			size:    info.Size(),
		})
	}

	sort.Slice(files, func(i, j int) bool {
		if files[i].name != files[j].name {
			return files[i].name > files[j].name
		}
		return files[i].modTime.After(files[j].modTime)
	})

	items := make([]CaptureItem, 0, len(files))
	for _, f := range files {
		thumbURL, _ := m.EnsureThumb(f.name)
		items = append(items, CaptureItem{
			Filename:     f.name,
			Tag:          ParseTag(f.name),
			Timestamp:    f.modTime.UTC().Format(time.RFC3339),
			SizeBytes:    f.size,
			Pinned:       pinned[f.name],
			ThumbDataURL: thumbURL,
		})
	}
	return items, nil
}

// EnsureThumb returns a data:image/jpeg;base64,... URL for a resized thumbnail (<= 240px wide),
// generating and caching it under <ShotsDir>/.thumbs/<filename>.jpg when needed.
func (m *Manager) EnsureThumb(filename string) (string, error) {
	clean, err := validateFilename(filename)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(m.ShotsDir) == "" {
		return "", errors.New("screenshots directory is not configured")
	}

	srcPath := filepath.Join(m.ShotsDir, clean)
	srcInfo, err := os.Stat(srcPath)
	if err != nil {
		return "", err
	}

	thumbsDir := filepath.Join(m.ShotsDir, ThumbsSubdir)
	thumbPath := filepath.Join(thumbsDir, clean+".jpg")

	if thumbInfo, err := os.Stat(thumbPath); err == nil && !thumbInfo.ModTime().Before(srcInfo.ModTime()) {
		if b, err := os.ReadFile(thumbPath); err == nil && len(b) > 0 {
			return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b), nil
		}
	}

	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return "", err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("decode png %s: %w", clean, err)
	}

	resized := resizeToMaxWidth(img, ThumbMaxWidth)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, resized, &jpeg.Options{Quality: 78}); err != nil {
		return "", fmt.Errorf("encode thumb %s: %w", clean, err)
	}

	if err := os.MkdirAll(thumbsDir, 0o755); err == nil {
		_ = os.WriteFile(thumbPath, buf.Bytes(), 0o644)
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// Delete removes a capture PNG, its cached thumbnail, and clears any pin state.
func (m *Manager) Delete(filename string) error {
	clean, err := validateFilename(filename)
	if err != nil {
		return err
	}
	if strings.TrimSpace(m.ShotsDir) == "" {
		return errors.New("screenshots directory is not configured")
	}

	srcPath := filepath.Join(m.ShotsDir, clean)
	if err := os.Remove(srcPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	thumbPath := filepath.Join(m.ShotsDir, ThumbsSubdir, clean+".jpg")
	_ = os.Remove(thumbPath)

	if m.Pins != nil {
		_ = m.Pins.SetCapturePinned(clean, false)
	}
	return nil
}

// SetPinned marks a capture as pinned or unpinned.
func (m *Manager) SetPinned(filename string, pinned bool) error {
	clean, err := validateFilename(filename)
	if err != nil {
		return err
	}
	if m.Pins == nil {
		return errors.New("pin store is not configured")
	}
	return m.Pins.SetCapturePinned(clean, pinned)
}

// Prune keeps all pinned captures plus the newest maxUnpinned unpinned captures,
// deleting older unpinned captures and their cached thumbnails.
func (m *Manager) Prune(maxUnpinned int) ([]string, error) {
	if maxUnpinned <= 0 {
		maxUnpinned = DefaultMaxUnpinned
	}
	if strings.TrimSpace(m.ShotsDir) == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(m.ShotsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	pinned := m.pinnedSet()
	type fileEntry struct {
		name    string
		modTime time.Time
	}
	var files []fileEntry
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".png") {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		files = append(files, fileEntry{name: name, modTime: info.ModTime()})
	}

	sort.Slice(files, func(i, j int) bool {
		if files[i].name != files[j].name {
			return files[i].name > files[j].name
		}
		return files[i].modTime.After(files[j].modTime)
	})

	unpinnedSeen := 0
	var pruned []string
	for _, f := range files {
		if pinned[f.name] {
			continue
		}
		unpinnedSeen++
		if unpinnedSeen <= maxUnpinned {
			continue
		}
		if err := os.Remove(filepath.Join(m.ShotsDir, f.name)); err == nil || errors.Is(err, os.ErrNotExist) {
			_ = os.Remove(filepath.Join(m.ShotsDir, ThumbsSubdir, f.name+".jpg"))
			pruned = append(pruned, f.name)
		}
	}
	return pruned, nil
}

// resizeToMaxWidth downscales img using bilinear interpolation if width > maxW.
func resizeToMaxWidth(img image.Image, maxW int) image.Image {
	b := img.Bounds()
	srcW := b.Dx()
	srcH := b.Dy()
	if srcW <= 0 || srcH <= 0 || srcW <= maxW {
		return img
	}
	dstW := maxW
	dstH := max(1, (srcH*dstW)/srcW)
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))

	xScale := float64(srcW) / float64(dstW)
	yScale := float64(srcH) / float64(dstH)

	for y := 0; y < dstH; y++ {
		sy := (float64(y)+0.5)*yScale - 0.5
		y0 := clampInt(int(sy), 0, srcH-1)
		y1 := clampInt(y0+1, 0, srcH-1)
		wy := sy - float64(y0)
		if wy < 0 {
			wy = 0
		}
		for x := 0; x < dstW; x++ {
			sx := (float64(x)+0.5)*xScale - 0.5
			x0 := clampInt(int(sx), 0, srcW-1)
			x1 := clampInt(x0+1, 0, srcW-1)
			wx := sx - float64(x0)
			if wx < 0 {
				wx = 0
			}

			c00 := color.RGBAModel.Convert(img.At(b.Min.X+x0, b.Min.Y+y0)).(color.RGBA)
			c10 := color.RGBAModel.Convert(img.At(b.Min.X+x1, b.Min.Y+y0)).(color.RGBA)
			c01 := color.RGBAModel.Convert(img.At(b.Min.X+x0, b.Min.Y+y1)).(color.RGBA)
			c11 := color.RGBAModel.Convert(img.At(b.Min.X+x1, b.Min.Y+y1)).(color.RGBA)

			r := bilerp(c00.R, c10.R, c01.R, c11.R, wx, wy)
			g := bilerp(c00.G, c10.G, c01.G, c11.G, wx, wy)
			bl := bilerp(c00.B, c10.B, c01.B, c11.B, wx, wy)
			dst.SetRGBA(x, y, color.RGBA{R: r, G: g, B: bl, A: 255})
		}
	}
	return dst
}

func bilerp(c00, c10, c01, c11 uint8, wx, wy float64) uint8 {
	top := float64(c00)*(1-wx) + float64(c10)*wx
	bot := float64(c01)*(1-wx) + float64(c11)*wx
	val := top*(1-wy) + bot*wy
	if val < 0 {
		return 0
	}
	if val > 255 {
		return 255
	}
	return uint8(val + 0.5)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
