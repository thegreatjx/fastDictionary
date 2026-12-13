package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

type VocabularyEntry struct {
	ID                 string    `json:"id"`
	Term               string    `json:"term"`
	Phonetic           string    `json:"phonetic"`
	PartOfSpeech       string    `json:"part_of_speech"`
	Definition         string    `json:"definition"`
	Context            string    `json:"context"`
	ContextTerm        string    `json:"context_term"`
	ContextTranslation string    `json:"context_translation"`
	MemoryTips         string    `json:"memory_tips"`
	Difficulty         string    `json:"difficulty"`
	Source             string    `json:"source"`
	CreatedAt          time.Time `json:"created_at"`
	ReviewDueAt        time.Time `json:"review_due_at"`
	ReviewIntervalDays int       `json:"review_interval_days"`
	ReviewCount        int       `json:"review_count"`
	ReviewStability    float64   `json:"review_stability,omitempty"`
	ReviewDifficulty   float64   `json:"review_difficulty,omitempty"`
	ReviewLapses       int       `json:"review_lapses,omitempty"`
}

type VocabularyStore struct {
	mu          sync.RWMutex
	path        string
	entries     []VocabularyEntry
	byTerm      map[string][]int
	byTermLen   int
	saveMu      sync.Mutex
	lastSaveErr error
	version     atomic.Uint64
	dueCacheMu  sync.Mutex
	dueCacheVer uint64
	dueCacheMin int64
	dueCacheVal int
}

func (s *VocabularyStore) Version() uint64 {
	return s.version.Load()
}

func (s *VocabularyStore) HasTerm(term string) bool {
	key := strings.ToLower(strings.TrimSpace(term))
	if key == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureTermIndexLocked()
	return len(s.byTerm[key]) > 0
}

func (s *VocabularyStore) DueCountCached(now time.Time) int {
	ver := s.version.Load()
	minBucket := now.Unix() / 60
	s.dueCacheMu.Lock()
	if s.dueCacheVer == ver && s.dueCacheMin == minBucket {
		v := s.dueCacheVal
		s.dueCacheMu.Unlock()
		return v
	}
	s.dueCacheMu.Unlock()

	v := s.DueCount(now)
	s.dueCacheMu.Lock()
	if s.version.Load() == ver && ver >= s.dueCacheVer {
		s.dueCacheVer = ver
		s.dueCacheMin = minBucket
		s.dueCacheVal = v
	}
	s.dueCacheMu.Unlock()
	return v
}

var (
	globalVocabStore *VocabularyStore
	globalVocabOnce  sync.Once
)

func GetVocabularyStore() *VocabularyStore {
	globalVocabOnce.Do(func() {
		globalVocabStore = newVocabularyStore()
	})
	return globalVocabStore
}

func defaultVocabPath() string {
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		return filepath.Join(dir, "vocabulary.json")
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		for _, legacy := range legacyDataDirs {
			p := filepath.Join(appData, legacy, "vocabulary.json")
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		return filepath.Join(appData, appName, "vocabulary.json")
	}
	return "vocabulary.json"
}

func newVocabularyStore() *VocabularyStore {
	s := &VocabularyStore{
		path:    defaultVocabPath(),
		entries: []VocabularyEntry{},
	}
	s.load()
	return s
}

func newMemoryVocabularyStore() *VocabularyStore {
	return &VocabularyStore{
		path:    "",
		entries: []VocabularyEntry{},
	}
}

func (s *VocabularyStore) load() {
	if s.path == "" {
		return
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var entries []VocabularyEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		log.Printf("fastDictionary: failed to parse vocabulary.json: %v", err)
		recovery := s.path + ".corrupt"
		if _, statErr := os.Stat(recovery); os.IsNotExist(statErr) {
			if writeErr := os.WriteFile(recovery, data, 0o644); writeErr != nil {
				log.Printf("fastDictionary: could not keep a copy of the damaged vocabulary: %v", writeErr)
			} else {
				log.Printf("fastDictionary: damaged vocabulary kept at %s; repair or delete the original file to reset", recovery)
			}
		}
		if bak, bakErr := os.ReadFile(s.path + ".bak"); bakErr == nil && len(bak) > 0 {
			bak = bytes.TrimPrefix(bak, []byte{0xEF, 0xBB, 0xBF})
			var recovered []VocabularyEntry
			if err := json.Unmarshal(bak, &recovered); err == nil {
				s.mu.Lock()
				s.entries = recovered
				s.mu.Unlock()
				log.Printf("fastDictionary: recovered %d vocabulary entries from %s.bak", len(recovered), s.path)
			}
		}
		return
	}
	s.mu.Lock()
	s.entries = entries
	s.mu.Unlock()
}

func (s *VocabularyStore) save() error {
	if s.path == "" {
		return nil
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	s.mu.RLock()
	entries := make([]VocabularyEntry, len(s.entries))
	copy(entries, s.entries)
	path := s.path
	s.mu.RUnlock()

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	err = atomicWriteFile(path, data, atomicWriteOptions{retries: 6, backup: true})
	s.mu.Lock()
	s.lastSaveErr = err
	s.mu.Unlock()
	return err
}

var vocabIDSeq atomic.Int64

func nextVocabID() string {
	return fmt.Sprintf("vocab_%d_%d", time.Now().UnixNano(), vocabIDSeq.Add(1))
}

func mergeVocabEntryFields(existing *VocabularyEntry, e VocabularyEntry) {
	if e.Phonetic != "" {
		existing.Phonetic = e.Phonetic
	}
	if e.Difficulty != "" {
		existing.Difficulty = e.Difficulty
	}
	if e.PartOfSpeech != "" {
		existing.PartOfSpeech = e.PartOfSpeech
	}
	if e.Definition != "" {
		existing.Definition = e.Definition
	}
	if e.Context != "" {
		existing.Context = e.Context
	}
	if e.ContextTerm != "" {
		existing.ContextTerm = e.ContextTerm
	}
	if e.ContextTranslation != "" {
		existing.ContextTranslation = e.ContextTranslation
	}
	if e.MemoryTips != "" {
		existing.MemoryTips = e.MemoryTips
	}
	if e.Source != "" {
		existing.Source = e.Source
	}
}

func (s *VocabularyStore) ensureTermIndexLocked() {
	if s.byTerm != nil && s.byTermLen == len(s.entries) {
		return
	}
	n := len(s.entries)
	idx := make(map[string][]int, n)
	for i := range s.entries {
		k := strings.ToLower(strings.TrimSpace(s.entries[i].Term))
		idx[k] = append(idx[k], n-1-i)
	}
	s.byTerm = idx
	s.byTermLen = n
}

func (s *VocabularyStore) Add(e VocabularyEntry) bool {
	if (e.Phonetic == "" || e.Difficulty == "") && isWord(e.Term) {
		EnrichVocabularyEntry(&e)
	}
	_, _, _ = s.addEntry(e)
	return true
}

func (s *VocabularyStore) AddLocal(e VocabularyEntry) (id string, created bool, prev VocabularyEntry) {
	return s.addEntry(e)
}

func (s *VocabularyStore) addEntry(e VocabularyEntry) (id string, created bool, prev VocabularyEntry) {
	e.Term = strings.TrimSpace(e.Term)
	s.mu.Lock()
	if e.ID == "" {
		e.ID = nextVocabID()
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now()
	}
	if e.ReviewDueAt.IsZero() {
		e.ReviewDueAt = e.CreatedAt
	}

	s.ensureTermIndexLocked()
	key := strings.ToLower(strings.TrimSpace(e.Term))
	n := len(s.entries)
	if revList := s.byTerm[key]; len(revList) > 0 {
		for _, rev := range revList {
			i := n - 1 - rev
			if i < 0 || i >= n {
				continue
			}
			existing := s.entries[i]
			if strings.EqualFold(strings.TrimSpace(existing.Term), e.Term) && (existing.Context == "" || e.Context == "" || existing.Context == e.Context) {
				prev = existing
				mergeVocabEntryFields(&existing, e)
				s.entries[i] = existing
				s.version.Add(1)
				s.mu.Unlock()
				s.saveOrLog()
				return existing.ID, false, prev
			}
		}
	}

	s.entries = append(s.entries, VocabularyEntry{})
	copy(s.entries[1:], s.entries[:n])
	s.entries[0] = e
	s.byTerm[key] = append([]int{n}, s.byTerm[key]...)
	s.byTermLen = len(s.entries)
	s.version.Add(1)
	s.mu.Unlock()
	s.saveOrLog()
	return e.ID, true, VocabularyEntry{}
}

func (s *VocabularyStore) DeleteByTerm(term string) bool {
	key := strings.ToLower(strings.TrimSpace(term))
	if key == "" {
		return false
	}
	s.mu.Lock()
	found := false
	newEntries := make([]VocabularyEntry, 0, len(s.entries))
	for _, e := range s.entries {
		if strings.ToLower(strings.TrimSpace(e.Term)) == key {
			found = true
			continue
		}
		newEntries = append(newEntries, e)
	}
	if found {
		s.entries = newEntries
		s.byTerm = nil
		s.byTermLen = 0
		s.version.Add(1)
	}
	s.mu.Unlock()
	if found {
		s.saveOrLog()
	}
	return found
}

func (s *VocabularyStore) AddBatch(entries []VocabularyEntry) int {
	n, _ := s.addBatch(entries)
	return n
}

func (s *VocabularyStore) addBatch(entries []VocabularyEntry) (int, error) {
	if len(entries) == 0 {
		return 0, nil
	}
	s.mu.Lock()
	s.ensureTermIndexLocked()
	added := 0
	prepended := make([]VocabularyEntry, 0, len(entries))
	prepIdx := make(map[string][]int, len(entries))
	n := len(s.entries)
	for _, e := range entries {
		if e.ID == "" {
			e.ID = nextVocabID()
		}
		if e.CreatedAt.IsZero() {
			e.CreatedAt = time.Now()
		}
		if e.ReviewDueAt.IsZero() {
			e.ReviewDueAt = e.CreatedAt
		}
		key := strings.ToLower(strings.TrimSpace(e.Term))
		merged := false
		for _, pi := range prepIdx[key] {
			if strings.EqualFold(strings.TrimSpace(prepended[pi].Term), strings.TrimSpace(e.Term)) && (prepended[pi].Context == "" || e.Context == "" || prepended[pi].Context == e.Context) {
				mergeVocabEntryFields(&prepended[pi], e)
				merged = true
				break
			}
		}
		if !merged {
			for _, rev := range s.byTerm[key] {
				i := n - 1 - rev
				if i < 0 || i >= n {
					continue
				}
				existing := s.entries[i]
				if strings.EqualFold(strings.TrimSpace(existing.Term), strings.TrimSpace(e.Term)) && (existing.Context == "" || e.Context == "" || existing.Context == e.Context) {
					mergeVocabEntryFields(&existing, e)
					s.entries[i] = existing
					merged = true
					break
				}
			}
		}
		if !merged {
			prepIdx[key] = append(prepIdx[key], len(prepended))
			prepended = append(prepended, e)
			added++
		}
	}
	if len(prepended) > 0 {
		next := make([]VocabularyEntry, len(prepended)+len(s.entries))
		for i, item := range prepended {
			next[len(prepended)-1-i] = item
		}
		copy(next[len(prepended):], s.entries)
		s.entries = next
		s.byTerm = nil
		s.byTermLen = 0
	}
	s.version.Add(1)
	s.mu.Unlock()
	return added, s.saveOrLog()
}

func (s *VocabularyStore) List() []VocabularyEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]VocabularyEntry, len(s.entries))
	copy(out, s.entries)
	return out
}

func (s *VocabularyStore) Delete(id string) bool {
	s.mu.Lock()
	found := false
	newEntries := make([]VocabularyEntry, 0, len(s.entries))
	for _, e := range s.entries {
		if e.ID == id {
			found = true
			continue
		}
		newEntries = append(newEntries, e)
	}
	if found {
		s.entries = newEntries
		s.byTerm = nil
		s.byTermLen = 0
		s.version.Add(1)
	}
	s.mu.Unlock()

	if found {
		s.saveOrLog()
	}
	return found
}

func (s *VocabularyStore) RemoveIDs(ids []string) int {
	if s == nil || len(ids) == 0 {
		return 0
	}
	drop := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id != "" {
			drop[id] = true
		}
	}
	s.mu.Lock()
	removed := 0
	kept := make([]VocabularyEntry, 0, len(s.entries))
	for _, e := range s.entries {
		if drop[e.ID] {
			removed++
			continue
		}
		kept = append(kept, e)
	}
	if removed > 0 {
		s.entries = kept
		s.byTerm = nil
		s.byTermLen = 0
		s.version.Add(1)
	}
	s.mu.Unlock()
	if removed > 0 {
		s.saveOrLog()
	}
	return removed
}

func (s *VocabularyStore) Clear() error {
	s.mu.Lock()
	s.entries = []VocabularyEntry{}
	s.byTerm = nil
	s.byTermLen = 0
	s.version.Add(1)
	s.mu.Unlock()
	return s.saveOrLog()
}

func (s *VocabularyStore) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

func (s *VocabularyStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.entries)
}

func (s *VocabularyStore) Search(query string) []VocabularyEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if strings.TrimSpace(query) == "" {
		out := make([]VocabularyEntry, len(s.entries))
		copy(out, s.entries)
		return out
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var results []VocabularyEntry
	for _, e := range s.entries {
		if strings.Contains(strings.ToLower(e.Term), q) ||
			strings.Contains(strings.ToLower(e.Definition), q) ||
			strings.Contains(strings.ToLower(e.Context), q) ||
			strings.Contains(strings.ToLower(e.ContextTranslation), q) ||
			strings.Contains(strings.ToLower(e.MemoryTips), q) {
			results = append(results, e)
		}
	}
	return results
}

func escapeCSVFormula(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

func (s *VocabularyStore) ExportJSON(filePath string) error {
	s.mu.RLock()
	entries := make([]VocabularyEntry, len(s.entries))
	copy(entries, s.entries)
	s.mu.RUnlock()

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(filePath, data, atomicWriteOptions{retries: 3})
}

func (s *VocabularyStore) ExportCSV(filePath string) error {
	s.mu.RLock()
	entries := make([]VocabularyEntry, len(s.entries))
	copy(entries, s.entries)
	s.mu.RUnlock()

	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	w := csv.NewWriter(&buf)

	header := []string{
		"单词", "音标", "词性", "释义", "难度(CEFR)",
		"例句", "例句翻译", "记忆技巧", "分类", "添加时间",
	}
	if err := w.Write(header); err != nil {
		return err
	}

	for _, e := range entries {
		record := []string{
			escapeCSVFormula(e.Term),
			escapeCSVFormula(e.Phonetic),
			escapeCSVFormula(e.PartOfSpeech),
			escapeCSVFormula(e.Definition),
			escapeCSVFormula(e.Difficulty),
			escapeCSVFormula(e.Context),
			escapeCSVFormula(e.ContextTranslation),
			escapeCSVFormula(e.MemoryTips),
			escapeCSVFormula(e.Source),
			e.CreatedAt.Format("2006-01-02 15:04:05"),
		}
		if err := w.Write(record); err != nil {
			return err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	return atomicWriteFile(filePath, buf.Bytes(), atomicWriteOptions{retries: 3})
}

func (s *VocabularyStore) ExportAnki(filePath string) error {
	s.mu.RLock()
	entries := make([]VocabularyEntry, len(s.entries))
	copy(entries, s.entries)
	s.mu.RUnlock()

	var sb strings.Builder
	sb.WriteString("#separator:tab\n")
	sb.WriteString("#html:true\n")
	sb.WriteString("#tags column:4\n")

	cleanField := func(str string) string {
		str = strings.ReplaceAll(str, "\t", " ")
		str = strings.ReplaceAll(str, "\r\n", "<br>")
		str = strings.ReplaceAll(str, "\n", "<br>")
		str = strings.ReplaceAll(str, "\r", "<br>")
		return str
	}

	for _, e := range entries {
		front, back, term, tags := formatAnkiCard(e)
		row := fmt.Sprintf("%s\t%s\t%s\t%s\n", cleanField(front), cleanField(back), cleanField(term), cleanField(tags))
		sb.WriteString(row)
	}

	return atomicWriteFile(filePath, []byte(sb.String()), atomicWriteOptions{retries: 3})
}

func highlightTermInContext(ctx, term string) string {
	if term == "" || ctx == "" {
		return html.EscapeString(ctx)
	}
	lowerCtx := strings.ToLower(ctx)
	lowerTerm := strings.ToLower(term)
	idx := strings.Index(lowerCtx, lowerTerm)
	if idx == -1 {
		return html.EscapeString(ctx)
	}
	if len(lowerCtx) == len(ctx) && len(lowerTerm) == len(term) && idx+len(term) <= len(ctx) {
		part1 := html.EscapeString(ctx[:idx])
		part2 := html.EscapeString(ctx[idx : idx+len(term)])
		part3 := html.EscapeString(ctx[idx+len(term):])
		return part1 + `<b class="fd-hl">` + part2 + `</b>` + part3
	}
	rCtx := []rune(ctx)
	rLowerCtx := []rune(strings.ToLower(ctx))
	rLowerTerm := []rune(lowerTerm)
	if len(rLowerTerm) == 0 || len(rLowerCtx) < len(rLowerTerm) {
		return html.EscapeString(ctx)
	}
	matchStart := -1
	for i := 0; i <= len(rLowerCtx)-len(rLowerTerm); i++ {
		match := true
		for j := 0; j < len(rLowerTerm); j++ {
			if rLowerCtx[i+j] != rLowerTerm[j] {
				match = false
				break
			}
		}
		if match {
			matchStart = i
			break
		}
	}
	if matchStart == -1 || matchStart+len(rLowerTerm) > len(rCtx) {
		return html.EscapeString(ctx)
	}
	matchEnd := matchStart + len(rLowerTerm)
	part1 := html.EscapeString(string(rCtx[:matchStart]))
	part2 := html.EscapeString(string(rCtx[matchStart:matchEnd]))
	part3 := html.EscapeString(string(rCtx[matchEnd:]))
	return part1 + `<b class="fd-hl">` + part2 + `</b>` + part3
}

func formatAnkiCard(e VocabularyEntry) (front, back, term, tags string) {
	esc := html.EscapeString
	term = e.Term
	isWord := e.Source != "grammar" && e.Source != "writing" && len(strings.Fields(e.Term)) <= 2

	var fSb, bSb strings.Builder

	ankiStyle := `<style>` +
		`.fastdict-anki{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;font-size:15px;line-height:1.6;color:#0F172A;}` +
		`.fd-front{padding:18px 20px;text-align:center;}` +
		`.fd-back{padding:16px 18px;text-align:left;}` +
		`.fd-term{font-size:22px;font-weight:700;color:#1E293B;}` +
		`.fd-phonetic{font-size:14px;color:#64748B;margin-top:4px;}` +
		`.fd-pos{background:#EFF6FF;color:#2563EB;font-size:11px;font-weight:600;padding:2px 7px;border-radius:4px;margin-left:6px;}` +
		`.fd-badge{font-size:10px;font-weight:700;padding:2px 8px;border-radius:12px;margin-left:6px;text-transform:uppercase;}` +
		`.fd-badge-a1,.fd-badge-a2{background:#EEF4F1;color:#2F6F5E;}` +
		`.fd-badge-b1,.fd-badge-b2{background:#EFF6FF;color:#2563EB;}` +
		`.fd-badge-c1,.fd-badge-c2{background:#F3EEF7;color:#6B4A8A;}` +
		`.fd-header{display:flex;align-items:center;flex-wrap:wrap;gap:6px;}` +
		`.fd-divider{border:none;border-top:1px solid #E2E8F0;margin:12px 0;}` +
		`.fd-def{font-size:15px;font-weight:500;color:#0F172A;margin:8px 0;line-height:1.5;}` +
		`.fd-example-box{background:#F8FAFC;border:1px solid #E2E8F0;border-radius:8px;padding:10px 14px;margin-top:10px;}` +
		`.fd-en{font-size:13.5px;color:#1E293B;line-height:1.55;}` +
		`.fd-zh{font-size:12.5px;color:#64748B;margin-top:4px;line-height:1.5;}` +
		`.fd-hl{color:#2563EB;background:#DBEAFE;padding:0 4px;border-radius:3px;font-weight:700;}` +
		`.fd-tips-box{background:#F3F7FF;border:1px solid #DCE7F7;border-radius:8px;padding:8px 12px;margin-top:10px;font-size:12.5px;color:#475569;display:flex;gap:6px;}` +
		`.fd-tag{font-size:11px;font-weight:600;padding:2px 8px;border-radius:4px;display:inline-block;}` +
		`.fd-tag-grammar{background:#EEF4F1;color:#2F6F5E;}` +
		`.fd-tag-writing{background:#F7F1EC;color:#9A5A44;}` +
		`.fd-sentence{font-size:17px;font-weight:600;line-height:1.5;margin-top:8px;color:#0F172A;}` +
		`.fd-sentence-hero{font-size:16px;font-weight:600;line-height:1.55;color:#0F172A;}` +
		`.fd-zh-trans{font-size:13.5px;color:#475569;margin:6px 0 10px 0;}` +
		`.fd-improved-box{background:#F3F7FF;border:1px solid #DCE7F7;border-radius:8px;padding:10px 14px;margin-top:8px;}` +
		`.fd-improved-label{font-size:11px;font-weight:700;color:#475569;margin-bottom:4px;}` +
		`.fd-improved-text{font-size:14px;font-weight:600;color:#0F172A;line-height:1.5;}` +
		`.fd-fix-note{font-size:13px;color:#334155;margin-top:8px;}` +
		`.fd-footer{font-size:10px;color:#94A3B8;margin-top:14px;text-align:right;}` +
		`.nightMode .fastdict-anki{color:#F1F5F9;}` +
		`.nightMode .fd-term{color:#F1F5F9;}` +
		`.nightMode .fd-phonetic{color:#94A3B8;}` +
		`.nightMode .fd-pos{background:rgba(59,130,246,0.2);color:#60A5FA;}` +
		`.nightMode .fd-divider{border-top-color:#334155;}` +
		`.nightMode .fd-def{color:#F1F5F9;}` +
		`.nightMode .fd-example-box{background:#1E293B;border-color:#334155;}` +
		`.nightMode .fd-en{color:#F1F5F9;}` +
		`.nightMode .fd-zh{color:#94A3B8;}` +
		`.nightMode .fd-hl{color:#93C5FD;background:rgba(59,130,246,0.25);}` +
		`.nightMode .fd-tips-box{background:rgba(96,165,250,0.10);border-color:rgba(96,165,250,0.25);color:#94A3B8;}` +
		`.nightMode .fd-improved-box{background:rgba(155,199,181,0.12);border-color:rgba(155,199,181,0.25);}` +
		`.nightMode .fd-improved-text{color:#9BC7B5;}` +
		`.nightMode .fd-sentence,.nightMode .fd-sentence-hero{color:#F1F5F9;}` +
		`.nightMode .fd-zh-trans{color:#CBD5E1;}` +
		`.nightMode .fd-fix-note{color:#CBD5E1;}` +
		`</style>`

	diffClass := ""
	if tok := sanitizeCSSClassToken(e.Difficulty); tok != "" {
		diffClass = "fd-badge-" + tok
	}

	if isWord {
		fSb.WriteString(ankiStyle)
		fSb.WriteString(`<div class="fastdict-anki fd-front">`)
		fSb.WriteString(fmt.Sprintf(`<div class="fd-term">%s</div>`, esc(e.Term)))
		if e.Phonetic != "" {
			fSb.WriteString(fmt.Sprintf(`<div class="fd-phonetic">%s</div>`, esc(e.Phonetic)))
		}
		if e.Context != "" {
			targetTerm := e.ContextTerm
			if targetTerm == "" {
				targetTerm = e.Term
			}
			cloze := ""
			lowerCtx := strings.ToLower(e.Context)
			lowerTerm := strings.ToLower(targetTerm)
			idx := strings.Index(lowerCtx, lowerTerm)
			clozeMarker := `<span style="border-bottom:2px dashed #94a3b8;padding:0 12px;color:#64748b;">...</span>`
			if idx != -1 && len(lowerCtx) == len(e.Context) && len(lowerTerm) == len(targetTerm) && idx+len(targetTerm) <= len(e.Context) {
				cloze = esc(e.Context[:idx]) + clozeMarker + esc(e.Context[idx+len(targetTerm):])
			} else {
				cloze = esc(e.Context)
			}
			fSb.WriteString(fmt.Sprintf(`<div style="margin-top:14px;font-size:13px;color:#64748B;font-style:italic;">%s</div>`, cloze))
		}
		fSb.WriteString(`</div>`)

		bSb.WriteString(ankiStyle)
		bSb.WriteString(`<div class="fastdict-anki fd-back">`)
		bSb.WriteString(`<div class="fd-header">`)
		bSb.WriteString(fmt.Sprintf(`<span class="fd-term">%s</span>`, esc(e.Term)))
		if e.Phonetic != "" {
			bSb.WriteString(fmt.Sprintf(`<span class="fd-phonetic">%s</span>`, esc(e.Phonetic)))
		}
		if e.PartOfSpeech != "" {
			bSb.WriteString(fmt.Sprintf(`<span class="fd-pos">%s</span>`, esc(e.PartOfSpeech)))
		}
		if e.Difficulty != "" {
			bSb.WriteString(fmt.Sprintf(`<span class="fd-badge %s">%s</span>`, diffClass, esc(strings.ToUpper(e.Difficulty))))
		}
		bSb.WriteString(`</div><hr class="fd-divider">`)
		if e.Definition != "" {
			bSb.WriteString(fmt.Sprintf(`<div class="fd-def">%s</div>`, esc(e.Definition)))
		}
		if e.Context != "" {
			bSb.WriteString(`<div class="fd-example-box">`)
			targetTerm := e.ContextTerm
			if targetTerm == "" {
				targetTerm = e.Term
			}
			bSb.WriteString(fmt.Sprintf(`<div class="fd-en">%s</div>`, highlightTermInContext(e.Context, targetTerm)))
			if e.ContextTranslation != "" {
				bSb.WriteString(fmt.Sprintf(`<div class="fd-zh">%s</div>`, esc(e.ContextTranslation)))
			}
			bSb.WriteString(`</div>`)
		}
		if e.MemoryTips != "" {
			bSb.WriteString(fmt.Sprintf(`<div class="fd-tips-box"><span>💡</span><span>%s</span></div>`, esc(e.MemoryTips)))
		}
		bSb.WriteString(`<div class="fd-footer">fast词典 · 生词本</div></div>`)

		tagList := []string{"fastDictionary", "生词"}
		if e.Difficulty != "" {
			tagList = append(tagList, "CEFR-"+strings.ToUpper(strings.TrimSpace(e.Difficulty)))
		}
		tags = strings.Join(tagList, " ")

	} else if e.Source == "writing" {
		fSb.WriteString(ankiStyle)
		fSb.WriteString(`<div class="fastdict-anki fd-front">`)
		fSb.WriteString(`<div class="fd-tag fd-tag-writing">✏️ 写作批改</div>`)
		fSb.WriteString(fmt.Sprintf(`<div class="fd-sentence" style="margin-top:12px;">%s</div>`, esc(e.Term)))
		fSb.WriteString(`</div>`)

		bSb.WriteString(ankiStyle)
		bSb.WriteString(`<div class="fastdict-anki fd-back">`)
		bSb.WriteString(`<div class="fd-header"><span class="fd-tag fd-tag-writing">写作润色与修改</span></div>`)
		bSb.WriteString(`<hr class="fd-divider">`)
		if e.Context != "" {
			bSb.WriteString(`<div class="fd-improved-box">`)
			bSb.WriteString(`<div class="fd-improved-label">✓ 改进版本：</div>`)
			bSb.WriteString(fmt.Sprintf(`<div class="fd-improved-text">%s</div>`, esc(e.Context)))
			bSb.WriteString(`</div>`)
		}
		if e.Definition != "" {
			bSb.WriteString(fmt.Sprintf(`<div class="fd-fix-note"><b>批注建议：</b>%s</div>`, esc(e.Definition)))
		}
		if e.MemoryTips != "" {
			bSb.WriteString(fmt.Sprintf(`<div class="fd-tips-box"><span>💡</span><span>%s</span></div>`, esc(e.MemoryTips)))
		}
		bSb.WriteString(`<div class="fd-footer">fast词典 · 写作笔记</div></div>`)

		tags = "fastDictionary 写作批改"

	} else {
		fSb.WriteString(ankiStyle)
		fSb.WriteString(`<div class="fastdict-anki fd-front">`)
		fSb.WriteString(`<div class="fd-tag fd-tag-grammar">🔍 长难句拆解</div>`)
		fSb.WriteString(fmt.Sprintf(`<div class="fd-sentence" style="margin-top:12px;">%s</div>`, esc(e.Term)))
		fSb.WriteString(`</div>`)

		bSb.WriteString(ankiStyle)
		bSb.WriteString(`<div class="fastdict-anki fd-back">`)
		bSb.WriteString(`<div class="fd-header">`)
		bSb.WriteString(`<span class="fd-tag fd-tag-grammar">长难句拆解</span>`)
		if e.Difficulty != "" {
			bSb.WriteString(fmt.Sprintf(`<span class="fd-badge %s">%s</span>`, diffClass, esc(strings.ToUpper(e.Difficulty))))
		}
		bSb.WriteString(`</div><hr class="fd-divider">`)
		bSb.WriteString(fmt.Sprintf(`<div class="fd-sentence-hero">%s</div>`, esc(e.Term)))
		if e.ContextTranslation != "" {
			bSb.WriteString(fmt.Sprintf(`<div class="fd-zh-trans">%s</div>`, esc(e.ContextTranslation)))
		}
		if e.Definition != "" {
			bSb.WriteString(fmt.Sprintf(`<div class="fd-def">%s</div>`, esc(e.Definition)))
		}
		if e.MemoryTips != "" {
			bSb.WriteString(fmt.Sprintf(`<div class="fd-tips-box"><span>💡</span><span>%s</span></div>`, esc(e.MemoryTips)))
		}
		bSb.WriteString(`<div class="fd-footer">fast词典 · 长难句本</div></div>`)

		tagList := []string{"fastDictionary", "长难句"}
		if e.Difficulty != "" {
			tagList = append(tagList, "CEFR-"+strings.ToUpper(strings.TrimSpace(e.Difficulty)))
		}
		tags = strings.Join(tagList, " ")
	}

	front = fSb.String()
	back = bSb.String()
	return
}

func readImportFile(filePath string) ([]byte, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}
	return data, nil
}

func (s *VocabularyStore) ImportFile(filePath string) (int, error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".csv":
		return s.ImportCSV(filePath)
	case ".txt":
		return s.ImportTXT(filePath)
	default:
		return s.ImportJSON(filePath)
	}
}

func (s *VocabularyStore) ImportJSON(filePath string) (int, error) {
	data, err := readImportFile(filePath)
	if err != nil {
		return 0, err
	}

	var entries []VocabularyEntry
	if err := json.Unmarshal(data, &entries); err == nil && len(entries) > 0 && entries[0].Term != "" {
		return s.importEntries(entries)
	}

	var words []string
	if err := json.Unmarshal(data, &words); err == nil && len(words) > 0 {
		var list []VocabularyEntry
		for _, w := range words {
			if strings.TrimSpace(w) != "" {
				list = append(list, VocabularyEntry{Term: strings.TrimSpace(w), Source: "import"})
			}
		}
		return s.importEntries(list)
	}

	var maps []map[string]any
	if err := json.Unmarshal(data, &maps); err == nil && len(maps) > 0 {
		var list []VocabularyEntry
		for _, m := range maps {
			entry := VocabularyEntry{Source: "import"}
			for k, v := range m {
				str, ok := v.(string)
				if !ok {
					continue
				}
				switch strings.ToLower(k) {
				case "term", "word", "单词":
					entry.Term = str
				case "phonetic", "phone", "音标":
					entry.Phonetic = str
				case "part_of_speech", "pos", "词性":
					entry.PartOfSpeech = str
				case "definition", "meaning", "explain", "释义":
					entry.Definition = str
				case "difficulty", "level", "难度":
					entry.Difficulty = str
				case "context", "sentence", "例句":
					entry.Context = str
				case "context_translation", "translation", "例句翻译":
					entry.ContextTranslation = str
				case "memory_tips", "tips", "记忆技巧":
					entry.MemoryTips = str
				}
			}
			if entry.Term != "" {
				list = append(list, entry)
			}
		}
		return s.importEntries(list)
	}

	return 0, fmt.Errorf("无法识别的 JSON 数据格式")
}

func (s *VocabularyStore) ImportCSV(filePath string) (int, error) {
	data, err := readImportFile(filePath)
	if err != nil {
		return 0, err
	}

	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil {
		return 0, err
	}
	if len(records) == 0 {
		return 0, fmt.Errorf("CSV 内容为空")
	}

	header := records[0]
	termCol, phoneCol, posCol, defCol, diffCol, ctxCol, ctxTransCol, tipsCol := -1, -1, -1, -1, -1, -1, -1, -1
	for i, h := range header {
		hLower := strings.ToLower(strings.TrimSpace(h))
		switch {
		case strings.Contains(hLower, "单词") || hLower == "term" || hLower == "word":
			termCol = i
		case strings.Contains(hLower, "音标") || hLower == "phonetic":
			phoneCol = i
		case strings.Contains(hLower, "词性") || hLower == "pos" || hLower == "part_of_speech":
			posCol = i
		case strings.Contains(hLower, "释义") || hLower == "definition" || hLower == "meaning":
			defCol = i
		case strings.Contains(hLower, "难度") || hLower == "difficulty" || hLower == "level":
			diffCol = i
		case strings.Contains(hLower, "例句") && !strings.Contains(hLower, "翻译") || hLower == "context":
			ctxCol = i
		case strings.Contains(hLower, "翻译") || hLower == "context_translation":
			ctxTransCol = i
		case strings.Contains(hLower, "记忆") || hLower == "memory_tips" || hLower == "tips":
			tipsCol = i
		}
	}

	startRow := 1
	if termCol == -1 {
		termCol = 0
		startRow = 0
	}

	var list []VocabularyEntry
	for i := startRow; i < len(records); i++ {
		row := records[i]
		if termCol >= len(row) || strings.TrimSpace(row[termCol]) == "" {
			continue
		}
		entry := VocabularyEntry{
			Term:   strings.TrimSpace(row[termCol]),
			Source: "import",
		}
		if phoneCol >= 0 && phoneCol < len(row) {
			entry.Phonetic = strings.TrimSpace(row[phoneCol])
		}
		if posCol >= 0 && posCol < len(row) {
			entry.PartOfSpeech = strings.TrimSpace(row[posCol])
		}
		if defCol >= 0 && defCol < len(row) {
			entry.Definition = strings.TrimSpace(row[defCol])
		}
		if diffCol >= 0 && diffCol < len(row) {
			entry.Difficulty = strings.TrimSpace(row[diffCol])
		}
		if ctxCol >= 0 && ctxCol < len(row) {
			entry.Context = strings.TrimSpace(row[ctxCol])
		}
		if ctxTransCol >= 0 && ctxTransCol < len(row) {
			entry.ContextTranslation = strings.TrimSpace(row[ctxTransCol])
		}
		if tipsCol >= 0 && tipsCol < len(row) {
			entry.MemoryTips = strings.TrimSpace(row[tipsCol])
		}
		list = append(list, entry)
	}

	return s.importEntries(list)
}

func (s *VocabularyStore) ImportTXT(filePath string) (int, error) {
	data, err := readImportFile(filePath)
	if err != nil {
		return 0, err
	}
	lines := strings.Split(string(data), "\n")
	var list []VocabularyEntry
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		term := line
		def := ""
		if parts := strings.SplitN(line, "	", 2); len(parts) == 2 {
			term, def = strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		} else if parts := strings.SplitN(line, " - ", 2); len(parts) == 2 {
			term, def = strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		} else if parts := strings.SplitN(line, ": ", 2); len(parts) == 2 {
			term, def = strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		}
		if term != "" {
			list = append(list, VocabularyEntry{
				Term:       term,
				Definition: def,
				Source:     "import",
			})
		}
	}
	return s.importEntries(list)
}

func (s *VocabularyStore) ImportEntries(entries []VocabularyEntry) int {
	n, _ := s.importEntries(entries)
	return n
}

func (s *VocabularyStore) importEntries(entries []VocabularyEntry) (int, error) {
	clean := make([]VocabularyEntry, 0, len(entries))
	for _, e := range entries {
		if strings.TrimSpace(e.Term) == "" {
			continue
		}
		if e.Phonetic == "" || e.Difficulty == "" {
			EnrichVocabularyEntry(&e)
		}
		clean = append(clean, e)
	}
	if len(clean) == 0 {
		return 0, nil
	}
	return s.addBatch(clean)
}

func (s *VocabularyStore) EnrichAll() (int, error) {
	s.mu.RLock()
	work := make([]VocabularyEntry, len(s.entries))
	copy(work, s.entries)
	s.mu.RUnlock()

	count := 0
	for i := range work {
		e := &work[i]
		if e.Phonetic == "" || e.Difficulty == "" || e.MemoryTips == "" || e.Context == "" {
			EnrichVocabularyEntry(e)
			count++
		}
	}
	if count == 0 {
		return 0, nil
	}

	s.mergeEnriched(work)
	return count, s.saveOrLog()
}

func (s *VocabularyStore) mergeEnriched(work []VocabularyEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	byID := make(map[string]VocabularyEntry, len(work))
	for _, e := range work {
		byID[e.ID] = e
	}
	for i := range s.entries {
		e, ok := byID[s.entries[i].ID]
		if !ok {
			continue
		}
		cur := &s.entries[i]
		if cur.Phonetic == "" && e.Phonetic != "" {
			cur.Phonetic = e.Phonetic
		}
		if cur.PartOfSpeech == "" && e.PartOfSpeech != "" {
			cur.PartOfSpeech = e.PartOfSpeech
		}
		if cur.Definition == "" && e.Definition != "" {
			cur.Definition = e.Definition
		}
		if cur.Difficulty == "" && e.Difficulty != "" {
			cur.Difficulty = e.Difficulty
		}
		if cur.Context == "" && e.Context != "" {
			cur.Context = e.Context
		}
		if cur.ContextTerm == "" && e.ContextTerm != "" {
			cur.ContextTerm = e.ContextTerm
		}
		if cur.ContextTranslation == "" && e.ContextTranslation != "" {
			cur.ContextTranslation = e.ContextTranslation
		}
		if cur.MemoryTips == "" && e.MemoryTips != "" {
			cur.MemoryTips = e.MemoryTips
		}
	}
	s.version.Add(1)
}

func (s *VocabularyStore) saveOrLog() error {
	err := s.save()
	if err != nil {
		log.Printf("fastDictionary: vocabulary save failed: %v", err)
	}
	return err
}

func (s *VocabularyStore) LastSaveError() error {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastSaveErr
}

func EnrichVocabularyEntry(e *VocabularyEntry) {
	if strings.TrimSpace(e.Term) == "" {
		return
	}
	term := strings.TrimSpace(e.Term)
	if !isWord(term) {
		return
	}

	if e.Phonetic == "" || e.Definition == "" || e.PartOfSpeech == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if yd, err := LookupYoudao(ctx, term); err == nil && yd != nil {
			if e.Phonetic == "" {
				if yd.UKPhone != "" {
					e.Phonetic = "/" + yd.UKPhone + "/"
				} else if yd.USPhone != "" {
					e.Phonetic = "/" + yd.USPhone + "/"
				}
			}
			if len(yd.Explains) > 0 {
				if e.PartOfSpeech == "" {
					parts := strings.SplitN(yd.Explains[0], " ", 2)
					if len(parts) == 2 && strings.HasSuffix(parts[0], ".") {
						e.PartOfSpeech = parts[0]
					}
				}
				if e.Definition == "" {
					e.Definition = strings.Join(yd.Explains, "；")
				}
			}
		}
		cancel()
	}

	if e.Difficulty == "" && !strings.Contains(term, " ") {
		e.Difficulty = estimateCEFR(term)
	}

	if e.Context == "" && !strings.Contains(term, " ") {
		e.Context, e.ContextTranslation = generateSampleSentence(term, e.PartOfSpeech, e.Definition)
	}

	if e.MemoryTips == "" && !strings.Contains(term, " ") {
		e.MemoryTips = generateMemoryTip(term, e.PartOfSpeech, e.Definition)
	}
}

func estimateCEFR(word string) string {
	w := strings.ToLower(word)
	switch w {
	case "blossom", "ambitious", "legendary", "ephemeral", "cherish", "candidate", "significant", "perspective":
		return "B2"
	case "apple", "book", "water", "time", "dog", "cat", "happy", "house", "friend":
		return "A1"
	case "beautiful", "decide", "famous", "problem", "difficult", "journey", "simple":
		return "A2"
	case "experience", "traditional", "situation", "relationship", "opportunity":
		return "B1"
	case "comprehensive", "contemporary", "sophisticated", "inevitable", "phenomenon", "fundamental":
		return "C1"
	case "ubiquitous", "serendipity", "plethora", "juxtaposition", "epiphany", "quintessential":
		return "C2"
	}

	l := len(w)
	if l <= 4 {
		return "A1"
	} else if l <= 6 {
		return "A2"
	} else if l <= 8 {
		return "B1"
	} else if l <= 10 {
		return "B2"
	} else if l <= 12 {
		return "C1"
	}
	return "C2"
}

func generateSampleSentence(word, pos, def string) (string, string) {
	w := strings.ToLower(word)
	switch w {
	case "ambitious":
		return "He is an ambitious young executive who wants to build a great company.", "他是一位雄心勃勃的年轻主管，想建立一家伟大的公司。"
	case "legendary":
		return "The musician achieved legendary status during his own lifetime.", "这位音乐家在生前就已获得了传奇般的地位。"
	case "blossom":
		return "The ephemeral beauty of cherry blossoms reminds us to cherish each moment.", "樱花短暂的美丽提醒我们珍惜每一刻。"
	default:
		return fmt.Sprintf("Understanding the word '%s' in authentic contexts helps deepen your language grasp.", word),
			fmt.Sprintf("在真实语境中理解「%s」有助于深化语言掌握。", word)
	}
}

func generateMemoryTip(word, pos, def string) string {
	w := strings.ToLower(word)
	switch {
	case strings.HasPrefix(w, "ambi"):
		return "词源：ambi-（周围、环顾）+ it（走）+ -ious（形容词）→ 四处奔走谋求发展 → 雄心勃勃的"
	case strings.HasPrefix(w, "leg") && strings.HasSuffix(w, "ary"):
		return "词源：legend（传奇、传说）+ -ary（形容词后缀）→ 传说的，名声显赫的"
	case strings.HasPrefix(w, "bl"):
		return "词源：与 bloom（花朵、开花）同源，bl- 开头的词多与花、膨胀或植物生长有关"
	case strings.HasPrefix(w, "trans"):
		return "词根词缀：trans-（跨越、转移），如 transport（运输）、transform（转变）"
	case strings.HasPrefix(w, "sub"):
		return "词根词缀：sub-（在...下方、次级），如 submarine（潜艇）、submit（屈服）"
	case strings.HasPrefix(w, "con") || strings.HasPrefix(w, "com"):
		return "词根词缀：con-/com-（共同、加强语气），如 connect（连接）、combine（结合）"
	case strings.HasPrefix(w, "re"):
		return "词根词缀：re-（回、向后、重新），如 review（复习）、reflect（反思）"
	case strings.HasSuffix(w, "tion") || strings.HasSuffix(w, "sion"):
		return "构词提示：-tion/-sion 抽象名词后缀，常表示行为、状态或结果"
	case strings.HasSuffix(w, "able") || strings.HasSuffix(w, "ible"):
		return "构词提示：-able/-ible 形容词后缀，表示“能够...的、值得...的”"
	default:
		return "记忆技巧：建议结合例句语境朗读识记，并在写作中主动尝试运用搭配。"
	}
}
