package vision

import (
	"errors"
	"path/filepath"
	"sort"

	"dofus-touch-companion/internal/store"
)

// ValidateCropBox checks that an HDV crop box has non-negative coordinates and positive size when enabled.
func ValidateCropBox(box store.HDVCropBox) error {
	if box.X < 0 || box.Y < 0 || box.Width < 0 || box.Height < 0 {
		return errors.New("crop box dimensions must be non-negative")
	}
	return nil
}

// ListScreenshots returns screenshot filenames sorted newest-first.
func ListScreenshots(shotsDir string) ([]string, error) {
	if shotsDir == "" {
		return []string{}, nil
	}
	matches, err := filepath.Glob(filepath.Join(shotsDir, "*.png"))
	if err != nil {
		return nil, err
	}
	sort.Sort(sort.Reverse(sort.StringSlice(matches)))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, filepath.Base(m))
	}
	return out, nil
}
