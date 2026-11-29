package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestExtractPartialGrammarPreview(t *testing.T) {
	partial := `{"backbone_summary": "委员会决定搁置该提案\u3002", "segments": [{"text": "The committee`
	backbone, trans := extractPartialGrammarPreview(partial)
	if backbone != "委员会决定搁置该提案。" {
		t.Fatalf("backbone = %q", backbone)
	}
	if trans != "" {
		t.Fatalf("expected empty translation before field arrives, got %q", trans)
	}

	full := `{"backbone_summary": "主干\"引号\"", "translation": "完整中文译文"}`
	backbone, trans = extractPartialGrammarPreview(full)
	if backbone != `主干"引号"` || trans != "完整中文译文" {
		t.Fatalf("got (%q, %q)", backbone, trans)
	}
}

func TestContextSenseMatchingAndPrompts(t *testing.T) {
	sent := "The committee decided to table the proposal until next quarter."
	if !isSentenceContextCandidate(sent) {
		t.Fatal("expected English sentence to qualify as context candidate")
	}
	if isSentenceContextCandidate("table") {
		t.Fatal("single word must not qualify as sentence context")
	}
	if got := matchingSentenceContext("table", sent); got != sent {
		t.Fatalf("matchingSentenceContext(table) = %q, want sentence", got)
	}
	if got := matchingSentenceContext("chair", sent); got != "" {
		t.Fatalf("unrelated word matched sentence: %q", got)
	}
	sys, usr := contextSensePrompts("table", sent, "zh-Hans")
	if !strings.Contains(usr, sent) || !strings.Contains(sys, "Chinese") {
		t.Fatalf("unexpected prompts: sys=%q usr=%q", sys, usr)
	}
}

func TestRequestContextSenseStreamsAndCaches(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"在此句中意为搁置提案。\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	st := newMemoryStore()
	st.Update(func(c *Config) {
		c.AIEnabled = true
		c.AIProvider = "custom"
		c.AIURL = srv.URL + "/v1"
		c.AIModel = "test-model"
	})
	a := &app{store: st, cache: newQueryCache("")}
	sent := "The committee decided to table the proposal until next quarter."

	a.requestContextSense("table", sent)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s := a.snap()
		if !s.contextSenseBusy && s.contextSense != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := a.snap().contextSense; got != "在此句中意为搁置提案。" {
		t.Fatalf("contextSense = %q", got)
	}

	a.requestContextSense("table", sent)
	if hits.Load() != 1 {
		t.Fatalf("expected second request to hit cache, server hits = %d", hits.Load())
	}
}
