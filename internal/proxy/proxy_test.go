package proxy

import (
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestNormalizeMode(t *testing.T) {
	cases := map[string]string{
		"":         ModeSystem,
		"system":   ModeSystem,
		" DIRECT ": ModeDirect,
		"Custom":   ModeCustom,
		"unknown":  ModeSystem,
	}
	for in, want := range cases {
		if got := NormalizeMode(in); got != want {
			t.Fatalf("NormalizeMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsLocalOrPrivateHost(t *testing.T) {
	for _, h := range []string{"localhost", "LOCALHOST", "127.0.0.1", "::1", "10.0.0.5", "192.168.1.20"} {
		if !IsLocalOrPrivateHost(h) {
			t.Fatalf("expected %q to be local/private", h)
		}
	}
	for _, h := range []string{"", "example.com", "8.8.8.8", "translate.googleapis.com"} {
		if IsLocalOrPrivateHost(h) {
			t.Fatalf("expected %q not to be local/private", h)
		}
	}
}

func TestParseAddressAndOverride(t *testing.T) {
	u, err := ParseAddress("http=127.0.0.1:7890;https=127.0.0.1:7897", "https")
	if err != nil || u == nil || u.String() != "http://127.0.0.1:7897" {
		t.Fatalf("ParseAddress https = (%v, %v)", u, err)
	}
	u, err = ParseAddress("socks=127.0.0.1:10808", "https")
	if err != nil || u == nil || u.String() != "socks5://127.0.0.1:10808" {
		t.Fatalf("ParseAddress socks = (%v, %v)", u, err)
	}
	if !MatchesOverride("api.corp.internal", "*.internal;<local>") {
		t.Fatal("expected wildcard override match")
	}
	if !MatchesOverride("intranet", "<local>") {
		t.Fatal("expected <local> override match")
	}
	if MatchesOverride("translate.googleapis.com", "*.internal;<local>") {
		t.Fatal("unexpected override match")
	}
}

func TestResolverModesAndConcurrency(t *testing.T) {
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("ALL_PROXY", "")

	var mode atomic.Value
	var custom atomic.Value
	mode.Store(ModeSystem)
	custom.Store("")

	var reads atomic.Int32
	r := NewResolver(func() (string, string) {
		return mode.Load().(string), custom.Load().(string)
	})
	r.TTL = 50 * time.Millisecond
	r.ReadSys = func() SystemState {
		reads.Add(1)
		return SystemState{
			Enabled:  true,
			Server:   "http=127.0.0.1:7890;https=127.0.0.1:7897",
			Override: "*.internal;<local>",
		}
	}

	tr := NewTransport(r, 10*time.Second)
	if tr.Proxy == nil {
		t.Fatal("expected non-nil transport proxy")
	}

	reqGoogle, _ := http.NewRequest("GET", "https://translate.googleapis.com/translate_a/single", nil)
	got, err := r.ProxyFunc(reqGoogle)
	if err != nil || got == nil || got.String() != "http://127.0.0.1:7897" {
		t.Fatalf("system proxy = (%v, %v)", got, err)
	}

	reqLocal, _ := http.NewRequest("GET", "http://127.0.0.1:11434/v1/models", nil)
	if p, err := r.ProxyFunc(reqLocal); err != nil || p != nil {
		t.Fatalf("local bypass = (%v, %v)", p, err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_, _ = r.ProxyFunc(reqGoogle)
			}
		}()
	}
	wg.Wait()
	if reads.Load() < 1 {
		t.Fatalf("expected at least 1 system proxy read, got %d", reads.Load())
	}

	mode.Store(ModeDirect)
	if p, err := r.ProxyFunc(reqGoogle); err != nil || p != nil {
		t.Fatalf("direct mode = (%v, %v)", p, err)
	}

	mode.Store(ModeCustom)
	custom.Store("127.0.0.1:7899")
	got, err = r.ProxyFunc(reqGoogle)
	if err != nil || got == nil || got.String() != "http://127.0.0.1:7899" {
		t.Fatalf("custom mode = (%v, %v)", got, err)
	}

	r.InvalidateCache()
}
