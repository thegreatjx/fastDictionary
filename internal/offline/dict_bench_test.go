package offline

import (
	"os"
	"path/filepath"
	"testing"
)

func realDictPath(b *testing.B) string {
	p := filepath.Join("..", "..", "dict", "ecdict.tsv.gz")
	if _, err := os.Stat(p); err != nil {
		b.Skipf("ecdict.tsv.gz not present: %v", err)
	}
	return p
}

func BenchmarkColdLoad(b *testing.B) {
	p := realDictPath(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st := NewStore(p)
		if st.Count() == 0 {
			b.Fatal("empty store")
		}
	}
}

func BenchmarkLookup(b *testing.B) {
	p := realDictPath(b)
	st := NewStore(p)
	if st.Count() == 0 {
		b.Fatal("empty store")
	}
	words := []string{"dictionary", "went", "running", "ephemeral", "nonexistentwordxyz"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = st.Lookup(words[i%len(words)])
	}
}

func BenchmarkPrefixSearch(b *testing.B) {
	p := realDictPath(b)
	st := NewStore(p)
	if st.Count() == 0 {
		b.Fatal("empty store")
	}
	prefixes := []string{"dict", "un", "re", "pro", "trans"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = st.PrefixSearch(prefixes[i%len(prefixes)], 24)
	}
}
