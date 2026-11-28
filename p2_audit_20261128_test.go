package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func withBrokenGlobalNotebookStore(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("setup blocker: %v", err)
	}
	oldStore := globalNotebookStore
	globalNotebookStore = &NotebookStore{
		path:    filepath.Join(blocker, "nested", "notebook.json"),
		entries: []NotebookEntry{},
	}
	t.Cleanup(func() {
		globalNotebookStore = oldStore
	})
}

func TestHookDoesNotReadWindowTitleInsideLockOrSpawnPerClickGoroutine(t *testing.T) {
	src := readSourceFile(t, "hook.go")
	mouseBody := sourceFuncBody(t, src, "func lowLevelMouseProc(")
	if strings.Contains(mouseBody, "windowTitleOf(") {
		t.Fatal("lowLevelMouseProc still calls windowTitleOf synchronously inside the LL mouse hook")
	}
	if !strings.Contains(mouseBody, "dispatchOwnReject(") {
		t.Fatal("lowLevelMouseProc should offload own-window reject diagnostics via dispatchOwnReject")
	}
	downBody := sourceFuncBody(t, src, "func dispatchMouseDown(")
	if !strings.Contains(downBody, "downWorker.Do") {
		t.Fatal("dispatchMouseDown should use a persistent worker instead of spawning a goroutine per click")
	}
}

func TestConfirmDeleteButtonsAvoidSolidDangerFill(t *testing.T) {
	for _, file := range []string{"settings_vocab.go", "settings_notebook.go"} {
		src := readSourceFile(t, file)
		for _, bad := range []string{"Background(at.Danger)", "Background(t.Danger)"} {
			if strings.Contains(src, bad) {
				t.Errorf("%s still uses solid danger fill %q; use DangerConfirmButton per DESIGN.md §4", file, bad)
			}
		}
		if !strings.Contains(src, "DangerConfirmButton(") {
			t.Errorf("%s should use DangerConfirmButton for destructive confirmations", file)
		}
	}
}

func TestSettingsVocabDoesNotDuplicateJobSpinnerInListItems(t *testing.T) {
	src := readSourceFile(t, "settings_vocab.go")
	if got := countOccurrences(src, "vocabJobStatus()"); got != 1 {
		t.Fatalf("settings_vocab.go calls vocabJobStatus() %d times, want 1 (toolbar only, not inside every list card)", got)
	}
}

func TestOpenPinnedScreenshotResetsAllCardFlags(t *testing.T) {
	src := readSourceFile(t, "ocr.go")
	body := sourceFuncBody(t, src, "func (a *app) openPinnedScreenshot(")
	for _, want := range []string{"a.writingSaved", "a.savedDictTerm", "a.echoNote"} {
		if !strings.Contains(body, want) {
			t.Errorf("openPinnedScreenshot does not reset %s", want)
		}
	}
}

func TestSettingsLogCopyRefreshesWindow(t *testing.T) {
	src := readSourceFile(t, "settings.go")
	idx := strings.Index(src, `日志路径已复制到剪贴板`)
	if idx < 0 {
		t.Fatal("log copy feedback not found in settings.go")
	}
	seg := src[idx:min(len(src), idx+120)]
	if !strings.Contains(seg, "a.settingsRefresh()") {
		t.Fatal("copying log path in settings.go does not trigger settingsRefresh()")
	}
}

func TestAsyncNotebookSavesRollBackOnDiskError(t *testing.T) {
	withBrokenGlobalNotebookStore(t)

	a := newTestApp()
	a.mu.Lock()
	a.source = "Only then did she realize the truth."
	a.home.gen = 1
	a.home.source = "Only then did she realize the truth."
	a.home.grammarResult = &SentenceAnalysisResult{Translation: "直到那时她才意识到真相。"}
	a.mu.Unlock()

	a.saveGrammarToNotebook(&SentenceAnalysisResult{Translation: "直到那时她才意识到真相。"})
	a.homeSaveGrammar()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		popupErr := a.saveErr
		popupSaved := a.grammarSaved
		homeErr := a.home.errText
		homeSaved := a.home.grammarSaved
		a.mu.Unlock()
		if popupErr != "" && homeErr != "" {
			if popupSaved {
				t.Fatal("popup grammarSaved stayed true after async disk failure")
			}
			if homeSaved {
				t.Fatal("home grammarSaved stayed true after async disk failure")
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out waiting for async notebook save failure rollbacks")
}
