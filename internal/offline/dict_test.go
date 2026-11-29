package offline

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestStoreLookupAndConcurrency(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "ecdict.tsv.gz")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	_, _ = gz.Write([]byte("go\tgəʊ\tv. 去；走\\nn. 尝试\tzk gk cet4\tp:went/d:gone/i:going/3:goes\n"))
	_, _ = gz.Write([]byte("insane\tɪn'seɪn\tadj. 疯狂的；精神失常的；荒唐的\tcet6 ky toefl\t\n"))
	_ = gz.Close()
	_ = f.Close()

	st := NewStore(p)
	e, ok := st.Lookup("Insane")
	if !ok || e.Phonetic != "ɪn'seɪn" || len(e.Explains()) != 1 {
		t.Fatalf("Lookup(Insane) = (%+v, %v)", e, ok)
	}
	if e.TagLabel() != "六级 · 考研 · 托福" {
		t.Fatalf("TagLabel = %q", e.TagLabel())
	}

	e2, ok := st.Lookup("went")
	if !ok || e2.Word != "go" || len(e2.Explains()) != 2 {
		t.Fatalf("Lookup(went) = (%+v, %v)", e2, ok)
	}
	if e2.ExchangeLabel() == "" {
		t.Fatal("expected non-empty ExchangeLabel")
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if _, ok := st.Lookup("went"); !ok {
					t.Errorf("concurrent lookup failed")
				}
			}
		}()
	}
	wg.Wait()
}
