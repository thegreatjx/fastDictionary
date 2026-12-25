package offline

import (
	"bytes"
	"compress/gzip"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Entry struct {
	Word        string
	Phonetic    string
	Translation string
	Tag         string
	Exchange    string
}

func (e Entry) Explains() []string {
	raw := strings.ReplaceAll(e.Translation, `\n`, "\n")
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

var tagLabels = map[string]string{
	"zk":    "中考",
	"gk":    "高考",
	"cet4":  "四级",
	"cet6":  "六级",
	"ky":    "考研",
	"toefl": "托福",
	"ielts": "雅思",
	"gre":   "GRE",
}

func (e Entry) TagLabel() string {
	if strings.TrimSpace(e.Tag) == "" {
		return ""
	}
	var parts []string
	for _, tok := range strings.Fields(strings.ToLower(e.Tag)) {
		if label, ok := tagLabels[tok]; ok {
			parts = append(parts, label)
		}
	}
	return strings.Join(parts, " · ")
}

var exchangeLabels = map[string]string{
	"p": "过去式",
	"d": "过去分词",
	"i": "现在分词",
	"3": "三单",
	"r": "比较级",
	"t": "最高级",
	"s": "复数",
	"0": "原形",
}

func (e Entry) ExchangeLabel() string {
	if strings.TrimSpace(e.Exchange) == "" {
		return ""
	}
	var parts []string
	for _, seg := range strings.Split(e.Exchange, "/") {
		k, v, ok := strings.Cut(seg, ":")
		if !ok || strings.TrimSpace(v) == "" {
			continue
		}
		if label, ok := exchangeLabels[k]; ok {
			parts = append(parts, label+" "+strings.TrimSpace(v))
		}
	}
	return strings.Join(parts, " · ")
}

type Store struct {
	Paths []string

	loadMu    sync.Mutex
	nextRetry time.Time
	mu        sync.RWMutex
	idx       *flatIndex
	ready     atomic.Bool
	errMsg    string
}

func (s *Store) currentIndex() *flatIndex {
	s.mu.RLock()
	idx := s.idx
	s.mu.RUnlock()
	return idx
}

func (s *Store) Close() error {
	s.loadMu.Lock()
	defer s.loadMu.Unlock()
	s.mu.Lock()
	idx := s.idx
	s.idx = nil
	s.errMsg = "离线词库未加载"
	s.nextRetry = time.Time{}
	s.mu.Unlock()
	s.ready.Store(false)
	if idx == nil {
		return nil
	}
	return idx.close()
}

func NewStore(paths ...string) *Store {
	return &Store{Paths: paths}
}

func DefaultPaths() []string {
	var out []string
	if res := os.Getenv("MYGO_RESOURCES"); res != "" {
		out = append(out,
			filepath.Join(res, "dict", "ecdict.tsv.gz"),
			filepath.Join(res, "dict", "ecdict.tsv"),
			filepath.Join(res, "ecdict.tsv.gz"),
			filepath.Join(res, "ecdict.tsv"),
		)
	}
	if exe, err := os.Executable(); err == nil {
		base := filepath.Dir(exe)
		out = append(out,
			filepath.Join(base, "dict", "ecdict.tsv.gz"),
			filepath.Join(base, "dict", "ecdict.tsv"),
		)
	}
	out = append(out,
		filepath.Join("dict", "ecdict.tsv.gz"),
		filepath.Join("dict", "ecdict.tsv"),
	)
	return out
}

var defaultStore = &Store{}

func Lookup(word string) (Entry, bool) {
	return defaultStore.Lookup(word)
}

func LookupIfReady(word string) (Entry, bool) {
	return defaultStore.LookupIfReady(word)
}

func PrefixSearch(prefix string, limit int) []Entry {
	return defaultStore.PrefixSearch(prefix, limit)
}

func Available() bool {
	return defaultStore.Count() > 0
}

func Ready() bool {
	return defaultStore.ready.Load()
}

func Count() int {
	return defaultStore.Count()
}

func WarmAsync(onReady func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("fastDictionary: panic in offline.WarmAsync: %v", r)
			}
		}()
		// Android asset extraction on first launch can take several seconds; retry until
		// ready instead of burning a one-shot load on an empty/missing path.
		for attempt := 0; attempt < 20; attempt++ {
			defaultStore.load()
			if defaultStore.ready.Load() {
				if onReady != nil {
					onReady()
				}
				return
			}
			if onReady != nil {
				onReady()
			}
			time.Sleep(3 * time.Second)
		}
	}()
}

// LoadStatus reports whether the offline dictionary is genuinely ready and a
// short human-readable reason when it is not.
func LoadStatus() (bool, string) {
	return defaultStore.LoadStatus()
}

func (s *Store) LoadStatus() (bool, string) {
	if s.ready.Load() {
		return true, ""
	}
	s.mu.RLock()
	msg := s.errMsg
	s.mu.RUnlock()
	if msg == "" {
		msg = "离线词库尚未加载"
	}
	return false, msg
}

func WordsByTag(tag string, limit int) []Entry {
	return defaultStore.WordsByTag(tag, limit)
}

func ScanWordsByTag(tag string, fn func(Entry) bool) {
	defaultStore.ScanWordsByTag(tag, fn)
}

func fallbackIndexDir() string {
	if runtime.GOOS == "android" {
		if dir, err := os.UserConfigDir(); err == nil && dir != "" {
			return filepath.Join(dir, "fastDictionary")
		}
	}
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		return filepath.Join(dir, "fastDictionary")
	}
	return ""
}

func (s *Store) load() {
	if s.ready.Load() {
		return
	}
	s.loadMu.Lock()
	defer s.loadMu.Unlock()
	if s.ready.Load() {
		return
	}
	if !s.nextRetry.IsZero() && time.Now().Before(s.nextRetry) {
		return
	}

	paths := s.Paths
	if len(paths) == 0 {
		paths = DefaultPaths()
	}
	fbDir := fallbackIndexDir()
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		srcSize := info.Size()
		srcMod := info.ModTime().UnixNano()
		idxPath := p + ".fdix"
		if idx, ok := loadFlatIndexFile(idxPath, srcSize, srcMod); ok && idx != nil && idx.entryCount > 0 {
			s.markReady(idx)
			return
		}
		cacheIdxPath := ""
		if fbDir != "" {
			cacheIdxPath = filepath.Join(fbDir, filepath.Base(p)+".fdix")
			if idx, ok := loadFlatIndexFile(cacheIdxPath, srcSize, srcMod); ok && idx != nil && idx.entryCount > 0 {
				s.markReady(idx)
				return
			}
		}
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		var magic [2]byte
		n, _ := f.Read(magic[:])
		_, _ = f.Seek(0, io.SeekStart)
		isGzip := (n == 2 && magic[0] == 0x1f && magic[1] == 0x8b) || strings.HasSuffix(strings.ToLower(p), ".gz")

		var r io.Reader = f
		var idx *flatIndex
		if isGzip {
			gz, gzErr := gzip.NewReader(f)
			if gzErr != nil {
				f.Close()
				continue
			}
			r = gz
			idx, err = buildFlatIndex(r, srcSize, srcMod)
			gz.Close()
		} else {
			idx, err = buildFlatIndex(r, srcSize, srcMod)
		}
		f.Close()
		if err == nil && idx != nil && idx.entryCount > 0 {
			writtenPath := ""
			if writeFlatIndexFile(idxPath, idx.data) == nil {
				writtenPath = idxPath
			} else if cacheIdxPath != "" {
				if _ = os.MkdirAll(filepath.Dir(cacheIdxPath), 0o755); writeFlatIndexFile(cacheIdxPath, idx.data) == nil {
					writtenPath = cacheIdxPath
				}
			}
			if writtenPath != "" && runtime.GOOS != "windows" {
				if mapped, ok := loadFlatIndexFile(writtenPath, srcSize, srcMod); ok && mapped != nil && mapped.entryCount > 0 {
					_ = idx.close()
					idx = mapped
				}
			}
			s.markReady(idx)
			return
		}
	}

	s.ready.Store(false)
	s.nextRetry = time.Now().Add(3 * time.Second)
	s.mu.Lock()
	s.errMsg = "离线词库文件缺失或尚未就绪，当前使用在线翻译"
	s.mu.Unlock()
	log.Printf("fastDictionary: offline dictionary not ready (checked %d paths); will retry after backoff", len(paths))
}

func (s *Store) markReady(idx *flatIndex) {
	s.mu.Lock()
	old := s.idx
	s.idx = idx
	s.errMsg = ""
	s.mu.Unlock()
	s.ready.Store(true)
	if old != nil && old != idx {
		_ = old.close()
	}
}

func (s *Store) PrefixSearch(prefix string, limit int) []Entry {
	s.load()
	idx := s.currentIndex()
	if idx == nil || idx.entryCount == 0 || limit <= 0 {
		return nil
	}
	p := strings.ToLower(strings.TrimSpace(prefix))
	if p == "" {
		return nil
	}
	pBytes := []byte(p)
	start, _ := idx.findEntry(pBytes)
	maxScan := limit * 128
	if maxScan < 8192 {
		maxScan = 8192
	}
	exactIdx := -1
	taggedIdx := make([]int, 0, limit)
	plainIdx := make([]int, 0, limit)
	for i := start; i < idx.entryCount && i-start < maxScan; i++ {
		k := idx.entryKey(i)
		if !bytes.HasPrefix(k, pBytes) {
			break
		}
		if len(k) == len(pBytes) {
			exactIdx = i
			continue
		}
		if idx.entryFlags(i)&flagHasTag != 0 {
			if len(taggedIdx) < limit {
				taggedIdx = append(taggedIdx, i)
			}
		} else if len(plainIdx) < limit {
			plainIdx = append(plainIdx, i)
		}
		if len(taggedIdx) >= limit {
			break
		}
	}
	out := make([]Entry, 0, limit)
	if exactIdx >= 0 {
		out = append(out, idx.decodeEntry(exactIdx))
	}
	for _, i := range taggedIdx {
		if len(out) >= limit {
			break
		}
		out = append(out, idx.decodeEntry(i))
	}
	for _, i := range plainIdx {
		if len(out) >= limit {
			break
		}
		out = append(out, idx.decodeEntry(i))
	}
	return out
}

func (s *Store) Count() int {
	s.load()
	idx := s.currentIndex()
	if idx == nil {
		return 0
	}
	return idx.entryCount
}

func (s *Store) ScanWordsByTag(tag string, fn func(Entry) bool) {
	if fn == nil {
		return
	}
	s.load()
	idx := s.currentIndex()
	if idx == nil || idx.entryCount == 0 {
		return
	}
	want := strings.ToLower(strings.TrimSpace(tag))
	if want == "" {
		return
	}
	for i := 0; i < idx.entryCount; i++ {
		if idx.entryFlags(i)&flagHasTag == 0 {
			continue
		}
		e := idx.decodeEntry(i)
		if e.Word == "" || e.Translation == "" {
			continue
		}
		matched := false
		for _, tok := range strings.Fields(strings.ToLower(e.Tag)) {
			if tok == want {
				matched = true
				break
			}
		}
		if matched && !fn(e) {
			return
		}
	}
}

func (s *Store) WordsByTag(tag string, limit int) []Entry {
	if limit <= 0 {
		return nil
	}
	out := make([]Entry, 0, limit)
	s.ScanWordsByTag(tag, func(e Entry) bool {
		out = append(out, e)
		return len(out) < limit
	})
	return out
}

func (s *Store) LookupIfReady(word string) (Entry, bool) {
	if !s.ready.Load() {
		return Entry{}, false
	}
	return s.lookupIdx(s.currentIndex(), word)
}

func (s *Store) Lookup(word string) (Entry, bool) {
	s.load()
	return s.lookupIdx(s.currentIndex(), word)
}

func (s *Store) lookupIdx(idx *flatIndex, word string) (Entry, bool) {
	if idx == nil || idx.entryCount == 0 {
		return Entry{}, false
	}
	key := strings.ToLower(strings.TrimSpace(word))
	if key == "" {
		return Entry{}, false
	}
	var keyBuf [128]byte
	var kb []byte
	if len(key) <= len(keyBuf) {
		n := copy(keyBuf[:], key)
		kb = keyBuf[:n]
	} else {
		kb = []byte(key)
	}
	if i, ok := idx.findEntry(kb); ok {
		return idx.decodeEntry(i), true
	}
	if i, ok := idx.findLemma(kb); ok {
		return idx.decodeEntry(i), true
	}
	for _, cand := range simpleStemCandidates(key) {
		if i, ok := idx.findEntry([]byte(cand)); ok {
			return idx.decodeEntry(i), true
		}
	}
	return Entry{}, false
}

func simpleStemCandidates(w string) []string {
	var out []string
	if strings.HasSuffix(w, "ies") && len(w) > 4 {
		out = append(out, w[:len(w)-3]+"y")
	}
	if strings.HasSuffix(w, "ied") && len(w) > 4 {
		out = append(out, w[:len(w)-3]+"y")
	}
	if strings.HasSuffix(w, "ing") && len(w) > 5 {
		out = append(out, w[:len(w)-3], w[:len(w)-3]+"e")
	}
	if strings.HasSuffix(w, "ed") && len(w) > 4 {
		out = append(out, w[:len(w)-2], w[:len(w)-1])
	}
	if strings.HasSuffix(w, "es") && len(w) > 4 {
		out = append(out, w[:len(w)-2])
	}
	if strings.HasSuffix(w, "s") && len(w) > 3 {
		out = append(out, w[:len(w)-1])
	}
	return out
}
