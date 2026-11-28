package main

import (
	"strings"
	"testing"
)

func TestIsSuspiciousOCRTextAllowsProperNounsAndIdentifiers(t *testing.T) {
	cases := map[string]bool{
		"GitHub provides code hosting":              false,
		"OpenAI released a new model":               false,
		"Kubernetes cluster status":                 false,
		"fastDictionary supports local OCR":         false,
		"DeepSeek":                                  false,
		"1\nChapter Overview":                       false,
		"注\n这是一段说明文字":                               false,
		"fficient and fast":                         true,
		"xyzzq wvvtr qqqpp":                         true,
		"st and efficient\nF\na":                    true,
		"□ and efficient":                           true,
		"Fast and efficient":                        false,
		"January 6-29\nFridays & Saturdays at 8 pm": false,
	}
	for text, want := range cases {
		if got := isSuspiciousOCRText(text); got != want {
			t.Errorf("isSuspiciousOCRText(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestRecognizeIndraWithRetriesUsesLazyVariants(t *testing.T) {
	src := readSourceFile(t, "ocr.go")
	body := sourceFuncBody(t, src, "func recognizeIndraWithRetries(")
	if strings.Contains(body, "[]image.Image{colorDistanceForOCR(img), backgroundSubtractForOCR(img)}") {
		t.Fatal("recognizeIndraWithRetries still eagerly computes all retry variants before the loop")
	}
	if !strings.Contains(body, "[]func(image.Image) image.Image{colorDistanceForOCR, backgroundSubtractForOCR}") {
		t.Fatal("recognizeIndraWithRetries should construct retry variants lazily via function slice")
	}
}

func TestDetPageToInputInvertsDarkBackgroundScreenshot(t *testing.T) {
	// Dark IDE screenshot: background ~25, white text stroke ~235.
	page := grayImage{W: 200, H: 80, Pix: make([]uint8, 200*80)}
	for i := range page.Pix {
		page.Pix[i] = 25
	}
	for y := 30; y < 50; y++ {
		for x := 40; x < 160; x++ {
			page.Pix[y*200+x] = 235
		}
	}
	ink, ph, pw, _ := detPageToInput(page)
	if ph <= 0 || pw <= 0 || len(ink) != ph*pw {
		t.Fatalf("unexpected detPageToInput shape %dx%d len=%d", pw, ph, len(ink))
	}
	bgSample := ink[0]
	fgSample := ink[(ph/2)*pw+(pw/2)]
	if bgSample > 0.25 {
		t.Fatalf("dark background mapped to high ink %.2f, want < 0.25", bgSample)
	}
	if fgSample < 0.75 {
		t.Fatalf("bright text on dark background mapped to low ink %.2f, want > 0.75", fgSample)
	}
}

func TestSortBoxesByYClustersVisualLines(t *testing.T) {
	boxes := []lineBox{
		// Row 1: right box is 3px higher than left box, still visually same line (height 20).
		{X0: 200, Y0: 10, X1: 300, Y1: 30},
		{X0: 10, Y0: 13, X1: 120, Y1: 33},
		// Row 2: clearly below Row 1.
		{X0: 150, Y0: 50, X1: 250, Y1: 70},
		{X0: 15, Y0: 52, X1: 100, Y1: 72},
	}
	sortBoxesByY(boxes)
	wantX0 := []float64{10, 200, 15, 150}
	for i, want := range wantX0 {
		if boxes[i].X0 != want {
			t.Fatalf("sorted box[%d].X0 = %.0f, want %.0f (full order: %+v)", i, boxes[i].X0, want, boxes)
		}
	}
}

func TestSelectionBlocklistAllowsUserClearedEmptyList(t *testing.T) {
	a := newTestApp()
	if len(a.selectionBlocklist()) == 0 {
		t.Fatal("default selection blocklist should not be empty")
	}

	// Simulate user explicitly deleting all entries in settings_pages.go.
	a.store.Update(func(c *Config) {
		c.SelectionBlocklist = make([]string, 0)
	})
	if got := a.selectionBlocklist(); len(got) != 0 {
		t.Fatalf("user-cleared SelectionBlocklist fell back to defaults: %v", got)
	}
	if blocked, why := a.shouldIgnoreSelection("snipaste.exe"); blocked {
		t.Fatalf("cleared blocklist still blocked snipaste.exe (%q)", why)
	}

	// Nil slice (unset legacy config) should still fall back to defaults.
	a.store.Update(func(c *Config) {
		c.SelectionBlocklist = nil
	})
	if got := a.selectionBlocklist(); len(got) == 0 {
		t.Fatal("nil SelectionBlocklist should fall back to DefaultSelectionBlocklist")
	}
}

func TestSelectionTextProblemAllowsSingleCJKAndPunctuatedShortWords(t *testing.T) {
	allow := []string{"中", "矗", "愛", "I'm", "C#", "C++", "go.", "ok?", "(hi)"}
	for _, text := range allow {
		if got := selectionTextProblem(text); got != "" {
			t.Errorf("selectionTextProblem(%q) = %q, want allowed (empty)", text, got)
		}
	}
	reject := map[string]string{
		"p":   "one character",
		"7":   "one character",
		"—":   "one character",
		"1+1": "fragment",
		"a b": "fragment",
		"，，":  "fragment",
		"...": "fragment",
	}
	for text, want := range reject {
		if got := selectionTextProblem(text); got != want {
			t.Errorf("selectionTextProblem(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestWindowAtUsesGetAncestorRoot(t *testing.T) {
	src := readSourceFile(t, "capture.go")
	body := sourceFuncBody(t, src, "func windowAt(")
	if strings.Contains(body, "procGetParent") {
		t.Fatal("windowAt still walks GetParent (which crosses owner windows)")
	}
	if !strings.Contains(body, "procGetAncestor.Call(h, gaRoot)") {
		t.Fatal("windowAt should use GetAncestor(h, GA_ROOT)")
	}
}

func TestUIASelectionMergesAllNonEmptyRanges(t *testing.T) {
	src := readSourceFile(t, "uia.go")
	body := sourceFuncBody(t, src, "func selectionFromElement(")
	if strings.Contains(body, "if text != \"\" {\n\t\t\tbreak") {
		t.Fatal("selectionFromElement still breaks after the first TextRange, dropping multi-range selections")
	}
	if !strings.Contains(body, `strings.Join(parts, "\n")`) {
		t.Fatal("selectionFromElement should join all non-empty selection ranges")
	}
}
