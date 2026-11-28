package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestIsWordSourceDistinguishesChineseSentencesFromWords(t *testing.T) {
	cases := []struct {
		name string
		snap snapshot
		want bool
	}{
		{name: "english word", snap: snapshot{source: "serendipity", isWord: true}, want: true},
		{name: "short chinese term", snap: snapshot{source: "人工智能"}, want: true},
		{name: "chinese sentence without spaces", snap: snapshot{source: "人工智能正在深刻改变软件开发流程"}, want: false},
		{name: "short chinese with punctuation", snap: snapshot{source: "你好，世界"}, want: false},
		{name: "dict present overrides", snap: snapshot{source: "人工智能系统", dict: &YoudaoDict{Explains: []string{"AI system"}}}, want: true},
	}
	for _, tc := range cases {
		if got := isWordSource(tc.snap); got != tc.want {
			t.Errorf("%s: isWordSource(%q) = %v, want %v", tc.name, tc.snap.source, got, tc.want)
		}
	}
}

func TestScreenshotPopupBoundsConvertsPhysicalPixelsAndClampsBottom(t *testing.T) {
	d := geomDisplay{
		Bounds:      mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080},
		WorkArea:    mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040},
		ScaleFactor: 1.5,
		Primary:     true,
	}
	// Physical rect corresponding to DIP (200, 900) .. (600, 960) on a 150% display.
	rect := winRect{Left: 300, Top: 1350, Right: 900, Bottom: 1440}
	x, y := calcScreenshotPopupBounds(rect, []geomDisplay{d}, d, 500, 420)
	if x != 608 {
		t.Errorf("x = %d, want 608 (dipRight 600 + 8)", x)
	}
	if y+420 > d.WorkArea.Y+d.WorkArea.Height-14 {
		t.Errorf("y=%d (+420) overflows work area bottom %d", y, d.WorkArea.Y+d.WorkArea.Height)
	}
	if y < d.WorkArea.Y+14 {
		t.Errorf("y=%d escapes work area top", y)
	}
}

func TestChipDPIForDIPSelectsMatchingMonitorScale(t *testing.T) {
	first := geomDisplay{
		Bounds:      mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080},
		WorkArea:    mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040},
		ScaleFactor: 1.0,
		Primary:     true,
	}
	second := geomDisplay{
		Bounds:      mygo.Rectangle{X: 1920, Y: 0, Width: 2560, Height: 1440},
		WorkArea:    mygo.Rectangle{X: 1920, Y: 0, Width: 2560, Height: 1400},
		ScaleFactor: 1.5,
	}
	ds := []geomDisplay{first, second}
	if got := chipDPIForDIP(ds, first, 400, 300); got != 96 {
		t.Errorf("primary monitor DPI = %d, want 96", got)
	}
	if got := chipDPIForDIP(ds, first, 2100, 300); got != 144 {
		t.Errorf("secondary monitor DPI = %d, want 144", got)
	}
}

func TestPlaybackVolumeSupportsMuteZero(t *testing.T) {
	old := activeStore
	s := newMemoryStore()
	activeStore = s
	t.Cleanup(func() { activeStore = old })

	s.Update(func(c *Config) { c.AudioVolume = 0 })
	if got := playbackVolume(); got != 0 {
		t.Fatalf("playbackVolume() with AudioVolume=0 = %d, want 0 (mute)", got)
	}

	s.Update(func(c *Config) { c.AudioVolume = -1 })
	if got := playbackVolume(); got != 800 {
		t.Fatalf("playbackVolume() with AudioVolume=-1 = %d, want 800 default", got)
	}
}

func TestHomeSwitchTabCancelsBusyGrammarAndStartsWriting(t *testing.T) {
	grammarStarted := make(chan struct{}, 1)
	grammarCanceled := make(chan struct{}, 1)
	var writingHits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		allText := ""
		for _, m := range body.Messages {
			allText += m.Content + "\n"
		}
		if strings.Contains(allText, "improved") || strings.Contains(allText, "改后") || strings.Contains(allText, "润色") {
			writingHits.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			payload := `{"setting":"通用","annotations":[],"improved":"The system works well.","summary":"Clear and concise."}`
			enc, _ := json.Marshal(payload)
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}]}\n\n", enc)
			fmt.Fprint(w, "data: [DONE]\n\n")
			return
		}
		select {
		case grammarStarted <- struct{}{}:
		default:
		}
		<-r.Context().Done()
		select {
		case grammarCanceled <- struct{}{}:
		default:
		}
	}))
	defer srv.Close()

	a := newTestApp()
	a.cache = newQueryCache("")
	a.store.Update(func(c *Config) {
		c.AIEnabled = true
		c.AIProvider = "custom"
		c.AIURL = srv.URL + "/v1"
		c.AIModel = "test-model"
		c.AIKey = "sk-test"
	})
	a.mu.Lock()
	a.home.source = "The system work good."
	a.home.tab = "grammar"
	a.mu.Unlock()

	a.homeRunGrammar("The system work good.", true)

	select {
	case <-grammarStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("grammar request never started")
	}

	a.homeSwitchTab("writing")

	select {
	case <-grammarCanceled:
	case <-time.After(2 * time.Second):
		t.Fatal("switching from busy grammar tab to writing tab did not cancel grammar request")
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		wr := a.home.writingResult
		busy := a.home.aiBusy
		busyTab := a.home.aiBusyTab
		a.mu.Unlock()
		if wr != nil && !busy {
			if wr.Improved != "The system works well." {
				t.Fatalf("writingResult.Improved = %q", wr.Improved)
			}
			if busyTab != "" {
				t.Fatalf("aiBusyTab = %q after completion, want empty", busyTab)
			}
			if writingHits.Load() < 1 {
				t.Fatal("writing endpoint was never called")
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out waiting for writing result after switching from busy grammar tab")
}

func TestRefineWithAIPreservesParagraphsForPreserveAndScreenshotModes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		enc, _ := json.Marshal("第一段译文。\n\n第二段译文。")
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}]}\n\n", enc)
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	runCase := func(name, layout string, screenshot bool, want string) {
		t.Helper()
		a := newTestApp()
		a.cache = newQueryCache("")
		a.store.Update(func(c *Config) {
			c.LayoutMode = layout
			c.AIEnabled = true
			c.AIProvider = "custom"
			c.AIURL = srv.URL + "/v1"
			c.AIModel = "test-model"
			c.AIKey = "sk-test"
		})
		a.mu.Lock()
		a.source = "First paragraph.\n\nSecond paragraph."
		a.target = "初始译文"
		a.isScreenshotMode = screenshot
		a.mu.Unlock()

		a.refineWithAI()

		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			a.mu.Lock()
			refining := a.aiRefining
			target := a.target
			engine := a.engine
			a.mu.Unlock()
			if !refining && engine == "AI 精翻" {
				if target != want {
					t.Fatalf("%s: refined target = %q, want %q", name, target, want)
				}
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatalf("%s: timed out waiting for refineWithAI", name)
	}

	runCase("preserve layout", layoutPreserve, false, "第一段译文。\n\n第二段译文。")
	runCase("smart screenshot", layoutSmart, true, "第一段译文。\n\n第二段译文。")
}

func TestExtractWordVocabFieldsKeepsFullDefinitionWithBothDicts(t *testing.T) {
	yd := &YoudaoDict{
		UKPhone:  "ˈserənˌdɪpəti",
		Explains: []string{"n. 机缘巧合", "n. 意外发现珍奇事物的运气"},
	}
	gd := &DictResult{
		Pron:    "ser-en-dip-i-ty",
		Entries: []DictEntry{{POS: "noun", Explain: "意外发现"}},
	}

	phone, pos, def := extractWordVocabFields(yd, gd, "机缘")
	if phone != "/ˈserənˌdɪpəti/" {
		t.Errorf("phone = %q, want /ˈserənˌdɪpəti/", phone)
	}
	if pos != "noun" {
		t.Errorf("pos = %q, want noun", pos)
	}
	if def != "n. 机缘巧合；n. 意外发现珍奇事物的运气" {
		t.Errorf("definition = %q, want full Youdao explains instead of fallback", def)
	}

	phone2, pos2, def2 := extractWordVocabFields(nil, gd, "机缘")
	if phone2 != "/ser-en-dip-i-ty/" || pos2 != "noun" || def2 != "noun 意外发现" {
		t.Errorf("gdict-only = (%q, %q, %q), want (/ser-en-dip-i-ty/, noun, noun 意外发现)", phone2, pos2, def2)
	}
}

func TestRerunCurrentModeFallsBackWhenAIModeDisabled(t *testing.T) {
	oldRace := translateRaceFunc
	t.Cleanup(func() { translateRaceFunc = oldRace })

	var transCalls atomic.Int32
	translateRaceFunc = func(ctx context.Context, text, from, to, mode string) raceResult {
		transCalls.Add(1)
		return raceResult{Text: "你好", Engine: "微软", Detected: "en"}
	}

	a := newTestApp()
	a.cache = newQueryCache("")
	a.store.Update(func(c *Config) {
		c.DictEnabled = false
		c.ShowNotes = false
		c.AutoPronounce = "off"
		for i := range c.CustomActions {
			if c.CustomActions[i].ID == "default-improve-writing" {
				c.CustomActions[i].Enabled = false
			}
		}
	})
	a.mu.Lock()
	a.mode = modeWriting
	a.source = "hello"
	a.mu.Unlock()

	a.rerunCurrentModeFresh("hello")

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		mode := a.mode
		target := a.target
		a.mu.Unlock()
		if mode == modeTranslate && target == "你好" && transCalls.Load() > 0 {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("disabled writing mode did not fall back to translate (mode=%v calls=%d)", a.mode, transCalls.Load())
}

func TestBuildHighlightedContextSpansAvoidsFalsePositivesAndBlankTargets(t *testing.T) {
	normal := ui.Color{R: 11, G: 18, B: 32, A: 255}
	accent := ui.Color{R: 43, G: 86, B: 181, A: 255}

	// Short word "in" should not highlight "finding" or "painting".
	spans := buildHighlightedContextSpans("Finding peace in painting.", "in", normal, accent)
	var highlighted []string
	for _, sp := range spans {
		if sp.Color == accent {
			highlighted = append(highlighted, sp.Text)
		}
	}
	if len(highlighted) != 1 || highlighted[0] != "in" {
		t.Fatalf("short word highlights = %v, want [in]", highlighted)
	}

	// Punctuation-only target should not highlight every word.
	punctSpans := buildHighlightedContextSpans("Hello world.", "...", normal, accent)
	for _, sp := range punctSpans {
		if sp.Color == accent {
			t.Fatalf("punctuation-only target highlighted %q", sp.Text)
		}
	}

	// Inflected form should match.
	inflectSpans := buildHighlightedContextSpans("Cherry blossoms bloom early.", "blossom", normal, accent)
	foundBlossoms := false
	for _, sp := range inflectSpans {
		if sp.Color == accent && sp.Text == "blossoms" {
			foundBlossoms = true
		}
	}
	if !foundBlossoms {
		t.Fatalf("expected blossoms to match target blossom: %+v", inflectSpans)
	}

	// CJK sentence without spaces should highlight target substring.
	cjkSpans := buildHighlightedContextSpans("映画を見て感動した。", "感動", normal, accent)
	foundCJK := false
	for _, sp := range cjkSpans {
		if sp.Color == accent && sp.Text == "感動" {
			foundCJK = true
		}
	}
	if !foundCJK {
		t.Fatalf("expected CJK target 感動 to be highlighted: %+v", cjkSpans)
	}
}
