package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type wbRoundTripFunc func(*http.Request) (*http.Response, error)

func (f wbRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVocabAddNoFakeEnrichmentAndPhoneticNormalized(t *testing.T) {
	var netHits atomic.Int32
	oldClient := httpClient
	httpClient = &http.Client{
		Timeout: time.Second,
		Transport: wbRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			netHits.Add(1)
			return nil, errors.New("network disabled in test")
		}),
	}
	t.Cleanup(func() { httpClient = oldClient })

	s := newMemoryVocabularyStore()
	start := time.Now()
	if !s.Add(VocabularyEntry{Term: "ambitious"}) {
		t.Fatal("Add returned false")
	}
	elapsed := time.Since(start)

	if netHits.Load() != 0 {
		t.Fatalf("Add triggered %d network requests, want 0", netHits.Load())
	}
	if elapsed > 300*time.Millisecond {
		t.Fatalf("Add took %v, looks like a synchronous lookup blocked it", elapsed)
	}
	list := s.List()
	if len(list) != 1 {
		t.Fatalf("entries = %d, want 1", len(list))
	}
	e := list[0]
	if e.Difficulty != "" || e.Context != "" || e.ContextTranslation != "" || e.MemoryTips != "" || e.Definition != "" {
		t.Fatalf("Add fabricated learning fields: %+v", e)
	}

	s.Add(VocabularyEntry{Term: "blossom", Phonetic: "  //ˈblɒsəm//  "})
	s.Add(VocabularyEntry{Term: "ephemeral", Phonetic: "ɪˈfemərəl"})
	found := map[string]string{}
	for _, item := range s.List() {
		found[item.Term] = item.Phonetic
	}
	if found["blossom"] != "/ˈblɒsəm/" || found["ephemeral"] != "/ɪˈfemərəl/" {
		t.Fatalf("phonetics not normalized: %#v", found)
	}
}

func TestEnrichVocabularyEntryOnlyFillsRealFields(t *testing.T) {
	const ydBody = `{"ec":{"word":[{"ukphone":"əmˈbɪʃəs","usphone":"əmˈbɪʃəs","trs":[{"tr":[{"l":{"i":"adj. 雄心勃勃的"}}]}]}]},"blng_sents_part":{"sentence-pair":[{"sentence":"She is an ambitious designer.","sentence-translation":"她是一位有抱负的设计师。"}]}}`
	var online atomic.Bool
	var ydHits atomic.Int32
	oldClient := httpClient
	httpClient = &http.Client{
		Timeout: time.Second,
		Transport: wbRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if !online.Load() {
				return nil, errors.New("offline")
			}
			ydHits.Add(1)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(ydBody)),
			}, nil
		}),
	}
	t.Cleanup(func() { httpClient = oldClient })

	online.Store(true)
	e := VocabularyEntry{Term: "ambitious"}
	EnrichVocabularyEntry(&e)
	if e.Phonetic != "/əmˈbɪʃəs/" || e.PartOfSpeech != "adj." || !strings.Contains(e.Definition, "雄心勃勃") {
		t.Fatalf("real Youdao fields not filled correctly: %+v", e)
	}
	if e.Context != "She is an ambitious designer." || e.ContextTranslation != "她是一位有抱负的设计师。" {
		t.Fatalf("real example not used: %q / %q", e.Context, e.ContextTranslation)
	}
	if e.Difficulty != "" || e.MemoryTips != "" {
		t.Fatalf("Enrich still fabricates difficulty/tips: %+v", e)
	}
	if ydHits.Load() != 1 {
		t.Fatalf("youdao hits = %d, want 1", ydHits.Load())
	}

	online.Store(false)
	off := VocabularyEntry{Term: "blossom"}
	EnrichVocabularyEntry(&off)
	if off.Difficulty != "" || off.Context != "" || off.ContextTranslation != "" || off.MemoryTips != "" {
		t.Fatalf("offline Enrich fabricated fallback data: %+v", off)
	}
}

func TestVocabClearFailureRestoresMemorySnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vocabulary.json")
	s := &VocabularyStore{path: path, entries: []VocabularyEntry{}}
	s.Add(VocabularyEntry{ID: "k1", Term: "alpha", Definition: "第一", Phonetic: "eɪlfə"})
	s.Add(VocabularyEntry{ID: "k2", Term: "beta", Definition: "第二", Phonetic: "ˈbiːtə"})
	if !s.HasTerm("alpha") {
		t.Fatal("seed term missing")
	}

	swapRenameFile(t, func(oldpath, newpath string) error {
		return os.ErrPermission
	})

	err := s.Clear()
	if err == nil {
		t.Fatal("Clear returned nil error when save failed")
	}
	if s.Count() != 2 || !s.HasTerm("alpha") || !s.HasTerm("beta") {
		t.Fatalf("memory not restored after failed Clear: count=%d entries=%+v", s.Count(), s.List())
	}
	if s.LastSaveError() == nil {
		t.Fatal("LastSaveError lost the failed save")
	}
}

func TestHomeErrorTextAndWordDetailErrRenderWithRetry(t *testing.T) {
	newConfiguredApp := func() *app {
		a := newTestApp()
		a.store.Update(func(c *Config) {
			c.AIEnabled = true
			c.AIProvider = "magpie"
		})
		return a
	}

	renderSplit := func(a *app) *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			applyTheme(c, "")
			a.renderTranslateSplitView(c, c.Theme(), a.store.Get())
		}, 960, 760)
		tt.Frame()
		return tt
	}
	renderStudio := func(a *app, mode string) *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			applyTheme(c, "")
			a.renderStudioVerticalView(c, c.Theme(), a.store.Get(), mode)
		}, 960, 760)
		tt.Frame()
		return tt
	}
	renderDict := func(a *app) *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			applyTheme(c, "")
			a.renderDictSplitView(c, c.Theme(), a.store.Get())
		}, 1120, 800)
		tt.Frame()
		return tt
	}

	t.Run("translate errText", func(t *testing.T) {
		a := newConfiguredApp()
		a.home.tab = "translate"
		a.home.input = "hello world"
		a.home.source = "hello world"
		a.home.errText = "翻译服务连接超时 429"
		tt := renderSplit(a)
		if !tt.HasText("翻译服务连接超时 429") || !tt.HasText("重试") {
			t.Fatalf("translate errText or retry missing: %v", tt.Texts())
		}
		if tt.HasText("这次没有取到译文，换一段文字或点「翻译」再试一次。") {
			t.Fatalf("stale hint pointing to non-existent button still rendered: %v", tt.Texts())
		}
	})

	t.Run("grammar errText", func(t *testing.T) {
		a := newConfiguredApp()
		a.home.tab = "grammar"
		a.home.input = "Only then did she realize it."
		a.home.source = a.home.input
		a.home.errText = "句法分析接口返回 502"
		tt := renderStudio(a, "grammar")
		if !tt.HasText("句法分析接口返回 502") || !tt.HasText("重试") {
			t.Fatalf("grammar errText or retry missing: %v", tt.Texts())
		}
	})

	t.Run("writing save error with result present", func(t *testing.T) {
		a := newConfiguredApp()
		a.home.tab = "writing"
		a.home.input = "I am agree."
		a.home.source = "I am agree."
		a.home.writingResult = &ImproveWritingResult{Improved: "I agree.", Summary: "简洁表达"}
		a.home.errText = "保存失败：磁盘写入被拒绝"
		a.home.errKind = "saveWriting"
		tt := renderStudio(a, "writing")
		if !tt.HasText("保存失败：磁盘写入被拒绝") || !tt.HasText("重试") {
			t.Fatalf("writing save error or retry missing: %v", tt.Texts())
		}
	})

	t.Run("translate wordDetailErr with retry button", func(t *testing.T) {
		a := newConfiguredApp()
		a.home.tab = "translate"
		a.home.input = "serendipity"
		a.home.source = "serendipity"
		a.home.target = "机缘巧合"
		a.home.dict = &YoudaoDict{UKPhone: "ˌserənˈdɪpəti", Explains: []string{"n. 机缘巧合"}}
		a.home.wordDetailErr = "AI 详释请求超时"
		tt := renderSplit(a)
		if !tt.HasText("AI 详释请求超时") {
			t.Fatalf("wordDetailErr missing in translate card: %v", tt.Texts())
		}
		if _, ok := tt.Find("重试"); !ok {
			t.Fatalf("retry button not clickable in translate card: %v", tt.Texts())
		}
	})

	t.Run("dict pane wordDetailErr with retry", func(t *testing.T) {
		a := newConfiguredApp()
		a.home.dictQuery = "serendipity"
		a.home.dictSelected = "serendipity"
		a.home.source = "serendipity"
		a.home.wordDetailErr = "详释服务连接失败"
		tt := renderDict(a)
		if !tt.HasText("详释服务连接失败") {
			t.Fatalf("wordDetailErr missing in dict pane: %v", tt.Texts())
		}
		if _, ok := tt.Find("重试"); !ok {
			t.Fatalf("retry button missing for dict wordDetailErr: %v", tt.Texts())
		}
	})

	t.Run("dict pane errText with retry", func(t *testing.T) {
		a := newConfiguredApp()
		a.home.dictQuery = "zzqqxx"
		a.home.dictSelected = "zzqqxx"
		a.home.source = "zzqqxx"
		a.home.errText = "在线词典查询失败"
		tt := renderDict(a)
		if !tt.HasText("在线词典查询失败") {
			t.Fatalf("errText missing in dict pane: %v", tt.Texts())
		}
		if _, ok := tt.Find("重试"); !ok {
			t.Fatalf("retry button missing for dict errText: %v", tt.Texts())
		}
	})
}

func TestHomeWritingOriginSnapshotSurvivesReplaceAndUndoWindow(t *testing.T) {
	origDraft := "I am very agree with your plan."
	improved := "I strongly agree with your plan."
	payload := `{"setting":"通用","annotations":[],"improved":"` + improved + `","summary":"ok"}`
	encPayload, _ := json.Marshal(payload)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}]}\n\n", encPayload)
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	nb := &NotebookStore{entries: []NotebookEntry{}}
	oldNb := globalNotebookStore
	globalNotebookStore = nb
	t.Cleanup(func() { globalNotebookStore = oldNb })

	a := newTestApp()
	a.cache = newQueryCache("")
	a.store.Update(func(c *Config) {
		c.AIEnabled = true
		c.AIProvider = "custom"
		c.AIURL = srv.URL + "/v1"
		c.AIModel = "test-model"
		c.AIKey = "sk-test"
	})
	a.home.tab = "writing"
	a.home.input = origDraft
	a.home.source = origDraft

	a.homeRunWriting(origDraft, true)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		done := a.home.writingResult != nil && !a.home.aiBusy
		a.mu.Unlock()
		if done {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	a.mu.Lock()
	gotOriginAfterRun, runErr := a.home.writingOriginSource, a.home.errText
	a.mu.Unlock()
	if gotOriginAfterRun != origDraft {
		t.Fatalf("writingOriginSource after polish = %q, want %q (err=%q)", gotOriginAfterRun, origDraft, runErr)
	}

	render := func() *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			applyTheme(c, "")
			a.renderStudioVerticalView(c, c.Theme(), a.store.Get(), "writing")
		}, 1080, 1000)
		tt.Frame()
		return tt
	}

	tt := render()
	beforeClick := time.Now()
	if err := tt.Click("原地替换"); err != nil {
		t.Fatalf("click 原地替换 failed: %v, texts=%v", err, tt.Texts())
	}
	tt.Frame()
	afterClick := time.Now()

	a.mu.Lock()
	gotInput, gotSource := a.home.input, a.home.source
	gotOrigin, gotUndoOrig := a.home.writingOriginSource, a.home.writingUndoOrig
	until := a.home.writingUndoUntil
	a.mu.Unlock()

	if gotInput != improved || gotSource != improved {
		t.Fatalf("in-place replace did not update input/source: %q / %q", gotInput, gotSource)
	}
	if gotOrigin != origDraft || gotUndoOrig != origDraft {
		t.Fatalf("replace polluted origin snapshot: writingOriginSource=%q undoOrig=%q", gotOrigin, gotUndoOrig)
	}
	if until.Before(beforeClick.Add(writingUndoWindow)) || until.After(afterClick.Add(writingUndoWindow+time.Second)) {
		t.Fatalf("undo window is not 10s: until=%v before=%v", until, beforeClick)
	}

	ttUndo := render()
	if !ttUndo.HasText("撤销") {
		t.Fatalf("undo bar missing after replace: %v", ttUndo.Texts())
	}

	a.mu.Lock()
	a.home.writingUndoOrig = ""
	a.home.writingUndoUntil = time.Time{}
	a.mu.Unlock()

	a.homeSaveWriting()
	saveDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(saveDeadline) && nb.Count() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if !nb.Contains("writing", origDraft) || nb.Contains("writing", improved) {
		t.Fatalf("saved note Source not original draft: orig=%v improved=%v", nb.Contains("writing", origDraft), nb.Contains("writing", improved))
	}
}

func TestHomeDirtyInputKeepsResultAndShowsUpdateBanner(t *testing.T) {
	const banner = "原文已修改 · 点此或 Enter 更新"
	renderTranslate := func(a *app) *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			applyTheme(c, "")
			a.renderTranslateSplitView(c, c.Theme(), a.store.Get())
		}, 960, 760)
		tt.Frame()
		return tt
	}
	renderStudio := func(a *app, mode string) *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			applyTheme(c, "")
			a.renderStudioVerticalView(c, c.Theme(), a.store.Get(), mode)
		}, 960, 760)
		tt.Frame()
		return tt
	}

	t.Run("translate keeps previous result when dirty and updates on banner click", func(t *testing.T) {
		a := newTestApp()
		a.cache = newQueryCache("")
		a.home.tab = "translate"
		a.home.input = "Hello world"
		a.home.source = "Hello world"
		a.home.target = "你好，世界"
		a.home.engine = "微软"

		ttClean := renderTranslate(a)
		if !ttClean.HasText("你好，世界") || ttClean.HasText(banner) {
			t.Fatalf("clean state unexpected: %v", ttClean.Texts())
		}

		newInput := "Hello world, edited"
		a.home.input = newInput
		ttDirty := renderTranslate(a)
		if !ttDirty.HasText("你好，世界") {
			t.Fatalf("previous translation lost when input became dirty: %v", ttDirty.Texts())
		}
		if !ttDirty.HasText(banner) {
			t.Fatalf("dirty banner missing: %v", ttDirty.Texts())
		}

		cfg := a.store.Get()
		from, to := homeTranslateLangs(cfg, newInput, a.home.sourceLang)
		mode := normalizeLayoutMode(cfg.LayoutMode)
		key := translationCacheKey(cfg.EngineMode, from, to, mode, false, newInput)
		a.ensureCache().putTranslation(key, cachedTranslation{Target: "编辑后的新译文", Engine: "缓存", Detected: "en"})

		if err := ttDirty.Click(banner); err != nil {
			t.Fatalf("click dirty banner failed: %v", err)
		}
		ttDirty.Frame()
		a.mu.Lock()
		gotSource, gotTarget := a.home.source, a.home.target
		a.mu.Unlock()
		if gotSource != newInput || gotTarget != "编辑后的新译文" {
			t.Fatalf("dirty banner click did not refresh result: source=%q target=%q", gotSource, gotTarget)
		}
		ttAfter := renderTranslate(a)
		if !ttAfter.HasText("编辑后的新译文") || ttAfter.HasText(banner) {
			t.Fatalf("updated result not rendered cleanly: %v", ttAfter.Texts())
		}

		a.home.input = ""
		ttNoInput := renderTranslate(a)
		if ttNoInput.HasText("编辑后的新译文") || ttNoInput.HasText(banner) {
			t.Fatalf("empty input should fall back to empty state: %v", ttNoInput.Texts())
		}

		a.homeClear()
		ttCleared := renderTranslate(a)
		if ttCleared.HasText("编辑后的新译文") || ttCleared.HasText(banner) {
			t.Fatalf("cleared workbench still shows old result or dirty banner: %v", ttCleared.Texts())
		}
	})

	t.Run("writing dirty keeps result and shows banner", func(t *testing.T) {
		a := newTestApp()
		a.home.tab = "writing"
		a.home.source = "I am agree."
		a.home.input = "I am agree with you."
		a.home.writingResult = &ImproveWritingResult{Improved: "I agree.", Summary: "ok"}
		tt := renderStudio(a, "writing")
		if !tt.HasText("I agree.") || !tt.HasText(banner) {
			t.Fatalf("writing dirty state lost result or banner: %v", tt.Texts())
		}
	})

	t.Run("grammar dirty keeps result and shows banner", func(t *testing.T) {
		a := newTestApp()
		a.home.tab = "grammar"
		a.home.source = "Only then did she realize."
		a.home.input = "Only then did she realize the truth."
		a.home.aiText = "主干是 she realized，句首为倒装结构"
		tt := renderStudio(a, "grammar")
		if !strings.Contains(strings.Join(tt.Texts(), ""), "倒装结构") || !tt.HasText(banner) {
			t.Fatalf("grammar dirty state lost result or banner: %v", tt.Texts())
		}
	})
}

func TestHomeSaveWritingFailureRetryOnlyRetriesSave(t *testing.T) {
	var aiHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aiHits.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"{}\"},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	failNB := &NotebookStore{path: filepath.Join(blocker, "nested", "notebook.json"), entries: []NotebookEntry{}}
	oldNB := globalNotebookStore
	globalNotebookStore = failNB
	t.Cleanup(func() { globalNotebookStore = oldNB })

	origDraft := "I am very agree with your plan."
	improved := "I strongly agree with your plan."
	a := newTestApp()
	a.store.Update(func(c *Config) {
		c.AIEnabled = true
		c.AIProvider = "custom"
		c.AIURL = srv.URL + "/v1"
		c.AIModel = "test-model"
		c.AIKey = "sk-test"
	})
	a.home.tab = "writing"
	a.home.input = improved
	a.home.source = improved
	a.home.writingOriginSource = origDraft
	a.home.writingResult = &ImproveWritingResult{Improved: improved, Summary: "ok"}
	a.home.gen = 3

	a.homeSaveWriting()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		msg, kind := a.home.errText, a.home.errKind
		a.mu.Unlock()
		if msg != "" && kind == "saveWriting" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.mu.Lock()
	errText, errKind, savedFlag := a.home.errText, a.home.errKind, a.home.writingSaved
	a.mu.Unlock()
	if errText == "" || errKind != "saveWriting" || savedFlag {
		t.Fatalf("save failure state wrong: errText=%q errKind=%q writingSaved=%v", errText, errKind, savedFlag)
	}

	goodNB := &NotebookStore{entries: []NotebookEntry{}}
	globalNotebookStore = goodNB

	render := func() *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			applyTheme(c, "")
			a.renderStudioVerticalView(c, c.Theme(), a.store.Get(), "writing")
		}, 1080, 900)
		tt.Frame()
		return tt
	}
	tt := render()
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("click 重试 failed: %v, texts=%v", err, tt.Texts())
	}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		msg, saved := a.home.errText, a.home.writingSaved
		a.mu.Unlock()
		if msg == "" && saved && goodNB.Count() == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	a.mu.Lock()
	resAfter := a.home.writingResult
	msgAfter := a.home.errText
	a.mu.Unlock()
	if aiHits.Load() != 0 {
		t.Fatalf("retry on save error triggered %d AI requests, want 0", aiHits.Load())
	}
	if resAfter == nil || resAfter.Improved != improved {
		t.Fatalf("retry reset or replaced writingResult: %+v", resAfter)
	}
	if msgAfter != "" || !goodNB.Contains("writing", origDraft) || goodNB.Count() != 1 {
		t.Fatalf("retry did not complete save cleanly: err=%q count=%d", msgAfter, goodNB.Count())
	}
	if render().HasText("保存失败") {
		t.Fatal("save error banner still visible after successful retry")
	}
}

func TestHomeWritingUndoClickRestoresDraftAndHitHeight(t *testing.T) {
	origDraft := "I am very agree with your plan."
	improved := "I strongly agree with your plan."
	a := newTestApp()
	a.home.tab = "writing"
	a.home.input = origDraft
	a.home.source = origDraft
	a.home.writingOriginSource = origDraft
	a.home.writingResult = &ImproveWritingResult{Improved: improved, Summary: "ok"}

	render := func() *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			applyTheme(c, "")
			a.renderStudioVerticalView(c, c.Theme(), a.store.Get(), "writing")
		}, 1080, 1000)
		tt.Frame()
		return tt
	}

	tt := render()
	if err := tt.Click("原地替换"); err != nil {
		t.Fatalf("click 原地替换 failed: %v", err)
	}
	if a.home.input != improved || a.home.writingUndoOrig != origDraft {
		t.Fatalf("in-place replace state wrong: input=%q undoOrig=%q", a.home.input, a.home.writingUndoOrig)
	}

	ttU := render()
	if _, ok := ttU.Find("撤销"); !ok {
		t.Fatalf("撤销 button not found: %v", ttU.Texts())
	}
	if err := ttU.Click("撤销"); err != nil {
		t.Fatalf("click 撤销 failed: %v", err)
	}
	ttU.Frame()
	if a.home.input != origDraft || a.home.source != origDraft {
		t.Fatalf("undo did not restore draft: input=%q source=%q", a.home.input, a.home.source)
	}

	for _, dy := range []float32{-12.5, 12.5} {
		if err := render().Click("原地替换"); err != nil {
			t.Fatalf("re-apply replace failed: %v", err)
		}
		ttE := render()
		r, ok := ttE.Find("撤销")
		if !ok || r.W <= 0 || r.H <= 0 {
			t.Fatalf("undo label rect invalid: %+v ok=%v", r, ok)
		}
		ttE.ClickAt(r.X+r.W/2, r.Y+r.H/2+dy)
		ttE.Frame()
		if a.home.input != origDraft {
			t.Fatalf("undo button hit area too small (height <28 check dy=%v failed): input=%q", dy, a.home.input)
		}
	}
}
