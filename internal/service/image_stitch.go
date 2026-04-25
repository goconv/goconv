package service

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/jpeg" // register decoder
	"image/png"
	_ "image/png" // register decoder
	"os"
	"strings"
)

// stitchVerticalParams controls the encoder used by stitchVertical.
type stitchVerticalParams struct {
	JPEGQuality int // 1..100; applied only when format is jpg/jpeg
}

// stitchVertical decodes the images at srcPaths and writes a single image with
// them stacked top-to-bottom into dstPath. Pages narrower than the widest page
// are horizontally centred on a white background so shapes remain aligned.
func stitchVertical(srcPaths []string, dstPath, format string, params stitchVerticalParams) error {
	if len(srcPaths) == 0 {
		return fmt.Errorf("stitchVertical: no source images")
	}

	images := make([]image.Image, 0, len(srcPaths))
	maxWidth := 0
	totalHeight := 0
	for _, p := range srcPaths {
		img, err := decodeImageFile(p)
		if err != nil {
			return fmt.Errorf("decode %s: %w", p, err)
		}
		b := img.Bounds()
		if b.Dx() > maxWidth {
			maxWidth = b.Dx()
		}
		totalHeight += b.Dy()
		images = append(images, img)
	}

	if maxWidth <= 0 || totalHeight <= 0 {
		return fmt.Errorf("stitchVertical: invalid canvas %dx%d", maxWidth, totalHeight)
	}

	canvas := image.NewRGBA(image.Rect(0, 0, maxWidth, totalHeight))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)

	y := 0
	for _, img := range images {
		b := img.Bounds()
		offsetX := (maxWidth - b.Dx()) / 2
		dstRect := image.Rect(offsetX, y, offsetX+b.Dx(), y+b.Dy())
		draw.Draw(canvas, dstRect, img, b.Min, draw.Src)
		y += b.Dy()
	}

	dst, err := os.Create(dstPath)
	if err != nil {
		return fmt.Errorf("create stitched image: %w", err)
	}
	defer dst.Close()

	switch strings.ToLower(format) {
	case "jpg", "jpeg":
		quality := params.JPEGQuality
		if quality <= 0 || quality > 100 {
			quality = 85
		}
		if err := jpeg.Encode(dst, canvas, &jpeg.Options{Quality: quality}); err != nil {
			return fmt.Errorf("encode jpeg: %w", err)
		}
	default:
		if err := png.Encode(dst, canvas); err != nil {
			return fmt.Errorf("encode png: %w", err)
		}
	}

	return nil
}

func decodeImageFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}
