package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestEffectiveGrammarLayerDefaultsToBackbone(t *testing.T) {
	cases := []struct {
		in   int
		want int
	}{
		{grammarLayerDefault, grammarLayerBackbone},
		{0, grammarLayerBackbone},
		{-1, grammarLayerBackbone},
		{99, grammarLayerBackbone},
		{grammarLayerBackbone, grammarLayerBackbone},
		{grammarLayerClauses, grammarLayerClauses},
		{grammarLayerFull, grammarLayerFull},
	}
	for _, tc := range cases {
		if got := effectiveGrammarLayer(tc.in); got != tc.want {
			t.Errorf("effectiveGrammarLayer(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestGrammarBackbonePreservesFullTextAndSpacesWithoutDecorNoise(t *testing.T) {
	a := newTestApp()
	a.mode = modeGrammar
	a.source = "Google AI Pro ($19.99/month) gets Gemini 4 and something interesting here."
	a.grammarResult = &SentenceAnalysisResult{
		Segments: []Segment{
			{Text: "Google AI Pro", Role: RoleSubject, IsBackbone: true},
			{Text: " ($19.99/month) ", Role: RoleModifier, PhraseID: "p1"},
			{Text: "gets", Role: RolePredicate, IsBackbone: true},
			{Text: " Gemini 4 and", Role: RoleObject, IsBackbone: true},
			{Text: " something interesting ", Role: RoleModifier, PhraseID: "p2"},
			{Text: "here.", Role: RoleModifier, IsBackbone: true},
		},
		Phrases: []PhraseInfo{
			{ID: "p1", Type: "插入语", ShortTag: "插入", Role: "插入", Target: "补充价格"},
			{ID: "p2", Type: "定语", ShortTag: "介短", Role: "定语", Target: "修饰"},
		},
		Clauses: []ClauseInfo{
			{ID: "c1", Type: "原因状语从句", ShortTag: "状从", Target: "修饰 gets"},
		},
		Translation: "Google AI Pro 获得 Gemini 4。",
	}
	a.grammarLayer = grammarLayerDefault

	tt := ui.NewTester(a.popupView, 520, 680)
	tt.Frame()
	joined := strings.Join(tt.Texts(), "")
	if strings.Contains(joined, ")gets") || strings.Contains(joined, "interestinghere.") {
		t.Fatalf("backbone layer glued words together after dropping phrase spaces: %q", joined)
	}
	if !strings.Contains(joined, "($19.99/month)") {
		t.Fatalf("backbone layer dropped own-paren segment text: %q", joined)
	}
	for _, want := range []string{"Google", "AI", "Pro", "gets", "Gemini", "something", "interesting", "here."} {
		if !strings.Contains(joined, want) {
			t.Errorf("backbone layer missing original word %q in %q", want, joined)
		}
	}
	for _, unwanted := range []string{"介短", "非谓语", "同位/插", "★", "宾语"} {
		if strings.Contains(joined, unwanted) {
			t.Errorf("backbone layer should hide %q, got %q", unwanted, joined)
		}
	}
	if !strings.Contains(joined, "主语") || !strings.Contains(joined, "谓语") {
		t.Errorf("backbone layer legend must show 主语 and 谓语, got %q", joined)
	}
}

func TestGrammarLayerSavedAndResetAcrossTabsAndReopen(t *testing.T) {
	a := newTestApp()
	a.mode = modeGrammar
	a.source = "Because it rained, we stayed home."
	a.grammarResult = &SentenceAnalysisResult{Translation: "因为下雨我们待在家里。"}
	a.grammarLayer = grammarLayerFull

	a.mu.Lock()
	a.saveTabLocked()
	a.grammarLayer = grammarLayerBackbone
	st := a.tabStates[modeGrammar]
	if st == nil || st.grammarLayer != grammarLayerFull {
		a.mu.Unlock()
		t.Fatalf("saveTabLocked did not preserve grammarLayer: %+v", st)
	}
	a.restoreTabLocked(st)
	restored := a.grammarLayer
	a.resetPopupTransientLocked()
	resetLayer := a.grammarLayer
	a.mu.Unlock()

	if restored != grammarLayerFull {
		t.Fatalf("restoreTabLocked grammarLayer = %d, want %d", restored, grammarLayerFull)
	}
	if resetLayer != grammarLayerBackbone {
		t.Fatalf("resetPopupTransientLocked grammarLayer = %d, want %d", resetLayer, grammarLayerBackbone)
	}
}

func TestGrammarInkContrastOnReadingSurfaces(t *testing.T) {
	for _, choice := range accentChoices {
		name := choice.Value
		th := themeForContract(t, choice.Value)
		at := appTheme(th)
		ink := grammarInkFor(th)

		textRoles := map[string]ui.Color{
			"body":          ink.body,
			"predicate":     ink.predicate,
			"subjectLine":   ink.subjectLine,
			"objectLine":    ink.objectLine,
			"connectorText": ink.connectorText,
			"clauseText":    ink.clauseText,
			"muted":         ink.muted,
			"obstacleStar":  ink.obstacleStar,
		}
		lineRoles := map[string]ui.Color{
			"subjectLine":    ink.subjectLine,
			"predicateLine":  ink.predicateLine,
			"objectLine":     ink.objectLine,
			"complementLine": ink.complementLine,
			"adverbialLine":  ink.adverbialLine,
			"arrowStroke":    ink.arrowStroke,
		}

		for bgName, bg := range map[string]ui.Color{
			"ListPane": at.ListPane,
			"Surface":  at.Surface,
		} {
			for role, fg := range textRoles {
				requireContrast(t, name+" grammar text "+role+" on "+bgName, fg, bg, 4.5)
			}
			for role, fg := range lineRoles {
				requireContrast(t, name+" grammar line "+role+" on "+bgName, fg, bg, 3.0)
			}
		}
	}
}

func TestPopupSideBySideBreakpoint(t *testing.T) {
	cases := []struct {
		popupW float32
		want   bool
	}{
		{360, false},
		{500, false},
		{560, false},
		{680, false},
		{765, false},
		{766, true},
		{960, true},
	}
	for _, tc := range cases {
		cw := popupContentWidth(tc.popupW)
		if got := useSideBySideInPopup(cw); got != tc.want {
			t.Errorf("popupW=%v (contentW=%v): useSideBySideInPopup = %v, want %v", tc.popupW, cw, got, tc.want)
		}
	}
}

func TestReplaceSelectionFailureSetsErrorInsteadOfUndo(t *testing.T) {
	oldFn := replaceSelectionFunc
	oldClip := writeClipboardTextFunc
	t.Cleanup(func() {
		replaceSelectionFunc = oldFn
		writeClipboardTextFunc = oldClip
	})

	called := make(chan struct{}, 1)
	replaceSelectionFunc = func(hwnd uintptr, text string) bool {
		called <- struct{}{}
		return false
	}
	copied := make(chan string, 1)
	writeClipboardTextFunc = func(text string) {
		copied <- text
	}

	a := newTestApp()
	a.sourceHWND = 0x1234
	a.source = "original text"
	a.replaceSelectionWithText("improved text")

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("replaceSelectionFunc was not invoked")
	}

	select {
	case got := <-copied:
		if got != "improved text" {
			t.Fatalf("fallback clipboard text = %q, want %q", got, "improved text")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected fallback clipboard copy on replace failure")
	}

	a.mu.Lock()
	errMsg := a.replaceErr
	failedText := a.replaceFailedText
	undoText := a.replaceUndoText
	a.mu.Unlock()
	if errMsg == "" {
		t.Fatal("expected replaceErr to be set when replaceSelectionFunc returns false")
	}
	if failedText != "improved text" {
		t.Fatalf("replaceFailedText = %q, want %q", failedText, "improved text")
	}
	if undoText != "" {
		t.Fatalf("failure path should not populate replaceUndoText: %q", undoText)
	}
}

func TestReplaceSelectionSuccessSetsUndoAndPopupErrorRetryAllModes(t *testing.T) {
	oldFn := replaceSelectionFunc
	t.Cleanup(func() { replaceSelectionFunc = oldFn })

	called := make(chan struct{}, 1)
	replaceSelectionFunc = func(hwnd uintptr, text string) bool {
		called <- struct{}{}
		return true
	}

	a := newTestApp()
	a.sourceHWND = 0x1234
	a.source = "original sentence"
	a.replaceSelectionWithText("polished sentence")

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("replaceSelectionFunc was not invoked")
	}

	undoReady := false
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s := a.snap()
		if s.replaceUndoAvailable {
			undoReady = true
			a.mu.Lock()
			a.clearReplaceUndoLocked()
			a.mu.Unlock()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !undoReady {
		t.Fatal("expected replaceUndoAvailable to be true after successful replaceSelectionFunc")
	}

	for _, mode := range []popupMode{modeTranslate, modeDictionary, modeGrammar, modeWriting} {
		a := newTestApp()
		a.mode = mode
		a.source = "Test sentence."
		a.errText = "服务暂时不可用"
		tt := ui.NewTester(a.popupView, 500, 420)
		tt.Frame()
		if !tt.HasText("重试") {
			t.Errorf("mode=%s error banner missing 重试 button: %v", modeName(mode), tt.Texts())
		}
	}
}
