package main

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

func TestColorDistancePreservesAntialiasedGradientWithoutHardSaturation(t *testing.T) {
	// Dark IDE background (30,30,30) with bright white stroke (230,230,230)
	// and a soft anti-aliased edge pixel (90,90,90, dist=60).
	// Old `(dist-4)*5` saturated dist=60 straight to pure black (0), bloating thin strokes.
	bg := color.RGBA{R: 30, G: 30, B: 30, A: 255}
	fg := color.RGBA{R: 230, G: 230, B: 230, A: 255}
	aa := color.RGBA{R: 90, G: 90, B: 90, A: 255}

	src := fillRGBA(160, 60, bg)
	for y := 22; y < 38; y++ {
		for x := 30; x < 130; x++ {
			src.SetRGBA(x, y, fg)
		}
	}
	// Anti-aliased halo row above the stroke.
	for x := 30; x < 130; x++ {
		src.SetRGBA(x, 21, aa)
	}

	out := colorDistanceForOCR(src)
	bgOut := color.RGBAModel.Convert(out.At(5, 5)).(color.RGBA).R
	fgOut := color.RGBAModel.Convert(out.At(80, 30)).(color.RGBA).R
	aaOut := color.RGBAModel.Convert(out.At(80, 21)).(color.RGBA).R

	if bgOut < 250 {
		t.Fatalf("background = %d, want white paper >= 250", bgOut)
	}
	if fgOut > 10 {
		t.Fatalf("foreground stroke = %d, want crisp dark ink <= 10", fgOut)
	}
	if aaOut <= 120 || aaOut >= 230 {
		t.Fatalf("anti-aliased edge = %d, want soft mid-gray (120..230), not hard-saturated black", aaOut)
	}
}

func TestColorDistanceRespectsMinimumAdaptiveFloorOnBlankImage(t *testing.T) {
	// Subtle 4-level noise on flat gray should stay clean white paper.
	src := fillRGBA(80, 40, color.RGBA{R: 40, G: 40, B: 40, A: 255})
	src.SetRGBA(40, 20, color.RGBA{R: 44, G: 44, B: 44, A: 255})
	out := colorDistanceForOCR(src)
	v := color.RGBAModel.Convert(out.At(40, 20)).(color.RGBA).R
	if v < 250 {
		t.Fatalf("tiny noise mapped to %d, want clean white paper >= 250", v)
	}
}

func TestIsSuspiciousOCRTextCatchesMidSentenceTyposWithoutFlaggingProperNouns(t *testing.T) {
	cases := map[string]bool{
		// Short sentence (<=4 lowercase words): 1 unknown lowercase word triggers retry.
		"The qick brown fox":                     true,
		"In the middl":                           true,
		"The quik brwn fox jumps over lazy dogs": true, // 2/7 >= 25%
		// Long technical sentence with 1 rare lowercase term (1/6 < 25%) stays quiet.
		"The nginx service runs very fast today": false,
		// Proper nouns / CamelCase identifiers stay quiet.
		"GitHub provides code hosting":        false,
		"OpenAI released a new model":         false,
		"fastDictionary supports local OCR":   false,
		"The quick brown fox jumps over dogs": false,
	}
	for text, want := range cases {
		if got := isSuspiciousOCRText(text); got != want {
			t.Errorf("isSuspiciousOCRText(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestCropLineDarkLineRemovesGrayFloorAndEdgeSeam(t *testing.T) {
	// Dark gray IDE background (36) with bright text strokes (220, ~25% coverage)
	// starting near the left edge of the page.
	page := grayImage{W: 160, H: 60, Pix: make([]uint8, 160*60)}
	for i := range page.Pix {
		page.Pix[i] = 36
	}
	for y := 24; y < 36; y++ {
		for x := 4; x < 118; x++ {
			if (x/3)%3 == 0 {
				page.Pix[y*160+x] = 220
			}
		}
	}
	// Box starts at X0=2 so padX extends outside left page boundary (sx < 0).
	box := lineBox{X0: 2, Y0: 22, X1: 120, Y1: 38, Score: 1}
	ink, w, h := cropLine(page, box, indraLineHeight, 1)
	if w <= 0 || h != indraLineHeight {
		t.Fatalf("unexpected cropLine shape %dx%d", w, h)
	}
	// Out-of-bounds padded left column and dark-gray background corners should both map cleanly to ~0.0.
	leftPad := ink[0]
	bgCorner := ink[(h-1)*w+w-1]
	maxInk := float32(0)
	for _, v := range ink {
		if v > maxInk {
			maxInk = v
		}
	}
	if leftPad > 0.05 {
		t.Fatalf("dark-line padded border = %.3f, want ~0.00 (no seam)", leftPad)
	}
	if bgCorner > 0.05 {
		t.Fatalf("dark-gray background = %.3f, want ~0.00 (baseline subtracted)", bgCorner)
	}
	if maxInk < 0.75 {
		t.Fatalf("bright text peak = %.3f, want >= 0.75", maxInk)
	}
}

func TestDetPageToInputZeroesDarkGrayBaseline(t *testing.T) {
	page := grayImage{W: 200, H: 80, Pix: make([]uint8, 200*80)}
	for i := range page.Pix {
		page.Pix[i] = 38
	}
	for y := 30; y < 50; y++ {
		for x := 40; x < 160; x++ {
			page.Pix[y*200+x] = 225
		}
	}
	ink, ph, pw, _ := detPageToInput(page)
	if ink[0] > 0.02 {
		t.Fatalf("dark-gray background in detPageToInput = %.3f, want ~0.00 to match zero padding", ink[0])
	}
	if fg := ink[(ph/2)*pw+(pw/2)]; fg < 0.80 {
		t.Fatalf("bright text in detPageToInput = %.3f, want >= 0.80", fg)
	}
}

func TestPrepareOCRImageDetailedInvertsDarkBackgroundForWindowsOCR(t *testing.T) {
	dir := t.TempDir()
	bg := color.RGBA{R: 28, G: 30, B: 34, A: 255}
	fg := color.RGBA{R: 235, G: 235, B: 235, A: 255}
	src := fillRGBA(120, 40, bg)
	for y := 12; y < 28; y++ {
		for x := 20; x < 100; x++ {
			src.SetRGBA(x, y, fg)
		}
	}
	inPath := filepath.Join(dir, "dark_snip.png")
	writeTestPNG(t, inPath, src)

	res, err := prepareOCRImageDetailed(inPath)
	if err != nil {
		t.Fatalf("prepareOCRImageDetailed: %v", err)
	}
	defer res.Cleanup()
	if res.Degraded || res.Path == inPath {
		t.Fatalf("expected scaled+inverted temp image, got degraded=%v path=%s", res.Degraded, res.Path)
	}

	f, err := os.Open(res.Path)
	if err != nil {
		t.Fatalf("open prepared png: %v", err)
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode prepared png: %v", err)
	}
	paper := color.RGBAModel.Convert(decoded.At(4, 4)).(color.RGBA).R
	ink := color.RGBAModel.Convert(decoded.At(120, 40)).(color.RGBA).R
	if paper < 230 {
		t.Fatalf("prepared dark screenshot border = %d, want light paper >= 230 for Windows OCR", paper)
	}
	if ink > 40 {
		t.Fatalf("prepared dark screenshot text = %d, want dark ink <= 40 for Windows OCR", ink)
	}
}
