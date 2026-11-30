package offline

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

	once   sync.Once
	idx    *flatIndex
	loaded bool
}

func NewStore(paths ...string) *Store {
	return &Store{Paths: paths}
}

func DefaultPaths() []string {
	var out []string
	if exe, err := os.Executable(); err == nil {
		base := filepath.Dir(exe)
		out = append(out, filepath.Join(base, "dict", "ecdict.tsv.gz"))
	}
	out = append(out, filepath.Join("dict", "ecdict.tsv.gz"))
	return out
}

var defaultStore = &Store{}

func Lookup(word string) (Entry, bool) {
	return defaultStore.Lookup(word)
}

func PrefixSearch(prefix string, limit int) []Entry {
	return defaultStore.PrefixSearch(prefix, limit)
}

func Available() bool {
	return defaultStore.Count() > 0
}

func (s *Store) load() {
	s.once.Do(func() {
		paths := s.Paths
		if len(paths) == 0 {
			paths = DefaultPaths()
		}
		for _, p := range paths {
			info, err := os.Stat(p)
			if err != nil {
				continue
			}
			srcSize := info.Size()
			srcMod := info.ModTime().UnixNano()
			idxPath := p + ".fdix"
			if idx, ok := loadFlatIndexFile(idxPath, srcSize, srcMod); ok {
				s.idx = idx
				s.loaded = true
				return
			}
			f, err := os.Open(p)
			if err != nil {
				continue
			}
			var r io.Reader = f
			var idx *flatIndex
			if strings.HasSuffix(strings.ToLower(p), ".gz") {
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
				s.idx = idx
				s.loaded = true
				writeFlatIndexFile(idxPath, idx.data)
				return
			}
		}
	})
}

func (s *Store) PrefixSearch(prefix string, limit int) []Entry {
	s.load()
	if s.idx == nil || s.idx.entryCount == 0 || limit <= 0 {
		return nil
	}
	p := strings.ToLower(strings.TrimSpace(prefix))
	if p == "" {
		return nil
	}
	pBytes := []byte(p)
	start, _ := s.idx.findEntry(pBytes)
	maxScan := limit * 128
	if maxScan < 8192 {
		maxScan = 8192
	}
	exactIdx := -1
	taggedIdx := make([]int, 0, limit)
	plainIdx := make([]int, 0, limit)
	for i := start; i < s.idx.entryCount && i-start < maxScan; i++ {
		k := s.idx.entryKey(i)
		if !bytes.HasPrefix(k, pBytes) {
			break
		}
		if len(k) == len(pBytes) {
			exactIdx = i
			continue
		}
		if s.idx.entryFlags(i)&flagHasTag != 0 {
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
		out = append(out, s.idx.decodeEntry(exactIdx))
	}
	for _, i := range taggedIdx {
		if len(out) >= limit {
			break
		}
		out = append(out, s.idx.decodeEntry(i))
	}
	for _, i := range plainIdx {
		if len(out) >= limit {
			break
		}
		out = append(out, s.idx.decodeEntry(i))
	}
	return out
}

func (s *Store) Count() int {
	s.load()
	if s.idx == nil {
		return 0
	}
	return s.idx.entryCount
}

func (s *Store) Lookup(word string) (Entry, bool) {
	s.load()
	if s.idx == nil || s.idx.entryCount == 0 {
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
	if i, ok := s.idx.findEntry(kb); ok {
		return s.idx.decodeEntry(i), true
	}
	if i, ok := s.idx.findLemma(kb); ok {
		return s.idx.decodeEntry(i), true
	}
	for _, cand := range simpleStemCandidates(key) {
		if i, ok := s.idx.findEntry([]byte(cand)); ok {
			return s.idx.decodeEntry(i), true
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
