package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestYoudaoAudioCacheNameAvoidsCollisionsAndLongPaths(t *testing.T) {
	a := youdaoAudioCacheName("it's", true)
	b := youdaoAudioCacheName("it_s", true)
	if a == b {
		t.Fatalf("cache filenames collided: %q == %q", a, b)
	}
	longWord := strings.Repeat("a", 200)
	longName := youdaoAudioCacheName(longWord, false)
	if len(longName) > 64 {
		t.Fatalf("cache filename too long (%d): %q", len(longName), longName)
	}
	if !strings.HasSuffix(longName, "_uk.mp3") {
		t.Fatalf("unexpected suffix: %q", longName)
	}
}

func TestDoubleClickSlackXYAtLeastFloor(t *testing.T) {
	dx, dy := doubleClickSlackXY()
	if dx < doubleClickSlack || dy < doubleClickSlack {
		t.Fatalf("doubleClickSlackXY() = (%d, %d), want >= %d", dx, dy, doubleClickSlack)
	}
}

func TestExportHTMLUsesRFC4180CSVAndFormulaGuard(t *testing.T) {
	dir := t.TempDir()
	s := &VocabularyStore{
		path: filepath.Join(dir, "vocabulary.json"),
		entries: []VocabularyEntry{
			{Term: "hello", Definition: "a, b", Context: "=cmd|' /C calc'!A0"},
		},
	}
	outPath, err := s.ExportHTML()
	if err != nil {
		t.Fatalf("ExportHTML: %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read exported html: %v", err)
	}
	page := string(raw)
	if strings.Contains(page, "replace(/,/g,'，')") {
		t.Fatal("ExportHTML CSV helper still corrupts English commas into Chinese commas")
	}
	if !strings.Contains(page, "/^[=+\\-@\\t\\r]/") {
		t.Fatal("ExportHTML CSV helper missing Excel formula neutralization")
	}
}
