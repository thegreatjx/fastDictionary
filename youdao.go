package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	youdaoKeyDefaultURL       = "https://dict.youdao.com/webtranslate/key"
	youdaoTranslateDefaultURL = "https://dict.youdao.com/webtranslate"
	youdaoKeyGetterSecret     = "asdjnjfenknafdfsdfsd"
	youdaoKeyTTL              = 30 * time.Minute
	youdaoWebCookie           = "OUTFOX_SEARCH_USER_ID=1795103355@10.112.57.88; OUTFOX_SEARCH_USER_ID_NCOO=929679451.541666"
)

var (
	youdaoClient       = &http.Client{Timeout: 8 * time.Second, Transport: sharedAppTransport}
	youdaoKeyURL       = youdaoKeyDefaultURL
	youdaoTranslateURL = youdaoTranslateDefaultURL
)

type youdaoKeySet struct {
	SecretKey string `json:"secretKey"`
	AESKey    string `json:"aesKey"`
	AESIV     string `json:"aesIv"`
}

type youdaoKeyCall struct {
	done chan struct{}
	keys youdaoKeySet
	err  error
}

var youdaoKeyCache = struct {
	mu       sync.Mutex
	keys     youdaoKeySet
	fetched  time.Time
	gen      uint64
	inflight *youdaoKeyCall
}{}

var youdaoTargets = map[string]string{
	"zh-Hans": "zh-CHS",
	"zh-CN":   "zh-CHS",
	"zh":      "zh-CHS",
	"zh-Hant": "zh-CHT",
	"zh-TW":   "zh-CHT",
	"zh-HK":   "zh-CHT",
	"en":      "en",
	"ja":      "ja",
	"ko":      "ko",
	"fr":      "fr",
	"de":      "de",
	"es":      "es",
	"pt":      "pt",
	"it":      "it",
	"ru":      "ru",
	"ar":      "ar",
	"vi":      "vi",
	"th":      "th",
	"id":      "id",
	"nl":      "nl",
	"tr":      "tr",
}

func youdaoSupportsTarget(tag string) bool {
	_, ok := youdaoTargets[strings.TrimSpace(tag)]
	return ok
}

func youdaoLangCode(tag string) string {
	t := strings.TrimSpace(tag)
	if t == "" || strings.EqualFold(t, "auto") {
		return "auto"
	}
	if mapped, ok := youdaoTargets[t]; ok {
		return mapped
	}
	for k, v := range youdaoTargets {
		if strings.EqualFold(k, t) {
			return v
		}
	}
	return "auto"
}

func youdaoSign(mysticTime, key string) string {
	raw := "client=fanyideskweb&mysticTime=" + mysticTime + "&product=webfanyi&key=" + key
	sum := md5.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func resetYoudaoKeyCache() {
	youdaoKeyCache.mu.Lock()
	youdaoKeyCache.keys = youdaoKeySet{}
	youdaoKeyCache.fetched = time.Time{}
	youdaoKeyCache.gen++
	youdaoKeyCache.inflight = nil
	youdaoKeyCache.mu.Unlock()
}

func getYoudaoKeys(ctx context.Context, forceRefresh bool) (youdaoKeySet, bool, error) {
	youdaoKeyCache.mu.Lock()
	if !forceRefresh && youdaoKeyCache.keys.SecretKey != "" && time.Since(youdaoKeyCache.fetched) < youdaoKeyTTL {
		keys := youdaoKeyCache.keys
		youdaoKeyCache.mu.Unlock()
		return keys, true, nil
	}
	if call := youdaoKeyCache.inflight; call != nil && !forceRefresh {
		youdaoKeyCache.mu.Unlock()
		select {
		case <-call.done:
			return call.keys, false, call.err
		case <-ctx.Done():
			return youdaoKeySet{}, false, ctx.Err()
		}
	}
	if forceRefresh {
		youdaoKeyCache.gen++
	}
	startGen := youdaoKeyCache.gen
	call := &youdaoKeyCall{done: make(chan struct{})}
	youdaoKeyCache.inflight = call
	youdaoKeyCache.mu.Unlock()

	keys, err := fetchYoudaoKeysHTTP(ctx)

	youdaoKeyCache.mu.Lock()
	if err == nil && youdaoKeyCache.gen == startGen {
		youdaoKeyCache.keys = keys
		youdaoKeyCache.fetched = time.Now()
		youdaoKeyCache.gen++
	}
	if youdaoKeyCache.inflight == call {
		youdaoKeyCache.inflight = nil
	}
	youdaoKeyCache.mu.Unlock()

	call.keys = keys
	call.err = err
	close(call.done)
	return keys, false, err
}

func fetchYoudaoKeysHTTP(ctx context.Context) (youdaoKeySet, error) {
	ms := strconv.FormatInt(time.Now().UnixMilli(), 10)
	q := url.Values{}
	q.Set("keyid", "webfanyi-key-getter")
	q.Set("sign", youdaoSign(ms, youdaoKeyGetterSecret))
	q.Set("client", "fanyideskweb")
	q.Set("product", "webfanyi")
	q.Set("appVersion", "1.0.0")
	q.Set("vendor", "web")
	q.Set("pointParam", "client,mysticTime,product")
	q.Set("mysticTime", ms)
	q.Set("keyfrom", "fanyi.web")
	q.Set("mid", "1")
	q.Set("screen", "1")
	q.Set("model", "1")
	q.Set("network", "wifi")
	q.Set("abtest", "0")
	q.Set("yduuid", "abcdefg")

	req, err := http.NewRequestWithContext(ctx, "GET", youdaoKeyURL+"?"+q.Encode(), nil)
	if err != nil {
		return youdaoKeySet{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", "https://fanyi.youdao.com/")

	resp, err := youdaoClient.Do(req)
	if err != nil {
		return youdaoKeySet{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return youdaoKeySet{}, err
	}
	if resp.StatusCode != 200 {
		return youdaoKeySet{}, fmt.Errorf("youdao key: http %d", resp.StatusCode)
	}

	var parsed struct {
		Code int          `json:"code"`
		Data youdaoKeySet `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return youdaoKeySet{}, fmt.Errorf("youdao key: bad json: %w", err)
	}
	if parsed.Code != 0 || parsed.Data.SecretKey == "" || parsed.Data.AESKey == "" || parsed.Data.AESIV == "" {
		return youdaoKeySet{}, fmt.Errorf("youdao key: invalid response code=%d", parsed.Code)
	}
	return parsed.Data, nil
}

func decryptYoudaoPayload(cipherB64, aesKey, aesIV string) ([]byte, error) {
	cleaned := strings.TrimSpace(cipherB64)
	cleaned = strings.TrimRight(cleaned, "=")
	ciphertext, err := base64.RawURLEncoding.DecodeString(cleaned)
	if err != nil {
		return nil, fmt.Errorf("youdao: base64 decode: %w", err)
	}
	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("youdao: invalid ciphertext length %d", len(ciphertext))
	}

	keySum := md5.Sum([]byte(aesKey))
	ivSum := md5.Sum([]byte(aesIV))
	block, err := aes.NewCipher(keySum[:])
	if err != nil {
		return nil, err
	}
	plain := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, ivSum[:]).CryptBlocks(plain, ciphertext)

	pad := int(plain[len(plain)-1])
	if pad <= 0 || pad > aes.BlockSize || pad > len(plain) {
		return nil, fmt.Errorf("youdao: invalid pkcs7 padding %d", pad)
	}
	for i := len(plain) - pad; i < len(plain); i++ {
		if int(plain[i]) != pad {
			return nil, fmt.Errorf("youdao: corrupt pkcs7 padding")
		}
	}
	return plain[:len(plain)-pad], nil
}

type youdaoWebResponse struct {
	Code            int    `json:"code"`
	Type            string `json:"type"`
	TranslateResult [][]struct {
		Src string `json:"src"`
		Tgt string `json:"tgt"`
	} `json:"translateResult"`
}

func parseYoudaoDetected(typ, fallbackFrom, text string) string {
	if idx := strings.Index(typ, "2"); idx > 0 {
		src := strings.TrimSpace(typ[:idx])
		switch src {
		case "zh-CHS":
			return "zh-Hans"
		case "zh-CHT":
			return "zh-Hant"
		default:
			if src != "" {
				return src
			}
		}
	}
	if fallbackFrom != "" && !strings.EqualFold(fallbackFrom, "auto") {
		return fallbackFrom
	}
	return detectLocal(text)
}

func shouldRefreshYoudaoKey(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "pkcs7") ||
		strings.Contains(msg, "base64") ||
		strings.Contains(msg, "invalid ciphertext") ||
		strings.Contains(msg, "bad json") ||
		strings.Contains(msg, "youdao: code ")
}

func YoudaoTranslate(ctx context.Context, text, from, to string) (msResult, error) {
	if strings.TrimSpace(text) == "" {
		return msResult{}, fmt.Errorf("youdao: empty text")
	}
	toCode := youdaoLangCode(to)
	if toCode == "auto" {
		return msResult{}, fmt.Errorf("youdao: unsupported target %q", to)
	}
	fromCode := youdaoLangCode(from)

	res, usedCachedKey, err := youdaoTranslateOnce(ctx, text, fromCode, toCode, from, false)
	if err == nil {
		return res, nil
	}
	if ctx.Err() != nil || !usedCachedKey || !shouldRefreshYoudaoKey(err) {
		return msResult{}, err
	}
	res, _, err = youdaoTranslateOnce(ctx, text, fromCode, toCode, from, true)
	return res, err
}

func youdaoTranslateOnce(ctx context.Context, text, fromCode, toCode, rawFrom string, forceRefresh bool) (msResult, bool, error) {
	keys, usedCached, err := getYoudaoKeys(ctx, forceRefresh)
	if err != nil {
		return msResult{}, usedCached, err
	}

	ms := strconv.FormatInt(time.Now().UnixMilli(), 10)
	form := url.Values{}
	form.Set("i", text)
	form.Set("from", fromCode)
	form.Set("to", toCode)
	form.Set("useTerm", "false")
	form.Set("domain", "0")
	form.Set("dictResult", "false")
	form.Set("keyid", "webfanyi")
	form.Set("sign", youdaoSign(ms, keys.SecretKey))
	form.Set("client", "fanyideskweb")
	form.Set("product", "webfanyi")
	form.Set("appVersion", "1.0.0")
	form.Set("vendor", "web")
	form.Set("pointParam", "client,mysticTime,product")
	form.Set("mysticTime", ms)
	form.Set("keyfrom", "fanyi.web")
	form.Set("mid", "1")
	form.Set("screen", "1")
	form.Set("model", "1")
	form.Set("network", "wifi")
	form.Set("abtest", "0")
	form.Set("yduuid", "abcdefg")

	req, err := http.NewRequestWithContext(ctx, "POST", youdaoTranslateURL, strings.NewReader(form.Encode()))
	if err != nil {
		return msResult{}, usedCached, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", "https://fanyi.youdao.com/")
	req.Header.Set("Origin", "https://fanyi.youdao.com")
	req.Header.Set("Cookie", youdaoWebCookie)

	resp, err := youdaoClient.Do(req)
	if err != nil {
		return msResult{}, usedCached, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return msResult{}, usedCached, err
	}
	if resp.StatusCode != 200 {
		return msResult{}, usedCached, fmt.Errorf("youdao: http %d", resp.StatusCode)
	}

	plain, err := decryptYoudaoPayload(string(raw), keys.AESKey, keys.AESIV)
	if err != nil {
		return msResult{}, usedCached, err
	}
	var parsed youdaoWebResponse
	if err := json.Unmarshal(plain, &parsed); err != nil {
		return msResult{}, usedCached, fmt.Errorf("youdao: bad json: %w", err)
	}
	if parsed.Code != 0 {
		return msResult{}, usedCached, fmt.Errorf("youdao: code %d", parsed.Code)
	}

	paras := make([]string, 0, len(parsed.TranslateResult))
	for _, group := range parsed.TranslateResult {
		var sb strings.Builder
		for _, seg := range group {
			sb.WriteString(seg.Tgt)
		}
		if s := strings.TrimSpace(sb.String()); s != "" {
			paras = append(paras, s)
		}
	}
	out := strings.TrimSpace(strings.Join(paras, "\n"))
	if out == "" {
		return msResult{}, usedCached, fmt.Errorf("youdao: empty result")
	}
	return msResult{
		Text:     out,
		Detected: parseYoudaoDetected(parsed.Type, rawFrom, text),
	}, usedCached, nil
}
