package service

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestFitThumbnailSizePreservesAspectRatio(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                  string
		width, height         int
		maxWidth, maxHeight   int
		wantWidth, wantHeight int
	}{
		{name: "box", width: 200, height: 100, maxWidth: 100, maxHeight: 100, wantWidth: 100, wantHeight: 50},
		{name: "width only", width: 200, height: 100, maxWidth: 50, maxHeight: 0, wantWidth: 50, wantHeight: 25},
		{name: "height only", width: 200, height: 100, maxWidth: 0, maxHeight: 25, wantWidth: 50, wantHeight: 25},
		{name: "no upscale", width: 100, height: 50, maxWidth: 500, maxHeight: 500, wantWidth: 100, wantHeight: 50},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gotWidth, gotHeight := fitThumbnailSize(tc.width, tc.height, tc.maxWidth, tc.maxHeight)
			if gotWidth != tc.wantWidth || gotHeight != tc.wantHeight {
				t.Fatalf("fitThumbnailSize() = (%d, %d), want (%d, %d)", gotWidth, gotHeight, tc.wantWidth, tc.wantHeight)
			}
		})
	}
}

func TestResizeThumbnailPNG(t *testing.T) {
	t.Parallel()

	input := solidPNG(t, 200, 100)
	resized, err := resizeThumbnail(input, "png", 100, 100)
	if err != nil {
		t.Fatalf("resizeThumbnail: %v", err)
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(resized))
	if err != nil {
		t.Fatalf("DecodeConfig: %v", err)
	}
	if cfg.Width != 100 || cfg.Height != 50 {
		t.Fatalf("resized dimensions = %dx%d, want 100x50", cfg.Width, cfg.Height)
	}
}

func TestResizeThumbnailJPEG(t *testing.T) {
	t.Parallel()

	input := solidJPEG(t, 160, 80)
	resized, err := resizeThumbnail(input, "jpg", 40, 0)
	if err != nil {
		t.Fatalf("resizeThumbnail: %v", err)
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(resized))
	if err != nil {
		t.Fatalf("DecodeConfig: %v", err)
	}
	if format != "jpeg" {
		t.Fatalf("format = %q, want jpeg", format)
	}
	if cfg.Width != 40 || cfg.Height != 20 {
		t.Fatalf("resized dimensions = %dx%d, want 40x20", cfg.Width, cfg.Height)
	}
}

func solidPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	fillImage(img)

	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return out.Bytes()
}

func solidJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	fillImage(img)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("jpeg.Encode: %v", err)
	}
	return out.Bytes()
}

func fillImage(img *image.RGBA) {
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			img.Set(x, y, color.RGBA{R: 64, G: 128, B: 192, A: 255})
		}
	}
}
