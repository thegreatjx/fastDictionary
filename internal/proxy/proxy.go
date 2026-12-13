package proxy

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http/httpproxy"
)

const (
	ModeSystem = "system"
	ModeDirect = "direct"
	ModeCustom = "custom"
)

type SystemState struct {
	Enabled  bool
	Server   string
	Override string
}

type Resolver struct {
	ConfigFn func() (mode, customURL string)
	ReadSys  func() SystemState
	TTL      time.Duration
	TTLFn    func() time.Duration

	sysMu        sync.Mutex
	sysCached    SystemState
	sysFetched   time.Time
	transportsMu sync.Mutex
	transports   []*http.Transport
	lastSig      string
}

func NewResolver(configFn func() (mode, customURL string)) *Resolver {
	return &Resolver{
		ConfigFn: configFn,
		ReadSys:  readSystemProxy,
		TTL:      2 * time.Second,
	}
}

func ReadSystemProxy() SystemState {
	return readSystemProxy()
}

func NormalizeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ModeDirect:
		return ModeDirect
	case ModeCustom:
		return ModeCustom
	default:
		return ModeSystem
	}
}

func IsLocalOrPrivateHost(host string) bool {
	h := strings.TrimSpace(host)
	if h == "" {
		return false
	}
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}

func (r *Resolver) NewTransport(responseHeaderTimeout time.Duration) *http.Transport {
	tr := &http.Transport{
		Proxy: r.ProxyFunc,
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
	r.transportsMu.Lock()
	r.transports = append(r.transports, tr)
	r.transportsMu.Unlock()
	return tr
}

func NewTransport(r *Resolver, responseHeaderTimeout time.Duration) *http.Transport {
	return r.NewTransport(responseHeaderTimeout)
}

func (r *Resolver) CloseIdleConnections() {
	r.transportsMu.Lock()
	list := append([]*http.Transport(nil), r.transports...)
	r.transportsMu.Unlock()
	for _, tr := range list {
		tr.CloseIdleConnections()
	}
}

func (r *Resolver) InvalidateCache() {
	r.sysMu.Lock()
	r.sysFetched = time.Time{}
	r.sysMu.Unlock()
	r.CloseIdleConnections()
}

func (r *Resolver) effectiveTTL() time.Duration {
	if r.TTLFn != nil {
		return r.TTLFn()
	}
	return r.TTL
}

func (r *Resolver) CachedSystemProxy() SystemState {
	r.sysMu.Lock()
	defer r.sysMu.Unlock()
	ttl := r.effectiveTTL()
	if !r.sysFetched.IsZero() && time.Since(r.sysFetched) < ttl {
		return r.sysCached
	}
	readFn := r.ReadSys
	if readFn == nil {
		readFn = readSystemProxy
	}
	st := readFn()
	r.sysCached = st
	r.sysFetched = time.Now()
	return st
}

func (r *Resolver) noteSignature(sig string) {
	r.transportsMu.Lock()
	changed := r.lastSig != "" && r.lastSig != sig
	r.lastSig = sig
	r.transportsMu.Unlock()
	if changed {
		r.CloseIdleConnections()
	}
}

func (r *Resolver) ProxyFunc(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	host := req.URL.Hostname()
	if IsLocalOrPrivateHost(host) {
		return nil, nil
	}

	mode := ModeSystem
	customURL := ""
	if r.ConfigFn != nil {
		m, c := r.ConfigFn()
		mode = NormalizeMode(m)
		customURL = strings.TrimSpace(c)
	}

	switch mode {
	case ModeDirect:
		r.noteSignature("direct")
		return nil, nil
	case ModeCustom:
		u, err := ParseAddress(customURL, req.URL.Scheme)
		if err != nil || u == nil {
			r.noteSignature("custom:")
			return nil, nil
		}
		r.noteSignature("custom:" + u.String())
		return u, nil
	default:
		if envU, err := httpproxy.FromEnvironment().ProxyFunc()(req.URL); err == nil && envU != nil {
			r.noteSignature("env:" + envU.String())
			return envU, nil
		}
		st := r.CachedSystemProxy()
		if !st.Enabled || strings.TrimSpace(st.Server) == "" {
			r.noteSignature("sys:off")
			return nil, nil
		}
		if MatchesOverride(host, st.Override) {
			return nil, nil
		}
		u, err := ParseAddress(st.Server, req.URL.Scheme)
		if err != nil || u == nil {
			r.noteSignature("sys:invalid")
			return nil, nil
		}
		r.noteSignature("sys:" + u.String())
		return u, nil
	}
}

func ParseAddress(raw, reqScheme string) (*url.URL, error) {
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

func MatchesOverride(host, override string) bool {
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
