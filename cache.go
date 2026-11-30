package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const queryCacheLimit = 64

type cachedTranslation struct {
	Target   string      `json:"target"`
	Engine   string      `json:"engine"`
	Detected string      `json:"detected,omitempty"`
	EchoNote string      `json:"echo_note,omitempty"`
	Dict     *YoudaoDict `json:"dict,omitempty"`
	GDict    *DictResult `json:"gdict,omitempty"`
}

const queryCachePersistDebounce = 500 * time.Millisecond

type queryCacheSnapshot struct {
	Translations map[string]cachedTranslation `json:"translations"`
	TransOrder   []string                     `json:"trans_order,omitempty"`
	Notes        map[string][]NoteItem        `json:"notes"`
	NotesOrder   []string                     `json:"notes_order,omitempty"`
	AI           map[string]string            `json:"ai"`
	AIOrder      []string                     `json:"ai_order,omitempty"`
}

type queryCache struct {
	mu             sync.Mutex
	saveMu         sync.Mutex
	persistMu      sync.Mutex
	persistTimer   *time.Timer
	persistDirty   bool
	persistWriting bool
	persistDone    chan struct{}
	persistGen     uint64
	persistDelay   time.Duration
	path           string
	Translations   map[string]cachedTranslation `json:"translations"`
	TransOrder     []string                     `json:"trans_order,omitempty"`
	Notes          map[string][]NoteItem        `json:"notes"`
	NotesOrder     []string                     `json:"notes_order,omitempty"`
	AI             map[string]string            `json:"ai"`
	AIOrder        []string                     `json:"ai_order,omitempty"`
}

func defaultQueryCachePath() string {
	if dir, err := mygo.App.Path(mygo.PathCache); err == nil && dir != "" {
		return filepath.Join(dir, "query_cache.json")
	}
	return ""
}

func newQueryCache(path string) *queryCache {
	qc := &queryCache{path: path}
	if path != "" {
		qc.load()
	}
	return qc
}

func (c *queryCache) load() {
	data, err := os.ReadFile(c.path)
	if err != nil {
		return
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var disk queryCache
	if err := json.Unmarshal(data, &disk); err != nil {
		log.Printf("fastDictionary: cache parse skipped: %v", err)
		return
	}
	c.mu.Lock()
	c.Translations = disk.Translations
	c.TransOrder = disk.TransOrder
	reconcileBoundedLRU(&c.Translations, &c.TransOrder, queryCacheLimit)
	c.Notes = disk.Notes
	c.NotesOrder = disk.NotesOrder
	reconcileBoundedLRU(&c.Notes, &c.NotesOrder, queryCacheLimit)
	c.AI = disk.AI
	c.AIOrder = disk.AIOrder
	reconcileBoundedLRU(&c.AI, &c.AIOrder, queryCacheLimit)
	c.mu.Unlock()
}

func (c *queryCache) snapshotForPersist() queryCacheSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	snap := queryCacheSnapshot{
		TransOrder: append([]string(nil), c.TransOrder...),
		NotesOrder: append([]string(nil), c.NotesOrder...),
		AIOrder:    append([]string(nil), c.AIOrder...),
	}
	if len(c.Translations) > 0 {
		snap.Translations = make(map[string]cachedTranslation, len(c.Translations))
		for k, v := range c.Translations {
			snap.Translations[k] = cloneCachedTranslation(v)
		}
	}
	if len(c.Notes) > 0 {
		snap.Notes = make(map[string][]NoteItem, len(c.Notes))
		for k, v := range c.Notes {
			snap.Notes[k] = append([]NoteItem(nil), v...)
		}
	}
	if len(c.AI) > 0 {
		snap.AI = make(map[string]string, len(c.AI))
		for k, v := range c.AI {
			snap.AI[k] = v
		}
	}
	return snap
}

func (c *queryCache) writeSnapshotToDisk() {
	if c == nil || c.path == "" {
		return
	}
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	snap := c.snapshotForPersist()
	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	if err := atomicWriteFile(c.path, data, atomicWriteOptions{retries: 3}); err != nil {
		log.Printf("fastDictionary: cache persist failed: %v", err)
	}
}

func (c *queryCache) persistAsync() {
	if c == nil || c.path == "" {
		return
	}
	c.persistMu.Lock()
	c.persistDirty = true
	c.persistGen++
	gen := c.persistGen
	delay := c.persistDelay
	if delay <= 0 {
		delay = queryCachePersistDebounce
	}
	if c.persistTimer != nil {
		c.persistTimer.Stop()
	}
	c.persistTimer = time.AfterFunc(delay, func() {
		defer recoverLog("cache.go:persistAsync")
		c.runScheduledPersist(gen)
	})
	c.persistMu.Unlock()
}

func (c *queryCache) runScheduledPersist(gen uint64) {
	c.persistMu.Lock()
	if gen != c.persistGen || !c.persistDirty {
		c.persistMu.Unlock()
		return
	}
	c.persistTimer = nil
	if c.persistWriting {
		c.persistMu.Unlock()
		return
	}
	c.persistWriting = true
	done := make(chan struct{})
	c.persistDone = done
	c.persistMu.Unlock()

	c.drainPersistLoop(done)
}

func (c *queryCache) drainPersistLoop(done chan struct{}) {
	defer func() {
		c.persistMu.Lock()
		c.persistWriting = false
		c.persistDone = nil
		close(done)
		c.persistMu.Unlock()
	}()
	for {
		c.persistMu.Lock()
		if !c.persistDirty {
			c.persistMu.Unlock()
			return
		}
		c.persistDirty = false
		c.persistMu.Unlock()

		c.writeSnapshotToDisk()
	}
}

func (c *queryCache) flush() {
	if c == nil {
		return
	}
	for {
		c.persistMu.Lock()
		if c.persistTimer != nil {
			c.persistTimer.Stop()
			c.persistTimer = nil
		}
		c.persistGen++
		if c.persistWriting {
			done := c.persistDone
			c.persistMu.Unlock()
			<-done
			continue
		}
		if !c.persistDirty {
			c.persistMu.Unlock()
			return
		}
		c.persistWriting = true
		done := make(chan struct{})
		c.persistDone = done
		c.persistMu.Unlock()

		c.drainPersistLoop(done)
		return
	}
}

func touchLRU(order *[]string, key string) {
	s := *order
	if n := len(s); n > 0 && s[n-1] == key {
		return
	}
	kept := s[:0]
	for _, k := range s {
		if k != key {
			kept = append(kept, k)
		}
	}
	*order = append(kept, key)
}

func reconcileBoundedLRU[V any](m *map[string]V, order *[]string, limit int) {
	if len(*m) == 0 {
		*m = nil
		*order = nil
		return
	}
	seen := make(map[string]struct{}, len(*m))
	clean := make([]string, 0, len(*m))
	for _, k := range *order {
		if _, exists := (*m)[k]; !exists {
			continue
		}
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		clean = append(clean, k)
	}
	if len(seen) < len(*m) {
		orphans := make([]string, 0, len(*m)-len(seen))
		for k := range *m {
			if _, ok := seen[k]; !ok {
				orphans = append(orphans, k)
			}
		}
		sort.Strings(orphans)
		clean = append(clean, orphans...)
	}
	for len(clean) > limit {
		oldest := clean[0]
		clean = clean[1:]
		delete(*m, oldest)
	}
	*order = clean
}

func putBoundedLRU[V any](m *map[string]V, order *[]string, key string, val V, limit int) {
	if *m == nil {
		*m = make(map[string]V, limit)
	}
	if _, ok := (*m)[key]; ok {
		kept := (*order)[:0]
		for _, k := range *order {
			if k != key {
				kept = append(kept, k)
			}
		}
		*order = kept
	}
	(*m)[key] = val
	*order = append(*order, key)
	for len(*order) > limit {
		oldest := (*order)[0]
		*order = (*order)[1:]
		delete(*m, oldest)
	}
}

func normalizeCacheText(text string) string {
	return strings.TrimSpace(text)
}

func translationCacheKey(engineMode, from, to, layoutMode string, keepParagraphs bool, text string) string {
	return fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%t\x00%s",
		engineMode, from, to, layoutMode, keepParagraphs, normalizeCacheText(text))
}

func notesCacheKey(model, text string) string {
	return model + "\x00" + normalizeCacheText(text)
}

func (c *queryCache) getTranslation(key string) (cachedTranslation, bool) {
	if c == nil {
		return cachedTranslation{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Translations == nil {
		return cachedTranslation{}, false
	}
	v, ok := c.Translations[key]
	if !ok {
		return cachedTranslation{}, false
	}
	touchLRU(&c.TransOrder, key)
	return cloneCachedTranslation(v), true
}

func (c *queryCache) putTranslation(key string, val cachedTranslation) {
	if c == nil || (val.Target == "" && val.EchoNote == "" && val.Dict == nil && val.GDict == nil) {
		return
	}
	c.mu.Lock()
	putBoundedLRU(&c.Translations, &c.TransOrder, key, cloneCachedTranslation(val), queryCacheLimit)
	c.mu.Unlock()
	c.persistAsync()
}

func cloneCachedTranslation(v cachedTranslation) cachedTranslation {
	if v.Dict != nil {
		cp := *v.Dict
		cp.Explains = append([]string(nil), v.Dict.Explains...)
		v.Dict = &cp
	}
	if v.GDict != nil {
		cp := *v.GDict
		cp.Entries = append([]DictEntry(nil), v.GDict.Entries...)
		v.GDict = &cp
	}
	return v
}

func (c *queryCache) getNotes(key string) ([]NoteItem, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Notes == nil {
		return nil, false
	}
	items, ok := c.Notes[key]
	if !ok {
		return nil, false
	}
	touchLRU(&c.NotesOrder, key)
	out := make([]NoteItem, len(items))
	copy(out, items)
	return out, true
}

func (c *queryCache) putNotes(key string, items []NoteItem) {
	if c == nil || len(items) == 0 {
		return
	}
	cp := make([]NoteItem, len(items))
	copy(cp, items)
	c.mu.Lock()
	putBoundedLRU(&c.Notes, &c.NotesOrder, key, cp, queryCacheLimit)
	c.mu.Unlock()
	c.persistAsync()
}

func (c *queryCache) getAI(key string) string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.AI == nil {
		return ""
	}
	v, ok := c.AI[key]
	if !ok {
		return ""
	}
	touchLRU(&c.AIOrder, key)
	return v
}

func (c *queryCache) putAI(key, raw string) {
	if c == nil || strings.TrimSpace(raw) == "" {
		return
	}
	c.mu.Lock()
	putBoundedLRU(&c.AI, &c.AIOrder, key, raw, queryCacheLimit)
	c.mu.Unlock()
	c.persistAsync()
}

func (c *queryCache) aiCount() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.AI)
}

func (c *queryCache) clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.Translations = nil
	c.TransOrder = nil
	c.Notes = nil
	c.NotesOrder = nil
	c.AI = nil
	c.AIOrder = nil
	c.mu.Unlock()
	c.persistAsync()
}
