//go:build !windows

package main

import (
	"log"
	"os/exec"
	"runtime"
	"strings"
	"sync"
)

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

func buildOfflineTTSCommand(text, lang string) *exec.Cmd {
	clean := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(text, "\r", " "), "\n", " "))
	if clean == "" {
		return nil
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("say", "--", clean)
	case "linux":
		if _, err := exec.LookPath("spd-say"); err == nil {
			args := []string{}
			if lp := langPrefix(lang); lp != "" {
				args = append(args, "-l", lp)
			}
			args = append(args, "--", clean)
			return exec.Command("spd-say", args...)
		}
		if _, err := exec.LookPath("espeak-ng"); err == nil {
			return exec.Command("espeak-ng", "--", clean)
		}
	}
	return nil
}

func speakOfflineTTS(text, lang string, gen int) {
	defer recoverLog("audio_tts_other.go:speakOfflineTTS")
	if playbackVolume() <= 0 {
		return
	}
	c := buildOfflineTTSCommand(text, lang)
	if c == nil {
		return
	}
	if err := c.Start(); err != nil {
		return
	}
	speakMu.Lock()
	stale := gen != speakGeneration
	speakMu.Unlock()
	if stale {
		_ = c.Process.Kill()
		go func() {
			defer recoverLog("audio_tts_other.go:speakOfflineTTS.wait")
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
		defer recoverLog("audio_tts_other.go:speakOfflineTTS.wait")
		if err := c.Wait(); err != nil {
			speakMu.Lock()
			stale := gen != speakGeneration
			speakMu.Unlock()
			if !stale {
				log.Printf("fastDictionary: offline TTS playback failed (lang=%q): %v", lang, err)
			}
		}
		offlineTTSMu.Lock()
		if offlineTTSCmd == c {
			offlineTTSCmd = nil
		}
		offlineTTSMu.Unlock()
	}()
}
