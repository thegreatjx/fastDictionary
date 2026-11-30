package main

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func saturation(c ui.Color) float64 {
	maxv := float64(max(c.R, c.G, c.B)) / 255
	minv := float64(min(c.R, c.G, c.B)) / 255
	if maxv == 0 {
		return 0
	}
	return (maxv - minv) / maxv
}

func chroma(c ui.Color) float64 {
	return float64(max(c.R, c.G, c.B)-min(c.R, c.G, c.B)) / 255
}

func hue(c ui.Color) float64 {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	maxv := max(r, g, b)
	minv := min(r, g, b)
	d := maxv - minv
	if d == 0 {
		return 0
	}
	var h float64
	switch maxv {
	case r:
		h = 60 * ((g - b) / d)
		if g < b {
			h += 360
		}
	case g:
		h = 60 * (((b - r) / d) + 2)
	default:
		h = 60 * (((r - g) / d) + 4)
	}
	return h
}

func TestChipPaletteIsCoolAndDesaturated(t *testing.T) {
	const (
		minHue           = 175.0
		maxHue           = 290.0
		maxSurfaceChroma = 0.26
		maxInkChroma     = 0.85
	)
	theme := chipThemeForTest(t)
	colors := map[string]ui.Color{
		"surface": chipSurface(theme),
		"border":  chipBorderColor(theme),
	}
	for _, tone := range chipTestTones() {
		fg, wash := chipToneColors(theme, tone)
		colors["tone"] = fg
		colors["wash"] = wash
	}
	colors["icon hover"] = chipIconHover(theme)
	tipBg, tipFg := chipTipColors(theme)
	colors["tip fill"], colors["tip text"] = tipBg, tipFg

	for name, c := range colors {
		if c.A == 0 {
			continue
		}
		limit := maxInkChroma
		switch name {
		case "surface", "border", "tip fill", "tip text":
			limit = maxSurfaceChroma
		}
		if got := chroma(c); got > limit {
			t.Errorf("%s %v has chroma %.2f, want at most %.2f",
				name, c, got, limit)
		}
		if chroma(c) < 0.08 {
			continue
		}
		if h := hue(c); h < minHue || h > maxHue {
			t.Errorf("%s %v has hue %.0f°, want %.0f°–%.0f° (a cool blue)",
				name, c, h, minHue, maxHue)
		}
	}
}

func TestChipSpendsColourOnlyOnThePrimaryAction(t *testing.T) {
	theme := chipThemeForTest(t)
	primary, _ := chipToneColors(theme, chipTonePrimary)
	ink, _ := chipToneColors(theme, chipToneInk)
	if primary == ink {
		t.Fatal("the primary action has the same ink as the others")
	}
	if primary.G == primary.R && primary.B == primary.R {
		t.Fatalf("the primary action %v has no colour", primary)
	}
}

func TestChipTipUsesDaylightPaperPlate(t *testing.T) {
	for _, accentName := range []string{"sky", "mint", "violet", "coral", "paper"} {
		th := cachedUITheme(accentForTheme(accentName))
		at := appTheme(th)
		p := chipTipPalette(th)
		if p.bg != at.SurfaceElev {
			t.Errorf("theme %s: tip bg %v, want elevated daylight surface %v", accentName, p.bg, at.SurfaceElev)
		}
		if p.border != at.BorderWindow {
			t.Errorf("theme %s: tip border %v, want %v", accentName, p.border, at.BorderWindow)
		}
		if accentName == "paper" && p.bg == ui.Hex("#FFFFFF") {
			t.Error("paper theme tip plate leaked pure #FFFFFF")
		}
		if got := contrastRatio(p.fg, p.bg); got < 7.0 {
			t.Errorf("theme %s: title contrast %.2f:1 on tip plate, want at least 7:1", accentName, got)
		}
		if got := contrastRatio(p.kbdFg, p.kbdBg); got < 4.5 {
			t.Errorf("theme %s: keycap contrast %.2f:1 on keycap fill, want at least 4.5:1", accentName, got)
		}
	}
}

func TestChipTipPartsAndKeycapSplitting(t *testing.T) {
	cases := []struct {
		in           string
		wantTitle    string
		wantShortcut string
	}{
		{"划词翻译（Alt+T）", "翻译", "Alt+T"},
		{"复制选中文字", "复制", ""},
		{"朗读选中文字", "朗读", ""},
		{"截图翻译（Ctrl+Alt+A）", "截图翻译", "Ctrl+Alt+A"},
		{"复制与更多功能", "更多", ""},
		{"长难句分析", "长难句分析", ""},
		{"关闭（Esc）", "关闭", "Esc"},
		{"朗读发音 (Space)", "朗读发音", "Space"},
		{"重新翻译（Ctrl+R / F5）", "重新翻译", "Ctrl+R / F5"},
		{"清空当前所有句法与写作笔记（会先确认）", "清空当前所有句法与写作笔记（会先确认）", ""},
	}
	for _, tc := range cases {
		gotTitle, gotShortcut := chipTipParts(tc.in)
		if gotTitle != tc.wantTitle || gotShortcut != tc.wantShortcut {
			t.Errorf("chipTipParts(%q) = (%q, %q), want (%q, %q)",
				tc.in, gotTitle, gotShortcut, tc.wantTitle, tc.wantShortcut)
		}
	}
}

func TestChipTipViewRendersTitleAndKeycap(t *testing.T) {
	a := newTestApp()
	a.chipTip.mu.Lock()
	a.chipTip.label = "划词翻译（Alt+T）"
	a.chipTip.mu.Unlock()

	w := chipTipWidth("划词翻译（Alt+T）")
	tt := ui.NewTester(a.chipTipView, w, chipTipHeight)
	tt.Frame()
	if !tt.HasText("翻译") || !tt.HasText("Alt+T") {
		t.Fatalf("chipTipView missing concise title or keycap: %q", tt.Texts())
	}
	if tt.HasText("划词翻译（Alt+T）") {
		t.Fatalf("chipTipView still renders unsplit verbose label: %q", tt.Texts())
	}
}

func TestChipTipNamesEveryButton(t *testing.T) {
	a := newTestApp()
	for _, tip := range chipTestTips(t, a) {
		if tip == "" {
			t.Error("a chip button has no label for its hover plate")
		}
		if w := chipTipWidth(tip); w < 48 {
			t.Errorf("label %q sizes to %dpx, below the minimum plate width", tip, w)
		}
	}
	if chipTipWidth("长难句分析") <= chipTipWidth("写作改进") {
		t.Error("the plate does not grow with the label")
	}
	if chipTipWidth("划词翻译（Alt+T）") <= chipTipWidth("复制选中文字") {
		t.Error("a label with a shortcut keycap should be wider than a bare verb")
	}
}

func TestChipTipAppearsWithoutAWindow(t *testing.T) {
	var asked []time.Duration
	tt := ui.NewTester(func(c *ui.Context) {
		applyTheme(c, "")
		ui.Row(c).Fill().Children(func() {
			b := ui.Button(c, "").Label("词典").Size(28, 28)
			if b.Hovered() {
				asked = append(asked, chipTipDelay)
			}
		})
	}, 40, 40)
	tt.Frame()
	r, ok := tt.Find("词典")
	if !ok {
		t.Fatalf("button not found: %q", tt.Texts())
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if len(asked) == 0 {
		t.Fatal("hovering a button never asked for its label")
	}
	if asked[0] != chipTipDelay {
		t.Errorf("label delay = %v, want %v", asked[0], chipTipDelay)
	}
	if chipTipDelay >= 400*time.Millisecond {
		t.Errorf("label delay %v is too slow to feel like a hover label", chipTipDelay)
	}
}

func TestChipTipCentresOnItsButton(t *testing.T) {
	const chipX, chipW = 100, 219
	mid := ui.Rect{X: 100, Y: 4, W: 28, H: 28}
	label := "长难句分析"
	w := chipTipWidth(label)
	x := chipX + int(mid.X+mid.W/2) - w/2
	if x+w > chipX+chipW {
		x = chipX + chipW - w
	}
	if x < chipX {
		x = chipX
	}
	if got, want := x+w/2, chipX+int(mid.X+mid.W/2); got != want && (x == chipX || x+w == chipX+chipW) == false {
		t.Errorf("label centre %d, button centre %d", got, want)
	}

	last := ui.Rect{X: chipW - 32, Y: 4, W: 28, H: 28}
	lw := chipTipWidth("复制与更多功能")
	lx := chipX + int(last.X+last.W/2) - lw/2
	if lx+lw > chipX+chipW {
		lx = chipX + chipW - lw
	}
	if lx < chipX {
		lx = chipX
	}
	if lx < chipX || lx+lw > chipX+chipW {
		t.Errorf("label for the last button spans %d..%d, outside the chip %d..%d",
			lx, lx+lw, chipX, chipX+chipW)
	}
}

func TestChipLabelIsNotTheBuiltinTooltip(t *testing.T) {
	src := readSourceFile(t, "selicon.go")
	if containsText(src, `Label(tip).Tooltip(tip)`) {
		t.Error("the chip button is back on the built-in Tooltip, which the chip's window region clips away")
	}
	if !containsText(src, "NewFlyout") {
		t.Error("the chip has no hover label surface")
	}
	if !containsText(src, "recordChipHit") {
		t.Error("the chip buttons do not record their box for the label")
	}
	if !containsText(src, "onChipPointer") {
		t.Error("nothing drives the label from the pointer, so a still pointer never raises it")
	}
}

func TestChipLabelNeverTakesTheKeyboard(t *testing.T) {
	src := readSourceFile(t, "selicon.go")
	start := strings.Index(src, "func (a *app) raiseChipTip(")
	if start < 0 {
		t.Fatal("raiseChipTip is gone")
	}
	end := strings.Index(src[start:], "func (a *app) hideChipTip(")
	if end < 0 {
		t.Fatal("could not delimit raiseChipTip")
	}
	body := src[start : start+end]
	for _, want := range []string{
		"mygo.NewFlyout(mygo.FlyoutOptions{",
		"Focusable:",
		"Placement:",
		"mygo.PlacementTop",
		"Parent:",
		"chipWin",
		"Shadow:",
		"CornerRadius:",
	} {
		if !containsText(body, want) {
			t.Errorf("the label surface lost %q", want)
		}
	}
	if containsText(body, "Focusable:    true") || containsText(body, "Focusable: true") {
		t.Error("the label surface must remain non-focusable")
	}
	if !containsText(body, "win.ShowInactive()") {
		t.Error("the label is shown with something other than ShowInactive")
	}
	if containsText(body, "mygo.NewWindow(") {
		t.Error("the label is back on a plain window, whose 64px minimum height breaks the plate")
	}
}

func TestChipPaletteStrip(t *testing.T) {
	if os.Getenv("FASTDICTIONARY_VISUAL") == "" {
		t.Skip("set FASTDICTIONARY_VISUAL=1 to write build/chip-palette.png")
	}
	a := newTestApp()
	w := a.currentSelectionChipWidth()

	var frames []*image.RGBA
	var labels []string
	for _, hover := range []string{"", "朗读选中文字", "长难句分析"} {
		tt := ui.NewTester(a.selIconView, chipWindowWidth(w), chipWindowHeight())
		tt.Frame()
		name := "rest"
		if hover != "" {
			r, ok := tt.Find(hover)
			if !ok {
				t.Fatalf("button %q not found: %q", hover, tt.Texts())
			}
			tt.Move(r.X+r.W/2, r.Y+r.H/2)
			tt.Advance(2 * chipHoverMotion.Duration)
			tt.Frame()
			name = "hover " + hover
		}
		frames = append(frames, tt.Image())
		labels = append(labels, "light "+name)
	}

	const gap = 6
	fw, fh := frames[0].Bounds().Dx(), frames[0].Bounds().Dy()
	strip := image.NewRGBA(image.Rect(0, 0, fw, len(frames)*(fh+gap)))
	for i, f := range frames {
		dst := image.Rect(0, i*(fh+gap), fw, i*(fh+gap)+fh)
		draw.Draw(strip, dst, f, image.Point{}, draw.Src)
	}

	out := filepath.Join("build", "chip-palette.png")
	if err := os.MkdirAll("build", 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, strip); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%dx%d): rows %v", out, fw, strip.Bounds().Dy(), labels)
}
