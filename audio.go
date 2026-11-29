package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fastDictionary/internal/offline"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type mciTask struct {
	fn   func() error
	done chan error
}

var (
	winmm         = windows.NewLazySystemDLL("winmm.dll")
	procMCISend   = winmm.NewProc("mciSendStringW")
	curAlias      string
	mciPlaying    atomic.Bool
	mciWorkerOnce sync.Once
	mciTasks      = make(chan mciTask, 8)
)

func runOnMCIThread(fn func() error) error {
	mciWorkerOnce.Do(func() {
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			for task := range mciTasks {
				var err error
				func() {
					defer recoverLog("audio.go:mciWorker")
					err = task.fn()
				}()
				task.done <- err
			}
		}()
	})
	done := make(chan error, 1)
	mciTasks <- mciTask{fn: fn, done: done}
	return <-done
}

func mciCall(cmd string) error {
	cmdPtr, err := syscall.UTF16PtrFromString(cmd)
	if err != nil {
		return err
	}
	ret, _, _ := procMCISend.Call(uintptr(unsafe.Pointer(cmdPtr)), 0, 0, 0)
	if ret != 0 {
		return fmt.Errorf("mci %q: code %d", cmd, ret)
	}
	return nil
}

func playbackVolume() int {
	v := GetConfigVolume()
	if v < 0 {
		v = 80
	}
	if v > 100 {
		v = 100
	}
	return v * 10
}

func playMP3(path string) error {
	return runOnMCIThread(func() error {
		if curAlias != "" {
			mciCall("stop " + curAlias)
			mciCall("close " + curAlias)
			curAlias = ""
			mciPlaying.Store(false)
		}
		const alias = "fastDictionary_snd"
		if err := mciCall(fmt.Sprintf("open \"%s\" alias %s type mpegvideo", path, alias)); err != nil {
			return err
		}
		curAlias = alias
		mciPlaying.Store(true)
		mciCall(fmt.Sprintf("setaudio %s volume to %d", alias, playbackVolume()))
		if err := mciCall("play " + alias); err != nil {
			mciCall("close " + alias)
			curAlias = ""
			mciPlaying.Store(false)
			return err
		}
		return nil
	})
}

func stopMP3Playback() {
	if !mciPlaying.Load() {
		return
	}
	_ = runOnMCIThread(func() error {
		if curAlias != "" {
			mciCall("stop " + curAlias)
			mciCall("close " + curAlias)
			curAlias = ""
		}
		mciPlaying.Store(false)
		return nil
	})
}

func stopAudio() {
	speakMu.Lock()
	speakGeneration++
	cmd := speakCmd
	speakCmd = nil
	prevCancel := speakCancel
	speakCancel = nil
	speakMu.Unlock()
	if prevCancel != nil {
		prevCancel()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	stopMP3Playback()
}

var errSpeechSuperseded = errors.New("speech request superseded")

var playMP3Func = playMP3

func playSpeechMP3(gen int, path string) error {
	speakMu.Lock()
	defer speakMu.Unlock()
	if gen != speakGeneration {
		return errSpeechSuperseded
	}
	return playMP3Func(path)
}

var (
	speakMu         sync.Mutex
	speakGeneration int
	speakCmd        *exec.Cmd
	speakCancel     context.CancelFunc
)

func PlaySpeech(text string, us bool) {
	PlaySpeechLang(text, "", us)
}

func PlaySpeechLang(text, lang string, us bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)

	speakMu.Lock()
	speakGeneration++
	gen := speakGeneration
	prev := speakCmd
	speakCmd = nil
	prevCancel := speakCancel
	speakCancel = cancel
	speakMu.Unlock()

	if prevCancel != nil {
		prevCancel()
	}
	if prev != nil && prev.Process != nil {
		_ = prev.Process.Kill()
	}
	stopMP3Playback()
	if playbackVolume() <= 0 {
		cancel()
		speakMu.Lock()
		if gen == speakGeneration {
			speakCancel = nil
		}
		speakMu.Unlock()
		return
	}

	go func() {
		defer recoverLog("audio.go:PlaySpeechLang")
		defer func() {
			cancel()
			speakMu.Lock()
			if gen == speakGeneration {
				speakCancel = nil
			}
			speakMu.Unlock()
		}()

		if activeStore != nil {
			cfg := activeStore.Get()
			if normalizeTTSMode(cfg.TTSMode) == ttsModeCustom && strings.TrimSpace(cfg.TTSURL) != "" {
				customPath, err := FetchCustomTTS(ctx, cfg, text)
				if err == nil && customPath != "" {
					playErr := playSpeechMP3(gen, customPath)
					if playErr == nil || errors.Is(playErr, errSpeechSuperseded) {
						return
					}
				} else if err != nil && ctx.Err() == nil {
					log.Printf("fastDictionary: custom TTS failed, falling back: %v", err)
				}
			}
		}

		if shouldUseYoudaoAudio(text, lang) {
			shortCtx, shortCancel := context.WithTimeout(ctx, 5*time.Second)
			path, err := FetchYoudaoAudio(shortCtx, text, us)
			shortCancel()
			if err == nil && path != "" {
				playErr := playSpeechMP3(gen, path)
				if playErr == nil || errors.Is(playErr, errSpeechSuperseded) {
					return
				}
			}
		}

		if ctx.Err() != nil {
			return
		}
		speechLang := resolveSpeechLang(ctx, text, lang)
		if ctx.Err() != nil {
			return
		}
		voice := edgeTTSVoice(speechLang, us, "")
		path, err := FetchEdgeTTS(ctx, text, voice)
		if err == nil && path != "" {
			playErr := playSpeechMP3(gen, path)
			if playErr == nil || errors.Is(playErr, errSpeechSuperseded) {
				return
			}
		}

		if ctx.Err() != nil {
			return
		}
		speakMu.Lock()
		current := gen == speakGeneration
		speakMu.Unlock()
		if current {
			speakWithSAPI(text, speechLang, gen)
		}
	}()
}

func resolveSpeechLang(ctx context.Context, text, lang string) string {
	if tag := strings.TrimSpace(lang); tag != "" {
		return tag
	}
	if tag := sourceLangFor(text); tag != "" {
		return tag
	}
	if looksEnglish(text) {
		return "en"
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if r, err := MicrosoftTranslate(probeCtx, text, "auto", "zh-Hans"); err == nil && r.Detected != "" {
		return r.Detected
	}
	return "en"
}

const (
	maxAudioDownloadBytes = 8 << 20
	sapiPowerShellScript  = `$raw = ([Console]::In.ReadToEnd()).Trim()
if (-not $raw) { exit 0 }
$text = [System.Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($raw))
$s = New-Object -ComObject SAPI.SpVoice
$vol = 80
if ([int]::TryParse($env:FD_SAPI_VOLUME, [ref]$vol)) {
  if ($vol -lt 0) { $vol = 0 }
  if ($vol -gt 100) { $vol = 100 }
  $s.Volume = $vol
}
$want = $env:FD_SAPI_LANG
$hit = $null
if ($want) {
  $pat = '(?i)(^|[_\-])' + [regex]::Escape($want) + '([_\-]|$)'
  $hit = $s.GetVoices() | Where-Object { $_.Id -match $pat } | Select-Object -First 1
} else {
  $hit = $s.GetVoices() | Select-Object -First 1
}
if (-not $hit) { exit 3 }
$s.Voice = $hit
$s.Speak($text)`
)

func buildSAPICommand(text, lang string, volumePct int) *exec.Cmd {
	clean := strings.ReplaceAll(strings.ReplaceAll(text, "\r", " "), "\n", " ")
	if volumePct < 0 {
		volumePct = 0
	}
	if volumePct > 100 {
		volumePct = 100
	}
	c := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", sapiPowerShellScript)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	c.Stdin = strings.NewReader(base64.StdEncoding.EncodeToString([]byte(clean)))
	c.Env = append(os.Environ(),
		"FD_SAPI_LANG="+langPrefix(lang),
		"FD_SAPI_VOLUME="+strconv.Itoa(volumePct),
	)
	return c
}

func speakWithSAPI(text, lang string, gen int) {
	defer recoverLog("audio.go:speakWithSAPI")
	volPct := playbackVolume() / 10
	if volPct <= 0 {
		return
	}
	c := buildSAPICommand(text, lang, volPct)
	if err := c.Start(); err != nil {
		return
	}
	speakMu.Lock()
	if gen != speakGeneration {
		speakMu.Unlock()
		_ = c.Process.Kill()
		go func() {
			defer recoverLog("audio.go:speakWithSAPI.wait")
			_ = c.Wait()
		}()
		return
	}
	speakCmd = c
	speakMu.Unlock()
	go func() {
		defer recoverLog("audio.go:speakWithSAPI.wait")
		if err := c.Wait(); err != nil {
			speakMu.Lock()
			stale := gen != speakGeneration
			speakMu.Unlock()
			if !stale {
				log.Printf("fastDictionary: SAPI playback failed (lang=%q): %v", lang, err)
			}
		}
	}()
}

func shouldUseYoudaoAudio(text, lang string) bool {
	if !isWord(text) {
		return false
	}
	tag := strings.TrimSpace(lang)
	return tag == "" || langPrefix(tag) == "en"
}

type YoudaoExample struct {
	En string `json:"en"`
	Zh string `json:"zh"`
}

type YoudaoCollins struct {
	POS     string `json:"pos,omitempty"`
	Meaning string `json:"meaning"`
	Example string `json:"example,omitempty"`
}

type YoudaoPhrase struct {
	Phrase  string `json:"phrase"`
	Meaning string `json:"meaning"`
}

type YoudaoDict struct {
	UKPhone  string          `json:"UKPhone,omitempty"`
	USPhone  string          `json:"USPhone,omitempty"`
	Explains []string        `json:"Explains,omitempty"`
	WebTrans []string        `json:"WebTrans,omitempty"`
	Collins  []YoudaoCollins `json:"Collins,omitempty"`
	Phrases  []YoudaoPhrase  `json:"Phrases,omitempty"`
	Examples []YoudaoExample `json:"Examples,omitempty"`
	Offline  bool            `json:"Offline,omitempty"`
	Tag      string          `json:"Tag,omitempty"`
	Exchange string          `json:"Exchange,omitempty"`
}

func stripSimpleHTML(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inTag := false
	for _, r := range s {
		switch r {
		case '<':
			inTag = true
		case '>':
			inTag = false
		default:
			if !inTag {
				b.WriteRune(r)
			}
		}
	}
	return strings.TrimSpace(strings.Join(strings.Fields(b.String()), " "))
}

func lookupOfflineDict(word string) *YoudaoDict {
	e, ok := offline.Lookup(word)
	if !ok {
		return nil
	}
	explains := e.Explains()
	if len(explains) == 0 {
		return nil
	}
	return &YoudaoDict{
		UKPhone:  e.Phonetic,
		Explains: explains,
		Offline:  true,
		Tag:      e.TagLabel(),
		Exchange: e.ExchangeLabel(),
	}
}

var youdaoDictsParam = url.QueryEscape(`{"count":99,"dicts":[["ec","simple","web_trans","collins","phrs","blng_sents_part"]]}`)

func LookupYoudao(ctx context.Context, word string) (*YoudaoDict, error) {
	endpoint := "https://dict.youdao.com/jsonapi?q=" + url.QueryEscape(word) + "&dicts=" + youdaoDictsParam
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("youdao dict: http %d", resp.StatusCode)
	}
	var raw struct {
		Ec struct {
			Word []struct {
				UKPhone string `json:"ukphone"`
				USPhone string `json:"usphone"`
				Trs     []struct {
					Tr []struct {
						L struct {
							I any `json:"i"`
						} `json:"l"`
					} `json:"tr"`
				} `json:"trs"`
			} `json:"word"`
		} `json:"ec"`
		WebTrans struct {
			List []struct {
				Trans []struct {
					Value string `json:"value"`
				} `json:"trans"`
			} `json:"web-translation"`
		} `json:"web_trans"`
		Collins struct {
			Entries []struct {
				Entries struct {
					Entry []struct {
						TranEntry []struct {
							PosEntry struct {
								Pos string `json:"pos"`
							} `json:"pos_entry"`
							Tran  string `json:"tran"`
							ExamS struct {
								Sent []struct {
									Eng string `json:"eng_sent"`
									Chn string `json:"chn_sent"`
								} `json:"sent"`
							} `json:"exam_sents"`
						} `json:"tran_entry"`
					} `json:"entry"`
				} `json:"entries"`
			} `json:"collins_entries"`
		} `json:"collins"`
		Phrs struct {
			List []struct {
				Phr struct {
					Headword struct {
						L struct {
							I string `json:"i"`
						} `json:"l"`
					} `json:"headword"`
					Trs []struct {
						Tr struct {
							L struct {
								I string `json:"i"`
							} `json:"l"`
						} `json:"tr"`
					} `json:"trs"`
				} `json:"phr"`
			} `json:"phrs"`
		} `json:"phrs"`
		BlngSents struct {
			Pairs []struct {
				Sentence            string `json:"sentence"`
				SentenceTranslation string `json:"sentence-translation"`
			} `json:"sentence-pair"`
		} `json:"blng_sents_part"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	if len(raw.Ec.Word) == 0 {
		return nil, fmt.Errorf("youdao dict: no entry")
	}
	w := raw.Ec.Word[0]
	d := &YoudaoDict{UKPhone: w.UKPhone, USPhone: w.USPhone}
	for _, tr := range w.Trs {
		for _, t := range tr.Tr {
			switch v := t.L.I.(type) {
			case string:
				d.Explains = append(d.Explains, v)
			case []any:
				var sb []string
				for _, item := range v {
					if s, ok := item.(string); ok {
						sb = append(sb, s)
					}
				}
				d.Explains = append(d.Explains, strings.Join(sb, ""))
			}
		}
	}
	if len(raw.WebTrans.List) > 0 {
		for _, t := range raw.WebTrans.List[0].Trans {
			if val := strings.TrimSpace(t.Value); val != "" && len(d.WebTrans) < 4 {
				d.WebTrans = append(d.WebTrans, val)
			}
		}
	}
	for _, ce := range raw.Collins.Entries {
		for _, ent := range ce.Entries.Entry {
			for _, te := range ent.TranEntry {
				if len(d.Collins) >= 3 {
					break
				}
				meaning := stripSimpleHTML(te.Tran)
				if meaning == "" {
					continue
				}
				item := YoudaoCollins{
					POS:     strings.TrimSpace(te.PosEntry.Pos),
					Meaning: meaning,
				}
				if len(te.ExamS.Sent) > 0 {
					eng := stripSimpleHTML(te.ExamS.Sent[0].Eng)
					chn := stripSimpleHTML(te.ExamS.Sent[0].Chn)
					if eng != "" && chn != "" {
						item.Example = eng + " — " + chn
					} else if eng != "" {
						item.Example = eng
					}
				}
				d.Collins = append(d.Collins, item)
			}
		}
	}
	for _, p := range raw.Phrs.List {
		if len(d.Phrases) >= 4 {
			break
		}
		hw := strings.TrimSpace(p.Phr.Headword.L.I)
		if hw == "" || len(p.Phr.Trs) == 0 {
			continue
		}
		tr := strings.TrimSpace(p.Phr.Trs[0].Tr.L.I)
		if tr == "" {
			continue
		}
		d.Phrases = append(d.Phrases, YoudaoPhrase{Phrase: hw, Meaning: tr})
	}
	for _, sp := range raw.BlngSents.Pairs {
		if len(d.Examples) >= 2 {
			break
		}
		en := stripSimpleHTML(sp.Sentence)
		zh := stripSimpleHTML(sp.SentenceTranslation)
		if en != "" && zh != "" {
			d.Examples = append(d.Examples, YoudaoExample{En: en, Zh: zh})
		}
	}
	return d, nil
}

func sanitizeFileName(s string) string {
	s = strings.TrimSpace(s)
	var sb strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			sb.WriteRune(r)
		} else {
			sb.WriteRune('_')
		}
	}
	return sb.String()
}

func youdaoAudioCacheName(word string, us bool) string {
	suffix := "uk"
	if us {
		suffix = "us"
	}
	base := sanitizeFileName(word)
	if len(base) > 40 {
		base = base[:40]
	}
	if base == "" {
		base = "word"
	}
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(word))))
	return base + "_" + hex.EncodeToString(sum[:4]) + "_" + suffix + ".mp3"
}

func FetchYoudaoAudio(ctx context.Context, word string, us bool) (string, error) {
	dir := filepath.Join(os.TempDir(), "fastDictionary_audio")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	t := "1"
	if us {
		t = "2"
	}
	path := filepath.Join(dir, youdaoAudioCacheName(word, us))
	if fi, err := os.Stat(path); err == nil && fi.Size() >= 1024 {
		return path, nil
	}
	endpoint := "https://dict.youdao.com/dictvoice?audio=" + url.QueryEscape(word) + "&type=" + t
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("youdao audio: http %d", resp.StatusCode)
	}
	f, err := os.CreateTemp(dir, filepath.Base(path)+".*.part")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	n, copyErr := io.Copy(f, io.LimitReader(resp.Body, maxAudioDownloadBytes+1))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil || n < 1024 || n > maxAudioDownloadBytes {
		os.Remove(tmp)
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if n > maxAudioDownloadBytes {
			return "", fmt.Errorf("youdao audio: too large (%d bytes)", n)
		}
		return "", fmt.Errorf("youdao audio: short audio (%d bytes)", n)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		if fi, statErr := os.Stat(path); statErr == nil && fi.Size() >= 1024 {
			return path, nil
		}
		return "", err
	}
	return path, nil
}
