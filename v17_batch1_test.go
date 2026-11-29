package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCustomTTSEndpointPolicy(t *testing.T) {
	got, err := customTTSEndpoint("https://api.openai.com/v1")
	if err != nil || got != "https://api.openai.com/v1/audio/speech" {
		t.Fatalf("customTTSEndpoint = (%q, %v)", got, err)
	}
	got, err = customTTSEndpoint("http://127.0.0.1:8880/v1/audio/speech")
	if err != nil || got != "http://127.0.0.1:8880/v1/audio/speech" {
		t.Fatalf("local customTTSEndpoint = (%q, %v)", got, err)
	}
	if _, err := customTTSEndpoint("http://api.openai.com/v1/audio/speech"); err == nil {
		t.Fatal("remote http:// TTS endpoint must be rejected")
	}
}

func TestFetchCustomTTSAndCache(t *testing.T) {
	var hits atomic.Int32
	fakeMP3 := bytes.Repeat([]byte{0xFF, 0xFB, 0x90, 0x64}, 128)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Authorization") != "Bearer sk-tts-test" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if body["model"] != "tts-1-hd" || body["voice"] != "nova" || body["input"] != "hello custom tts" {
			http.Error(w, "unexpected payload", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(fakeMP3)
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.TTSMode = ttsModeCustom
	cfg.TTSURL = srv.URL + "/v1"
	cfg.TTSModel = "tts-1-hd"
	cfg.TTSVoice = "nova"
	cfg.TTSKey = "sk-tts-test"

	p1, err := FetchCustomTTS(context.Background(), cfg, "hello custom tts")
	if err != nil {
		t.Fatalf("FetchCustomTTS #1: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(p1) })

	p2, err := FetchCustomTTS(context.Background(), cfg, "hello custom tts")
	if err != nil {
		t.Fatalf("FetchCustomTTS #2: %v", err)
	}
	if p1 != p2 || hits.Load() != 1 {
		t.Fatalf("expected cache hit: p1=%q p2=%q hits=%d", p1, p2, hits.Load())
	}
}

func TestTTSKeyDPAPIRoundtrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	s := &store{cfg: DefaultConfig(), path: path}
	s.Update(func(c *Config) {
		c.TTSMode = ttsModeCustom
		c.TTSURL = "https://api.openai.com/v1/audio/speech"
		c.TTSKey = "sk-tts-roundtrip-secret"
	})

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sk-tts-roundtrip-secret") {
		t.Fatal("plaintext TTS key leaked to config.json")
	}

	s2 := &store{cfg: DefaultConfig(), path: path}
	if !s2.load() {
		t.Fatal("failed to reload config")
	}
	if got := s2.Get().TTSKey; got != "sk-tts-roundtrip-secret" {
		t.Fatalf("reloaded TTSKey = %q, want sk-tts-roundtrip-secret", got)
	}
}

func TestWarmPaperThemeChoiceAndSurface(t *testing.T) {
	ch := accentThemeChoice("paper")
	if ch.Value != "paper" || ch.Label != "暖纸" {
		t.Fatalf("accentThemeChoice(paper) = %+v", ch)
	}
	at := newAppTheme(ch.Light)
	if at.Surface == newAppTheme(accentChoices[0].Light).Surface {
		t.Fatal("paper theme should use warm paper surface distinct from default white")
	}
}
