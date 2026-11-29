package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrayFlyoutViewUsesLockedCloseHelper(t *testing.T) {
	raw, err := os.ReadFile("tray.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	if strings.Contains(src, "a.trayFlyout.Close()") {
		t.Fatal("tray.go still calls a.trayFlyout.Close() without holding a.mu")
	}
}

func TestCorruptVocabAndNotebookRecoverFromBak(t *testing.T) {
	dir := t.TempDir()

	vPath := filepath.Join(dir, "vocabulary.json")
	if err := os.WriteFile(vPath, []byte(`[{"id":"broken"`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vPath+".bak", []byte(`[{"id":"v1","term":"resilient","definition":"有韧性的"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	vs := &VocabularyStore{path: vPath, entries: []VocabularyEntry{}}
	vs.load()
	if vs.Count() != 1 {
		t.Fatalf("vocabulary bak recovery count = %d, want 1", vs.Count())
	}
	if _, err := os.Stat(vPath + ".corrupt"); err != nil {
		t.Fatalf("expected .corrupt preserved alongside recovery: %v", err)
	}

	nPath := filepath.Join(dir, "notebook.json")
	if err := os.WriteFile(nPath, []byte(`[{"id":"broken"`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nPath+".bak", []byte(`[{"id":"n1","kind":"grammar","source":"Hello world."}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	ns := &NotebookStore{path: nPath, entries: []NotebookEntry{}}
	ns.load()
	if ns.Count() != 1 {
		t.Fatalf("notebook bak recovery count = %d, want 1", ns.Count())
	}
}

func TestDesktopExportCSVNeutralizesFormulas(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "out.csv")
	s := &VocabularyStore{
		path: filepath.Join(dir, "vocabulary.json"),
		entries: []VocabularyEntry{
			{Term: "=SUM(A1:A2)", Definition: "+1", Context: "@cmd"},
		},
	}
	if err := s.ExportCSV(csvPath); err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	raw, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "'=SUM(A1:A2)") || !strings.Contains(text, "'+1") || !strings.Contains(text, "'@cmd") {
		t.Fatalf("ExportCSV did not neutralize formula prefixes: %s", text)
	}
}

func TestCompareVersionsHandlesPrerelease(t *testing.T) {
	if compareVersions("1.7.0", "1.7.0-beta.1") <= 0 {
		t.Fatal("stable 1.7.0 must be newer than 1.7.0-beta.1")
	}
	if compareVersions("1.7.0-beta.1", "1.7.0") >= 0 {
		t.Fatal("1.7.0-beta.1 must be older than stable 1.7.0")
	}
	if compareVersions("1.7.0-beta.2", "1.7.0-beta.1") <= 0 {
		t.Fatal("1.7.0-beta.2 must be newer than 1.7.0-beta.1")
	}
}

func TestExportDiagnosticsReportRedactsSecrets(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "fastDictionary.log")
	if err := os.WriteFile(logPath, []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.AIKey = "sk-super-secret-plain-key"
	cfg.AIKeyEnc = "DPAPI_CIPHERTEXT_BLOB"
	cfg.AIKeyEncByProvider = map[string]string{"openai": "DPAPI_OPENAI_BLOB"}

	outPath, err := exportDiagnosticsReport(cfg, logPath)
	if err != nil {
		t.Fatalf("exportDiagnosticsReport: %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	report := string(raw)
	for _, secret := range []string{"sk-super-secret-plain-key", "DPAPI_CIPHERTEXT_BLOB", "DPAPI_OPENAI_BLOB"} {
		if strings.Contains(report, secret) {
			t.Fatalf("diagnostics report leaked secret %q", secret)
		}
	}
	if !strings.Contains(report, `"has_ai_key": true`) || !strings.Contains(report, "line2") {
		t.Fatalf("diagnostics report missing expected metadata/log: %s", report)
	}
}
