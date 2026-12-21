package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

const maxTranslateHistoryEntries = 100

type TranslateHistoryEntry struct {
	ID         string    `json:"id"`
	Source     string    `json:"source"`
	Target     string    `json:"target"`
	SourceLang string    `json:"source_lang"`
	TargetLang string    `json:"target_lang"`
	Engine     string    `json:"engine"`
	CreatedAt  time.Time `json:"created_at"`
}

type TranslateHistoryStore struct {
	mu          sync.RWMutex
	path        string
	entries     []TranslateHistoryEntry
	saveMu      sync.Mutex
	lastSaveErr error
	seq         atomic.Uint64
}

var (
	globalTranslateHistoryStore *TranslateHistoryStore
	globalTranslateHistoryOnce  sync.Once
)

func GetTranslateHistoryStore() *TranslateHistoryStore {
	globalTranslateHistoryOnce.Do(func() {
		globalTranslateHistoryStore = newTranslateHistoryStore(defaultTranslateHistoryPath())
	})
	return globalTranslateHistoryStore
}

func defaultTranslateHistoryPath() string {
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		return filepath.Join(dir, "translate_history.json")
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, appName, "translate_history.json")
	}
	return "translate_history.json"
}

func newTranslateHistoryStore(path string) *TranslateHistoryStore {
	s := &TranslateHistoryStore{
		path:    path,
		entries: []TranslateHistoryEntry{},
	}
	s.load()
	return s
}

func (s *TranslateHistoryStore) load() {
	if s.path == "" {
		return
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var entries []TranslateHistoryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		log.Printf("fastDictionary: failed to parse translate_history.json: %v", err)
		recovery := s.path + ".corrupt"
		if _, statErr := os.Stat(recovery); os.IsNotExist(statErr) {
			if writeErr := os.WriteFile(recovery, data, 0o600); writeErr != nil {
				log.Printf("fastDictionary: could not keep corrupt translate history copy: %v", writeErr)
			}
		}
		if bak, bakErr := os.ReadFile(s.path + ".bak"); bakErr == nil && len(bak) > 0 {
			bak = bytes.TrimPrefix(bak, []byte{0xEF, 0xBB, 0xBF})
			var recovered []TranslateHistoryEntry
			if err := json.Unmarshal(bak, &recovered); err == nil {
				s.mu.Lock()
				s.entries = recovered
				s.mu.Unlock()
			}
		}
		return
	}
	if len(entries) > maxTranslateHistoryEntries {
		entries = entries[:maxTranslateHistoryEntries]
	}
	s.mu.Lock()
	s.entries = entries
	s.mu.Unlock()
}

func (s *TranslateHistoryStore) save() error {
	if s.path == "" {
		return nil
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	s.mu.RLock()
	entries := make([]TranslateHistoryEntry, len(s.entries))
	copy(entries, s.entries)
	s.mu.RUnlock()

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		s.mu.Lock()
		s.lastSaveErr = err
		s.mu.Unlock()
		log.Printf("fastDictionary: failed to marshal translate history: %v", err)
		return err
	}
	if err := atomicWriteFile(s.path, data, atomicWriteOptions{retries: 5, backup: true}); err != nil {
		s.mu.Lock()
		s.lastSaveErr = err
		s.mu.Unlock()
		log.Printf("fastDictionary: failed to save translate_history.json: %v", err)
		return err
	}
	s.mu.Lock()
	s.lastSaveErr = nil
	s.mu.Unlock()
	return nil
}

func (s *TranslateHistoryStore) LastSaveError() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastSaveErr
}

func (s *TranslateHistoryStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.entries)
}

func (s *TranslateHistoryStore) Filter(query string) []TranslateHistoryEntry {
	q := strings.ToLower(strings.TrimSpace(query))
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]TranslateHistoryEntry, 0, len(s.entries))
	for _, e := range s.entries {
		if q != "" &&
			!strings.Contains(strings.ToLower(e.Source), q) &&
			!strings.Contains(strings.ToLower(e.Target), q) &&
			!strings.Contains(strings.ToLower(e.Engine), q) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func (s *TranslateHistoryStore) Record(entry TranslateHistoryEntry) {
	entry.Source = strings.TrimSpace(entry.Source)
	entry.Target = strings.TrimSpace(entry.Target)
	if entry.Source == "" || entry.Target == "" {
		return
	}
	if entry.SourceLang == "" {
		entry.SourceLang = "auto"
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now()
	}
	if entry.ID == "" {
		entry.ID = fmt.Sprintf("th-%d-%d", entry.CreatedAt.UnixNano(), s.seq.Add(1))
	}

	s.mu.Lock()
	filtered := make([]TranslateHistoryEntry, 0, len(s.entries)+1)
	filtered = append(filtered, entry)
	for _, existing := range s.entries {
		if strings.EqualFold(existing.Source, entry.Source) &&
			existing.TargetLang == entry.TargetLang &&
			existing.Engine == entry.Engine {
			continue
		}
		filtered = append(filtered, existing)
		if len(filtered) >= maxTranslateHistoryEntries {
			break
		}
	}
	s.entries = filtered
	s.mu.Unlock()
	_ = s.save()
}

func (s *TranslateHistoryStore) Delete(id string) {
	if id == "" {
		return
	}
	s.mu.Lock()
	next := make([]TranslateHistoryEntry, 0, len(s.entries))
	changed := false
	for _, e := range s.entries {
		if e.ID == id {
			changed = true
			continue
		}
		next = append(next, e)
	}
	if changed {
		s.entries = next
	}
	s.mu.Unlock()
	if changed {
		_ = s.save()
	}
}

func (s *TranslateHistoryStore) Clear() {
	s.mu.Lock()
	if len(s.entries) == 0 {
		s.mu.Unlock()
		return
	}
	s.entries = []TranslateHistoryEntry{}
	s.mu.Unlock()
	_ = s.save()
}

func formatHistoryTime(ts, now time.Time) string {
	if ts.IsZero() {
		return ""
	}
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	ts = ts.In(loc)
	y1, m1, d1 := ts.Date()
	y2, m2, d2 := now.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return ts.Format("15:04")
	}
	todayStart := time.Date(y2, m2, d2, 0, 0, 0, 0, loc)
	yesterdayStart := todayStart.AddDate(0, 0, -1)
	if !ts.Before(yesterdayStart) && ts.Before(todayStart) {
		return "昨天"
	}
	return ts.Format("01-02")
}
