package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConfigLoadStripsBOMAndClampsBounds(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	raw := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{
		"popup_width": 9999,
		"audio_volume": 250,
		"window_opacity": 2.5
	}`)...)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	swapConfigPath(t, path)

	s := newStore()
	cfg := s.Get()
	if cfg.PopupWidth != 1200 {
		t.Fatalf("PopupWidth = %v, want 1200", cfg.PopupWidth)
	}
	if cfg.AudioVolume != 100 {
		t.Fatalf("AudioVolume = %d, want 100", cfg.AudioVolume)
	}
	if cfg.WindowOpacity != 0.95 {
		t.Fatalf("WindowOpacity = %v, want 0.95", cfg.WindowOpacity)
	}

	rawNeg := []byte(`{"audio_volume": -5, "popup_width": 100}`)
	if err := os.WriteFile(path, rawNeg, 0o644); err != nil {
		t.Fatalf("write negative config: %v", err)
	}
	s2 := newStore()
	cfg2 := s2.Get()
	if cfg2.AudioVolume != 80 {
		t.Fatalf("negative AudioVolume = %d, want 80", cfg2.AudioVolume)
	}
	if cfg2.PopupWidth != 360 {
		t.Fatalf("tiny PopupWidth = %v, want 360", cfg2.PopupWidth)
	}
}

func TestUpdateGuardsSealFailureAndPreservesEncryptedKey(t *testing.T) {
	src := readSourceFile(t, "config.go")
	updateBody := sourceFuncBody(t, src, "func (s *store) Update(")
	if !strings.Contains(updateBody, "if sealErr != nil") || !strings.Contains(updateBody, "} else if path != \"\" {") {
		t.Fatal("store.Update must skip saveConfig when sealAIKey fails")
	}
	sealBody := sourceFuncBody(t, src, "func (c *Config) sealAIKey(")
	if strings.Contains(sealBody, "if err != nil {\n\t\tc.AIKeyEnc = \"\"") {
		t.Fatal("sealAIKey must not wipe existing AIKeyEnc on encryption error")
	}
}

func TestQuitAppUnregistersShortcutsAndNextReviewClampsNegatives(t *testing.T) {
	mainSrc := readSourceFile(t, "main.go")
	quitBody := sourceFuncBody(t, mainSrc, "func (a *app) quitApp(")
	if !strings.Contains(quitBody, "mygo.GlobalShortcut.UnregisterAll()") {
		t.Fatal("quitApp must unregister global shortcuts on exit")
	}

	now := time.Date(2026, 11, 29, 2, 0, 0, 0, time.UTC)
	sched := nextReview(-10, -3, reviewGood, now)
	if sched.Count != 1 || sched.IntervalDays != 1 {
		t.Fatalf("nextReview(-10, -3, good) = %+v, want Count=1 IntervalDays=1", sched)
	}
}
