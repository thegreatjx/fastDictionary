package main

import (
	"math"
	"sort"
	"strconv"
	"time"
)

type reviewGrade uint8

const (
	reviewAgain reviewGrade = iota
	reviewHard
	reviewGood
)

func (g reviewGrade) String() string {
	switch g {
	case reviewAgain:
		return "again"
	case reviewHard:
		return "hard"
	case reviewGood:
		return "good"
	}
	return "unknown"
}

const (
	reviewAgainDelay      = 10 * time.Minute
	reviewMaxIntervalDays = 180
	reviewHardFactor      = 1.3
	reviewGoodFactor      = 2.3
)

type reviewSchedule struct {
	Due          time.Time
	IntervalDays int
	Count        int
}

func nextReview(intervalDays, count int, grade reviewGrade, now time.Time) reviewSchedule {
	if intervalDays < 0 {
		intervalDays = 0
	}
	if count < 0 {
		count = 0
	}
	count++
	switch grade {
	case reviewAgain:
		return reviewSchedule{Due: now.Add(reviewAgainDelay), IntervalDays: 0, Count: count}
	case reviewHard:
		next := int(math.Round(float64(intervalDays) * reviewHardFactor))
		if next < 1 {
			next = 1
		}
		if next > reviewMaxIntervalDays {
			next = reviewMaxIntervalDays
		}
		return reviewSchedule{Due: now.AddDate(0, 0, next), IntervalDays: next, Count: count}
	default:
		var next int
		switch {
		case intervalDays < 1:
			next = 1
		case intervalDays < 3:
			next = 3
		default:
			next = int(math.Round(float64(intervalDays) * reviewGoodFactor))
		}
		if next > reviewMaxIntervalDays {
			next = reviewMaxIntervalDays
		}
		return reviewSchedule{Due: now.AddDate(0, 0, next), IntervalDays: next, Count: count}
	}
}

func (e VocabularyEntry) reviewDue(now time.Time) bool {
	return e.ReviewDueAt.IsZero() || !e.ReviewDueAt.After(now)
}

func reviewable(e VocabularyEntry) bool {
	return classifyVocabEntry(e) == vocabCategoryWords
}

func (s *VocabularyStore) DueEntries(now time.Time) []VocabularyEntry {
	s.mu.RLock()
	out := make([]VocabularyEntry, 0, len(s.entries))
	for _, e := range s.entries {
		if reviewable(e) && e.reviewDue(now) {
			out = append(out, e)
		}
	}
	s.mu.RUnlock()

	sort.SliceStable(out, func(i, j int) bool {
		zi, zj := out[i].ReviewDueAt.IsZero(), out[j].ReviewDueAt.IsZero()
		if zi != zj {
			return zi
		}
		if !out[i].ReviewDueAt.Equal(out[j].ReviewDueAt) {
			return out[i].ReviewDueAt.Before(out[j].ReviewDueAt)
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out
}

func (s *VocabularyStore) DueCount(now time.Time) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := 0
	for _, e := range s.entries {
		if reviewable(e) && e.reviewDue(now) {
			n++
		}
	}
	return n
}

func (s *VocabularyStore) Get(id string) (VocabularyEntry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.entries {
		if e.ID == id {
			return e, true
		}
	}
	return VocabularyEntry{}, false
}

type reviewSnapshot struct {
	ID           string
	Idx          int
	DueAt        time.Time
	IntervalDays int
	Count        int
	Stability    float64
	Difficulty   float64
	Lapses       int
}

type fsrsSchedule struct {
	Due          time.Time
	IntervalDays int
	Count        int
	Stability    float64
	Difficulty   float64
	Lapses       int
}

func nextReviewFSRS(e VocabularyEntry, grade reviewGrade, now time.Time) fsrsSchedule {
	count := e.ReviewCount
	if count < 0 {
		count = 0
	}
	count++
	lapses := e.ReviewLapses
	s := e.ReviewStability
	d := e.ReviewDifficulty

	if s <= 0 {
		if e.ReviewIntervalDays > 0 {
			s = float64(e.ReviewIntervalDays)
		}
	}
	if d <= 0 {
		d = 5.0
	}

	switch grade {
	case reviewAgain:
		lapses++
		d = clampFSRS(d+1.2, 1.0, 10.0)
		if s > 0 {
			s = clampFSRS(s*0.35, 0.4, 3.0)
		} else {
			s = 0.4
		}
		return fsrsSchedule{
			Due:          now.Add(reviewAgainDelay),
			IntervalDays: 0,
			Count:        count,
			Stability:    s,
			Difficulty:   d,
			Lapses:       lapses,
		}
	case reviewHard:
		if s <= 0 {
			s = 1.0
			d = 6.0
		} else {
			d = clampFSRS(d+0.35, 1.0, 10.0)
			s = clampFSRS(s*1.25, 1.0, float64(reviewMaxIntervalDays))
		}
		days := clampIntervalDays(int(math.Round(s)))
		return fsrsSchedule{
			Due:          now.AddDate(0, 0, days),
			IntervalDays: days,
			Count:        count,
			Stability:    s,
			Difficulty:   d,
			Lapses:       lapses,
		}
	default:
		if s <= 0 {
			s = 1.0
			d = 5.0
		} else {
			elapsed := float64(e.ReviewIntervalDays)
			if elapsed < 1 {
				elapsed = 1
			}
			r := math.Pow(1.0+elapsed/(9.0*s), -1.0)
			gain := 1.0 + math.Exp(0.5)*(11.0-d)*math.Pow(s, -0.15)*(math.Exp(0.9*(1.0-r))-1.0)
			if gain < 1.8 {
				gain = 1.8
			}
			if gain > 3.2 {
				gain = 3.2
			}
			s = clampFSRS(s*gain, 1.0, float64(reviewMaxIntervalDays))
			d = clampFSRS(d-0.15, 1.0, 10.0)
		}
		days := clampIntervalDays(int(math.Round(s)))
		return fsrsSchedule{
			Due:          now.AddDate(0, 0, days),
			IntervalDays: days,
			Count:        count,
			Stability:    s,
			Difficulty:   d,
			Lapses:       lapses,
		}
	}
}

func clampFSRS(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampIntervalDays(days int) int {
	if days < 1 {
		return 1
	}
	if days > reviewMaxIntervalDays {
		return reviewMaxIntervalDays
	}
	return days
}

func formatIntervalLabel(days int) string {
	if days <= 0 {
		return "10分钟"
	}
	if days >= 30 {
		months := days / 30
		if days%30 == 0 {
			return fmtInterval("%d个月", months)
		}
	}
	return fmtInterval("%d天", days)
}

func fmtInterval(format string, n int) string {
	if format == "%d个月" {
		return strconv.Itoa(n) + "个月"
	}
	return strconv.Itoa(n) + "天"
}

func previewReviewIntervals(e VocabularyEntry, now time.Time) (again, hard, good string) {
	a := nextReviewFSRS(e, reviewAgain, now)
	h := nextReviewFSRS(e, reviewHard, now)
	g := nextReviewFSRS(e, reviewGood, now)
	return formatIntervalLabel(a.IntervalDays), formatIntervalLabel(h.IntervalDays), formatIntervalLabel(g.IntervalDays)
}

func (s *VocabularyStore) RestoreReview(snap reviewSnapshot) bool {
	s.mu.Lock()
	idx := -1
	for i := range s.entries {
		if s.entries[i].ID == snap.ID {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.mu.Unlock()
		return false
	}
	e := &s.entries[idx]
	e.ReviewDueAt = snap.DueAt
	e.ReviewIntervalDays = snap.IntervalDays
	e.ReviewCount = snap.Count
	e.ReviewStability = snap.Stability
	e.ReviewDifficulty = snap.Difficulty
	e.ReviewLapses = snap.Lapses
	s.version.Add(1)
	s.mu.Unlock()

	s.saveOrLog()
	return true
}

func (s *VocabularyStore) ApplyReview(id string, grade reviewGrade, now time.Time) (VocabularyEntry, bool) {
	s.mu.Lock()
	idx := -1
	for i := range s.entries {
		if s.entries[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.mu.Unlock()
		return VocabularyEntry{}, false
	}
	e := &s.entries[idx]
	sched := nextReviewFSRS(*e, grade, now)
	e.ReviewDueAt = sched.Due
	e.ReviewIntervalDays = sched.IntervalDays
	e.ReviewCount = sched.Count
	e.ReviewStability = sched.Stability
	e.ReviewDifficulty = sched.Difficulty
	e.ReviewLapses = sched.Lapses
	s.version.Add(1)
	out := *e
	s.mu.Unlock()

	s.saveOrLog()
	return out, true
}
