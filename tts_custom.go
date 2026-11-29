package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	ttsModeDefault = "default"
	ttsModeCustom  = "custom"
)

var customTTSClient = &http.Client{Timeout: 20 * time.Second, Transport: sharedAppTransport}

func normalizeTTSMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), ttsModeCustom) {
		return ttsModeCustom
	}
	return ttsModeDefault
}

func customTTSEndpoint(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("未填写自定义 TTS 地址")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" {
		return "", fmt.Errorf("TTS 地址必须是有效的 http:// 或 https:// 地址")
	}
	if u.Scheme == "http" && !isLocalOrPrivateHost(u.Hostname()) {
		return "", fmt.Errorf("远程 TTS 地址必须使用 https://（仅本机或局域网允许 http://）")
	}
	p := strings.TrimRight(u.Path, "/")
	if p == "" || p == "/v1" {
		p += "/audio/speech"
	} else if !strings.HasSuffix(p, "/audio/speech") && strings.HasSuffix(p, "/v1") {
		p += "/audio/speech"
	}
	u.Path = p
	u.RawPath = ""
	return u.String(), nil
}

func FetchCustomTTS(ctx context.Context, cfg Config, text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("custom tts: empty text")
	}
	endpoint, err := customTTSEndpoint(cfg.TTSURL)
	if err != nil {
		return "", err
	}
	model := strings.TrimSpace(cfg.TTSModel)
	if model == "" {
		model = "tts-1"
	}
	voice := strings.TrimSpace(cfg.TTSVoice)
	if voice == "" {
		voice = "alloy"
	}

	dir := filepath.Join(os.TempDir(), "fastDictionary_audio")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(endpoint + "\x00" + model + "\x00" + voice + "\x00" + text))
	outPath := filepath.Join(dir, "custom_"+hex.EncodeToString(sum[:8])+".mp3")
	if fi, err := os.Stat(outPath); err == nil && fi.Size() >= 256 {
		return outPath, nil
	}

	payload, err := json.Marshal(map[string]any{
		"model":           model,
		"input":           text,
		"voice":           voice,
		"response_format": "mp3",
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "fastDictionary (Windows)")
	if key := normalizeAPIKey(cfg.TTSKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := customTTSClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("custom tts: http %d", resp.StatusCode)
	}

	f, err := os.CreateTemp(dir, filepath.Base(outPath)+".*.part")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	n, copyErr := io.Copy(f, io.LimitReader(resp.Body, maxAudioDownloadBytes+1))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil || n < 256 || n > maxAudioDownloadBytes {
		_ = os.Remove(tmp)
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if n > maxAudioDownloadBytes {
			return "", fmt.Errorf("custom tts: audio too large (%d bytes)", n)
		}
		return "", fmt.Errorf("custom tts: short audio (%d bytes)", n)
	}
	if err := os.Rename(tmp, outPath); err != nil {
		_ = os.Remove(tmp)
		if fi, statErr := os.Stat(outPath); statErr == nil && fi.Size() >= 256 {
			return outPath, nil
		}
		return "", err
	}
	return outPath, nil
}
