package main

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestHomeTranslateLangs_ManualSameLangFallback(t *testing.T) {
	cfg := Config{TargetLang: "zh-Hans", SecondLang: "en"}
	from, to := homeTranslateLangs(cfg, "你好世界", "zh-Hans")
	if from != "zh-Hans" || to != "en" {
		t.Fatalf("homeTranslateLangs(zh-Hans -> zh-Hans) = (%q, %q), want (zh-Hans, en)", from, to)
	}
	from2, to2 := homeTranslateLangs(Config{TargetLang: "en", SecondLang: "en"}, "hello", "en")
	if from2 != "en" || to2 != "zh-Hans" {
		t.Fatalf("homeTranslateLangs(en -> en) = (%q, %q), want (en, zh-Hans)", from2, to2)
	}
}

func TestFormatHistoryTime_CalendarYesterdayAndTimezone(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 21, 15, 30, 0, 0, loc)
	yesterdayMorning := time.Date(2026, 12, 20, 9, 0, 0, 0, loc)
	if got := formatHistoryTime(yesterdayMorning, now); got != "昨天" {
		t.Fatalf("yesterday 09:00 vs today 15:30 = %q, want 昨天", got)
	}
	todayUTC := time.Date(2026, 12, 20, 18, 15, 0, 0, time.UTC)
	if got := formatHistoryTime(todayUTC, now); got != "02:15" {
		t.Fatalf("UTC 18:15 (= CST 02:15 today) = %q, want 02:15", got)
	}
}

func TestConfigDecryptFailurePreservesEncryptedKey(t *testing.T) {
	cfg := Config{
		AIProvider:         "openai",
		AIKeyEnc:           "invalid-dpapi-blob",
		AIKeyEncByProvider: map[string]string{"openai": "invalid-dpapi-blob"},
		TTSKeyEnc:          "invalid-tts-blob",
	}
	if err := cfg.restoreAIKeyFor("openai"); err == nil {
		t.Fatal("expected decrypt error for invalid blob")
	}
	cfg.ttsKeyDecryptFailed = true
	if err := cfg.sealAIKey(); err != nil {
		t.Fatalf("sealAIKey failed: %v", err)
	}
	if cfg.AIKeyEnc != "invalid-dpapi-blob" || cfg.providerKeyEnc("openai") != "invalid-dpapi-blob" {
		t.Fatalf("encrypted AI key was wiped on decrypt failure: enc=%q map=%v", cfg.AIKeyEnc, cfg.AIKeyEncByProvider)
	}
	if cfg.TTSKeyEnc != "invalid-tts-blob" {
		t.Fatalf("encrypted TTS key was wiped on decrypt failure: %q", cfg.TTSKeyEnc)
	}

	cfg.AIKey = "new-key"
	if err := cfg.sealAIKey(); err != nil {
		t.Fatalf("sealAIKey with new key failed: %v", err)
	}
	if cfg.AIKeyEnc == "" || cfg.AIKeyEnc == "invalid-dpapi-blob" || cfg.aiKeyDecryptFailed {
		t.Fatalf("new key did not replace preserved blob: enc=%q failed=%v", cfg.AIKeyEnc, cfg.aiKeyDecryptFailed)
	}
}

func TestSanitizeURLErrorAndBreaker4xx(t *testing.T) {
	rawErr := &url.Error{
		Op:  "Get",
		URL: "https://translate.googleapis.com/translate_a/single?client=gtx&q=top-secret-password",
		Err: errors.New("dial tcp timeout"),
	}
	clean := sanitizeURLError(rawErr)
	if strings.Contains(clean.Error(), "top-secret-password") {
		t.Fatalf("sanitizeURLError leaked query string: %v", clean)
	}
	if shouldRecordBreaker(context.Background(), errors.New("google: http 414")) {
		t.Fatal("http 414 should not trip engine circuit breaker")
	}
	if shouldRecordBreaker(context.Background(), errors.New("google: http 400")) {
		t.Fatal("http 400 should not trip engine circuit breaker")
	}
}

func TestUpdateNumericVersionAndTrustedURL(t *testing.T) {
	if got := compareVersions("V1.9.0", "v1.8.1"); got <= 0 {
		t.Fatalf("compareVersions(V1.9.0, v1.8.1) = %d, want > 0", got)
	}
	if isTrustedReleaseURL("http://evil.example/releases/tag/v9.9.9", nil) {
		t.Fatal("untrusted http host should be rejected")
	}
	if !isTrustedReleaseURL("https://github.com/thegreatjx/fastDictionary/releases/tag/v1.9.0", nil) {
		t.Fatal("official https github release URL should be trusted")
	}
}

func TestSettingsGeneralTriggerCallsApplySelectionMode(t *testing.T) {
	data, err := os.ReadFile("settings_pages.go")
	if err != nil {
		t.Fatalf("read settings_pages.go: %v", err)
	}
	src := string(data)
	idx := strings.Index(src, `sc.Row("划词触发方式"`)
	if idx < 0 {
		t.Fatal("pageGeneral 划词触发方式 not found")
	}
	chunk := src[idx : idx+450]
	if !strings.Contains(chunk, "a.applySelectionMode()") {
		t.Fatal("pageGeneral 划词触发方式 missing a.applySelectionMode()")
	}
}

func TestIsRemovableOCRPath_SnipCacheAndTempOnly(t *testing.T) {
	if cacheDir, err := snipCacheDir(); err == nil && cacheDir != "" {
		if !isRemovableOCRPath(cacheDir + string(os.PathSeparator) + "snip-12345-1.png") {
			t.Fatal("snipCacheDir snip-*.png should be removable")
		}
		if isRemovableOCRPath(cacheDir + string(os.PathSeparator) + "other.png") {
			t.Fatal("non-snip png inside cacheDir should not be removable")
		}
	}
	if !isRemovableOCRPath(os.TempDir() + string(os.PathSeparator) + "ocr-123.png") {
		t.Fatal("TempDir png should be removable")
	}
	if isRemovableOCRPath(`C:\Windows\System32\important.png`) {
		t.Fatal("arbitrary system path must not be removable")
	}
}
