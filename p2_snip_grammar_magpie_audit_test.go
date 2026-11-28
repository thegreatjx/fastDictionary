package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSnipPointClampingAndRectNormalization(t *testing.T) {
	x, y := clampSnipPoint(-25, 2000, 1920, 1080)
	if x != 0 || y != 1080 {
		t.Fatalf("clampSnipPoint = (%d,%d), want (0,1080)", x, y)
	}
	rect, ok := normalizeSnipRect(-1920, 0, 3840, 1080, -50, -20, 100, 200)
	if !ok {
		t.Fatal("expected valid normalized rect")
	}
	if rect.Left != -1920 || rect.Top != 0 || rect.Right != -1820 || rect.Bottom != 200 {
		t.Fatalf("rect = %+v, want {-1920 0 -1820 200}", rect)
	}
	if _, ok := normalizeSnipRect(0, 0, 1920, 1080, 10, 10, 15, 15); ok {
		t.Fatal("expected tiny 5x5 selection to be rejected")
	}
}

func TestWriteSnipPNGAtomicallyAndCaptureScreenAreaRejectsEmptySize(t *testing.T) {
	if _, err := captureScreenArea(0, 0, 0, 10); err == nil {
		t.Fatal("expected captureScreenArea to reject zero width")
	}
	if _, err := captureScreenArea(0, 0, 10, -5); err == nil {
		t.Fatal("expected captureScreenArea to reject negative height")
	}

	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 12, 8))
	img.Set(0, 0, color.RGBA{R: 12, G: 34, B: 56, A: 255})
	outPath, err := writeSnipPNGAtomically(dir, img)
	if err != nil {
		t.Fatalf("writeSnipPNGAtomically: %v", err)
	}
	if filepath.Base(outPath) != "snip.png" {
		t.Fatalf("outPath = %q, want snip.png", outPath)
	}
	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open snip.png: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode snip.png: %v", err)
	}
	if decoded.Bounds().Dx() != 12 || decoded.Bounds().Dy() != 8 {
		t.Fatalf("decoded bounds = %v, want 12x8", decoded.Bounds())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("leftover temp file %q", e.Name())
		}
	}
}

func TestSnipSourceFillsDarkMaskAndHandlesCaptureChanged(t *testing.T) {
	src := readSourceFile(t, "snip.go")
	if !strings.Contains(src, "procFillRect.Call(hdcDark") {
		t.Fatal("snip.go must initialize 1x1 hdcDark bitmap with black brush")
	}
	if !strings.Contains(src, "case 0x0215:") {
		t.Fatal("snipWndProc must handle WM_CAPTURECHANGED (0x0215)")
	}
	if !strings.Contains(src, "if s.hdcDark == 0 || w <= 0 || h <= 0") {
		t.Fatal("blendDim must guard against zero hdcDark")
	}
}

func TestLowestReasoningLevelNormalizesModelPrefixAndWhitespace(t *testing.T) {
	modelEfforts.Lock()
	old := modelEfforts.m
	modelEfforts.m = map[string][]string{
		"o3-mini": {"high", "low", "medium"},
	}
	modelEfforts.Unlock()
	t.Cleanup(func() {
		modelEfforts.Lock()
		modelEfforts.m = old
		modelEfforts.Unlock()
	})

	level, ok := lowestReasoningLevel(" models/o3-mini ")
	if !ok || level != "low" {
		t.Fatalf("lowestReasoningLevel = (%q, %v), want (low, true)", level, ok)
	}
}

func TestNormalizeClausesClearsSelfParentAndStrokeDashedGuardsBadPattern(t *testing.T) {
	res := &SentenceAnalysisResult{
		Clauses: []ClauseInfo{
			{ID: "c1", ParentID: "c1", Type: "定语从句"},
		},
		Phrases: []PhraseInfo{
			{ID: "p1", ParentID: "p1", Type: "介词短语"},
		},
	}
	normalizeClauses(res)
	if res.Clauses[0].ParentID != "" {
		t.Fatalf("clause self-parent not cleared: %q", res.Clauses[0].ParentID)
	}
	if res.Phrases[0].ParentID != "" {
		t.Fatalf("phrase self-parent not cleared: %q", res.Phrases[0].ParentID)
	}

	pts := [][2]float32{{0, 0}, {100, 0}}
	box := markBox{w: 100, h: 10}
	rect := ui.Rect{X: 0, Y: 0, W: 100, H: 10}
	strokeDashedSmooth(nil, rect, box, pts, ui.Color{}, 1.5, nil)
	strokeDashedSmooth(nil, rect, box, pts, ui.Color{}, 1.5, []float32{0, -1})
}
