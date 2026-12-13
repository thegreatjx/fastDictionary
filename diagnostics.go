package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http/httpproxy"
)

type engineProbeItem struct {
	Engine  string
	OK      bool
	Latency time.Duration
	Err     string
}

type engineProbeState struct {
	Running bool
	Results []engineProbeItem
	Proxy   string
}

func proxyStatusSummary(cfg Config) string {
	mode := normalizeProxyMode(cfg.ProxyMode)
	req, _ := http.NewRequest(http.MethodGet, "https://translate.googleapis.com/", nil)
	switch mode {
	case proxyModeDirect:
		return "当前出口：直连"
	case proxyModeCustom:
		u, err := parseProxyAddress(cfg.ProxyURL, "https")
		if err != nil || u == nil {
			return "当前出口：直连（自定义代理地址未填写或无效）"
		}
		return "当前出口：自定义代理（" + u.String() + "）"
	default:
		if envU, err := httpproxy.FromEnvironment().ProxyFunc()(req.URL); err == nil && envU != nil {
			return "当前出口：环境变量代理（" + envU.String() + "）"
		}
		st := cachedSystemProxy()
		if !st.enabled || strings.TrimSpace(st.server) == "" {
			return "当前出口：直连（Windows 系统代理未开启）"
		}
		u, err := parseProxyAddress(st.server, "https")
		if err != nil || u == nil {
			return "当前出口：直连（系统代理地址无效）"
		}
		return "当前出口：Windows 系统代理（" + u.String() + "）"
	}
}

func (a *app) engineProbeSnapshot() engineProbeState {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.engineProbe
	if len(out.Results) > 0 {
		out.Results = append([]engineProbeItem(nil), out.Results...)
	}
	return out
}

func (a *app) probeTranslateEnginesAsync() {
	a.mu.Lock()
	if a.engineProbe.Running {
		a.mu.Unlock()
		return
	}
	cfg := a.store.Get()
	a.engineProbe = engineProbeState{
		Running: true,
		Proxy:   proxyStatusSummary(cfg),
	}
	a.mu.Unlock()
	a.settingsRefresh()

	go func() {
		defer recoverLog("diagnostics.go:probeTranslateEnginesAsync")
		invalidateProxyCache()
		proxySummary := proxyStatusSummary(a.store.Get())

		type target struct {
			name string
			run  func(context.Context) error
		}
		targets := []target{
			{
				name: "有道",
				run: func(ctx context.Context) error {
					_, err := YoudaoTranslate(ctx, "hello", "en", "zh-Hans")
					return err
				},
			},
			{
				name: "微软",
				run: func(ctx context.Context) error {
					_, err := MicrosoftTranslate(ctx, "hello", "en", "zh-Hans")
					return err
				},
			},
			{
				name: "谷歌",
				run: func(ctx context.Context) error {
					_, _, err := googleTranslate(ctx, "hello", "en", "zh-Hans", true)
					return err
				},
			},
			{
				name: "腾讯",
				run: func(ctx context.Context) error {
					_, err := tencentTranslate(ctx, "good morning", "en", "zh-Hans")
					return err
				},
			},
		}

		results := make([]engineProbeItem, len(targets))
		var wg sync.WaitGroup
		for i, tg := range targets {
			i, tg := i, tg
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer recoverLog("diagnostics.go:probeEngine")
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				start := time.Now()
				err := tg.run(ctx)
				item := engineProbeItem{
					Engine:  tg.name,
					OK:      err == nil,
					Latency: time.Since(start).Round(time.Millisecond),
				}
				if err != nil {
					item.Err = err.Error()
				}
				results[i] = item
			}()
		}
		wg.Wait()

		a.mu.Lock()
		a.engineProbe = engineProbeState{
			Running: false,
			Results: results,
			Proxy:   proxySummary,
		}
		a.mu.Unlock()
		a.settingsRefresh()
	}()
}

func redactConfigForDiagnostics(cfg Config) map[string]any {
	clone := cloneConfig(cfg)
	clone.AIKey = ""
	clone.AIKeyEnc = ""
	clone.AIKeyEncByProvider = nil
	clone.TTSKey = ""
	clone.TTSKeyEnc = ""
	raw, err := json.Marshal(clone)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{"error": err.Error()}
	}
	delete(out, "ai_key_enc")
	delete(out, "ai_key_enc_by_provider")
	delete(out, "tts_key_enc")
	out["has_ai_key"] = normalizeAPIKey(cfg.AIKey) != "" || cfg.AIKeyEnc != ""
	out["has_tts_key"] = normalizeAPIKey(cfg.TTSKey) != "" || cfg.TTSKeyEnc != ""
	return out
}

func tailLinesOfFile(path string, maxLines int) string {
	if path == "" || maxLines <= 0 {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func exportDiagnosticsReport(cfg Config, logPath string) (string, error) {
	dir := filepath.Dir(logPath)
	if dir == "" || dir == "." {
		dir = os.TempDir()
	}
	outPath := filepath.Join(dir, fmt.Sprintf("fastDictionary_diagnostics_%s.txt", time.Now().Format("20060102_150405")))

	var sb strings.Builder
	fmt.Fprintf(&sb, "fastDictionary Diagnostics Report\n")
	fmt.Fprintf(&sb, "Generated: %s\n", time.Now().Format(time.RFC3339))
	fmt.Fprintf(&sb, "Version:   %s (build %s)\n", appVersion, buildStamp)
	fmt.Fprintf(&sb, "Runtime:   %s/%s %s (elevated=%v)\n", runtime.GOOS, runtime.GOARCH, runtime.Version(), currentProcessElevated())
	fmt.Fprintf(&sb, "Proxy:     mode=%s | %s\n", normalizeProxyMode(cfg.ProxyMode), proxyStatusSummary(cfg))
	fmt.Fprintf(&sb, "Vocab:     %d entries | Notebook: %d entries\n\n", GetVocabularyStore().Count(), GetNotebookStore().Count())

	sb.WriteString("=== Engine Health ===\n")
	for _, h := range engineHealths() {
		fmt.Fprintf(&sb, "- %s: open=%v fails=%d\n", h.Engine, h.Open, h.Fails)
	}

	sb.WriteString("\n=== Redacted Config ===\n")
	if cfgJSON, err := json.MarshalIndent(redactConfigForDiagnostics(cfg), "", "  "); err == nil {
		sb.Write(cfgJSON)
		sb.WriteByte('\n')
	}

	if tail := tailLinesOfFile(logPath, 200); tail != "" {
		sb.WriteString("\n=== Recent Log (last 200 lines) ===\n")
		sb.WriteString(tail)
		sb.WriteByte('\n')
	}

	if err := atomicWriteFile(outPath, []byte(sb.String()), atomicWriteOptions{retries: 3}); err != nil {
		return "", err
	}
	return outPath, nil
}
