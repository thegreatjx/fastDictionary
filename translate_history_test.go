package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTranslateHistoryStore_LifecycleAndDedupe(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "translate_history.json")
	s := newTranslateHistoryStore(path)

	t1 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)
	s.Record(TranslateHistoryEntry{Source: "hello", Target: "你好", SourceLang: "en", TargetLang: "zh-Hans", Engine: "微软", CreatedAt: t1})
	s.Record(TranslateHistoryEntry{Source: "world", Target: "世界", SourceLang: "en", TargetLang: "zh-Hans", Engine: "有道", CreatedAt: t1.Add(time.Minute)})
	s.Record(TranslateHistoryEntry{Source: "Hello", Target: "您好", SourceLang: "en", TargetLang: "zh-Hans", Engine: "微软", CreatedAt: t1.Add(2 * time.Minute)})

	rows := s.Filter("")
	if len(rows) != 2 {
		t.Fatalf("expected 2 deduped rows, got %d", len(rows))
	}
	if rows[0].Target != "您好" || rows[1].Source != "world" {
		t.Fatalf("unexpected ordering/content: %+v", rows)
	}
	if filtered := s.Filter("有道"); len(filtered) != 1 || filtered[0].Source != "world" {
		t.Fatalf("filter by engine failed: %+v", filtered)
	}

	reloaded := newTranslateHistoryStore(path)
	if reloaded.Count() != 2 {
		t.Fatalf("reloaded count = %d, want 2", reloaded.Count())
	}

	reloaded.Delete(rows[0].ID)
	if reloaded.Count() != 1 {
		t.Fatalf("count after delete = %d, want 1", reloaded.Count())
	}
	reloaded.Clear()
	if reloaded.Count() != 0 {
		t.Fatalf("count after clear = %d, want 0", reloaded.Count())
	}
}

func TestTranslateHistoryStore_CapAndCorruptRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "translate_history.json")
	s := newTranslateHistoryStore(path)

	for i := 0; i < maxTranslateHistoryEntries+15; i++ {
		s.Record(TranslateHistoryEntry{
			Source:     fmt.Sprintf("sentence %d", i),
			Target:     fmt.Sprintf("句子 %d", i),
			SourceLang: "en",
			TargetLang: "zh-Hans",
			Engine:     "微软",
		})
	}
	if got := s.Count(); got != maxTranslateHistoryEntries {
		t.Fatalf("count = %d, want cap %d", got, maxTranslateHistoryEntries)
	}
	if got := s.Filter("")[0].Source; got != fmt.Sprintf("sentence %d", maxTranslateHistoryEntries+14) {
		t.Fatalf("newest entry = %q", got)
	}

	if err := os.WriteFile(path, []byte("{corrupt"), 0o644); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}
	recovered := newTranslateHistoryStore(path)
	if recovered.Count() != maxTranslateHistoryEntries {
		t.Fatalf("backup recovery count = %d, want %d", recovered.Count(), maxTranslateHistoryEntries)
	}
}
