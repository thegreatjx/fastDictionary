package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestExportHTMLAllCatsValidJSONAndEscapesDifficultyClass(t *testing.T) {
	dir := t.TempDir()

	// Empty store: allCats must be valid JSON [] (not `let allCats = ;`).
	emptyStore := &VocabularyStore{
		path:    filepath.Join(dir, "empty_vocab.json"),
		entries: []VocabularyEntry{},
	}
	emptyPath, err := emptyStore.ExportHTML()
	if err != nil {
		t.Fatalf("ExportHTML(empty): %v", err)
	}
	emptyRaw, err := os.ReadFile(emptyPath)
	if err != nil {
		t.Fatalf("read empty html: %v", err)
	}
	if !strings.Contains(string(emptyRaw), "let allCats = [];") {
		t.Fatalf("empty ExportHTML did not emit valid JSON array for allCats")
	}

	// Populated store with hostile Difficulty containing quotes/XSS payload.
	store := &VocabularyStore{
		path: filepath.Join(dir, "vocab.json"),
		entries: []VocabularyEntry{
			{
				ID:         "1",
				Term:       "serendipity",
				Difficulty: `B2" onmouseover="alert(1)`,
				Source:     "dict",
				CreatedAt:  time.Now(),
			},
			{
				ID:        "2",
				Term:      "Although it rained, we went out.",
				Source:    "grammar",
				CreatedAt: time.Now(),
			},
		},
	}
	htmlPath, err := store.ExportHTML()
	if err != nil {
		t.Fatalf("ExportHTML: %v", err)
	}
	raw, err := os.ReadFile(htmlPath)
	if err != nil {
		t.Fatalf("read exported html: %v", err)
	}
	page := string(raw)

	const marker = "let allCats = "
	idx := strings.Index(page, marker)
	if idx < 0 {
		t.Fatal("missing let allCats = in exported HTML")
	}
	lineEnd := strings.Index(page[idx:], ";\n")
	if lineEnd < 0 {
		t.Fatal("unterminated let allCats statement")
	}
	jsonPart := page[idx+len(marker) : idx+lineEnd]
	var cats []string
	if err := json.Unmarshal([]byte(jsonPart), &cats); err != nil {
		t.Fatalf("allCats is not valid JSON (%q): %v", jsonPart, err)
	}
	if len(cats) != 2 || cats[0] != "words" || cats[1] != "sentences" {
		t.Fatalf("allCats = %v, want [words sentences]", cats)
	}
	if strings.Contains(page, `onmouseover="alert(1)`) {
		t.Fatal("ExportHTML allowed unescaped attribute injection via Difficulty class")
	}

	// Verify Anki export also blocks attribute injection via Difficulty.
	_, back, _, _ := formatAnkiCard(store.entries[0])
	if strings.Contains(back, `onmouseover="alert(1)`) {
		t.Fatal("formatAnkiCard allowed attribute injection via Difficulty class")
	}
}

func TestBuildSAPICommandUsesStdinAndEnvWithoutScriptInterpolation(t *testing.T) {
	hostileText := "Japan’s don‘t $(Start-Process calc); 'hello'"
	hostileLang := "en'$(calc)"

	cmd := buildSAPICommand(hostileText, hostileLang, 35)
	joinedArgs := strings.Join(cmd.Args, " ")
	for _, forbidden := range []string{"Japan", "Start-Process", "calc", "hello"} {
		if strings.Contains(joinedArgs, forbidden) {
			t.Fatalf("user text/lang leaked into PowerShell -Command args (%q): %s", forbidden, joinedArgs)
		}
	}
	if !strings.Contains(joinedArgs, "[regex]::Escape") {
		t.Fatal("SAPI PowerShell script should escape $want with [regex]::Escape")
	}
	if !strings.Contains(joinedArgs, "$s.Volume") {
		t.Fatal("SAPI PowerShell script must apply volume from FD_SAPI_VOLUME")
	}

	b64Bytes, err := io.ReadAll(cmd.Stdin)
	if err != nil {
		t.Fatalf("read cmd.Stdin: %v", err)
	}
	decoded, err := base64.StdEncoding.DecodeString(string(b64Bytes))
	if err != nil {
		t.Fatalf("decode base64 stdin: %v", err)
	}
	if string(decoded) != hostileText {
		t.Fatalf("decoded stdin = %q, want %q", string(decoded), hostileText)
	}

	hasVol, hasLang := false, false
	for _, kv := range cmd.Env {
		if kv == "FD_SAPI_VOLUME=35" {
			hasVol = true
		}
		if strings.HasPrefix(kv, "FD_SAPI_LANG=") {
			hasLang = true
		}
	}
	if !hasVol || !hasLang {
		t.Fatalf("missing expected env vars: hasVol=%v hasLang=%v", hasVol, hasLang)
	}
}

func TestVocabAndNotebookSaveLockOrderingPreventsStaleOverwrite(t *testing.T) {
	for _, tc := range []struct {
		file string
		sig  string
	}{
		{file: "vocabulary.go", sig: "func (s *VocabularyStore) save() error"},
		{file: "notebook_store.go", sig: "func (s *NotebookStore) save() error"},
	} {
		src := readSourceFile(t, tc.file)
		body := sourceFuncBody(t, src, tc.sig)
		saveLock := strings.Index(body, "s.saveMu.Lock()")
		readLock := strings.Index(body, "s.mu.RLock()")
		if saveLock < 0 || readLock < 0 || saveLock > readLock {
			t.Fatalf("%s: %s must acquire s.saveMu.Lock() BEFORE s.mu.RLock() snapshot (saveLock=%d readLock=%d)",
				tc.file, tc.sig, saveLock, readLock)
		}
	}

	dir := t.TempDir()
	vs := &VocabularyStore{path: filepath.Join(dir, "vocab.json"), entries: []VocabularyEntry{}}
	ns := &NotebookStore{path: filepath.Join(dir, "notebook.json"), entries: []NotebookEntry{}}

	const workers = 16
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		i := i
		wg.Add(2)
		go func() {
			defer wg.Done()
			vs.Add(VocabularyEntry{
				ID:         fmt.Sprintf("v-%d", i),
				Term:       fmt.Sprintf("term_%d", i),
				Phonetic:   "/t/",
				Difficulty: "B1",
				Definition: "def",
			})
		}()
		go func() {
			defer wg.Done()
			ns.Add(NotebookEntry{
				ID:     fmt.Sprintf("n-%d", i),
				Kind:   "grammar",
				Source: fmt.Sprintf("Sentence number %d.", i),
			})
		}()
	}
	wg.Wait()

	reloadedV := &VocabularyStore{path: vs.path, entries: []VocabularyEntry{}}
	reloadedV.load()
	if got := reloadedV.Count(); got != workers {
		t.Fatalf("reloaded VocabularyStore count = %d, want %d (concurrent save overwrote disk with stale snapshot)", got, workers)
	}

	reloadedN := &NotebookStore{path: ns.path, entries: []NotebookEntry{}}
	reloadedN.load()
	if got := reloadedN.Count(); got != workers {
		t.Fatalf("reloaded NotebookStore count = %d, want %d (concurrent save overwrote disk with stale snapshot)", got, workers)
	}
}

func TestAudioDownloadsUseUniquePartTempAndLimitSize(t *testing.T) {
	audioSrc := readSourceFile(t, "audio.go")
	youdaoBody := sourceFuncBody(t, audioSrc, "func FetchYoudaoAudio(")
	for _, want := range []string{"os.CreateTemp(", ".part", "io.LimitReader(", "maxAudioDownloadBytes", "n < 1024"} {
		if !strings.Contains(youdaoBody, want) {
			t.Errorf("FetchYoudaoAudio missing %q", want)
		}
	}
	if strings.Contains(youdaoBody, `tmp := path + ".part"`) {
		t.Error("FetchYoudaoAudio still uses shared fixed .part temp filename")
	}

	ttsSrc := readSourceFile(t, "tts.go")
	ttsBody := sourceFuncBody(t, ttsSrc, "func fetchEdgeTTSFormat(")
	for _, want := range []string{"os.CreateTemp(", ".part", "io.LimitReader(", "maxAudioDownloadBytes", "os.Remove(tmp)"} {
		if !strings.Contains(ttsBody, want) {
			t.Errorf("fetchEdgeTTSFormat missing %q", want)
		}
	}
	if strings.Contains(ttsBody, `tmp := path + ".part"`) {
		t.Error("fetchEdgeTTSFormat still uses shared fixed .part temp filename")
	}
}

func TestQueryCacheConcurrentPersistAsyncAndFlushNoRace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "query_cache.json")
	qc := newQueryCache(path)
	qc.persistDelay = 2 * time.Millisecond

	var wg sync.WaitGroup
	for w := 0; w < 6; w++ {
		w := w
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				key := fmt.Sprintf("k-%d-%d", w, i)
				qc.putTranslation(key, cachedTranslation{Target: "ok", Engine: "微软"})
				if i%5 == 0 {
					qc.flush()
				}
			}
		}()
	}
	wg.Wait()
	qc.putTranslation("final-key", cachedTranslation{Target: "final-val", Engine: "微软"})
	qc.flush()

	reloaded := newQueryCache(path)
	if tr, ok := reloaded.getTranslation("final-key"); !ok || tr.Target != "final-val" {
		t.Fatalf("final-key missing after concurrent persist/flush: ok=%v tr=%+v", ok, tr)
	}
}
