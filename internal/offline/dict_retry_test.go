package offline

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOfflineLoadFailureIsNotReadyAndCanRecover(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "late-dict.tsv")
	st := NewStore(p)

	st.load()
	if st.ready.Load() {
		t.Fatal("load() failure must not mark dictionary ready")
	}
	ready, reason := st.LoadStatus()
	if ready || reason == "" {
		t.Fatalf("expected not-ready status with reason, got ready=%v reason=%q", ready, reason)
	}

	// Simulate Android asset extraction finishing AFTER the first failed load attempt.
	content := "insane\t\u026a\u02c8se\u026an\tadj. \u75af\u72c2\u7684\nhello\th\u0259\u02c8l\u0259\u028a\tint. \u4f60\u597d\n"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	// Simulate retry backoff elapsed.
	st.loadMu.Lock()
	st.nextRetry = st.nextRetry.Add(-10 * 1e9)
	st.loadMu.Unlock()

	st.load()
	if !st.ready.Load() {
		t.Fatal("expected load() to recover once dictionary file appears; once-lock bug regressed")
	}
	e, ok := st.LookupIfReady("insane")
	if !ok || e.Word != "insane" {
		t.Fatalf("LookupIfReady(insane) after recovery = (%+v, %v)", e, ok)
	}
}
