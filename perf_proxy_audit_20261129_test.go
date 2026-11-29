package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestIndraIdleUnload(t *testing.T) {
	closeIndraOCR()
	prevLoader := indraLoadEngine
	prevTTL := indraIdleTTL
	t.Cleanup(func() {
		closeIndraOCR()
		indraLoadEngine = prevLoader
		indraIdleTTL = prevTTL
	})

	var loads atomic.Int32
	indraIdleTTL = 40 * time.Millisecond
	indraLoadEngine = func() (*indraEngine, error) {
		loads.Add(1)
		return &indraEngine{}, nil
	}

	inst, err := indraGet()
	if err != nil || inst == nil {
		t.Fatalf("indraGet() = (%v, %v)", inst, err)
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		indraMu.Lock()
		unloaded := !indraLoaded && indraInst == nil
		indraMu.Unlock()
		if unloaded {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	indraMu.Lock()
	unloaded := !indraLoaded && indraInst == nil
	indraMu.Unlock()
	if !unloaded {
		t.Fatal("expected indra engine to unload after idle TTL")
	}
	if _, err := indraGet(); err != nil {
		t.Fatalf("reload after idle unload failed: %v", err)
	}
	if loads.Load() != 2 {
		t.Fatalf("loads = %d, want 2", loads.Load())
	}
}

func TestAppProxyModesAndLocalBypass(t *testing.T) {
	prevStore := activeStore
	prevRead := readSysProxyFn
	prevTTL := sysProxyTTL
	t.Cleanup(func() {
		activeStore = prevStore
		readSysProxyFn = prevRead
		sysProxyTTL = prevTTL
		invalidateProxyCache()
	})

	st := newMemoryStore()
	activeStore = st
	sysProxyTTL = 0
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("ALL_PROXY", "")

	readSysProxyFn = func() systemProxyState {
		return systemProxyState{
			enabled:  true,
			server:   "http=127.0.0.1:7890;https=127.0.0.1:7897;socks=127.0.0.1:7891",
			override: "localhost;*.internal;<local>",
		}
	}

	reqGoogle, _ := http.NewRequest("GET", "https://translate.googleapis.com/translate_a/single", nil)
	got, err := appProxyFunc(reqGoogle)
	if err != nil || got == nil || got.String() != "http://127.0.0.1:7897" {
		t.Fatalf("system https proxy = (%v, %v), want http://127.0.0.1:7897", got, err)
	}

	for _, raw := range []string{
		"http://127.0.0.1:3425/v1/chat/completions",
		"http://localhost:11434/v1/models",
		"http://192.168.1.20:11434/v1/models",
		"https://api.corp.internal/v1",
		"https://intranet/v1",
	} {
		req, _ := http.NewRequest("GET", raw, nil)
		if p, err := appProxyFunc(req); err != nil || p != nil {
			t.Fatalf("expected direct bypass for %s, got (%v, %v)", raw, p, err)
		}
	}

	readSysProxyFn = func() systemProxyState {
		return systemProxyState{enabled: true, server: "socks=127.0.0.1:10808"}
	}
	invalidateProxyCache()
	got, err = appProxyFunc(reqGoogle)
	if err != nil || got == nil || got.String() != "socks5://127.0.0.1:10808" {
		t.Fatalf("socks system proxy = (%v, %v), want socks5://127.0.0.1:10808", got, err)
	}

	st.Update(func(c *Config) { c.ProxyMode = proxyModeDirect })
	if p, err := appProxyFunc(reqGoogle); err != nil || p != nil {
		t.Fatalf("direct mode proxy = (%v, %v), want nil", p, err)
	}

	st.Update(func(c *Config) {
		c.ProxyMode = proxyModeCustom
		c.ProxyURL = "127.0.0.1:7897"
	})
	got, err = appProxyFunc(reqGoogle)
	if err != nil || got == nil || got.String() != "http://127.0.0.1:7897" {
		t.Fatalf("custom proxy = (%v, %v), want http://127.0.0.1:7897", got, err)
	}
}

func TestAIStreamIdleTimeout(t *testing.T) {
	prevIdle := aiStreamIdleTimeout
	aiStreamIdleTimeout = 80 * time.Millisecond
	t.Cleanup(func() { aiStreamIdleTimeout = prevIdle })

	stallSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer stallSrv.Close()

	conn := aiConn{Provider: "custom", Endpoint: stallSrv.URL + "/v1", Model: "m"}
	_, err := StreamAI(context.Background(), conn, "sys", "usr", "", nil)
	var af *aiFailure
	if !errors.As(err, &af) || af.kind != aiFailureTimeout {
		t.Fatalf("stalled stream err = %v, want aiFailureTimeout", err)
	}

	activeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		for _, tok := range []string{"a", "b", "c", "d"} {
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", tok)
			if flusher != nil {
				flusher.Flush()
			}
			time.Sleep(35 * time.Millisecond)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer activeSrv.Close()

	conn2 := aiConn{Provider: "custom", Endpoint: activeSrv.URL + "/v1", Model: "m"}
	got, err := StreamAI(context.Background(), conn2, "sys", "usr", "", nil)
	if err != nil || got != "abcd" {
		t.Fatalf("active stream = (%q, %v), want (\"abcd\", nil)", got, err)
	}
}
