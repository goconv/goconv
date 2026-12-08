package service

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"strings"

	v1 "github.com/goconv/goconv/api/v1"
)

// resizeAndPromote decodes the rendered image, optionally resizes it to fit the
// thumbnail constraints, and writes the final bytes into outDir as dstName.
func resizeAndPromote(srcPath, outDir, dstName, format string, req *v1.ThumbnailRequest) (string, error) {
	if req == nil {
		return promoteFile(srcPath, outDir, dstName)
	}
	return resizeAndPromoteImage(srcPath, outDir, dstName, format, req.Width, req.Height)
}

func resizeAndPromoteImage(srcPath, outDir, dstName, format string, maxWidth, maxHeight int) (string, error) {
	if maxWidth <= 0 && maxHeight <= 0 {
		return promoteFile(srcPath, outDir, dstName)
	}

	data, err := os.ReadFile(srcPath)
	if err != nil {
		return "", &ConvertError{Code: v1.ErrInternal, Msg: fmt.Sprintf("read rendered image: %v", err)}
	}

	resized, err := resizeThumbnail(data, format, maxWidth, maxHeight)
	if err != nil {
		return "", &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("resize thumbnail: %v", err)}
	}
	if bytes.Equal(resized, data) {
		return promoteFile(srcPath, outDir, dstName)
	}
	return writeBytes(outDir, dstName, resized)
}

func resizeImageFile(path, format string, maxWidth, maxHeight int) error {
	if maxWidth <= 0 && maxHeight <= 0 {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	resized, err := resizeThumbnail(data, format, maxWidth, maxHeight)
	if err != nil {
		return err
	}
	if bytes.Equal(resized, data) {
		return nil
	}
	return os.WriteFile(path, resized, 0o600)
}

func resizeThumbnail(data []byte, format string, maxWidth, maxHeight int) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	targetWidth, targetHeight := fitThumbnailSize(src.Bounds().Dx(), src.Bounds().Dy(), maxWidth, maxHeight)
	if targetWidth == src.Bounds().Dx() && targetHeight == src.Bounds().Dy() {
		return data, nil
	}

	resized := scaleImageNearest(src, targetWidth, targetHeight)

	var out bytes.Buffer
	switch strings.ToLower(format) {
	case "jpg", "jpeg":
		if err := jpeg.Encode(&out, resized, &jpeg.Options{Quality: 85}); err != nil {
			return nil, err
		}
	case "", "png":
		if err := png.Encode(&out, resized); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported thumbnail format: %s", format)
	}
	return out.Bytes(), nil
}

func fitThumbnailSize(width, height, maxWidth, maxHeight int) (int, int) {
	if width <= 0 || height <= 0 {
		return width, height
	}
	if maxWidth <= 0 && maxHeight <= 0 {
		return width, height
	}

	scale := 1.0
	switch {
	case maxWidth > 0 && maxHeight > 0:
		scale = math.Min(float64(maxWidth)/float64(width), float64(maxHeight)/float64(height))
	case maxWidth > 0:
		scale = float64(maxWidth) / float64(width)
	case maxHeight > 0:
		scale = float64(maxHeight) / float64(height)
	}

	if scale >= 1 {
		return width, height
	}

	targetWidth := int(math.Round(float64(width) * scale))
	targetHeight := int(math.Round(float64(height) * scale))
	if targetWidth < 1 {
		targetWidth = 1
	}
	if targetHeight < 1 {
		targetHeight = 1
	}
	return targetWidth, targetHeight
}

func scaleImageNearest(src image.Image, width, height int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	bounds := src.Bounds()
	srcWidth := bounds.Dx()
	srcHeight := bounds.Dy()

	for y := 0; y < height; y++ {
		srcY := bounds.Min.Y + y*srcHeight/height
		for x := 0; x < width; x++ {
			srcX := bounds.Min.X + x*srcWidth/width
			dst.Set(x, y, src.At(srcX, srcY))
		}
	}

	return dst
}

func contentTypeForThumbnailFormat(format string) string {
	switch strings.ToLower(format) {
	case "jpg", "jpeg":
		return "image/jpeg"
	default:
		return "image/png"
	}
}
