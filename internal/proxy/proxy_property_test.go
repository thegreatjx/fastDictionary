package proxy

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"testing/quick"
)

func TestPropertyNormalizeModeValidAndIdempotent(t *testing.T) {
	prop := func(raw string) bool {
		m := NormalizeMode(raw)
		if m != ModeSystem && m != ModeDirect && m != ModeCustom {
			return false
		}
		return NormalizeMode(m) == m
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyParseAddressNeverPanicsAndReturnsValidURL(t *testing.T) {
	schemes := []string{"", "http", "https", "HTTP", "socks", "ftp"}
	prop := func(raw string, schemeIdx uint8) bool {
		if len(raw) > 256 {
			raw = raw[:256]
		}
		scheme := schemes[int(schemeIdx)%len(schemes)]
		u, err := ParseAddress(raw, scheme)
		if err == nil && u != nil {
			if u.Host == "" || u.Scheme == "" {
				return false
			}
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyMatchesOverrideCaseInsensitiveAndSafe(t *testing.T) {
	hosts := []string{"", "localhost", "intranet", "api.example.com", "sub.api.example.com", "127.0.0.1"}
	rules := []string{"", "<local>", "*.example.com", "api.example.com", "a[bad", "  ; ; *.local; <local> "}
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		h := hosts[rng.Intn(len(hosts))]
		nRules := rng.Intn(4)
		parts := make([]string, nRules)
		for i := range parts {
			parts[i] = rules[rng.Intn(len(rules))]
		}
		override := strings.Join(parts, ";")
		m1 := MatchesOverride(h, override)
		m2 := MatchesOverride(strings.ToUpper(h), strings.ToUpper(override))
		if m1 != m2 {
			return false
		}
		if (strings.TrimSpace(h) == "" || strings.TrimSpace(override) == "") && m1 {
			return false
		}
		if h != "" && !MatchesOverride(h, h) {
			return false
		}
		if h != "" && !strings.Contains(h, ".") && !MatchesOverride(h, "<local>") {
			return false
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyIsLocalOrPrivateHost(t *testing.T) {
	prop := func(a, b, c uint8) bool {
		if !IsLocalOrPrivateHost(fmt.Sprintf("127.%d.%d.%d", a, b, c)) {
			return false
		}
		if !IsLocalOrPrivateHost(fmt.Sprintf("10.%d.%d.%d", a, b, c)) {
			return false
		}
		if !IsLocalOrPrivateHost(fmt.Sprintf("192.168.%d.%d", a, b)) {
			return false
		}
		if !IsLocalOrPrivateHost("localhost") || !IsLocalOrPrivateHost("LOCALHOST") || !IsLocalOrPrivateHost("::1") {
			return false
		}
		if IsLocalOrPrivateHost("") || IsLocalOrPrivateHost("   ") || IsLocalOrPrivateHost("8.8.8.8") {
			return false
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}
