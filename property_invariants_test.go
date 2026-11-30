package main

import (
	"math/rand"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/quick"
	"time"

	"github.com/egoist/mygo/transfer"
)

func TestPropertyBoundedLRUInvariants(t *testing.T) {
	prop := func(seed int64, rawLimit uint8) bool {
		limit := int(rawLimit%16) + 1
		rng := rand.New(rand.NewSource(seed))
		var m map[string]int
		var order []string
		keys := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r"}
		for step := 0; step < 60; step++ {
			k := keys[rng.Intn(len(keys))]
			switch rng.Intn(4) {
			case 0, 1:
				putBoundedLRU(&m, &order, k, step, limit)
			case 2:
				if _, ok := m[k]; ok {
					touchLRU(&order, k)
				}
			case 3:
				order = append(order, "ghost", k)
				reconcileBoundedLRU(&m, &order, limit)
			}
			if len(m) > limit || len(order) > limit || len(m) != len(order) {
				return false
			}
			seen := make(map[string]struct{}, len(order))
			for _, okKey := range order {
				if _, dup := seen[okKey]; dup {
					return false
				}
				if _, exists := m[okKey]; !exists {
					return false
				}
				seen[okKey] = struct{}{}
			}
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyCacheSnapshotIsolatesPointers(t *testing.T) {
	qc := newQueryCache("")
	orig := cachedTranslation{
		Target: "你好",
		Dict: &YoudaoDict{
			UKPhone:  "həˈləʊ",
			Explains: []string{"n. 问候"},
		},
	}
	qc.putTranslation("k1", orig)
	snap := qc.snapshotForPersist()

	orig.Dict.UKPhone = "mutated"
	orig.Dict.Explains[0] = "mutated"
	got, ok := qc.getTranslation("k1")
	if !ok {
		t.Fatal("missing cached translation")
	}
	got.Dict.UKPhone = "mutated-again"

	if snap.Translations["k1"].Dict.UKPhone != "həˈləʊ" || snap.Translations["k1"].Dict.Explains[0] != "n. 问候" {
		t.Fatalf("snapshot aliased mutable Dict pointer: %+v", snap.Translations["k1"].Dict)
	}
}

func TestPropertyClipboardTransactionAtMostOnce(t *testing.T) {
	prop := func(ops []uint8) bool {
		calls := 0
		tx := &clipboardTransaction{
			snapshot:  transfer.Data{},
			previous:  "prev",
			restoreFn: func(transfer.Data, string) { calls++ },
		}
		canceled := false
		for _, op := range ops {
			if op%2 == 0 {
				tx.cancel()
				canceled = true
			} else {
				tx.restore()
			}
		}
		if canceled && calls > 1 {
			return false
		}
		return calls <= 1
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyConfigMigrationIdempotent(t *testing.T) {
	for _, seed := range []Config{{}, DefaultConfig()} {
		cfg := seed
		_ = ensureDefaultActions(&cfg)
		if changed := ensureDefaultActions(&cfg); changed {
			t.Fatalf("second ensureDefaultActions unexpectedly mutated config")
		}
	}
}

func TestPropertyVocabStoreIndexAndDedupeInvariants(t *testing.T) {
	terms := []string{"alpha", "Alpha", "beta", "gamma", "delta", "中文词", "epsilon"}
	contexts := []string{"", "ctx-1", "ctx-2"}
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		store := newMemoryVocabularyStore()
		for step := 0; step < 50; step++ {
			switch rng.Intn(5) {
			case 0, 1:
				store.Add(VocabularyEntry{
					Term:       terms[rng.Intn(len(terms))],
					Phonetic:   "/p/",
					Difficulty: "B1",
					Context:    contexts[rng.Intn(len(contexts))],
					Definition: "def",
				})
			case 2:
				batch := make([]VocabularyEntry, 1+rng.Intn(4))
				for i := range batch {
					batch[i] = VocabularyEntry{
						Term:       terms[rng.Intn(len(terms))],
						Context:    contexts[rng.Intn(len(contexts))],
						Definition: "batch-def",
					}
				}
				store.AddBatch(batch)
			case 3:
				list := store.List()
				if len(list) > 0 {
					store.Delete(list[rng.Intn(len(list))].ID)
				}
			case 4:
				if rng.Intn(6) == 0 {
					_ = store.Clear()
				} else {
					list := store.List()
					if len(list) > 0 {
						store.RemoveIDs([]string{list[0].ID, "nonexistent"})
					}
				}
			}

			// Verify structural & reverse-offset index invariants.
			store.mu.RLock()
			n := len(store.entries)
			seenIDs := make(map[string]struct{}, n)
			for _, e := range store.entries {
				if e.ID == "" || e.CreatedAt.IsZero() || e.ReviewDueAt.IsZero() {
					store.mu.RUnlock()
					return false
				}
				if _, dup := seenIDs[e.ID]; dup {
					store.mu.RUnlock()
					return false
				}
				seenIDs[e.ID] = struct{}{}
			}
			if store.byTerm != nil {
				if store.byTermLen != n {
					store.mu.RUnlock()
					return false
				}
				indexed := 0
				for k, revList := range store.byTerm {
					for _, rev := range revList {
						i := n - 1 - rev
						if i < 0 || i >= n || strings.ToLower(store.entries[i].Term) != k {
							store.mu.RUnlock()
							return false
						}
						indexed++
					}
				}
				if indexed != n {
					store.mu.RUnlock()
					return false
				}
			}
			store.mu.RUnlock()
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 150}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyVocabExportImportBOMAndCSVEscape(t *testing.T) {
	dir := t.TempDir()
	store := newMemoryVocabularyStore()
	seed := []VocabularyEntry{
		{Term: "serendipity", Definition: "意外发现珍奇事物的本领", Context: "pure serendipity", Source: "dict"},
		{Term: "ephemeral", Definition: "短暂的", Context: "ephemeral beauty", Source: "dict"},
		{Term: "=SUM(A1)", Definition: "+formula", Context: "-dash", Source: "@at"},
	}
	store.AddBatch(seed)

	csvPath := filepath.Join(dir, "vocab.csv")
	if err := store.ExportCSV(csvPath); err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	importedCSV := newMemoryVocabularyStore()
	n, err := importedCSV.ImportFile(csvPath)
	if err != nil || n != len(seed) {
		t.Fatalf("ImportCSV(BOM) got n=%d err=%v, want n=%d", n, err, len(seed))
	}

	jsonPath := filepath.Join(dir, "vocab.json")
	if err := store.ExportJSON(jsonPath); err != nil {
		t.Fatalf("ExportJSON: %v", err)
	}
	importedJSON := newMemoryVocabularyStore()
	n2, err := importedJSON.ImportFile(jsonPath)
	if err != nil || n2 != len(seed) {
		t.Fatalf("ImportJSON got n=%d err=%v, want n=%d", n2, err, len(seed))
	}

	prop := func(s string) bool {
		esc := escapeCSVFormula(s)
		if s == "" {
			return esc == ""
		}
		switch s[0] {
		case '=', '+', '-', '@', '\t', '\r':
			return strings.HasPrefix(esc, "'") && esc[1:] == s
		default:
			return esc == s
		}
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyCaptureStrategyRoundTripAndTotal(t *testing.T) {
	prop := func(raw string) bool {
		s := parseCaptureStrategy(raw)
		if parseCaptureStrategy(s.String()) != s {
			return false
		}
		tryUIA, allowCopy := s.capturePlan()
		return tryUIA || allowCopy
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyAIPassPhaseConsistency(t *testing.T) {
	modes := []popupMode{modeTranslate, modeGrammar, modeDictionary, modeWriting}
	texts := []string{"", "plain prose response", `{"term":"hello"}`, "```json\n{\"a\":1}\n```"}
	for _, m := range modes {
		for _, busy := range []bool{false, true} {
			for _, txt := range texts {
				for _, ready := range []bool{false, true} {
					snap := snapshot{mode: m, aiBusy: busy, aiText: txt}
					if ready {
						snap.grammarResult = &SentenceAnalysisResult{}
						snap.dictResult = &DictionaryResult{}
						snap.writingResult = &ImproveWritingResult{}
					}
					phase := classifyAIView(snap)
					if phase.String() == "unknown" {
						t.Fatalf("unknown phase for %+v", snap)
					}
					if cardReadyForMode(snap) {
						if phase != aiPassStructured {
							t.Fatalf("ready card must be aiPassStructured, got %v", phase)
						}
						continue
					}
					if busy && phase != aiPassStreaming {
						t.Fatalf("busy without ready card must be aiPassStreaming, got %v", phase)
					}
					if !busy && txt == "" && phase != aiPassIdle {
						t.Fatalf("idle state must be aiPassIdle, got %v", phase)
					}
				}
			}
		}
	}
}

func TestPropertyTranslateLangsNeverSameSourceAndTarget(t *testing.T) {
	langs := []string{"", "zh-Hans", "en", "ja", "ko", "fr"}
	samples := []string{"hello", "你好世界", "こんにちは", "안녕하세요", "mixed 中文 and English text", "12345"}
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		cfg := DefaultConfig()
		cfg.TargetLang = langs[rng.Intn(len(langs))]
		cfg.SecondLang = langs[rng.Intn(len(langs))]
		txt := samples[rng.Intn(len(samples))]
		from, to := translateLangs(cfg, txt)
		if to == "" {
			return false
		}
		if from != "" && sameLang(from, to) {
			return false
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyEngineBreakerRaceAndThreshold(t *testing.T) {
	b := &engineBreaker{until: map[string]time.Time{}, fails: map[string]int{}}
	engines := []string{"google", "microsoft", "youdao", "bing"}

	// Deterministic threshold invariant: 1 fail never opens; ok immediately closes.
	b.fail("google")
	if b.open("google") {
		t.Fatal("single fail must not open breaker")
	}
	b.fail("google")
	if !b.open("google") {
		t.Fatal("two consecutive fails must open breaker")
	}
	b.ok("google")
	if b.open("google") {
		t.Fatal("ok() must immediately close breaker")
	}

	// Concurrent stress under -race.
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			rng := rand.New(rand.NewSource(int64(id + 1)))
			for step := 0; step < 100; step++ {
				eng := engines[rng.Intn(len(engines))]
				switch rng.Intn(4) {
				case 0:
					b.fail(eng)
				case 1:
					b.ok(eng)
				case 2:
					_ = b.allow(eng)
				case 3:
					_ = b.health(eng)
				}
			}
		}(g)
	}
	wg.Wait()
}

func TestPropertyQueryCacheConcurrentLRUInvariants(t *testing.T) {
	qc := newQueryCache("")
	keys := []string{"k1", "k2", "k3", "k4", "k5", "k6", "k7", "k8"}
	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			rng := rand.New(rand.NewSource(int64(id + 42)))
			for step := 0; step < 80; step++ {
				k := keys[rng.Intn(len(keys))]
				switch rng.Intn(3) {
				case 0:
					qc.putTranslation(k, cachedTranslation{
						Target: "val",
						Dict:   &YoudaoDict{UKPhone: "p", Explains: []string{"e"}},
					})
				case 1:
					_, _ = qc.getTranslation(k)
				case 2:
					_ = qc.snapshotForPersist()
				}
			}
		}(g)
	}
	wg.Wait()

	qc.mu.Lock()
	defer qc.mu.Unlock()
	if len(qc.Translations) != len(qc.TransOrder) {
		t.Fatalf("LRU drift: map=%d order=%d", len(qc.Translations), len(qc.TransOrder))
	}
}
