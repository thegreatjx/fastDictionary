package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoUnsafeLazyDLL(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "build", "docs", "indra-models", "resources", "scripts", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "syscall.NewLazyDLL(") {
			t.Errorf("%s uses syscall.NewLazyDLL; use golang.org/x/sys/windows.NewLazySystemDLL instead", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestIndraRuntimeCandidatesExcludeWorkingDir(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	wdDLL := filepath.Join(wd, "onnxruntime.dll")
	exe, _ := os.Executable()
	exeDLL := filepath.Join(filepath.Dir(exe), "onnxruntime.dll")
	if strings.EqualFold(wdDLL, exeDLL) {
		t.Skip("executable resides in working directory")
	}
	t.Setenv(indraRuntimeEnv, "")
	for _, cand := range indraRuntimeCandidates() {
		if strings.EqualFold(cand, wdDLL) {
			t.Fatalf("indraRuntimeCandidates must not include cwd DLL: %s", cand)
		}
	}
}

func TestIndraEnvOverrideBlockedInShippedBuild(t *testing.T) {
	prev := buildStamp
	buildStamp = "2026-11-29T13:00"
	defer func() { buildStamp = prev }()

	t.Setenv(indraRuntimeEnv, `C:\evil\onnxruntime.dll`)
	t.Setenv(indraModelDirEnv, `C:\evil\models`)

	for _, cand := range indraRuntimeCandidates() {
		if strings.EqualFold(cand, `C:\evil\onnxruntime.dll`) {
			t.Fatalf("shipped build must ignore %s override", indraRuntimeEnv)
		}
	}
	for _, dir := range indraLookupDirs() {
		if strings.EqualFold(dir, `C:\evil\models`) {
			t.Fatalf("shipped build must ignore %s override", indraModelDirEnv)
		}
	}
}

func TestAIBaseURLHTTPSPolicy(t *testing.T) {
	allowed := []string{
		"https://api.openai.com/v1",
		"http://127.0.0.1:11434/v1",
		"http://localhost:3425/v1/chat/completions",
		"http://[::1]:8080/v1",
		"http://192.168.1.50:11434/v1",
	}
	for _, raw := range allowed {
		if _, err := aiBaseURL(raw, false); err != nil {
			t.Errorf("aiBaseURL(%q) unexpected error: %v", raw, err)
		}
	}

	blocked := []string{
		"http://api.openai.com/v1",
		"http://8.8.8.8/v1",
		"http://example.com:8080/v1",
	}
	for _, raw := range blocked {
		if _, err := aiBaseURL(raw, false); err == nil {
			t.Errorf("aiBaseURL(%q) expected HTTPS policy error, got nil", raw)
		}
	}
}
