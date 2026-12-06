package vision

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/draw"
	"image/png"

	"dofus-touch-companion/internal/store"
)

// CropPNG crops pngBytes to the configured HDVCropBox.
// If box.Width <= 0 or box.Height <= 0, the original PNG bytes are returned unchanged.
func CropPNG(pngBytes []byte, box store.HDVCropBox) ([]byte, error) {
	if err := ValidateCropBox(box); err != nil {
		return nil, err
	}
	if box.Width <= 0 || box.Height <= 0 {
		return pngBytes, nil
	}
	src, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, fmt.Errorf("decode png for crop: %w", err)
	}
	b := src.Bounds()
	rect := image.Rect(
		b.Min.X+box.X,
		b.Min.Y+box.Y,
		b.Min.X+box.X+box.Width,
		b.Min.Y+box.Y+box.Height,
	).Intersect(b)
	if rect.Empty() {
		return nil, fmt.Errorf("crop box %+v lies outside image bounds %v", box, b)
	}

	dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(dst, dst.Bounds(), src, rect.Min, draw.Src)

	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, fmt.Errorf("encode cropped png: %w", err)
	}
	return out.Bytes(), nil
}

// ThumbnailBase64 returns a PNG data URI scaled down to maxWidth (nearest-neighbor, stdlib-only).
func ThumbnailBase64(pngBytes []byte, maxWidth int) (string, error) {
	if len(pngBytes) == 0 {
		return "", nil
	}
	src, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes), nil
	}
	b := src.Bounds()
	if maxWidth <= 0 || b.Dx() <= maxWidth {
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes), nil
	}
	newW := maxWidth
	newH := max(1, b.Dy()*newW/b.Dx())
	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	for y := 0; y < newH; y++ {
		sy := b.Min.Y + y*b.Dy()/newH
		for x := 0; x < newW; x++ {
			sx := b.Min.X + x*b.Dx()/newW
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(out.Bytes()), nil
}
