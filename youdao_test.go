package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func encryptYoudaoForTest(t *testing.T, plain, aesKey, aesIV string) string {
	t.Helper()
	keySum := md5.Sum([]byte(aesKey))
	ivSum := md5.Sum([]byte(aesIV))
	block, err := aes.NewCipher(keySum[:])
	if err != nil {
		t.Fatal(err)
	}
	pad := aes.BlockSize - (len(plain) % aes.BlockSize)
	padded := append([]byte(plain), bytes.Repeat([]byte{byte(pad)}, pad)...)
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, ivSum[:]).CryptBlocks(out, padded)
	return base64.RawURLEncoding.EncodeToString(out)
}

func TestYoudaoDecryptAndTranslate(t *testing.T) {
	resetYoudaoKeyCache()
	t.Cleanup(resetYoudaoKeyCache)

	const (
		testSecret = "test-secret-key"
		testAESKey = "ydsecret://query/key/test"
		testAESIV  = "ydsecret://query/iv/test"
	)

	payload := `{"code":0,"type":"en2zh-CHS","translateResult":[[{"src":"Not giving is not killing.","tgt":"不给予并不是杀戮。"}],[{"src":"Second paragraph.","tgt":"第二段。"}]]}`
	cipherText := encryptYoudaoForTest(t, payload, testAESKey, testAESIV)

	var keyHits, transHits int
	stubRaceHTTP(t, func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "/webtranslate/key") {
			keyHits++
			body, _ := json.Marshal(map[string]any{
				"code": 0,
				"data": map[string]string{
					"secretKey": testSecret,
					"aesKey":    testAESKey,
					"aesIv":     testAESIV,
				},
			})
			return cannedHTTP(200, string(body)), nil
		}
		if strings.Contains(req.URL.Path, "/webtranslate") {
			transHits++
			return cannedHTTP(200, cipherText), nil
		}
		return cannedHTTP(404, "not found"), nil
	})

	res, err := YoudaoTranslate(context.Background(), "Not giving is not killing.\nSecond paragraph.", "auto", "zh-Hans")
	if err != nil {
		t.Fatalf("YoudaoTranslate error = %v", err)
	}
	want := "不给予并不是杀戮。\n第二段。"
	if res.Text != want {
		t.Fatalf("Text = %q, want %q", res.Text, want)
	}
	if res.Detected != "en" {
		t.Fatalf("Detected = %q, want en", res.Detected)
	}

	_, err = YoudaoTranslate(context.Background(), "hello", "en", "zh-Hans")
	if err != nil {
		t.Fatalf("second YoudaoTranslate error = %v", err)
	}
	if keyHits != 1 {
		t.Fatalf("keyHits = %d, want 1 (cached)", keyHits)
	}
	if transHits != 2 {
		t.Fatalf("transHits = %d, want 2", transHits)
	}
}

func TestYoudaoRefreshesKeyOnDecryptFailure(t *testing.T) {
	resetYoudaoKeyCache()
	t.Cleanup(resetYoudaoKeyCache)

	const (
		goodSecret = "fresh-secret"
		goodAESKey = "ydsecret://query/key/fresh"
		goodAESIV  = "ydsecret://query/iv/fresh"
	)

	youdaoKeyCache.mu.Lock()
	youdaoKeyCache.keys = youdaoKeySet{SecretKey: "stale", AESKey: "stale-key", AESIV: "stale-iv"}
	youdaoKeyCache.fetched = time.Now()
	youdaoKeyCache.mu.Unlock()

	payload := `{"code":0,"type":"en2zh-CHS","translateResult":[[{"src":"hello","tgt":"你好"}]]}`
	cipherText := encryptYoudaoForTest(t, payload, goodAESKey, goodAESIV)

	var keyHits int
	stubRaceHTTP(t, func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "/webtranslate/key") {
			keyHits++
			body, _ := json.Marshal(map[string]any{
				"code": 0,
				"data": map[string]string{
					"secretKey": goodSecret,
					"aesKey":    goodAESKey,
					"aesIv":     goodAESIV,
				},
			})
			return cannedHTTP(200, string(body)), nil
		}
		if keyHits == 0 {
			return cannedHTTP(200, "not-valid-base64!!!"), nil
		}
		return cannedHTTP(200, cipherText), nil
	})

	res, err := YoudaoTranslate(context.Background(), "hello", "en", "zh-Hans")
	if err != nil {
		t.Fatalf("YoudaoTranslate after key refresh failed: %v", err)
	}
	if res.Text != "你好" {
		t.Fatalf("Text = %q, want 你好", res.Text)
	}
	if keyHits != 1 {
		t.Fatalf("keyHits = %d, want 1", keyHits)
	}
}

func TestEngineKeyNamesYoudao(t *testing.T) {
	if got := engineKey("有道"); got != "youdao" {
		t.Fatalf("engineKey(有道) = %q, want youdao", got)
	}
}

func TestYoudaoLive(t *testing.T) {
	if os.Getenv("FASTDICT_LIVE_YOUDAO") != "1" {
		t.Skip("set FASTDICT_LIVE_YOUDAO=1 to run live youdao probe")
	}
	res, err := YoudaoTranslate(context.Background(), "Not giving is not killing. But single-handedly stopping a recurring gift established long ago through a collective decision process is definitely killing.", "auto", "zh-Hans")
	if err != nil {
		t.Fatalf("live YoudaoTranslate failed: %v", err)
	}
	t.Logf("detected=%q text=%q", res.Detected, res.Text)
}
