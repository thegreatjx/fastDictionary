package main

import (
	"context"
	"errors"
	"fastDictionary/internal/androidlookup"
	"fastDictionary/internal/offline"
	"strings"
	"testing"
)

func TestOverlayLookupOfflineWordFastPath(t *testing.T) {
	store := newMemoryVocabularyStore()
	store.AddLocal(VocabularyEntry{Term: "ephemeral", Definition: "短暂的"})

	onlineCalled := false
	deps := overlayLookupDeps{
		lookupOffline: func(word string) (offline.Entry, bool) {
			if strings.EqualFold(word, "ephemeral") {
				return offline.Entry{
					Word:        "ephemeral",
					Phonetic:    "ɪˈfem.ər.əl",
					Translation: "a. 短暂的，瞬息的\nn. 朝生暮死之物",
					Tag:         "gre toefl",
				}, true
			}
			return offline.Entry{}, false
		},
		lookupYoudao: func(ctx context.Context, word string) (*YoudaoDict, error) {
			onlineCalled = true
			return nil, nil
		},
		translateRace: func(ctx context.Context, text, from, to, mode string) raceResult {
			onlineCalled = true
			return raceResult{}
		},
	}

	res := executeOverlayLookupWithDeps(
		context.Background(),
		DefaultConfig(),
		newQueryCache(""),
		store,
		androidlookup.LookupRequest{ReqID: 7, Text: "  ephemeral  "},
		deps,
	)

	if onlineCalled {
		t.Fatal("expected offline word hit to avoid network calls")
	}
	if res.ReqID != 7 || res.Mode != "word" || !res.Offline || !res.Saved {
		t.Fatalf("unexpected word result: %+v", res)
	}
	if res.Phonetic != "/ɪˈfem.ər.əl/" || res.Engine != "离线词典" {
		t.Fatalf("unexpected phonetic/engine: %+v", res)
	}
	if len(res.Explains) == 0 {
		t.Fatalf("expected explains from offline entry, got %+v", res)
	}
}

func TestOverlayLookupForceOnlineAndCache(t *testing.T) {
	cache := newQueryCache("")
	cfg := DefaultConfig()
	cfg.EngineMode = "race"
	cfg.TargetLang = "zh-Hans"

	raceCalls := 0
	deps := overlayLookupDeps{
		lookupOffline: func(word string) (offline.Entry, bool) {
			return offline.Entry{Word: word, Translation: "离线释义"}, true
		},
		lookupYoudao: func(ctx context.Context, word string) (*YoudaoDict, error) {
			return &YoudaoDict{
				USPhone:  "ˈsɜːr.kɪt",
				UKPhone:  "ˈsɜː.kɪt",
				Explains: []string{"n. 电路；巡回"},
			}, nil
		},
		translateRace: func(ctx context.Context, text, from, to, mode string) raceResult {
			raceCalls++
			return raceResult{Text: "电路", Engine: "有道", Detected: "en"}
		},
	}

	// ForceOnline bypasses offline dictionary.
	res := executeOverlayLookupWithDeps(
		context.Background(),
		cfg,
		cache,
		nil,
		androidlookup.LookupRequest{ReqID: 11, Text: "circuit", ForceOnline: true},
		deps,
	)
	if res.Offline || res.Mode != "word" || len(res.Explains) != 1 || !strings.Contains(res.Phonetic, "美 /ˈsɜːr.kɪt/") {
		t.Fatalf("unexpected forced online result: %+v", res)
	}

	// Sentence path caches and serves second request from LRU cache without extra network call.
	raceCalls = 0
	sentence := "Fast floating translation over any Android app."
	deps.translateRace = func(ctx context.Context, text, from, to, mode string) raceResult {
		raceCalls++
		return raceResult{Text: "在任意安卓应用上方极速悬浮翻译。", Engine: "有道", Detected: "en"}
	}

	first := executeOverlayLookupWithDeps(context.Background(), cfg, cache, nil, androidlookup.LookupRequest{ReqID: 12, Text: sentence}, deps)
	if first.Mode != "translate" || first.Translation != "在任意安卓应用上方极速悬浮翻译。" || first.Engine != "有道" {
		t.Fatalf("unexpected first sentence result: %+v", first)
	}
	second := executeOverlayLookupWithDeps(context.Background(), cfg, cache, nil, androidlookup.LookupRequest{ReqID: 13, Text: sentence}, deps)
	if raceCalls != 1 {
		t.Fatalf("expected cache hit to skip second network call, raceCalls=%d", raceCalls)
	}
	if !strings.Contains(second.Engine, "缓存") || second.Translation != first.Translation {
		t.Fatalf("unexpected cached sentence result: %+v", second)
	}
}

func TestOverlayLookupEmptyClipAndError(t *testing.T) {
	resEmpty := executeOverlayLookupWithDeps(
		context.Background(),
		DefaultConfig(),
		nil,
		nil,
		androidlookup.LookupRequest{ReqID: 1, Text: "   \n\t  "},
		overlayLookupDeps{},
	)
	if resEmpty.Error == "" {
		t.Fatalf("expected friendly error on empty clipboard text")
	}

	longText := strings.Repeat("a", overlayMaxQueryRunes+250)
	if clipped := clipOverlayText(longText); len([]rune(clipped)) != overlayMaxQueryRunes {
		t.Fatalf("expected clip to %d runes, got %d", overlayMaxQueryRunes, len([]rune(clipped)))
	}

	deps := overlayLookupDeps{
		translateRace: func(ctx context.Context, text, from, to, mode string) raceResult {
			return raceResult{Err: errors.New("connection refused")}
		},
	}
	resErr := executeOverlayLookupWithDeps(
		context.Background(),
		DefaultConfig(),
		nil,
		nil,
		androidlookup.LookupRequest{ReqID: 2, Text: "Hello world sentence."},
		deps,
	)
	if !strings.Contains(resErr.Error, "connection refused") {
		t.Fatalf("expected surfaced error, got %+v", resErr)
	}
}

func TestOverlayToggleVocabAndConfigNormalization(t *testing.T) {
	store := newMemoryVocabularyStore()

	added := executeOverlayToggleVocab(store, androidlookup.VocabToggleRequest{
		ReqID:      21,
		Term:       "ubiquitous",
		Phonetic:   "/juːˈbɪk.wɪ.təs/",
		Definition: "adj. 无处不在的",
	})
	if !added.Saved || !store.HasTerm("ubiquitous") {
		t.Fatalf("expected term saved, got %+v", added)
	}

	removed := executeOverlayToggleVocab(store, androidlookup.VocabToggleRequest{
		ReqID: 22,
		Term:  "ubiquitous",
	})
	if removed.Saved || store.HasTerm("ubiquitous") {
		t.Fatalf("expected term removed on second toggle, got %+v", removed)
	}

	cfg := DefaultConfig()
	cfg.AccentTheme = "paper"
	cfg.EngineMode = "tencent"
	cfg.TargetLang = "zh-Hans"
	ov := buildOverlayConfig(cfg, false)
	if ov.Theme != "paper" || ov.EngineMode != "race" || ov.TargetLangLabel != "简体中文" || ov.PreferUS {
		t.Fatalf("unexpected overlay config: %+v", ov)
	}
}

func TestBuildOverlayConfigIncludesColorsForAllDaylightThemes(t *testing.T) {
	for _, id := range []string{"sky", "mint", "violet", "coral", "paper"} {
		cfg := DefaultConfig()
		cfg.AccentTheme = id
		ov := buildOverlayConfig(cfg, true)
		if ov.Theme != id {
			t.Fatalf("theme %q normalized unexpectedly to %q", id, ov.Theme)
		}
		if ov.Colors.Surface == "" || ov.Colors.Accent == "" || ov.Colors.Scrim == "" {
			t.Fatalf("theme %q missing overlay color tokens: %+v", id, ov.Colors)
		}
		if id == "paper" {
			for name, val := range map[string]string{
				"surface":     ov.Colors.Surface,
				"surfaceElev": ov.Colors.SurfaceElev,
				"accentText":  ov.Colors.AccentText,
			} {
				if strings.EqualFold(val, "#FFFFFF") {
					t.Errorf("paper theme must not emit #FFFFFF for %s", name)
				}
			}
		}
	}

	for _, legacy := range []string{"dark", "classic", ""} {
		cfg := DefaultConfig()
		cfg.AccentTheme = legacy
		ov := buildOverlayConfig(cfg, true)
		if ov.Theme != "sky" {
			t.Errorf("legacy theme %q should normalize to sky, got %q", legacy, ov.Theme)
		}
	}
}
