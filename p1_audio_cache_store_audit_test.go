package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAudioUsesCrossPlatformMyGoAudioAndCancelsInFlightRequest(t *testing.T) {
	src := readSourceFile(t, "audio.go")
	for _, want := range []string{`"github.com/egoist/mygo/audio"`, `_ "github.com/egoist/mygo/audio/mp3"`, "audio.OpenStream("} {
		if !strings.Contains(src, want) {
			t.Errorf("audio.go missing cross-platform mygo/audio wiring %q", want)
		}
	}
	for _, forbidden := range []string{`"golang.org/x/sys/windows"`, `"syscall"`, "winmm.dll", "mciSendStringW"} {
		if strings.Contains(src, forbidden) {
			t.Errorf("audio.go still depends on Windows-only %q", forbidden)
		}
	}
	playBody := sourceFuncBody(t, src, "func PlaySpeechLang(")
	for _, want := range []string{"stopMP3Playback()", "prevCancel()", "speakCancel = cancel"} {
		if !strings.Contains(playBody, want) {
			t.Errorf("PlaySpeechLang missing %q", want)
		}
	}
	stopBody := sourceFuncBody(t, src, "func stopAudio(")
	for _, want := range []string{"stopMP3Playback()", "prevCancel()"} {
		if !strings.Contains(stopBody, want) {
			t.Errorf("stopAudio missing %q", want)
		}
	}

	// Verify live cancellation of stored speakCancel on stopAudio.
	ctx, cancel := context.WithCancel(context.Background())
	speakMu.Lock()
	oldCancel := speakCancel
	speakCancel = cancel
	speakMu.Unlock()
	t.Cleanup(func() {
		if oldCancel != nil {
			oldCancel()
		}
	})
	stopAudio()
	select {
	case <-ctx.Done():
	default:
		t.Fatal("stopAudio did not cancel active speakCancel context")
	}
}

func TestVocabClearRecordsErrorLoadStripsBOMAndMergesContextTerm(t *testing.T) {
	// 1. Load strips UTF-8 BOM.
	dir := t.TempDir()
	bomPath := filepath.Join(dir, "vocab_bom.json")
	rawJSON := `[{"id":"v1","term":"alpha","definition":"first"}]`
	bomData := append([]byte{0xEF, 0xBB, 0xBF}, []byte(rawJSON)...)
	if err := os.WriteFile(bomPath, bomData, 0o644); err != nil {
		t.Fatalf("write bom file: %v", err)
	}
	loaded := &VocabularyStore{path: bomPath, entries: []VocabularyEntry{}}
	loaded.load()
	if loaded.Count() != 1 || loaded.List()[0].Term != "alpha" {
		t.Fatalf("VocabularyStore.load failed on UTF-8 BOM file: count=%d", loaded.Count())
	}

	// 2. Clear records LastSaveError on disk failure.
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	broken := &VocabularyStore{
		path:    filepath.Join(blocker, "nested", "vocab.json"),
		entries: []VocabularyEntry{{ID: "1", Term: "a"}},
	}
	if err := broken.Clear(); err == nil {
		t.Fatal("Clear on broken path should return error")
	}
	if broken.LastSaveError() == nil {
		t.Fatal("Clear failed to record LastSaveError via saveOrLog")
	}

	// 3. Unique IDs under tight loop + ContextTerm preserved across Add / AddBatch.
	mem := newMemoryVocabularyStore()
	ids := make(map[string]bool)
	for i := 0; i < 50; i++ {
		id := nextVocabID()
		if ids[id] {
			t.Fatalf("duplicate vocab ID generated: %s", id)
		}
		ids[id] = true
	}
	mem.Add(VocabularyEntry{
		Term:       "seize",
		Phonetic:   "/siːz/",
		Difficulty: "B2",
		Context:    "They are seizing the moment.",
	})
	mem.Add(VocabularyEntry{
		Term:        "seize",
		Phonetic:    "/siːz/",
		Difficulty:  "B2",
		Context:     "They are seizing the moment.",
		ContextTerm: "seizing",
	})
	if got := mem.List()[0].ContextTerm; got != "seizing" {
		t.Fatalf("Add merge dropped ContextTerm: got %q, want %q", got, "seizing")
	}

	n := mem.AddBatch([]VocabularyEntry{
		{Term: "batchA", Context: "ctxA", ContextTerm: "batchedA"},
		{Term: "batchA", Context: "ctxA", Definition: "defA"},
		{Term: "batchB", Definition: "defB"},
	})
	if n != 2 {
		t.Fatalf("AddBatch intra-batch dedupe count = %d, want 2", n)
	}
	list := mem.List()
	if list[0].Term != "batchB" || list[1].Term != "batchA" || list[1].ContextTerm != "batchedA" || list[1].Definition != "defA" {
		t.Fatalf("unexpected AddBatch order/merge result: %+v", list)
	}
}

func TestVocabExportCSVAndAnkiCheckFlushAndCloseErrors(t *testing.T) {
	src := readSourceFile(t, "vocabulary.go")
	csvBody := sourceFuncBody(t, src, "func (s *VocabularyStore) ExportCSV(")
	if strings.Contains(csvBody, "defer w.Flush()") {
		t.Fatal("ExportCSV still uses silent defer w.Flush() instead of checking w.Error()")
	}
	for _, want := range []string{"w.Flush()", "w.Error()"} {
		if !strings.Contains(csvBody, want) {
			t.Errorf("ExportCSV missing %q", want)
		}
	}
	if !strings.Contains(csvBody, "atomicWriteFile(") && !strings.Contains(csvBody, "f.Close()") {
		t.Error("ExportCSV should write atomically or check f.Close()")
	}
	ankiBody := sourceFuncBody(t, src, "func (s *VocabularyStore) ExportAnki(")
	if !strings.Contains(ankiBody, "atomicWriteFile(") && !strings.Contains(ankiBody, "closeErr := f.Close()") {
		t.Error("ExportAnki should write atomically or explicitly check f.Close() error")
	}
}

func TestEdgeTTSRetriesOnceOn401AndValidatesRegionAndCryptoRand(t *testing.T) {
	if !isValidEdgeTTSRegion("eastus") || !isValidEdgeTTSRegion("china-east-2") {
		t.Fatal("valid Edge TTS regions were rejected")
	}
	for _, bad := range []string{"", "east.us", "east/us", "EASTUS", "-bad", "bad-", "a@b", strings.Repeat("a", 40)} {
		if isValidEdgeTTSRegion(bad) {
			t.Errorf("invalid region %q was accepted", bad)
		}
	}

	// Ensure consecutive randomHexID calls never collide.
	seen := make(map[string]bool)
	for i := 0; i < 32; i++ {
		id := randomHexID(16)
		if len(id) != 32 || seen[id] {
			t.Fatalf("invalid or colliding randomHexID: %q", id)
		}
		seen[id] = true
	}

	// Simulate stale token returning 401 on first request, then succeeding on retry.
	var authCalls atomic.Int32
	var synthCalls atomic.Int32
	audioPayload := bytes.Repeat([]byte{0xFF, 0xFB, 0x90, 0x64}, 400) // 1600 bytes

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := synthCalls.Add(1)
		if r.Header.Get("Authorization") == "stale-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if n < 2 || r.Header.Get("Authorization") != "fresh-token" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(audioPayload)
	}))
	defer srv.Close()

	oldFetchAuth := edgeTTSFetchAuthFunc
	oldEndpoint := edgeTTSSynthEndpoint
	edgeTTSMu.Lock()
	oldAuth := edgeTTSAuth_
	oldGen := edgeTTSAuthGen
	edgeTTSAuth_ = edgeTTSAuth{token: "stale-token", region: "eastus", expiresAt: time.Now().Add(time.Hour)}
	edgeTTSAuthGen++
	edgeTTSMu.Unlock()
	t.Cleanup(func() {
		edgeTTSFetchAuthFunc = oldFetchAuth
		edgeTTSSynthEndpoint = oldEndpoint
		edgeTTSMu.Lock()
		edgeTTSAuth_ = oldAuth
		edgeTTSAuthGen = oldGen
		edgeTTSMu.Unlock()
	})

	edgeTTSFetchAuthFunc = func(ctx context.Context) (edgeTTSAuth, error) {
		authCalls.Add(1)
		return edgeTTSAuth{token: "fresh-token", region: "eastus", expiresAt: time.Now().Add(time.Hour)}, nil
	}
	edgeTTSSynthEndpoint = func(region string) string {
		return srv.URL
	}

	uniqueText := fmt.Sprintf("retry-test-%d", time.Now().UnixNano())
	p, err := fetchEdgeTTSFormat(context.Background(), uniqueText, "en-US-AriaNeural", edgeTTSFormat)
	if err != nil {
		t.Fatalf("fetchEdgeTTSFormat failed to recover after 401: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(p) })
	if authCalls.Load() != 1 {
		t.Fatalf("auth refresh calls = %d, want 1", authCalls.Load())
	}
	if synthCalls.Load() != 2 {
		t.Fatalf("synth calls = %d, want 2 (1 rejected + 1 retry)", synthCalls.Load())
	}
}

func TestNotebookKindCountsNormalizesKindAndGeneratesUniqueIDs(t *testing.T) {
	s := newMemoryNotebookStore()
	s.entries = []NotebookEntry{
		{ID: "1", Kind: "Writing", Source: "a"},
		{ID: "2", Kind: " writing ", Source: "b"},
		{ID: "3", Kind: "Grammar", Source: "c"},
		{ID: "4", Kind: "", Source: "d"},
	}
	all, gr, wr := s.KindCounts()
	if all != 4 || gr != 2 || wr != 2 {
		t.Fatalf("KindCounts = %d/%d/%d, want 4/2/2", all, gr, wr)
	}

	seen := make(map[string]bool)
	for i := 0; i < 50; i++ {
		id := nextNotebookID()
		if seen[id] {
			t.Fatalf("duplicate notebook ID: %s", id)
		}
		seen[id] = true
	}
}

func TestQueryCachePromotesHitsForTrueLRUAndReconcilesOrphansOnLoad(t *testing.T) {
	// 1. Read hit promotes key so it is NOT evicted first.
	qc := newQueryCache("")
	for i := 0; i < queryCacheLimit; i++ {
		qc.putAI(fmt.Sprintf("k-%02d", i), fmt.Sprintf("v-%02d", i))
	}
	// Access oldest key k-00 -> should promote to MRU.
	if got := qc.getAI("k-00"); got != "v-00" {
		t.Fatalf("getAI(k-00) = %q, want v-00", got)
	}
	// Insert one more key -> k-01 should be evicted, k-00 must survive.
	qc.putAI("k-new", "v-new")
	if got := qc.getAI("k-00"); got != "v-00" {
		t.Fatal("hot key k-00 was evicted despite recent read hit (not true LRU)")
	}
	if got := qc.getAI("k-01"); got != "" {
		t.Fatalf("cold key k-01 survived eviction: %q", got)
	}

	// 2. load() reconciles orphan map keys, duplicate/missing order entries, and trims > queryCacheLimit.
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	aiMap := make(map[string]string, queryCacheLimit+10)
	for i := 0; i < queryCacheLimit+10; i++ {
		aiMap[fmt.Sprintf("item-%03d", i)] = "val"
	}
	payload := map[string]any{
		"ai":       aiMap,
		"ai_order": []string{"ghost-key", "item-000", "item-000"},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal test cache: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write test cache: %v", err)
	}

	reloaded := newQueryCache(path)
	if got := reloaded.aiCount(); got != queryCacheLimit {
		t.Fatalf("reloaded aiCount = %d, want %d after load reconciliation", got, queryCacheLimit)
	}
	if len(reloaded.AIOrder) != queryCacheLimit {
		t.Fatalf("reloaded AIOrder len = %d, want %d", len(reloaded.AIOrder), queryCacheLimit)
	}
	for _, k := range reloaded.AIOrder {
		if _, ok := reloaded.AI[k]; !ok {
			t.Fatalf("reloaded AIOrder contains missing key %q", k)
		}
	}
}
