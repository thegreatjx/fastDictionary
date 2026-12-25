package main

import (
	"context"
	"fastDictionary/internal/androidlookup"
	"fastDictionary/internal/offline"
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"sync"
	"time"
)

const overlayMaxQueryRunes = 4000

// clipOverlayText normalizes whitespace and caps long clipboard payloads safely by rune count.
func clipOverlayText(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) > overlayMaxQueryRunes {
		return strings.TrimSpace(string(runes[:overlayMaxQueryRunes]))
	}
	return s
}

func normalizeOverlayTheme(theme string) string {
	return normalizeAccentTheme(strings.ToLower(strings.TrimSpace(theme)))
}

func normalizeMobileEngineMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "youdao", "microsoft", "google":
		return strings.ToLower(strings.TrimSpace(mode))
	default:
		return "race"
	}
}

func buildOverlayConfig(cfg Config, preferUS bool) androidlookup.OverlayConfig {
	targetCode := cfg.TargetLang
	if targetCode == "" {
		targetCode = "zh-Hans"
	}
	targetLabel := langDisplayName(targetCode)
	if targetLabel == "" {
		targetLabel = "简体中文"
	}
	return androidlookup.OverlayConfig{
		Theme:           normalizeOverlayTheme(cfg.AccentTheme),
		TargetLang:      targetCode,
		TargetLangLabel: targetLabel,
		EngineMode:      normalizeMobileEngineMode(cfg.EngineMode),
		PreferUS:        preferUS,
		Colors:          buildOverlayColors(cfg.AccentTheme),
	}
}

func overlayHex(c ui.Color) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func buildOverlayColors(accentTheme string) androidlookup.OverlayColors {
	at := newAppTheme(accentForTheme(accentTheme))
	return androidlookup.OverlayColors{
		Surface:        overlayHex(at.Surface),
		SurfaceElev:    overlayHex(at.SurfaceElev),
		SurfaceSubtle:  overlayHex(at.SurfaceSubtle),
		SurfaceHover:   overlayHex(at.SurfaceHover),
		SurfacePress:   overlayHex(at.SurfacePress),
		Text:           overlayHex(at.Text),
		TextSec:        overlayHex(at.TextSec),
		TextMuted:      overlayHex(at.TextMuted),
		BorderHairline: overlayHex(at.BorderHairline),
		BorderSubtle:   overlayHex(at.BorderSubtle),
		BorderCtrl:     overlayHex(at.BorderCtrl),
		Accent:         overlayHex(at.Accent),
		AccentHover:    overlayHex(at.AccentHover),
		AccentPress:    overlayHex(at.AccentPress),
		AccentSoft:     overlayHex(at.AccentSoft),
		AccentRing:     overlayHex(at.AccentRing),
		AccentText:     overlayHex(at.AccentText),
		Danger:         overlayHex(at.Danger),
		DangerSoft:     overlayHex(at.DangerHoverBg.Over(at.Surface)),
		Success:        overlayHex(at.Success),
		Warning:        overlayHex(at.Warning),
		Scrim:          "#300F1419",
	}
}

type overlayLookupDeps struct {
	lookupOffline func(word string) (offline.Entry, bool)
	lookupYoudao  func(ctx context.Context, word string) (*YoudaoDict, error)
	translateRace func(ctx context.Context, text, from, to, mode string) raceResult
}

func defaultOverlayLookupDeps() overlayLookupDeps {
	return overlayLookupDeps{
		lookupOffline: offline.LookupIfReady,
		lookupYoudao:  LookupYoudao,
		translateRace: TranslateRace,
	}
}

func formatYoudaoPhonetic(yd *YoudaoDict) string {
	if yd == nil {
		return ""
	}
	var parts []string
	if uk := strings.Trim(strings.TrimSpace(yd.UKPhone), "/"); uk != "" {
		parts = append(parts, "英 /"+uk+"/")
	}
	if us := strings.Trim(strings.TrimSpace(yd.USPhone), "/"); us != "" {
		parts = append(parts, "美 /"+us+"/")
	}
	return strings.Join(parts, "  ")
}

func executeOverlayLookup(ctx context.Context, cfg Config, cache *queryCache, store *VocabularyStore, req androidlookup.LookupRequest) androidlookup.LookupResult {
	return executeOverlayLookupWithDeps(ctx, cfg, cache, store, req, defaultOverlayLookupDeps())
}

func executeOverlayLookupWithDeps(ctx context.Context, cfg Config, cache *queryCache, store *VocabularyStore, req androidlookup.LookupRequest, deps overlayLookupDeps) androidlookup.LookupResult {
	start := time.Now()
	q := clipOverlayText(req.Text)
	if q == "" {
		return androidlookup.LookupResult{
			ReqID: req.ReqID,
			Error: "剪贴板为空，请先复制需要翻译的文字",
		}
	}

	isWordQuery := isWordLookupQuery(q)
	saved := store != nil && store.HasTerm(q)

	// 1. Sub-millisecond offline ECDICT path for English words unless user explicitly asks for online details.
	if isWordQuery && !req.ForceOnline && deps.lookupOffline != nil {
		if entry, ok := deps.lookupOffline(q); ok {
			phon := ""
			if p := strings.Trim(strings.TrimSpace(entry.Phonetic), "/"); p != "" {
				phon = "/" + p + "/"
			}
			explains := entry.Explains()
			return androidlookup.LookupResult{
				ReqID:        req.ReqID,
				Source:       q,
				Mode:         "word",
				Phonetic:     phon,
				Explains:     explains,
				Exchange:     entry.ExchangeLabel(),
				Tag:          entry.TagLabel(),
				Engine:       "离线词典",
				ElapsedMs:    time.Since(start).Milliseconds(),
				DetectedLang: "英语",
				TargetLang:   "简体中文",
				Saved:        saved,
				Offline:      true,
			}
		}
	}

	from, to := translateLangs(cfg, q)
	mode := normalizeMobileEngineMode(cfg.EngineMode)
	targetLabel := langDisplayName(to)
	if targetLabel == "" {
		targetLabel = to
	}
	cacheKey := translationCacheKey(mode, from, to, cfg.LayoutMode, false, q)

	// 2. Instant LRU cache hit when not forced online.
	if !req.ForceOnline && cache != nil {
		if cached, ok := cache.getTranslation(cacheKey); ok {
			res := androidlookup.LookupResult{
				ReqID:        req.ReqID,
				Source:       q,
				Translation:  strings.TrimSpace(cached.Target),
				Engine:       cached.Engine,
				ElapsedMs:    time.Since(start).Milliseconds(),
				DetectedLang: langDisplayName(cached.Detected),
				TargetLang:   targetLabel,
				Saved:        saved,
			}
			if res.Engine == "" {
				res.Engine = "缓存"
			} else {
				res.Engine += " · 缓存"
			}
			if isWordQuery && cached.Dict != nil && len(cached.Dict.Explains) > 0 {
				res.Mode = "word"
				res.Phonetic = formatYoudaoPhonetic(cached.Dict)
				res.Explains = append([]string(nil), cached.Dict.Explains...)
			} else if isWordQuery && res.Translation != "" {
				res.Mode = "word"
				res.Explains = []string{res.Translation}
			} else {
				res.Mode = "translate"
			}
			if res.Translation != "" || len(res.Explains) > 0 {
				return res
			}
		}
	}

	// 3. Fast China-friendly online lookup (Youdao dict + Youdao/Microsoft/Google race).
	lookupCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	var yd *YoudaoDict
	var race raceResult
	var wg sync.WaitGroup

	if isWordQuery && deps.lookupYoudao != nil {
		wg.Add(1)
		go func() {
			defer recoverLog("mobile_overlay_logic.go:lookupYoudao")
			defer wg.Done()
			d, _ := deps.lookupYoudao(lookupCtx, q)
			yd = d
		}()
	}
	if deps.translateRace != nil {
		wg.Add(1)
		go func() {
			defer recoverLog("mobile_overlay_logic.go:translateRace")
			defer wg.Done()
			race = deps.translateRace(lookupCtx, q, from, to, mode)
		}()
	}
	wg.Wait()

	elapsedMs := time.Since(start).Milliseconds()

	if isWordQuery && yd != nil && len(yd.Explains) > 0 {
		engine := "有道词典"
		if race.Err == nil && race.Engine != "" && strings.TrimSpace(race.Text) != "" {
			engine = "有道词典"
		}
		if cache != nil {
			cache.putTranslation(cacheKey, cachedTranslation{
				Target:   strings.TrimSpace(race.Text),
				Engine:   engine,
				Detected: "en",
				Dict:     yd,
			})
		}
		return androidlookup.LookupResult{
			ReqID:        req.ReqID,
			Source:       q,
			Mode:         "word",
			Translation:  strings.TrimSpace(race.Text),
			Phonetic:     formatYoudaoPhonetic(yd),
			Explains:     append([]string(nil), yd.Explains...),
			Engine:       engine,
			ElapsedMs:    elapsedMs,
			DetectedLang: "英语",
			TargetLang:   targetLabel,
			Saved:        saved,
			Offline:      false,
		}
	}

	if race.Err == nil && strings.TrimSpace(race.Text) != "" {
		detected := race.Detected
		if detected == "" {
			detected = from
		}
		if cache != nil {
			cache.putTranslation(cacheKey, cachedTranslation{
				Target:   strings.TrimSpace(race.Text),
				Engine:   race.Engine,
				Detected: detected,
				Dict:     yd,
			})
		}
		resMode := "translate"
		var explains []string
		if isWordQuery {
			resMode = "word"
			explains = []string{strings.TrimSpace(race.Text)}
		}
		return androidlookup.LookupResult{
			ReqID:        req.ReqID,
			Source:       q,
			Mode:         resMode,
			Translation:  strings.TrimSpace(race.Text),
			Phonetic:     formatYoudaoPhonetic(yd),
			Explains:     explains,
			Engine:       race.Engine,
			ElapsedMs:    elapsedMs,
			DetectedLang: langDisplayName(detected),
			TargetLang:   targetLabel,
			Saved:        saved,
			Offline:      false,
		}
	}

	errMsg := "翻译失败，请检查网络后重试"
	if race.Err != nil {
		if lookupCtx.Err() == context.DeadlineExceeded {
			errMsg = "网络响应超时，请点此重试"
		} else if msg := strings.TrimSpace(race.Err.Error()); msg != "" {
			errMsg = "翻译失败：" + msg
		}
	}
	return androidlookup.LookupResult{
		ReqID:        req.ReqID,
		Source:       q,
		Mode:         "translate",
		ElapsedMs:    elapsedMs,
		DetectedLang: langDisplayName(from),
		TargetLang:   targetLabel,
		Saved:        saved,
		Error:        errMsg,
	}
}

func executeOverlayToggleVocab(store *VocabularyStore, req androidlookup.VocabToggleRequest) androidlookup.VocabToggleResult {
	term := strings.TrimSpace(req.Term)
	if term == "" || store == nil {
		return androidlookup.VocabToggleResult{
			ReqID:   req.ReqID,
			Term:    term,
			Saved:   false,
			Message: "无可收藏词条",
			Error:   "无可收藏词条",
		}
	}
	if store.HasTerm(term) {
		if !store.DeleteByTerm(term) {
			return androidlookup.VocabToggleResult{
				ReqID:   req.ReqID,
				Term:    term,
				Saved:   store.HasTerm(term),
				Message: "移除失败，请重试",
				Error:   "移除词条失败",
			}
		}
		return androidlookup.VocabToggleResult{
			ReqID:   req.ReqID,
			Term:    term,
			Saved:   false,
			Message: "已移出生词本",
		}
	}
	store.AddLocal(VocabularyEntry{
		Term:       term,
		Phonetic:   strings.TrimSpace(req.Phonetic),
		Definition: strings.TrimSpace(req.Definition),
		Source:     "overlay",
	})
	return androidlookup.VocabToggleResult{
		ReqID:   req.ReqID,
		Term:    term,
		Saved:   true,
		Message: "已加入生词本",
	}
}
