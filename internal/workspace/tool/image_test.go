package tool

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A wide picture comes back as a downscaled JPEG data URI, and the read tool hands it to the model as an image.
func TestEncodeImageDownscales(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3000, 100))
	for x := range 3000 {
		img.Set(x, 50, color.RGBA{255, 0, 0, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	uri, mime, err := EncodeImage(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if mime != "image/jpeg" || !strings.HasPrefix(uri, "data:image/jpeg;base64,") {
		t.Fatalf("uri %q mime %q", uri[:40], mime)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "data:image/jpeg;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != 2000 {
		t.Errorf("scaled width %d", decoded.Bounds().Dx())
	}
	if !IsImagePath("a/photo.JPEG") || IsImagePath("a/doc.pdf") {
		t.Error("image path detection")
	}
	if _, _, err := EncodeImage([]byte("not a picture")); err == nil {
		t.Error("garbage encoded as an image")
	}
}

// The read tool returns a picture as an image result instead of rejecting the binary.
func TestReadImageFile(t *testing.T) {
	env := testEnv(t)
	path := filepath.Join(env.Workspace, "shot.png")
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := (Read{}).Run(context.Background(), []byte(`{"path":"shot.png"}`), env)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(result.Image, "data:image/jpeg;base64,") {
		t.Errorf("image result %q", result.Image[:min(40, len(result.Image))])
	}
	if !strings.Contains(result.Output, "Image shot.png") {
		t.Errorf("output %q", result.Output)
	}
}
