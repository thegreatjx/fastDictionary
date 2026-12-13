package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"
)

var tencentClient = &http.Client{Timeout: 10 * time.Second, Transport: sharedAppTransport}

const (
	tencentDefaultURL   = magpieDefaultEndpoint
	tencentDefaultModel = "txhy-translate/hy"
)

var tencentAPIURL = tencentDefaultURL

var tencentTargets = map[string]bool{
	"zh-Hans": true, "zh-Hant": true,
	"en": true, "ja": true, "ko": true,
	"fr": true, "de": true, "es": true, "pt": true, "it": true,
	"ru": true, "tr": true,
	"th": true, "vi": true, "ar": true,
}

func tencentSupportsTarget(tag string) bool {
	if runtime.GOOS == "android" {
		return false
	}
	return tencentTargets[strings.TrimSpace(tag)]
}

func tencentRaceEnabled() bool {
	if runtime.GOOS == "android" {
		return false
	}
	st := getActiveStore()
	if st == nil {
		return false
	}
	cfg := st.Get()
	return cfg.AIEnabled && strings.EqualFold(strings.TrimSpace(cfg.AIProvider), "magpie")
}

func tencentTargetName(tag string) string {
	switch strings.ToLower(strings.TrimSpace(tag)) {
	case "zh-hans", "zh-cn", "zh":
		return "Chinese"
	case "zh-hant", "zh-tw", "zh-hk":
		return "Traditional Chinese"
	case "en":
		return "English"
	case "ja":
		return "Japanese"
	case "ko":
		return "Korean"
	case "fr":
		return "French"
	case "de":
		return "German"
	case "es":
		return "Spanish"
	case "pt":
		return "Portuguese"
	case "it":
		return "Italian"
	case "ru":
		return "Russian"
	case "tr":
		return "Turkish"
	case "th":
		return "Thai"
	case "vi":
		return "Vietnamese"
	case "ar":
		return "Arabic"
	default:
		return strings.TrimSpace(tag)
	}
}

type tencentChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func tencentTranslate(ctx context.Context, text, from, to string) (msResult, error) {
	if strings.TrimSpace(text) == "" {
		return msResult{}, fmt.Errorf("腾讯: 缺少原文")
	}
	target := tencentTargetName(to)
	if target == "" {
		return msResult{}, fmt.Errorf("腾讯: 缺少目标语言")
	}

	body := map[string]any{
		"model":  tencentDefaultModel,
		"stream": false,
		"messages": []map[string]string{
			{"role": "system", "content": fmt.Sprintf("Translate into %s. Output only the translation.", target)},
			{"role": "user", "content": text},
		},
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return msResult{}, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", tencentAPIURL, bytes.NewReader(payload))
	if err != nil {
		return msResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := tencentClient.Do(req)
	if err != nil {
		return msResult{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return msResult{}, err
	}

	var parsed tencentChatResponse
	jsonErr := json.Unmarshal(raw, &parsed)

	if resp.StatusCode != 200 {
		if parsed.Error != nil && strings.TrimSpace(parsed.Error.Message) != "" {
			return msResult{}, fmt.Errorf("腾讯: http %d: %s", resp.StatusCode, strings.TrimSpace(parsed.Error.Message))
		}
		return msResult{}, fmt.Errorf("腾讯: http %d", resp.StatusCode)
	}
	if jsonErr != nil {
		return msResult{}, fmt.Errorf("腾讯: bad json: %w", jsonErr)
	}
	if parsed.Error != nil && strings.TrimSpace(parsed.Error.Message) != "" {
		return msResult{}, fmt.Errorf("腾讯: %s", strings.TrimSpace(parsed.Error.Message))
	}
	if len(parsed.Choices) == 0 {
		return msResult{}, fmt.Errorf("腾讯: empty result")
	}
	out := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if out == "" {
		return msResult{}, fmt.Errorf("腾讯: empty result")
	}

	detected := strings.TrimSpace(from)
	if detected == "" || strings.EqualFold(detected, "auto") {
		detected = detectLocal(text)
	}
	return msResult{Text: out, Detected: detected}, nil
}
