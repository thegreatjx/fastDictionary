package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type testRoundTripperFunc func(*http.Request) (*http.Response, error)

func (f testRoundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestTranslateRacePanicDoesNotDeadlockAndCancelsPromptly(t *testing.T) {
	oldYoudaoClient := youdaoClient
	oldHTTPClient := httpClient
	oldHedge := getHedgeDelay()
	oldStore := getActiveStore()
	oldBreaker := currentBreaker()
	var inflight sync.WaitGroup
	t.Cleanup(func() {
		inflight.Wait()
		youdaoClient = oldYoudaoClient
		httpClient = oldHTTPClient
		setHedgeDelay(oldHedge)
		setActiveStore(oldStore)
		breakers.Store(oldBreaker)
		resetYoudaoKeyCache()
	})

	setActiveStore(nil)
	setHedgeDelay(10 * time.Millisecond)
	breakers.Store(&engineBreaker{
		until:   map[string]time.Time{},
		fails:   map[string]int{},
		lastErr: map[string]string{},
	})
	resetYoudaoKeyCache()

	var blockAll atomic.Bool
	youdaoClient = &http.Client{
		Transport: testRoundTripperFunc(func(r *http.Request) (*http.Response, error) {
			inflight.Add(1)
			defer inflight.Done()
			if blockAll.Load() {
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
			panic("simulated youdao transport panic")
		}),
	}
	httpClient = &http.Client{
		Transport: testRoundTripperFunc(func(r *http.Request) (*http.Response, error) {
			inflight.Add(1)
			defer inflight.Done()
			if blockAll.Load() {
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
			if strings.Contains(r.URL.Host, "edge.microsoft.com") && strings.Contains(r.URL.Path, "auth") {
				return &http.Response{
					StatusCode: 200,
					Header:     http.Header{},
					Body:       io.NopCloser(strings.NewReader("header.eyJleHAiOjQxMDI0NDQ4MDB9.sig")),
				}, nil
			}
			if strings.Contains(r.URL.Host, "edge.microsoft.com") {
				return &http.Response{
					StatusCode: 200,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`[{"translations":[{"text":"微软兜底成功"}],"detectedLanguage":{"language":"en"}}]`)),
				}, nil
			}
			<-r.Context().Done()
			return nil, r.Context().Err()
		}),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	res := TranslateRace(ctx, "hello world", "en", "zh-Hans", "race")
	if res.Err != nil {
		t.Fatalf("TranslateRace failed after sibling panic: %v", res.Err)
	}
	if res.Text != "微软兜底成功" {
		t.Fatalf("res.Text = %q, want 微软兜底成功", res.Text)
	}

	// Verify cancellation exits immediately even when all candidates block.
	blockAll.Store(true)
	breakers.Store(&engineBreaker{
		until:   map[string]time.Time{},
		fails:   map[string]int{},
		lastErr: map[string]string{},
	})

	ctx2, cancel2 := context.WithCancel(context.Background())
	go func() {
		time.Sleep(25 * time.Millisecond)
		cancel2()
	}()
	start := time.Now()
	res2 := TranslateRace(ctx2, "blocked", "en", "zh-Hans", "race")
	if res2.Err == nil {
		t.Fatal("expected error after context cancellation")
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("TranslateRace took %v to return after cancel", elapsed)
	}
}

func TestEngineBreakerConcurrentRecordAndCooldownClear(t *testing.T) {
	b := &engineBreaker{
		until:   map[string]time.Time{},
		fails:   map[string]int{},
		lastErr: map[string]string{},
	}
	err429 := errors.New("HTTP 429 rate limited")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 40; j++ {
				if (id+j)%2 == 0 {
					b.record("youdao", err429)
				} else {
					b.record("youdao", nil)
				}
				_ = b.allow("youdao")
				_ = b.health("youdao")
			}
		}(i)
	}
	wg.Wait()

	b.ok("youdao")
	b.record("youdao", err429)
	b.record("youdao", err429)
	if b.allow("youdao") {
		t.Fatal("breaker should trip after 2 failures")
	}
	b.mu.Lock()
	b.until["youdao"] = time.Now().Add(-time.Second)
	b.mu.Unlock()
	if !b.allow("youdao") {
		t.Fatal("breaker should allow after cooldown expiry")
	}
	if got := b.health("youdao").LastError; got != "" {
		t.Fatalf("LastError after cooldown expiry = %q, want empty", got)
	}
}

func TestYoudaoKeyCacheConcurrentRefreshNoRegress(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		time.Sleep(15 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 0,
			"data": map[string]string{
				"secretKey": fmt.Sprintf("sec-%d", n),
				"aesKey":    "1234567890abcdef",
				"aesIv":     "abcdef1234567890",
			},
		})
	}))
	defer srv.Close()

	oldURL := youdaoKeyURL
	youdaoKeyURL = srv.URL
	resetYoudaoKeyCache()
	t.Cleanup(func() {
		youdaoKeyURL = oldURL
		resetYoudaoKeyCache()
	})

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			k, _, err := getYoudaoKeys(context.Background(), false)
			if err != nil {
				t.Errorf("getYoudaoKeys error: %v", err)
				return
			}
			if k.SecretKey == "" {
				t.Errorf("empty SecretKey")
			}
		}()
	}
	wg.Wait()

	if got := hits.Load(); got != 1 {
		t.Fatalf("expected singleflight to coalesce 8 concurrent cold fetches into 1 HTTP hit, got %d", got)
	}
}

func TestGrammarResultCopyOnWriteConcurrentSnap(t *testing.T) {
	a := newTestApp()
	a.mu.Lock()
	a.grammarResult = &SentenceAnalysisResult{Translation: "initial"}
	a.mu.Unlock()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			a.mu.Lock()
			var next SentenceAnalysisResult
			if a.grammarResult != nil {
				next = *a.grammarResult
			}
			next.Translation = fmt.Sprintf("trans-%d", i)
			a.grammarResult = &next
			a.mu.Unlock()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			s := a.snap()
			if s.grammarResult != nil {
				_ = s.grammarResult.Translation
			}
		}
	}()
	wg.Wait()
}

func TestVocabularyAddLocalSessionUndoAndFSRSCaps(t *testing.T) {
	dir := t.TempDir()
	vs := &VocabularyStore{
		path:    filepath.Join(dir, "vocabulary.json"),
		entries: []VocabularyEntry{},
	}
	ps := newStudyPlanStore(filepath.Join(dir, "study_plan.json"))
	now := time.Now()

	id, created, _ := vs.AddLocal(VocabularyEntry{
		Term:       "resilient",
		Definition: "adj. 有弹性的",
		Source:     "dict",
	})
	if !created || id == "" {
		t.Fatalf("expected new local entry, got id=%q created=%v", id, created)
	}
	id2, created2, _ := vs.AddLocal(VocabularyEntry{
		Term:       "resilient",
		Definition: "adj. 重复",
		Source:     "dict",
	})
	if created2 || id2 != id {
		t.Fatalf("duplicate AddLocal should keep existing id=%q, got id=%q created=%v", id, id2, created2)
	}

	sess := &StudySession{
		Active: true,
		Cards: []sessionCard{{
			PlannedCard: PlannedCard{
				Word:       "resilient",
				Definition: "adj. 有弹性的",
				IsNew:      true,
				Entry: VocabularyEntry{
					Term:       "resilient",
					Definition: "adj. 有弹性的",
				},
			},
		}},
		TotalNew: 1,
	}
	sess.Grade(reviewGood, ps, vs, now)
	if !sess.Undo(ps, vs, now) {
		t.Fatal("expected Undo to succeed")
	}
	if !vs.HasTerm("resilient") {
		t.Fatal("Undo deleted a pre-existing manual vocabulary entry")
	}

	extreme := VocabularyEntry{
		Term:               "capped",
		ReviewStability:    10000,
		ReviewDifficulty:   2,
		ReviewCount:        5,
		ReviewIntervalDays: 400,
		ReviewDueAt:        now.Add(-time.Hour),
	}
	afterGood := nextReviewFSRS(extreme, reviewGood, now)
	if afterGood.Stability > float64(reviewMaxIntervalDays) {
		t.Fatalf("Stability exceeded max cap: %.2f > %d", afterGood.Stability, reviewMaxIntervalDays)
	}
	afterAgain := nextReviewFSRS(extreme, reviewAgain, now)
	if afterAgain.Stability > 3.0 {
		t.Fatalf("post-lapse Stability = %.2f, want <= 3.0", afterAgain.Stability)
	}
}

func TestVocabularyAndStudyPlanCacheConcurrentRace(t *testing.T) {
	dir := t.TempDir()
	vs := &VocabularyStore{
		path:    filepath.Join(dir, "vocabulary.json"),
		entries: []VocabularyEntry{},
	}
	ps := newStudyPlanStore(filepath.Join(dir, "study_plan.json"))
	now := time.Now()

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			vs.AddLocal(VocabularyEntry{
				Term:       fmt.Sprintf("word%d", i),
				Definition: "def",
			})
			ps.MarkMastered(fmt.Sprintf("master%d", i), now)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			_ = vs.DueCountCached(now)
			_ = ps.TodaySummaryCached(vs, now)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			ps.UnmarkMastered(fmt.Sprintf("master%d", i))
			_ = vs.HasTerm(fmt.Sprintf("word%d", i))
		}
	}()
	wg.Wait()
}

func TestMobileDaylightOnlyAndWarmPaperContrast(t *testing.T) {
	paper := themeForContract(t, "paper")
	paperAT := appTheme(paper)
	pureWhite := ui.Hex("#FFFFFF")
	for name, col := range map[string]ui.Color{
		"paper.Surface":    paperAT.Surface,
		"paper.Canvas":     paperAT.Canvas,
		"paper.AccentText": paperAT.AccentText,
	} {
		if col == pureWhite {
			t.Errorf("%s must not use pure #FFFFFF on warm paper theme", name)
		}
	}

	var darkTheme *ui.Theme
	tt := ui.NewTester(func(c *ui.Context) {
		applyMobileTheme(c, "dark")
		darkTheme = c.Theme()
	}, 40, 20)
	tt.Frame()
	if darkTheme == nil || darkTheme.Dark {
		t.Fatalf("applyMobileTheme(\"dark\") must force daylight theme, got Dark=%v", darkTheme != nil && darkTheme.Dark)
	}
	darkAT := appTheme(darkTheme)
	requireContrast(t, "legacy dark request Text on Surface", darkAT.Text, darkAT.Surface, 4.5)
	requireContrast(t, "legacy dark request TextSec on Surface", darkAT.TextSec, darkAT.Surface, 4.5)
	requireContrast(t, "legacy dark request TextMuted on Surface", darkAT.TextMuted, darkAT.Surface, 4.5)
	requireContrast(t, "legacy dark request Accent on Surface", darkAT.Accent, darkAT.Surface, 4.5)
	requireContrast(t, "legacy dark request AccentText on Accent", darkAT.AccentText, darkAT.Accent, 4.5)
}
