package main

import "testing"

func TestNormalizeThemeAndPronounceConfigMigratesLegacyValues(t *testing.T) {
	cases := []struct {
		name      string
		theme     string
		wantTheme string
		pronounce string
		wantPron  string
	}{
		{"dark migrates to sky", "dark", "sky", "word", "uk"},
		{"classic overlay id migrates to sky", "classic", "sky", "off", "off"},
		{"paper preserved", "paper", "paper", "us", "us"},
		{"violet preserved", "violet", "violet", "uk", "uk"},
		{"unknown values fall back safely", "neon-xyz", "sky", "loud", "off"},
		{"plum alias", "plum", "violet", "", "off"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{AccentTheme: tc.theme, AutoPronounce: tc.pronounce}
			normalizeThemeAndPronounceConfig(&cfg)
			if cfg.AccentTheme != tc.wantTheme || cfg.AutoPronounce != tc.wantPron {
				t.Fatalf("got theme=%q pron=%q, want theme=%q pron=%q", cfg.AccentTheme, cfg.AutoPronounce, tc.wantTheme, tc.wantPron)
			}
			// idempotency
			normalizeThemeAndPronounceConfig(&cfg)
			if cfg.AccentTheme != tc.wantTheme || cfg.AutoPronounce != tc.wantPron {
				t.Fatalf("migration not idempotent on second run: %+v", cfg)
			}
		})
	}
}
