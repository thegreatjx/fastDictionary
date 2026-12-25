package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var appVersion = "1.10.0"

const (
	releasesAPI    = "https://api.github.com/repos/thegreatjx/fastDictionary/releases/latest"
	releasesWebURL = "https://github.com/thegreatjx/fastDictionary/releases/latest"
)

var errNoRelease = errors.New("GitHub 上还没有可用的发布版本")

type releaseInfo struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Name    string `json:"name"`
}

func fetchLatestRelease(ctx context.Context, client *http.Client, url string) (releaseInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return releaseInfo{}, err
	}
	req.Header.Set("User-Agent", "fastDictionary/"+appVersion)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return releaseInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return releaseInfo{}, errNoRelease
	}
	if resp.StatusCode != http.StatusOK {
		return releaseInfo{}, fmt.Errorf("GitHub 返回 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return releaseInfo{}, err
	}
	var out releaseInfo
	if err := json.Unmarshal(body, &out); err != nil {
		return releaseInfo{}, fmt.Errorf("无法解析更新信息: %w", err)
	}
	if strings.TrimSpace(out.TagName) == "" {
		return releaseInfo{}, fmt.Errorf("更新信息缺少版本号")
	}
	if out.HTMLURL != "" && !isTrustedReleaseURL(out.HTMLURL, resp.Request.URL) {
		out.HTMLURL = ""
	}
	return out, nil
}

func isTrustedReleaseURL(raw string, reqURL *url.URL) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if strings.EqualFold(u.Scheme, "https") && (host == "github.com" || strings.HasSuffix(host, ".github.com")) {
		return true
	}
	if reqURL != nil && strings.EqualFold(u.Host, reqURL.Host) && (host == "127.0.0.1" || host == "localhost" || host == "::1") {
		return true
	}
	return false
}

func prereleaseTag(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	if i := strings.IndexByte(v, '-'); i >= 0 {
		return strings.TrimSpace(v[i+1:])
	}
	return ""
}

func compareVersions(a, b string) int {
	as := numericVersion(a)
	bs := numericVersion(b)
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		av, bv := 0, 0
		if i < len(as) {
			av = as[i]
		}
		if i < len(bs) {
			bv = bs[i]
		}
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
	}
	pa, pb := prereleaseTag(a), prereleaseTag(b)
	switch {
	case pa == "" && pb == "":
		return 0
	case pa == "" && pb != "":
		return 1
	case pa != "" && pb == "":
		return -1
	case pa < pb:
		return -1
	case pa > pb:
		return 1
	default:
		return 0
	}
}

func numericVersion(v string) []int {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			n = 0
		}
		out = append(out, n)
	}
	return out
}

func updateMessage(current string, rel releaseInfo) (msg string, newer bool) {
	if compareVersions(rel.TagName, current) > 0 {
		name := strings.TrimSpace(rel.Name)
		if name == "" || strings.EqualFold(name, rel.TagName) {
			name = rel.TagName
		}
		return "发现新版本 " + name, true
	}
	return "已是最新版本（" + current + "）", false
}

func fetchLatestReleaseFromWeb(ctx context.Context, client *http.Client, webURL string) (releaseInfo, error) {
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, webURL, nil)
	if err != nil {
		return releaseInfo{}, err
	}
	req.Header.Set("User-Agent", "fastDictionary/"+appVersion)

	resp, err := c.Do(req)
	if err != nil {
		return releaseInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return releaseInfo{}, errNoRelease
	}
	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		return releaseInfo{}, fmt.Errorf("GitHub 网页返回 HTTP %d", resp.StatusCode)
	}
	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if loc == "" {
		return releaseInfo{}, fmt.Errorf("GitHub 网页未返回版本跳转地址")
	}
	resolved, err := resp.Request.URL.Parse(loc)
	if err != nil {
		return releaseInfo{}, err
	}
	if !isTrustedReleaseURL(resolved.String(), resp.Request.URL) {
		return releaseInfo{}, fmt.Errorf("更新跳转地址不受信任")
	}
	const marker = "/releases/tag/"
	idx := strings.Index(resolved.Path, marker)
	if idx < 0 {
		if strings.HasSuffix(strings.TrimRight(resolved.Path, "/"), "/releases") {
			return releaseInfo{}, errNoRelease
		}
		return releaseInfo{}, fmt.Errorf("无法从跳转地址解析版本号")
	}
	tag := strings.Trim(resolved.Path[idx+len(marker):], "/")
	if unescaped, err := url.PathUnescape(tag); err == nil {
		tag = unescaped
	}
	if tag == "" {
		return releaseInfo{}, errNoRelease
	}
	return releaseInfo{TagName: tag, HTMLURL: resolved.String(), Name: tag}, nil
}

func fetchLatestReleaseWithFallback(ctx context.Context, client *http.Client, apiURL, webURL string) (releaseInfo, error) {
	rel, err := fetchLatestRelease(ctx, client, apiURL)
	if err == nil || errors.Is(err, errNoRelease) {
		return rel, err
	}
	if webRel, webErr := fetchLatestReleaseFromWeb(ctx, client, webURL); webErr == nil || errors.Is(webErr, errNoRelease) {
		return webRel, webErr
	}
	return releaseInfo{}, err
}

var checkForUpdate = func(ctx context.Context, client *http.Client) (releaseInfo, error) {
	return fetchLatestReleaseWithFallback(ctx, client, releasesAPI, releasesWebURL)
}

func updateHTTPClient() *http.Client {
	return &http.Client{Timeout: 10 * time.Second, Transport: sharedAppTransport}
}

func (a *app) updateSnapshot() (checking bool, msg, url string, newer bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.updateChecking, a.updateMsg, a.updateURL, a.updateNewer
}

func (a *app) setUpdateState(checking bool, msg, url string, newer bool) {
	a.mu.Lock()
	a.updateChecking, a.updateMsg, a.updateURL, a.updateNewer = checking, msg, url, newer
	a.mu.Unlock()
	a.settingsRefresh()
}

func (a *app) checkUpdatesAsync() {
	a.mu.Lock()
	if a.updateChecking {
		a.mu.Unlock()
		return
	}
	a.updateChecking, a.updateMsg, a.updateURL, a.updateNewer = true, "正在检查…", "", false
	a.mu.Unlock()
	a.settingsRefresh()
	go func() {
		defer recoverLog("update.go:checkUpdates")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		rel, err := checkForUpdate(ctx, updateHTTPClient())
		if err != nil {
			if errors.Is(err, errNoRelease) {
				a.setUpdateState(false, err.Error(), "", false)
				return
			}
			a.setUpdateState(false, "检查更新失败："+err.Error(), "", false)
			return
		}
		msg, newer := updateMessage(appVersion, rel)
		a.setUpdateState(false, msg, rel.HTMLURL, newer)
	}()
}
