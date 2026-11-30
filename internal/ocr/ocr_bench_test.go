package ocr

import (
	"image"
	"image/color"
	"testing"
)

func makeBenchImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(24 + (x+y)%16)
			if y%32 >= 10 && y%32 < 20 && x%12 < 8 {
				v = 225
			}
			img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func BenchmarkDetDecode(b *testing.B) {
	const h, w = 256, 512
	out := make([]float32, 3*h*w)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			if y%24 >= 8 && y%24 < 12 && x >= 20 && x < 480 {
				out[idx] = 2.0
			} else {
				out[idx] = -2.0
			}
			out[h*w+idx] = 6.0
			out[2*h*w+idx] = 6.0
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = DetDecode(out, h, w, 1.0)
	}
}

func BenchmarkColorDistance(b *testing.B) {
	img := makeBenchImage(1280, 720)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ColorDistance(img)
	}
}

func BenchmarkBackgroundSubtract(b *testing.B) {
	img := makeBenchImage(1280, 720)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = BackgroundSubtract(img)
	}
}
