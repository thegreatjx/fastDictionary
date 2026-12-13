package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTencentTargetNameMapsTags(t *testing.T) {
	for in, want := range map[string]string{
		"zh-Hans": "Chinese",
		"zh-CN":   "Chinese",
		"zh":      "Chinese",
		"ZH-HANS": "Chinese",
		"zh-Hant": "Traditional Chinese",
		"zh-TW":   "Traditional Chinese",
		"zh-HK":   "Traditional Chinese",
		"en":      "English",
		"JA":      "Japanese",
		"":        "",
	} {
		if got := tencentTargetName(in); got != want {
			t.Errorf("tencentTargetName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTencentSupportsTargetOnlyListsMeasuredLanguages(t *testing.T) {
	for _, tag := range []string{"zh-Hans", "zh-Hant", "en", "ja", "ko", "fr", "de", "ru", "ar"} {
		if !tencentSupportsTarget(tag) {
			t.Errorf("tencentSupportsTarget(%q) = false, want true", tag)
		}
	}
	for _, tag := range []string{"id", "tl", "he", "hi", "nl", "pl", "uk", "th-TH", ""} {
		if tencentSupportsTarget(tag) {
			t.Errorf("tencentSupportsTarget(%q) = true, want false", tag)
		}
	}
}

func TestTencentTranslateRejectsErrorInBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"error":{"message":"upstream rate limited"}}`))
	}))
	defer srv.Close()

	old := tencentAPIURL
	tencentAPIURL = srv.URL
	defer func() { tencentAPIURL = old }()

	if _, err := tencentTranslate(context.Background(), "good morning", "en", "zh-Hans"); err == nil {
		t.Fatal("expected an error for error object in body")
	} else if !strings.Contains(err.Error(), "upstream rate limited") {
		t.Fatalf("error should carry the service message, got %v", err)
	}
}

func TestTencentTranslateSendsMagpieHYChatRequest(t *testing.T) {
	type chatMsg struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	type payload struct {
		Model    string    `json:"model"`
		Stream   bool      `json:"stream"`
		Messages []chatMsg `json:"messages"`
	}
	var got payload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("method = %s, want POST", r.Method)
		}
		json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"content":"早上好"}}]}`))
	}))
	defer srv.Close()

	old := tencentAPIURL
	tencentAPIURL = srv.URL
	defer func() { tencentAPIURL = old }()

	res, err := tencentTranslate(context.Background(), "good morning", "en", "zh-Hans")
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if res.Text != "早上好" {
		t.Errorf("text = %q, want 早上好", res.Text)
	}
	if res.Detected != "en" {
		t.Errorf("detected = %q, want en", res.Detected)
	}
	if got.Model != tencentDefaultModel {
		t.Errorf("model = %q, want %q", got.Model, tencentDefaultModel)
	}
	if got.Stream {
		t.Errorf("stream = true, want false")
	}
	if len(got.Messages) != 2 {
		t.Fatalf("messages len = %d, want 2", len(got.Messages))
	}
	if got.Messages[0].Role != "system" || !strings.Contains(got.Messages[0].Content, "Chinese") {
		t.Errorf("system message = %+v, want Chinese target instruction", got.Messages[0])
	}
	if got.Messages[1].Role != "user" || got.Messages[1].Content != "good morning" {
		t.Errorf("user message = %+v, want good morning", got.Messages[1])
	}
}

func TestTencentTranslateHandlesHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		w.Write([]byte(`{"error":{"message":"backend unavailable"}}`))
	}))
	defer srv.Close()

	old := tencentAPIURL
	tencentAPIURL = srv.URL
	defer func() { tencentAPIURL = old }()

	if _, err := tencentTranslate(context.Background(), "good morning", "", "zh-Hans"); err == nil {
		t.Fatal("expected error for HTTP 502")
	} else if !strings.Contains(err.Error(), "502") || !strings.Contains(err.Error(), "backend unavailable") {
		t.Fatalf("unexpected error: %v", err)
	}
}
