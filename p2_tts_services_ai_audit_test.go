package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestIsWordAndYoudaoAudioLangGuard(t *testing.T) {
	for _, bad := range []string{"", "---", "'", "-'", "   "} {
		if isWord(bad) {
			t.Errorf("isWord(%q) = true, want false", bad)
		}
	}
	for _, good := range []string{"hello", "don't", "well-known", "A"} {
		if !isWord(good) {
			t.Errorf("isWord(%q) = false, want true", good)
		}
	}
	if shouldUseYoudaoAudio("bonjour", "fr") {
		t.Fatal("shouldUseYoudaoAudio accepted French word")
	}
	if shouldUseYoudaoAudio("danke", "de-DE") {
		t.Fatal("shouldUseYoudaoAudio accepted German word")
	}
	if !shouldUseYoudaoAudio("hello", "") || !shouldUseYoudaoAudio("hello", "en-US") {
		t.Fatal("shouldUseYoudaoAudio rejected English word")
	}
}

func TestPruneAudioCacheDirRemovesStalePartsExpiredAndExcessFiles(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	writeAged := func(name string, age time.Duration) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("data"), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		mt := now.Add(-age)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatalf("chtimes %s: %v", name, err)
		}
		return p
	}

	stalePart := writeAged("a.mp3.1.part", 30*time.Minute)
	freshPart := writeAged("b.mp3.2.part", 2*time.Minute)
	expiredMP3 := writeAged("old.mp3", 10*24*time.Hour)
	excessMP3 := writeAged("c1.mp3", 3*time.Hour)
	keep2 := writeAged("c2.mp3", 2*time.Hour)
	keep1 := writeAged("c3.mp3", 1*time.Hour)

	pruneAudioCacheDir(dir, 2, 7*24*time.Hour, now)

	for _, gone := range []string{stalePart, expiredMP3, excessMP3} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("expected %s to be pruned", filepath.Base(gone))
		}
	}
	for _, stay := range []string{freshPart, keep1, keep2} {
		if _, err := os.Stat(stay); err != nil {
			t.Errorf("expected %s to remain: %v", filepath.Base(stay), err)
		}
	}
}

func TestPlaySpeechLangReturnsEarlyWhenMuted(t *testing.T) {
	oldStore := activeStore
	s := newMemoryStore()
	s.Update(func(c *Config) { c.AudioVolume = 0 })
	activeStore = s
	t.Cleanup(func() { activeStore = oldStore })

	PlaySpeechLang("hello", "en", true)

	speakMu.Lock()
	activeCancel := speakCancel
	speakMu.Unlock()
	if activeCancel != nil {
		t.Fatal("expected muted PlaySpeechLang to leave no active speakCancel")
	}
}

func TestPinnedTranslateRaceDoesNotTripBreakerOnCanceledContext(t *testing.T) {
	old := breakers.Load()
	fresh := &engineBreaker{
		until:   map[string]time.Time{},
		fails:   map[string]int{},
		lastErr: map[string]string{},
	}
	breakers.Store(fresh)
	t.Cleanup(func() { breakers.Store(old) })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for i := 0; i < breakerThreshold+2; i++ {
		_ = TranslateRace(ctx, "hello", "en", "zh-Hans", "microsoft")
	}
	if fresh.open("microsoft") {
		t.Fatal("canceled context tripped pinned microsoft circuit breaker")
	}
}

func TestStreamAISurfacesNonSSEJSONErrorBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, `{"error":{"message":"insufficient quota for sk-secret-xyz"}}`)
	}))
	defer srv.Close()

	conn := aiConn{
		Provider: "custom",
		Endpoint: srv.URL + "/v1",
		Model:    "gpt-test",
		Key:      "sk-secret-xyz",
	}
	_, err := StreamAI(context.Background(), conn, "sys", "hi", "", nil)
	if err == nil {
		t.Fatal("expected error for non-SSE JSON error body")
	}
	msg := err.Error()
	if !strings.Contains(msg, "insufficient quota") {
		t.Fatalf("expected underlying API error message, got %q", msg)
	}
	if strings.Contains(msg, "sk-secret-xyz") {
		t.Fatalf("API key leaked in error message: %q", msg)
	}
}

func TestFetchAvailableModelsTrimsReasoningLevelsKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"data":[{"id":" models/o3-mini ","reasoning_levels":["low","high"]}]}`)
	}))
	defer srv.Close()

	modelEfforts.Lock()
	oldMap := modelEfforts.m
	modelEfforts.m = nil
	modelEfforts.Unlock()
	t.Cleanup(func() {
		modelEfforts.Lock()
		modelEfforts.m = oldMap
		modelEfforts.Unlock()
	})

	conn := aiConn{Provider: "magpie", Endpoint: srv.URL + "/v1"}
	models, err := FetchAvailableModels(context.Background(), conn)
	if err != nil {
		t.Fatalf("FetchAvailableModels error: %v", err)
	}
	if len(models) != 1 || models[0] != "o3-mini" {
		t.Fatalf("models = %v, want [o3-mini]", models)
	}
	modelEfforts.RLock()
	levels := modelEfforts.m["o3-mini"]
	modelEfforts.RUnlock()
	if len(levels) != 2 || levels[0] != "low" || levels[1] != "high" {
		t.Fatalf("reasoning levels for o3-mini = %v, want [low high]", levels)
	}
}

func TestCheckUpdatesAsyncAtomicallyGuardsConcurrentCalls(t *testing.T) {
	a := newTestApp()
	gate := make(chan struct{})
	var calls atomic.Int32
	oldCheck := checkForUpdate
	checkForUpdate = func(ctx context.Context, client *http.Client) (releaseInfo, error) {
		calls.Add(1)
		<-gate
		return releaseInfo{TagName: "v" + appVersion}, nil
	}
	t.Cleanup(func() { checkForUpdate = oldCheck })

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a.checkUpdatesAsync()
		}()
	}
	wg.Wait()
	close(gate)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if checking, _, _, _ := a.updateSnapshot(); !checking {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("checkForUpdate calls = %d, want 1", got)
	}
}

func TestShouldIgnoreSelectionUsesInjectedForegroundApp(t *testing.T) {
	a := newTestApp()
	a.foregroundApp = func() string { return "snipaste.exe" }
	if ignored, reason := a.shouldIgnoreSelection(""); !ignored || !strings.HasPrefix(reason, "blocked-foreground:") {
		t.Fatalf("expected injected snipaste.exe to be blocked, got ignored=%v reason=%q", ignored, reason)
	}
	a.foregroundApp = func() string { return "chrome.exe" }
	if ignored, reason := a.shouldIgnoreSelection(""); ignored {
		t.Fatalf("expected injected chrome.exe to pass, got ignored=%v reason=%q", ignored, reason)
	}
}
