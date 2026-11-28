package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIndraEngineDestroyWaitsForInFlightAcquire(t *testing.T) {
	e := &indraEngine{}
	if !e.acquire() {
		t.Fatal("fresh indraEngine acquire returned false")
	}

	done := make(chan struct{})
	go func() {
		e.Destroy()
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("Destroy returned while an in-flight inference still held acquire()")
	case <-time.After(30 * time.Millisecond):
	}

	e.release()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Destroy did not finish after release()")
	}

	if e.acquire() {
		t.Fatal("acquire succeeded after Destroy()")
	}
}

func TestListProcessWindowsUsesStaticCallback(t *testing.T) {
	src := readSourceFile(t, "selicon.go")
	start := strings.Index(src, "func listProcessWindows(")
	if start < 0 {
		t.Fatal("listProcessWindows not found")
	}
	end := strings.Index(src[start:], "\n}\n")
	if end < 0 {
		t.Fatal("listProcessWindows body not delimited")
	}
	body := src[start : start+end]
	if !strings.Contains(body, "enumWindowsOnce.Do") {
		t.Fatal("listProcessWindows should register its Win32 callback once via sync.Once")
	}
	if strings.Contains(body, "syscall.NewCallback(func(") {
		t.Fatal("listProcessWindows still allocates a fresh syscall.NewCallback closure per call")
	}
}

func TestQuitAppCancelsHomeAndClosesChipTip(t *testing.T) {
	src := readSourceFile(t, "main.go")
	start := strings.Index(src, "func (a *app) quitApp()")
	if start < 0 {
		t.Fatal("quitApp not found")
	}
	end := strings.Index(src[start:], "\n}\n")
	if end < 0 {
		t.Fatal("quitApp body not delimited")
	}
	fn := src[start : start+end]
	for _, want := range []string{
		"a.home.aiCancel",
		"a.home.aiRefineCancel",
		"a.closeChipTip()",
	} {
		if !strings.Contains(fn, want) {
			t.Errorf("quitApp missing %q", want)
		}
	}
}

func withBrokenGlobalVocabStore(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("setup blocker: %v", err)
	}
	oldStore := globalVocabStore
	globalVocabStore = &VocabularyStore{
		path:    filepath.Join(blocker, "nested", "vocabulary.json"),
		entries: []VocabularyEntry{},
	}
	t.Cleanup(func() {
		globalVocabStore = oldStore
	})
}

func TestSaveCurrentWordToVocabRollsBackOnDiskError(t *testing.T) {
	withBrokenGlobalVocabStore(t)

	a := newTestApp()
	a.mu.Lock()
	a.source = "ephemeral"
	a.mu.Unlock()

	s := snapshot{
		source: "ephemeral",
		target: "短暂的",
		dict:   &YoudaoDict{UKPhone: "ɪˈfemərəl", Explains: []string{"adj. 短暂的"}},
		gdict:  &DictResult{Entries: []DictEntry{{POS: "adj.", Explain: "短暂的"}}},
	}
	a.saveCurrentWordToVocab(s)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		saved := a.savedDictTerm
		errText := a.saveErr
		a.mu.Unlock()
		if errText != "" {
			if saved != "" {
				t.Fatalf("savedDictTerm = %q on save failure, want empty", saved)
			}
			if !strings.Contains(errText, "保存失败") {
				t.Fatalf("saveErr = %q, want 保存失败", errText)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out waiting for saveCurrentWordToVocab failure rollback")
}

func TestSaveNotesToVocabRejectsAllUnchecked(t *testing.T) {
	a := newTestApp()
	a.mu.Lock()
	a.source = "A quick brown fox jumps over the lazy dog."
	a.mu.Unlock()

	s := snapshot{
		source: "A quick brown fox jumps over the lazy dog.",
		target: "一只敏捷的棕色狐狸跳过懒狗。",
		notes: []NoteItem{
			{Word: "fox", Pos: "n.", Meaning: "狐狸", Checked: false},
		},
	}
	a.saveNotesToVocab(s)

	a.mu.Lock()
	saved := a.notesSaved
	errText := a.saveErr
	a.mu.Unlock()
	if saved {
		t.Fatal("notesSaved became true even though zero notes were checked")
	}
	if errText == "" {
		t.Fatal("saveErr should explain that at least one word must be checked")
	}
}

func TestSaveNotesToVocabRollsBackOnDiskError(t *testing.T) {
	withBrokenGlobalVocabStore(t)

	a := newTestApp()
	a.mu.Lock()
	a.source = "An ephemeral phenomenon appeared briefly."
	a.mu.Unlock()

	s := snapshot{
		source: "An ephemeral phenomenon appeared briefly.",
		target: "一个短暂的现象瞬间出现。",
		notes: []NoteItem{
			{
				Word:       "ephemeral",
				Phonetic:   "/ɪˈfemərəl/",
				Pos:        "adj.",
				Meaning:    "短暂的",
				Difficulty: "C1",
				Checked:    true,
			},
		},
	}
	a.saveNotesToVocab(s)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		saved := a.notesSaved
		errText := a.saveErr
		a.mu.Unlock()
		if errText != "" {
			if saved {
				t.Fatal("notesSaved stayed true after disk save failure")
			}
			if !strings.Contains(errText, "保存失败") {
				t.Fatalf("saveErr = %q, want 保存失败", errText)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out waiting for saveNotesToVocab failure rollback")
}

func TestHomeSaveWordRollsBackOnDiskErrorAndGuardsStaleSource(t *testing.T) {
	withBrokenGlobalVocabStore(t)

	a := newTestApp()
	a.mu.Lock()
	a.home.gen = 1
	a.home.source = "ephemeral"
	a.home.target = "短暂的"
	a.home.dict = &YoudaoDict{UKPhone: "ɪˈfemərəl", Explains: []string{"adj. 短暂的"}}
	a.home.gdict = &DictResult{Entries: []DictEntry{{POS: "adj.", Explain: "短暂的"}}}
	a.mu.Unlock()

	a.homeSaveWord()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		saved := a.home.wordSaved
		errText := a.home.errText
		a.mu.Unlock()
		if errText != "" {
			if saved {
				t.Fatal("home.wordSaved stayed true after disk save failure")
			}
			if !strings.Contains(errText, "保存失败") {
				t.Fatalf("home.errText = %q, want 保存失败", errText)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out waiting for homeSaveWord failure rollback")
}
