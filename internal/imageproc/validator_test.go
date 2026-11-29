package imageproc

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func makePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 100, G: 150, B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func makeJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func TestValidator_Process(t *testing.T) {
	v := Validator{
		MaxBytes:     10 * 1024 * 1024,
		MinDimension: 10,
		MaxPixels:    40_000_000,
	}

	t.Run("exact minimum 10x10 PNG passes", func(t *testing.T) {
		res, err := v.Process(makePNG(t, 10, 10))
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if res.Width != 10 || res.Height != 10 || res.Ext != "png" || res.MimeType != "image/png" {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("9x10 PNG rejected", func(t *testing.T) {
		_, err := v.Process(makePNG(t, 9, 10))
		if !errors.Is(err, ErrDimensionsTooSmall) {
			t.Fatalf("expected ErrDimensionsTooSmall, got %v", err)
		}
	})

	t.Run("10x9 PNG rejected", func(t *testing.T) {
		_, err := v.Process(makePNG(t, 10, 9))
		if !errors.Is(err, ErrDimensionsTooSmall) {
			t.Fatalf("expected ErrDimensionsTooSmall, got %v", err)
		}
	})

	t.Run("oversized payload rejected", func(t *testing.T) {
		big := make([]byte, 10*1024*1024+1)
		_, err := v.Process(big)
		if !errors.Is(err, ErrTooLarge) {
			t.Fatalf("expected ErrTooLarge, got %v", err)
		}
	})

	t.Run("empty payload rejected", func(t *testing.T) {
		_, err := v.Process(nil)
		if !errors.Is(err, ErrEmptyFile) {
			t.Fatalf("expected ErrEmptyFile, got %v", err)
		}
	})

	t.Run("SVG rejected as unsupported", func(t *testing.T) {
		svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><script>alert(1)</script></svg>`)
		_, err := v.Process(svg)
		if !errors.Is(err, ErrUnsupportedFormat) {
			t.Fatalf("expected ErrUnsupportedFormat, got %v", err)
		}
	})

	t.Run("JPEG passes", func(t *testing.T) {
		res, err := v.Process(makeJPEG(t, 32, 24))
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if res.Width != 32 || res.Height != 24 || res.Ext != "jpg" || res.MimeType != "image/jpeg" {
			t.Fatalf("unexpected result: %+v", res)
		}
	})
}
