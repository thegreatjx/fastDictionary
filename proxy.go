package main

import (
	"fastDictionary/internal/proxy"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	proxyModeSystem = proxy.ModeSystem
	proxyModeDirect = proxy.ModeDirect
	proxyModeCustom = proxy.ModeCustom
)

type systemProxyState struct {
	enabled  bool
	server   string
	override string
}

var (
	sysProxyTTL    = 2 * time.Second
	readSysProxyFn = readWindowsSystemProxy

	appProxyResolver = &proxy.Resolver{
		ConfigFn: func() (string, string) {
			if activeStore == nil {
				return proxy.ModeSystem, ""
			}
			cfg := activeStore.Get()
			return cfg.ProxyMode, strings.TrimSpace(cfg.ProxyURL)
		},
		ReadSys: func() proxy.SystemState {
			st := readSysProxyFn()
			return proxy.SystemState{
				Enabled:  st.enabled,
				Server:   st.server,
				Override: st.override,
			}
		},
		TTLFn: func() time.Duration {
			return sysProxyTTL
		},
	}

	sharedAppTransport = newAppTransport(15 * time.Second)
	sharedAITransport  = newAppTransport(60 * time.Second)
)

func readWindowsSystemProxy() systemProxyState {
	st := proxy.ReadSystemProxy()
	return systemProxyState{
		enabled:  st.Enabled,
		server:   st.Server,
		override: st.Override,
	}
}

func normalizeProxyMode(mode string) string {
	return proxy.NormalizeMode(mode)
}

func isLocalOrPrivateHost(host string) bool {
	return proxy.IsLocalOrPrivateHost(host)
}

func newAppTransport(responseHeaderTimeout time.Duration) *http.Transport {
	return appProxyResolver.NewTransport(responseHeaderTimeout)
}

func closeAppIdleConnections() {
	appProxyResolver.CloseIdleConnections()
}

func invalidateProxyCache() {
	appProxyResolver.InvalidateCache()
}

func cachedSystemProxy() systemProxyState {
	st := appProxyResolver.CachedSystemProxy()
	return systemProxyState{
		enabled:  st.Enabled,
		server:   st.Server,
		override: st.Override,
	}
}

func appProxyFunc(req *http.Request) (*url.URL, error) {
	return appProxyResolver.ProxyFunc(req)
}

func parseProxyAddress(raw, reqScheme string) (*url.URL, error) {
	return proxy.ParseAddress(raw, reqScheme)
}

func matchesProxyOverride(host, override string) bool {
	return proxy.MatchesOverride(host, override)
}
