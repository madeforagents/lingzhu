package tool

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	sdraw "image/draw"
	"image/jpeg"
	"os"
	"strings"

	xdraw "golang.org/x/image/draw"

	_ "golang.org/x/image/webp"
	_ "image/gif"
	_ "image/png"
)

const (
	imageMaxDimension = 2000
	imageMaxBytes     = 20 * 1024 * 1024
)

// IsImagePath reports whether a path looks like a still picture the model can be shown.
func IsImagePath(path string) bool {
	lower := strings.ToLower(path)
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif", ".webp"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// EncodeImageFile reads a picture and returns it as a downscaled JPEG data URI.
func EncodeImageFile(path string) (string, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	return EncodeImage(data)
}

// EncodeImage downscales picture bytes to at most imageMaxDimension on a side and returns a JPEG data URI for chat content.
func EncodeImage(data []byte) (string, string, error) {
	if len(data) > imageMaxBytes {
		return "", "", fmt.Errorf("image is too large (over %d bytes)", imageMaxBytes)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", "", fmt.Errorf("unsupported image: %w", err)
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width > imageMaxDimension || height > imageMaxDimension {
		scale := float32(imageMaxDimension) / float32(max(width, height))
		newW := max(1, int(float32(width)*scale))
		newH := max(1, int(float32(height)*scale))
		scaled := image.NewRGBA(image.Rect(0, 0, newW, newH))
		xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), img, bounds, xdraw.Src, nil)
		img = scaled
	}
	flat := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	sdraw.Draw(flat, flat.Bounds(), &image.Uniform{color.White}, image.Point{}, sdraw.Src)
	sdraw.Draw(flat, flat.Bounds(), img, img.Bounds().Min, sdraw.Over)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: 85}); err != nil {
		return "", "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), "image/jpeg", nil
}
