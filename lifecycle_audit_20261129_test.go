package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRotatingLogWriterRotatesAtRuntime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	var rotations atomic.Int32

	w, err := newRotatingLogWriter(path, 32, func(f *os.File) {
		if f != nil {
			rotations.Add(1)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if _, err := w.Write([]byte("12345678901234567890\n")); err != nil {
		t.Fatal(err)
	}
	if rotations.Load() != 0 {
		t.Fatalf("unexpected early rotation: %d", rotations.Load())
	}
	if _, err := w.Write([]byte("abcdefghijklmnopqrst\n")); err != nil {
		t.Fatal(err)
	}
	if rotations.Load() != 1 {
		t.Fatalf("expected 1 runtime rotation, got %d", rotations.Load())
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	backup, err := os.ReadFile(path + logBackupSuffix)
	if err != nil {
		t.Fatalf("missing backup log: %v", err)
	}
	if !strings.Contains(string(backup), "12345678901234567890") {
		t.Fatalf("backup content = %q", string(backup))
	}
	current, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing current log: %v", err)
	}
	if !strings.Contains(string(current), "abcdefghijklmnopqrst") {
		t.Fatalf("current content = %q", string(current))
	}
}

func TestAcquireSingleInstanceLockTakeoverPollsUntilFree(t *testing.T) {
	if acquireSingleInstanceLock(false, func() bool { return false }, time.Second, time.Millisecond) {
		t.Fatal("non-takeover launch must fail immediately when lock is busy")
	}

	var attempts int
	got := acquireSingleInstanceLock(true, func() bool {
		attempts++
		return attempts >= 3
	}, 200*time.Millisecond, 5*time.Millisecond)
	if !got || attempts != 3 {
		t.Fatalf("takeover lock = %v after %d attempts, want true after 3", got, attempts)
	}
}

func TestShutdownResourcesFlushesCache(t *testing.T) {
	prevUnreg := unregisterHotkeysFunc
	unregCalled := false
	unregisterHotkeysFunc = func() { unregCalled = true }
	t.Cleanup(func() { unregisterHotkeysFunc = prevUnreg })

	dir := t.TempDir()
	cachePath := filepath.Join(dir, "query_cache.json")
	qc := newQueryCache(cachePath)
	qc.persistDelay = 10 * time.Second
	qc.putTranslation("hello|zh-Hans|auto", cachedTranslation{
		Target: "你好",
		Engine: "微软",
	})

	a := &app{cache: qc}
	a.flushOnBeforeQuit()

	if !unregCalled {
		t.Fatal("expected shutdownResources to unregister global hotkeys")
	}
	raw, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("expected cache file flushed on shutdown: %v", err)
	}
	if !strings.Contains(string(raw), "你好") {
		t.Fatalf("flushed cache missing entry: %s", string(raw))
	}
}
