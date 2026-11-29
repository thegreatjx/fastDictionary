package main

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"
)

const (
	proxyModeSystem = "system"
	proxyModeDirect = "direct"
	proxyModeCustom = "custom"
)

type systemProxyState struct {
	enabled  bool
	server   string
	override string
}

var (
	sysProxyMu      sync.Mutex
	sysProxyCached  systemProxyState
	sysProxyFetched time.Time
	sysProxyTTL     = 2 * time.Second
	readSysProxyFn  = readWindowsSystemProxy

	appTransportsMu sync.Mutex
	appTransports   []*http.Transport
	lastProxySig    string
)

func normalizeProxyMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case proxyModeDirect:
		return proxyModeDirect
	case proxyModeCustom:
		return proxyModeCustom
	default:
		return proxyModeSystem
	}
}

func newAppTransport(responseHeaderTimeout time.Duration) *http.Transport {
	tr := &http.Transport{
		Proxy: appProxyFunc,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: responseHeaderTimeout,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}
	appTransportsMu.Lock()
	appTransports = append(appTransports, tr)
	appTransportsMu.Unlock()
	return tr
}

var (
	sharedAppTransport = newAppTransport(15 * time.Second)
	sharedAITransport  = newAppTransport(60 * time.Second)
)

func closeAppIdleConnections() {
	appTransportsMu.Lock()
	list := append([]*http.Transport(nil), appTransports...)
	appTransportsMu.Unlock()
	for _, tr := range list {
		tr.CloseIdleConnections()
	}
}

func invalidateProxyCache() {
	sysProxyMu.Lock()
	sysProxyFetched = time.Time{}
	sysProxyMu.Unlock()
	closeAppIdleConnections()
}

func cachedSystemProxy() systemProxyState {
	sysProxyMu.Lock()
	defer sysProxyMu.Unlock()
	if !sysProxyFetched.IsZero() && time.Since(sysProxyFetched) < sysProxyTTL {
		return sysProxyCached
	}
	st := readSysProxyFn()
	sysProxyCached = st
	sysProxyFetched = time.Now()
	return st
}

func noteProxySignature(sig string) {
	appTransportsMu.Lock()
	changed := lastProxySig != "" && lastProxySig != sig
	lastProxySig = sig
	appTransportsMu.Unlock()
	if changed {
		closeAppIdleConnections()
	}
}

func appProxyFunc(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	host := req.URL.Hostname()
	if isLocalOrPrivateHost(host) {
		return nil, nil
	}

	mode := proxyModeSystem
	customURL := ""
	if activeStore != nil {
		cfg := activeStore.Get()
		mode = normalizeProxyMode(cfg.ProxyMode)
		customURL = strings.TrimSpace(cfg.ProxyURL)
	}

	switch mode {
	case proxyModeDirect:
		noteProxySignature("direct")
		return nil, nil
	case proxyModeCustom:
		u, err := parseProxyAddress(customURL, req.URL.Scheme)
		if err != nil || u == nil {
			noteProxySignature("custom:")
			return nil, nil
		}
		noteProxySignature("custom:" + u.String())
		return u, nil
	default:
		if envU, err := http.ProxyFromEnvironment(req); err == nil && envU != nil {
			noteProxySignature("env:" + envU.String())
			return envU, nil
		}
		st := cachedSystemProxy()
		if !st.enabled || strings.TrimSpace(st.server) == "" {
			noteProxySignature("sys:off")
			return nil, nil
		}
		if matchesProxyOverride(host, st.override) {
			return nil, nil
		}
		u, err := parseProxyAddress(st.server, req.URL.Scheme)
		if err != nil || u == nil {
			noteProxySignature("sys:invalid")
			return nil, nil
		}
		noteProxySignature("sys:" + u.String())
		return u, nil
	}
}

func parseProxyAddress(raw, reqScheme string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	reqScheme = strings.ToLower(strings.TrimSpace(reqScheme))
	if reqScheme == "" {
		reqScheme = "https"
	}

	candidate := raw
	if strings.Contains(raw, "=") {
		entries := map[string]string{}
		for _, part := range strings.Split(raw, ";") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			k, v, ok := strings.Cut(part, "=")
			if !ok {
				continue
			}
			k = strings.ToLower(strings.TrimSpace(k))
			v = strings.TrimSpace(v)
			if k != "" && v != "" {
				entries[k] = v
			}
		}
		switch {
		case entries[reqScheme] != "":
			candidate = entries[reqScheme]
		case reqScheme == "https" && entries["http"] != "":
			candidate = entries["http"]
		case entries["http"] != "":
			candidate = entries["http"]
		case entries["socks"] != "":
			candidate = entries["socks"]
			if !strings.Contains(candidate, "://") {
				candidate = "socks5://" + candidate
			}
		case entries["socks5"] != "":
			candidate = entries["socks5"]
			if !strings.Contains(candidate, "://") {
				candidate = "socks5://" + candidate
			}
		default:
			return nil, nil
		}
	}

	if !strings.Contains(candidate, "://") {
		candidate = "http://" + candidate
	}
	u, err := url.Parse(candidate)
	if err != nil || u.Host == "" {
		return nil, err
	}
	return u, nil
}

func matchesProxyOverride(host, override string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" || strings.TrimSpace(override) == "" {
		return false
	}
	for _, token := range strings.Split(override, ";") {
		p := strings.ToLower(strings.TrimSpace(token))
		if p == "" {
			continue
		}
		if p == "<local>" {
			if !strings.Contains(host, ".") {
				return true
			}
			continue
		}
		if p == host {
			return true
		}
		if ok, err := path.Match(p, host); err == nil && ok {
			return true
		}
	}
	return false
}
