package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMobileThemeChoicesMatchSSOT(t *testing.T) {
	choices := mobileThemeChoices()
	if len(choices) != 5 {
		t.Fatalf("expected 5 daylight theme choices, got %d: %+v", len(choices), choices)
	}
	wantIDs := []string{"sky", "mint", "violet", "coral", "paper"}
	for i, want := range wantIDs {
		if choices[i].ID != want {
			t.Errorf("theme choice[%d]: got ID=%q, want %q", i, choices[i].ID, want)
		}
		if choices[i].ID == "dark" || choices[i].ID == "classic" {
			t.Errorf("forbidden legacy theme ID %q exposed in mobileThemeChoices", choices[i].ID)
		}
		if strings.TrimSpace(choices[i].Label) == "" {
			t.Errorf("theme choice %q has empty label", choices[i].ID)
		}
	}
}

func TestMobileEngineChoicesAndLabels(t *testing.T) {
	choices := mobileEngineChoices()
	if len(choices) != 4 {
		t.Fatalf("expected 4 mobile engines, got %d", len(choices))
	}
	cases := []struct {
		mode string
		want string
	}{
		{"", "智能竞速"},
		{"race", "智能竞速"},
		{"tencent", "智能竞速"},
		{"youdao", "有道"},
		{"microsoft", "微软"},
		{"google", "谷歌"},
	}
	for _, tc := range cases {
		if got := mobileEngineLabel(tc.mode); got != tc.want {
			t.Errorf("mobileEngineLabel(%q) = %q, want %q", tc.mode, got, tc.want)
		}
	}
}

// Contract updated per docs/DESIGN.md: user requested removing persistent floating ball mode.
func TestNormalizeOverlayEntryMode(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", overlayEntryTile},
		{"tile", overlayEntryTile},
		{" TILE ", overlayEntryTile},
		{"ball", overlayEntryTile},
		{" BALL ", overlayEntryTile},
		{"off", overlayEntryOff},
		{"unknown", overlayEntryTile},
	}
	for _, tc := range cases {
		if got := normalizeOverlayEntryMode(tc.in); got != tc.want {
			t.Errorf("normalizeOverlayEntryMode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// Contract updated per docs/DESIGN.md: user requested removing persistent floating ball mode.
func TestMobileOverlayEntryChoicesExcludeBall(t *testing.T) {
	choices := mobileOverlayEntryChoices()
	if len(choices) != 2 {
		t.Fatalf("expected only tile and off overlay entry choices, got %d: %+v", len(choices), choices)
	}
	if choices[0].ID != overlayEntryTile || choices[1].ID != overlayEntryOff {
		t.Fatalf("expected [tile, off] order, got %+v", choices)
	}
	for _, ch := range choices {
		if ch.ID == "ball" || strings.Contains(ch.Title, "常驻悬浮球") {
			t.Errorf("persistent floating ball choice must not be exposed: %+v", ch)
		}
		if strings.TrimSpace(ch.Desc) == "" {
			t.Errorf("choice %q missing description", ch.ID)
		}
	}
}

func TestOverlayClipCacheMatches(t *testing.T) {
	if !overlayClipCacheMatches("hello", "zh-Hans", "race", false, " hello ", "zh-Hans", "race", false) {
		t.Fatal("expected exact match (ignoring outer whitespace) to hit cache")
	}
	if overlayClipCacheMatches("hello", "zh-Hans", "race", false, "world", "zh-Hans", "race", false) {
		t.Fatal("different source text must not hit cache")
	}
	if overlayClipCacheMatches("hello", "zh-Hans", "race", false, "hello", "en", "race", false) {
		t.Fatal("different targetLang must not hit cache")
	}
	if overlayClipCacheMatches("hello", "zh-Hans", "race", false, "hello", "zh-Hans", "youdao", false) {
		t.Fatal("different engineMode must not hit cache")
	}
	if overlayClipCacheMatches("hello", "zh-Hans", "race", false, "hello", "zh-Hans", "race", true) {
		t.Fatal("different forceOnline flag must not hit cache")
	}
	if overlayClipCacheMatches("", "zh-Hans", "race", false, "", "zh-Hans", "race", false) {
		t.Fatal("empty text must never hit cache")
	}
}

func TestMobileOfflineStatusHonesty(t *testing.T) {
	// Never report "已就绪" with 0 entries.
	if s := mobileOfflineStatusText(true, "", 0); strings.Contains(s, "已就绪") {
		t.Fatalf("must not claim ready with 0 entries, got %q", s)
	}
	show, loading, text := mobileOfflineBannerState(true, "", 0)
	if !show || loading || strings.Contains(text, "已就绪") {
		t.Fatalf("unexpected banner for ready+0: show=%v loading=%v text=%q", show, loading, text)
	}

	// Real error reason must show non-loading warning banner with reason.
	show, loading, text = mobileOfflineBannerState(false, "ecdict.tsv.gz missing", 0)
	if !show || loading || !strings.Contains(text, "ecdict.tsv.gz missing") {
		t.Fatalf("unexpected error banner: show=%v loading=%v text=%q", show, loading, text)
	}

	// Initial loading state shows spinner.
	show, loading, _ = mobileOfflineBannerState(false, "离线词库尚未加载", 0)
	if !show || !loading {
		t.Fatalf("expected loading banner when not yet loaded: show=%v loading=%v", show, loading)
	}

	// Ready with entries hides banner and prints count.
	show, loading, text = mobileOfflineBannerState(true, "", 770611)
	if show || loading || text != "" {
		t.Fatalf("expected hidden banner when ready, got show=%v loading=%v text=%q", show, loading, text)
	}
	if s := mobileOfflineStatusText(true, "", 770611); !strings.Contains(s, "770611") || !strings.Contains(s, "已就绪") {
		t.Fatalf("unexpected ready status text: %q", s)
	}
}

func TestMobileResolveBackActionPriority(t *testing.T) {
	if got := mobileResolveBackAction(true, true, "vocabulary", "library", false, "a", "b"); got != mobileBackCloseSheet {
		t.Fatalf("sheet must take top priority, got %q", got)
	}
	if got := mobileResolveBackAction(false, true, "vocabulary", "library", false, "a", "b"); got != mobileBackCloseSession {
		t.Fatalf("study session must beat subpage, got %q", got)
	}
	if got := mobileResolveBackAction(false, false, "vocabulary", "library", true, "", ""); got != mobileBackVocabHome {
		t.Fatalf("vocab subpage must return to vocab home, got %q", got)
	}
	if got := mobileResolveBackAction(false, false, "home", "home", false, "apple", ""); got != mobileBackDictList {
		t.Fatalf("dict detail must return to list first, got %q", got)
	}
	if got := mobileResolveBackAction(false, false, "home", "home", true, "apple", ""); got != mobileBackClearDictInput {
		t.Fatalf("non-empty dict search must clear before exiting, got %q", got)
	}
	if got := mobileResolveBackAction(false, false, "split_translate", "home", true, "", "hello"); got != mobileBackClearTranslateInput {
		t.Fatalf("non-empty translate input must clear before switching tab, got %q", got)
	}
	if got := mobileResolveBackAction(false, false, "general", "home", true, "", ""); got != mobileBackHomeTab {
		t.Fatalf("settings tab must go back to home tab, got %q", got)
	}
	if got := mobileResolveBackAction(false, false, "home", "home", true, "", ""); got != mobileBackNone {
		t.Fatalf("empty home list should return none, got %q", got)
	}
}

func TestMobileFormatPosAndDef(t *testing.T) {
	pos, rest := mobileFormatPosAndDef("adj. 短暂的，瞬息的")
	if pos != "adj." || rest != "短暂的，瞬息的" {
		t.Fatalf("unexpected split: pos=%q rest=%q", pos, rest)
	}
	pos, rest = mobileFormatPosAndDef("短暂的")
	if pos != "" || rest != "短暂的" {
		t.Fatalf("unexpected split without POS: pos=%q rest=%q", pos, rest)
	}
}

func TestOverlayFallbackMatchesSkyTheme(t *testing.T) {
	path := filepath.Join("internal", "androidlookup", "android", "OverlayTheme.kt")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	src := string(raw)
	if strings.Contains(src, "private val dark =") || strings.Contains(src, "private val classic =") {
		t.Fatalf("OverlayTheme.kt must not retain legacy dark or classic palettes")
	}

	colors := buildOverlayColors("sky")
	wantPairs := map[string]string{
		"surface":        colors.Surface,
		"surfaceElev":    colors.SurfaceElev,
		"surfaceSubtle":  colors.SurfaceSubtle,
		"surfaceHover":   colors.SurfaceHover,
		"surfacePress":   colors.SurfacePress,
		"text":           colors.Text,
		"textSec":        colors.TextSec,
		"textMuted":      colors.TextMuted,
		"borderHairline": colors.BorderHairline,
		"borderSubtle":   colors.BorderSubtle,
		"borderCtrl":     colors.BorderCtrl,
		"accent":         colors.Accent,
		"accentHover":    colors.AccentHover,
		"accentPress":    colors.AccentPress,
		"accentSoft":     colors.AccentSoft,
		"accentRing":     colors.AccentRing,
		"accentText":     colors.AccentText,
		"danger":         colors.Danger,
		"dangerSoft":     colors.DangerSoft,
		"success":        colors.Success,
		"warning":        colors.Warning,
		"scrim":          colors.Scrim,
	}
	for field, hex := range wantPairs {
		needle := field + ` = Color.parseColor("` + hex + `")`
		if !strings.Contains(src, needle) {
			t.Errorf("OverlayTheme.kt skyFallback missing %s", needle)
		}
	}
}
