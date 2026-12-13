package offline

import (
	_ "embed"
	"strings"
	"sync"
)

// Word frequency list derived from first20hours/google-10000-english (MIT License),
// intersected with local ECDICT entries.
//
//go:embed freq_words.txt
var rawFreqWords string

var (
	freqOnce  sync.Once
	freqWords []string
)

func loadFreqWords() []string {
	freqOnce.Do(func() {
		lines := strings.Split(rawFreqWords, "\n")
		out := make([]string, 0, len(lines))
		for _, line := range lines {
			w := strings.TrimSpace(line)
			if w != "" {
				out = append(out, w)
			}
		}
		freqWords = out
	})
	return freqWords
}

type FreqBand struct {
	ID    string
	Title string
	Desc  string
	Start int
	End   int
}

var DefaultFreqBands = []FreqBand{
	{ID: "freq-b", Title: "B 档 · 2001–3500", Desc: "唤醒四级核心高频词", Start: 2000, End: 3500},
	{ID: "freq-c", Title: "C 档 · 3501–5500", Desc: "突破阅读与技术文档瓶颈", Start: 3500, End: 5500},
	{ID: "freq-d", Title: "D 档 · 5501–8000", Desc: "外刊与原版内容流利", Start: 5500, End: 8000},
}

func FreqBandWords(start, end int) []string {
	all := loadFreqWords()
	if start < 0 {
		start = 0
	}
	if start >= len(all) {
		return nil
	}
	if end > len(all) || end <= 0 {
		end = len(all)
	}
	if start >= end {
		return nil
	}
	return all[start:end:end]
}
