package main

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEmpiricalUIAudit_AllMainPagesAndNavHitTargets(t *testing.T) {
	pages := []string{"home", "split_translate", "split_grammar", "split_writing", "vocabulary", "notebook", "hotkey"}
	sizes := [][2]int{{960, 680}, {740, 520}}
	navLabels := []string{"查词", "翻译", "句法", "写作", "生词", "笔记", "设置"}

	for _, sz := range sizes {
		for _, p := range pages {
			a := newTestApp()
			a.page = p
			tt := ui.NewTester(a.settingsView, sz[0], sz[1])
			tt.Frame()

			for _, label := range navLabels {
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("size=%dx%d page=%q: missing nav item %q", sz[0], sz[1], p, label)
				}
				if r.W < 28 || r.H < 28 {
					t.Errorf("size=%dx%d page=%q: nav %q hit target %.0fx%.0f < 28x28", sz[0], sz[1], p, label, r.W, r.H)
				}
				if r.X < 0 || r.X+r.W > float32(NavWidth)+1 {
					t.Errorf("size=%dx%d page=%q: nav %q bounds %+v escape %dpx sidebar rail", sz[0], sz[1], p, label, r, NavWidth)
				}
			}
		}
	}
}

func TestEmpiricalUIAudit_HotkeyLabelsNeverCrushed(t *testing.T) {
	for _, sz := range [][2]int{{960, 680}, {740, 520}} {
		a := newTestApp()
		a.page = "hotkey"
		tt := ui.NewTester(a.settingsView, sz[0], sz[1])
		tt.Frame()

		for _, label := range []string{"划词翻译快捷键", "截图翻译快捷键", "输入翻译快捷键"} {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("size=%dx%d: hotkey label %q not found", sz[0], sz[1], label)
			}
			if r.W < 80 {
				t.Errorf("size=%dx%d: hotkey label %q crushed to width %.1fpx (want >= 80px)", sz[0], sz[1], label, r.W)
			}
		}
	}
}

func TestEmpiricalUIAudit_DictSelectionIsolatesSentenceInput(t *testing.T) {
	a := newTestApp()
	a.home.input = ""
	a.selectDictWord("transparency")
	if a.home.input != "" {
		t.Fatalf("selectDictWord polluted sentence input with %q", a.home.input)
	}
	if !strings.EqualFold(a.home.dictSelected, "transparency") {
		t.Fatalf("dictSelected = %q, want transparency", a.home.dictSelected)
	}
}

func TestEmpiricalUIAudit_SelectionChipOneClickCopy(t *testing.T) {
	a := newTestApp()
	w := a.currentSelectionChipWidth()
	tt := ui.NewTester(a.selIconView, chipWindowWidth(w), chipWindowHeight())
	tt.Frame()

	cfg := a.store.Get()
	rTrans, ok1 := tt.Find("划词翻译（" + cfg.HotkeySelection + "）")
	rCopy, ok2 := tt.Find("复制选中文字")
	rSpeak, ok3 := tt.Find("朗读选中文字")
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("missing primary chip buttons: trans=%v copy=%v speak=%v", ok1, ok2, ok3)
	}
	if !(rCopy.X > rTrans.X && rCopy.X < rSpeak.X) {
		t.Errorf("copy button X=%.1f should sit between translate (%.1f) and speak (%.1f)", rCopy.X, rTrans.X, rSpeak.X)
	}
	if rCopy.W < 28 || rCopy.H < 28 {
		t.Errorf("copy button hit target %.0fx%.0f < 28x28", rCopy.W, rCopy.H)
	}
}

func TestEmpiricalUIAudit_PopupDictUsesEditorialTypography(t *testing.T) {
	src, err := os.ReadFile("popup_view.go")
	if err != nil {
		t.Fatalf("read popup_view.go: %v", err)
	}
	if strings.Contains(string(src), `ui.Text(c, pos).Font(fontMono)`) {
		t.Error("popup_view.go still renders dictionary POS tags in monospace code font")
	}

	a := newTestApp()
	a.mu.Lock()
	a.mode = modeTranslate
	a.source = "transparency"
	a.dict = &YoudaoDict{
		UKPhone:  "træns'pærənsi",
		USPhone:  "træns'pærənsi",
		Explains: []string{"n. 透明，透明度；公开性"},
		Collins:  []YoudaoCollins{{POS: "N-UNCOUNT", Meaning: "Transparency is the quality of being clear.", Example: "We need more transparency."}},
		Phrases:  []YoudaoPhrase{{Phrase: "transparency international", Meaning: "透明国际组织"}},
		Examples: []YoudaoExample{{En: "Do not underestimate the power of transparency.", Zh: "不要低估透明度的力量。"}},
	}
	a.mu.Unlock()

	tt := ui.NewTester(a.popupView, 440, 420)
	tt.Frame()
	for _, want := range []string{"transparency", "双解", "搭配", "例句"} {
		if !tt.HasText(want) {
			t.Errorf("popup dictionary view missing %q", want)
		}
	}
}
