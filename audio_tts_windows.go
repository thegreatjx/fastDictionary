//go:build windows

package main

import (
	"encoding/base64"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

const sapiPowerShellScript = `$raw = ([Console]::In.ReadToEnd()).Trim()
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

var (
	offlineTTSMu  sync.Mutex
	offlineTTSCmd *exec.Cmd
)

func stopOfflineTTS() {
	offlineTTSMu.Lock()
	cmd := offlineTTSCmd
	offlineTTSCmd = nil
	offlineTTSMu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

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

func speakOfflineTTS(text, lang string, gen int) {
	defer recoverLog("audio_tts_windows.go:speakOfflineTTS")
	volPct := playbackVolume() / 10
	if volPct <= 0 {
		return
	}
	c := buildSAPICommand(text, lang, volPct)
	if err := c.Start(); err != nil {
		return
	}
	speakMu.Lock()
	stale := gen != speakGeneration
	speakMu.Unlock()
	if stale {
		_ = c.Process.Kill()
		go func() {
			defer recoverLog("audio_tts_windows.go:speakOfflineTTS.wait")
			_ = c.Wait()
		}()
		return
	}
	offlineTTSMu.Lock()
	prev := offlineTTSCmd
	offlineTTSCmd = c
	offlineTTSMu.Unlock()
	if prev != nil && prev.Process != nil {
		_ = prev.Process.Kill()
	}
	go func() {
		defer recoverLog("audio_tts_windows.go:speakOfflineTTS.wait")
		if err := c.Wait(); err != nil {
			speakMu.Lock()
			stale := gen != speakGeneration
			speakMu.Unlock()
			if !stale {
				log.Printf("fastDictionary: SAPI playback failed (lang=%q): %v", lang, err)
			}
		}
		offlineTTSMu.Lock()
		if offlineTTSCmd == c {
			offlineTTSCmd = nil
		}
		offlineTTSMu.Unlock()
	}()
}
