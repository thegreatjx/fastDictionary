package offline

import (
	"bufio"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"sort"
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

	once       sync.Once
	entries    map[string]Entry
	lemmas     map[string]string
	sortedKeys []string
	loaded     bool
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
			f, err := os.Open(p)
			if err != nil {
				continue
			}
			var r io.Reader = f
			if strings.HasSuffix(strings.ToLower(p), ".gz") {
				gz, gzErr := gzip.NewReader(f)
				if gzErr != nil {
					f.Close()
					continue
				}
				r = gz
				err = s.loadReader(r)
				gz.Close()
			} else {
				err = s.loadReader(r)
			}
			f.Close()
			if err == nil && len(s.entries) > 0 {
				s.loaded = true
				return
			}
		}
	})
}

func (s *Store) loadReader(r io.Reader) error {
	entries := make(map[string]Entry, 65536)
	lemmas := make(map[string]string, 65536)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) < 3 {
			continue
		}
		w := strings.TrimSpace(cols[0])
		if w == "" {
			continue
		}
		key := strings.ToLower(w)
		e := Entry{
			Word:        w,
			Phonetic:    strings.TrimSpace(cols[1]),
			Translation: strings.TrimSpace(cols[2]),
		}
		if len(cols) > 3 {
			e.Tag = strings.TrimSpace(cols[3])
		}
		if len(cols) > 4 {
			e.Exchange = strings.TrimSpace(cols[4])
		}
		entries[key] = e
		if e.Exchange != "" {
			for _, seg := range strings.Split(e.Exchange, "/") {
				k, v, ok := strings.Cut(seg, ":")
				if !ok || k == "0" || k == "1" {
					continue
				}
				form := strings.ToLower(strings.TrimSpace(v))
				if form != "" && form != key {
					if _, exists := lemmas[form]; !exists {
						lemmas[form] = key
					}
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s.entries = entries
	s.lemmas = lemmas
	s.sortedKeys = keys
	return nil
}

func (s *Store) PrefixSearch(prefix string, limit int) []Entry {
	s.load()
	if len(s.sortedKeys) == 0 || limit <= 0 {
		return nil
	}
	p := strings.ToLower(strings.TrimSpace(prefix))
	if p == "" {
		return nil
	}
	idx := sort.SearchStrings(s.sortedKeys, p)
	var tagged, plain []Entry
	maxScan := limit * 12
	if maxScan < 200 {
		maxScan = 200
	}
	for i := idx; i < len(s.sortedKeys) && i-idx < maxScan; i++ {
		k := s.sortedKeys[i]
		if !strings.HasPrefix(k, p) {
			break
		}
		e := s.entries[k]
		if k == p {
			tagged = append([]Entry{e}, tagged...)
			continue
		}
		if e.Tag != "" {
			if len(tagged) < limit {
				tagged = append(tagged, e)
			}
		} else if len(plain) < limit {
			plain = append(plain, e)
		}
		if len(tagged) >= limit {
			break
		}
	}
	out := make([]Entry, 0, limit)
	for _, e := range tagged {
		if len(out) >= limit {
			break
		}
		out = append(out, e)
	}
	for _, e := range plain {
		if len(out) >= limit {
			break
		}
		out = append(out, e)
	}
	return out
}

func (s *Store) Count() int {
	s.load()
	return len(s.entries)
}

func (s *Store) Lookup(word string) (Entry, bool) {
	s.load()
	if len(s.entries) == 0 {
		return Entry{}, false
	}
	key := strings.ToLower(strings.TrimSpace(word))
	if key == "" {
		return Entry{}, false
	}
	if e, ok := s.entries[key]; ok {
		return e, true
	}
	if base, ok := s.lemmas[key]; ok {
		if e, ok := s.entries[base]; ok {
			return e, true
		}
	}
	for _, cand := range simpleStemCandidates(key) {
		if e, ok := s.entries[cand]; ok {
			return e, true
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
