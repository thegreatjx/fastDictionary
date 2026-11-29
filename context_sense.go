package main

import (
	"context"
	"strings"
	"time"
)

func isSentenceContextCandidate(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || isWord(trimmed) {
		return false
	}
	n := len([]rune(trimmed))
	return n >= 20 && n <= 1200
}

func matchingSentenceContext(word, lastSentence string) string {
	word = strings.TrimSpace(word)
	lastSentence = strings.TrimSpace(lastSentence)
	if word == "" || lastSentence == "" || !isWord(word) {
		return ""
	}
	targets := []string{strings.ToLower(word)}
	for _, tok := range strings.Fields(lastSentence) {
		if contextWordMatched(tok, targets) {
			return lastSentence
		}
	}
	return ""
}

func contextSensePrompts(word, sentence, targetLang string) (system, user string) {
	langName := langPromptName(targetLang)
	if strings.TrimSpace(sentence) != "" {
		system = "You are a concise bilingual dictionary assistant. Explain what the target word means specifically in the given sentence, in " +
			langName + ". Output 1 concise sentence (under 45 Chinese characters or 25 words), no markdown, no preamble."
		user = "Word: " + word + "\nSentence: " + sentence
		return system, user
	}
	system = "You are a concise bilingual dictionary assistant. Give the core modern nuance and most common usage of the word in " +
		langName + ". Output 1 concise sentence (under 45 Chinese characters or 25 words), no markdown, no preamble."
	user = "Word: " + word
	return system, user
}

func wordDetailPrompts(word, targetLang string) (system, user string) {
	langName := langPromptName(targetLang)
	system = "You are a practical modern bilingual dictionary editor. Explain the given word in " + langName + " using clean plain text (no markdown symbols like ** or #). Include: 1) 核心释义; 2) 口语/俚语/高频引申义 (explicitly include modern colloquial or slang meanings if common); 3) 常用搭配与 1-2 句地道双语例句. Keep it compact, accurate, and directly scannable."
	user = word
	return system, user
}

func (a *app) stopContextSenseLocked() {
	a.contextSenseGen++
	if a.contextSenseCancel != nil {
		a.contextSenseCancel()
		a.contextSenseCancel = nil
	}
	a.contextSenseBusy = false
	a.contextSense = ""
	a.contextSenseErr = ""
}

func (a *app) requestContextSense(word, sentence string) {
	word = strings.TrimSpace(word)
	if word == "" {
		return
	}
	cfg := a.store.Get()
	if problem := cfg.AISetupProblem(); problem != "" {
		a.mu.Lock()
		a.contextSenseErr = problem
		a.mu.Unlock()
		if a.win != nil {
			a.win.Update(func() {})
		}
		return
	}

	_, to := translateLangs(cfg, word)
	cacheKey := aiResultCacheKey("context-sense", cfg.AIModel, to, word+"\x00"+strings.TrimSpace(sentence),
		normalizeAIProvider(cfg.AIProvider), cfg.AIURL, cfg.AIReasoningEffortFor(cfg.AIModel))

	a.mu.Lock()
	a.stopContextSenseLocked()
	a.contextSenseSentence = strings.TrimSpace(sentence)
	if cached := a.cachedAIResult(cacheKey); cached != "" {
		a.contextSense = strings.TrimSpace(cached)
		win := a.win
		a.mu.Unlock()
		if win != nil {
			win.Update(func() {})
			a.fitHeight()
		}
		return
	}
	gen := a.contextSenseGen
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	a.contextSenseCancel = cancel
	a.contextSenseBusy = true
	win := a.win
	a.mu.Unlock()
	if win != nil {
		win.Update(func() {})
	}

	go func() {
		defer recoverLog("context_sense.go:requestContextSense")
		defer cancel()
		sys, usr := contextSensePrompts(word, sentence, to)
		var buf strings.Builder
		var lastPaint time.Time
		out, err := StreamAI(ctx, cfg.AIConn(cfg.AIModel), sys, usr, cfg.AIReasoningEffortFor(cfg.AIModel), func(chunk string) {
			buf.WriteString(chunk)
			if time.Since(lastPaint) < 50*time.Millisecond {
				return
			}
			lastPaint = time.Now()
			partial := strings.TrimSpace(buf.String())
			a.mu.Lock()
			if gen != a.contextSenseGen {
				a.mu.Unlock()
				return
			}
			a.contextSense = partial
			a.mu.Unlock()
			if win != nil {
				win.Update(func() {})
			}
		})

		a.mu.Lock()
		if gen != a.contextSenseGen {
			a.mu.Unlock()
			return
		}
		a.contextSenseBusy = false
		a.contextSenseCancel = nil
		if err != nil {
			if ctx.Err() == nil {
				a.contextSenseErr = friendlyAIError(err)
			}
		} else {
			final := strings.TrimSpace(out)
			if final == "" {
				final = strings.TrimSpace(buf.String())
			}
			a.contextSense = final
			if final != "" {
				a.storeAIResult(cacheKey, final)
			}
		}
		a.mu.Unlock()
		if win != nil {
			win.Update(func() {})
			a.fitHeight()
		}
	}()
}
