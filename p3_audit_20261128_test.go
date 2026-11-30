package main

import (
	"strings"
	"testing"
)

func TestAppEmbedsDomainStateStructsAndDropsDeadFields(t *testing.T) {
	src := readSourceFile(t, "popup.go")
	for _, want := range []string{
		"type popupGeometryState struct",
		"type selectionUIState struct",
		"type settingsUIState struct",
		"type vocabUIState struct",
		"type notebookUIState struct",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("popup.go missing domain struct %q", want)
		}
	}
	for _, dead := range []string{"selHoverTip", "selHoverIdx", "showNotes"} {
		if strings.Contains(src, dead) {
			t.Errorf("popup.go still contains dead field %q", dead)
		}
	}
}

func TestHomeIgnoresPopupCopyFeedback(t *testing.T) {
	a := newTestApp()
	a.mu.Lock()
	a.copiedMsg = "已复制 12 字到剪贴板 ✓"
	a.mu.Unlock()

	texts := strings.Join(renderTranslateSplit(t, a), "")
	if strings.Contains(texts, "已复制 12 字到剪贴板") {
		t.Fatalf("popup copiedMsg leaked into main window home page: %q", texts)
	}
}

func TestActionEditorAndOCRUseThemePrimitives(t *testing.T) {
	for _, file := range []string{"settings_vocab.go", "ocr.go"} {
		src := readSourceFile(t, file)
		if strings.Contains(src, "ui.PrimaryButton(") {
			t.Errorf("%s still calls bare ui.PrimaryButton(; use theme.go PrimaryButton", file)
		}
	}
	ocrSrc := readSourceFile(t, "ocr.go")
	if strings.Contains(ocrSrc, "ui.Button(") {
		t.Error("ocr.go still calls bare ui.Button(; use SecondaryButton / LoadingSecondaryButton")
	}
}

func TestNoDarkModeLeftInCoreUI(t *testing.T) {
	for _, file := range []string{"theme.go", "actions.go", "settings_vocab.go", "config.go", "main.go"} {
		src := readSourceFile(t, file)
		for _, banned := range []string{"ThemeMode", "theme_mode", "previewDark", "if t.Dark", "if at.Dark", "DarkSoft"} {
			if strings.Contains(src, banned) {
				t.Errorf("%s still contains dark-mode leftover %q", file, banned)
			}
		}
	}
}
