package main

import (
	"strings"
	"time"
)

type sessionCard struct {
	PlannedCard
	Requeued   bool
	WrongCount int
}

type sessionUndoRecord struct {
	PrevCards      []sessionCard
	PrevDoneNew    int
	PrevDoneReview int
	PrevRevealed   bool
	WasMastered    bool
	MasteredWord   string
	CreatedEntryID string
	PrevReviewSnap *reviewSnapshot
	CountedDone    bool
	CountedIsNew   bool
	PrevCheckIn    *checkInSnapshot
}

type StudySession struct {
	Active        bool
	Cards         []sessionCard
	TotalNew      int
	TotalReview   int
	DoneNew       int
	DoneReview    int
	Revealed      bool
	LastSpokenKey string
	UndoStack     []sessionUndoRecord
}

func StartStudySession(planStore *StudyPlanStore, vocabStore *VocabularyStore, now time.Time) *StudySession {
	planned := planStore.BuildTodayQueue(vocabStore, now)
	cards := make([]sessionCard, 0, len(planned))
	totalNew := 0
	totalReview := 0
	for _, p := range planned {
		cards = append(cards, sessionCard{PlannedCard: p})
		if p.IsNew {
			totalNew++
		} else {
			totalReview++
		}
	}
	return &StudySession{
		Active:      true,
		Cards:       cards,
		TotalNew:    totalNew,
		TotalReview: totalReview,
	}
}

func (s *StudySession) Current() (sessionCard, bool) {
	if s == nil || len(s.Cards) == 0 {
		return sessionCard{}, false
	}
	return s.Cards[0], true
}

func (s *StudySession) Finished() bool {
	return s == nil || len(s.Cards) == 0
}

func (s *StudySession) CanUndo() bool {
	return s != nil && len(s.UndoStack) > 0
}

func cloneSessionCards(in []sessionCard) []sessionCard {
	out := make([]sessionCard, len(in))
	copy(out, in)
	return out
}

func (s *StudySession) ensureEntryInStore(card *sessionCard, vocabStore *VocabularyStore) (createdID string, prevSnap *reviewSnapshot) {
	if card.EntryID != "" {
		return "", nil
	}
	entry := card.Entry
	if entry.Term == "" {
		entry.Term = card.Word
	}
	if entry.Phonetic == "" {
		entry.Phonetic = card.Phonetic
	}
	if entry.Definition == "" {
		entry.Definition = card.Definition
	}
	id, created, prev := vocabStore.AddLocal(entry)
	card.EntryID = id
	if cur, ok := vocabStore.Get(id); ok {
		card.Entry = cur
	}
	if created {
		return id, nil
	}
	return "", &reviewSnapshot{
		ID:           prev.ID,
		DueAt:        prev.ReviewDueAt,
		IntervalDays: prev.ReviewIntervalDays,
		Count:        prev.ReviewCount,
		Stability:    prev.ReviewStability,
		Difficulty:   prev.ReviewDifficulty,
		Lapses:       prev.ReviewLapses,
	}
}

func (s *StudySession) Grade(grade reviewGrade, planStore *StudyPlanStore, vocabStore *VocabularyStore, now time.Time) {
	if s == nil || len(s.Cards) == 0 {
		return
	}
	undo := sessionUndoRecord{
		PrevCards:      cloneSessionCards(s.Cards),
		PrevDoneNew:    s.DoneNew,
		PrevDoneReview: s.DoneReview,
		PrevRevealed:   s.Revealed,
	}

	cur := s.Cards[0]
	rest := s.Cards[1:]

	if cur.EntryID != "" {
		if prev, ok := vocabStore.Get(cur.EntryID); ok {
			undo.PrevReviewSnap = &reviewSnapshot{
				ID:           prev.ID,
				DueAt:        prev.ReviewDueAt,
				IntervalDays: prev.ReviewIntervalDays,
				Count:        prev.ReviewCount,
				Stability:    prev.ReviewStability,
				Difficulty:   prev.ReviewDifficulty,
				Lapses:       prev.ReviewLapses,
			}
		}
	} else {
		createdID, mergedPrev := s.ensureEntryInStore(&cur, vocabStore)
		undo.CreatedEntryID = createdID
		undo.PrevReviewSnap = mergedPrev
	}

	switch grade {
	case reviewAgain:
		if cur.EntryID != "" && cur.WrongCount == 0 {
			if updated, ok := vocabStore.ApplyReview(cur.EntryID, reviewAgain, now); ok {
				cur.Entry = updated
			}
		}
		cur.Requeued = true
		cur.WrongCount++
		insertPos := 3
		if insertPos > len(rest) {
			insertPos = len(rest)
		}
		next := make([]sessionCard, 0, len(rest)+1)
		next = append(next, rest[:insertPos]...)
		next = append(next, cur)
		next = append(next, rest[insertPos:]...)
		s.Cards = next

	case reviewHard:
		if cur.IsNew || cur.WrongCount > 0 {
			cur.Requeued = true
			next := make([]sessionCard, 0, len(rest)+1)
			next = append(next, rest...)
			next = append(next, cur)
			s.Cards = next
		} else {
			if cur.EntryID != "" {
				if updated, ok := vocabStore.ApplyReview(cur.EntryID, reviewHard, now); ok {
					cur.Entry = updated
				}
			}
			s.Cards = rest
			s.DoneReview++
			prevCheck := planStore.RecordDone(false, now)
			undo.CountedDone = true
			undo.CountedIsNew = false
			undo.PrevCheckIn = &prevCheck
		}

	default:
		if cur.EntryID != "" {
			applyGrade := reviewGood
			if cur.WrongCount > 0 {
				applyGrade = reviewHard
			}
			if updated, ok := vocabStore.ApplyReview(cur.EntryID, applyGrade, now); ok {
				cur.Entry = updated
			}
		}
		s.Cards = rest
		if cur.IsNew {
			s.DoneNew++
			prevCheck := planStore.RecordDone(true, now)
			undo.CountedDone = true
			undo.CountedIsNew = true
			undo.PrevCheckIn = &prevCheck
		} else {
			s.DoneReview++
			prevCheck := planStore.RecordDone(false, now)
			undo.CountedDone = true
			undo.CountedIsNew = false
			undo.PrevCheckIn = &prevCheck
		}
	}

	s.Revealed = false
	s.LastSpokenKey = ""
	if len(s.UndoStack) >= 20 {
		s.UndoStack = s.UndoStack[1:]
	}
	s.UndoStack = append(s.UndoStack, undo)
}

func (s *StudySession) MarkMastered(planStore *StudyPlanStore, vocabStore *VocabularyStore, now time.Time) {
	if s == nil || len(s.Cards) == 0 {
		return
	}
	cur := s.Cards[0]
	undo := sessionUndoRecord{
		PrevCards:      cloneSessionCards(s.Cards),
		PrevDoneNew:    s.DoneNew,
		PrevDoneReview: s.DoneReview,
		PrevRevealed:   s.Revealed,
		WasMastered:    planStore.MarkMastered(cur.Word, now),
		MasteredWord:   cur.Word,
	}

	// Remove all occurrences of this word in current queue
	key := strings.ToLower(strings.TrimSpace(cur.Word))
	next := make([]sessionCard, 0, len(s.Cards)-1)
	for _, c := range s.Cards[1:] {
		if strings.ToLower(strings.TrimSpace(c.Word)) != key {
			next = append(next, c)
		}
	}
	s.Cards = next
	if cur.IsNew {
		s.DoneNew++
		prevCheck := planStore.RecordDone(true, now)
		undo.CountedDone = true
		undo.CountedIsNew = true
		undo.PrevCheckIn = &prevCheck
	} else {
		s.DoneReview++
		prevCheck := planStore.RecordDone(false, now)
		undo.CountedDone = true
		undo.CountedIsNew = false
		undo.PrevCheckIn = &prevCheck
	}
	s.Revealed = false
	s.LastSpokenKey = ""
	if len(s.UndoStack) >= 20 {
		s.UndoStack = s.UndoStack[1:]
	}
	s.UndoStack = append(s.UndoStack, undo)
}

func (s *StudySession) Undo(planStore *StudyPlanStore, vocabStore *VocabularyStore, now time.Time) bool {
	if s == nil || len(s.UndoStack) == 0 {
		return false
	}
	last := s.UndoStack[len(s.UndoStack)-1]
	s.UndoStack = s.UndoStack[:len(s.UndoStack)-1]

	if last.WasMastered && last.MasteredWord != "" {
		planStore.UnmarkMastered(last.MasteredWord)
	}
	if last.CreatedEntryID != "" {
		vocabStore.Delete(last.CreatedEntryID)
	} else if last.PrevReviewSnap != nil {
		vocabStore.RestoreReview(*last.PrevReviewSnap)
	}
	if last.CountedDone {
		if last.PrevCheckIn != nil {
			planStore.UndoRecordDone(last.CountedIsNew, now, *last.PrevCheckIn)
		} else {
			planStore.UndoRecordDone(last.CountedIsNew, now)
		}
	}

	s.Cards = last.PrevCards
	s.DoneNew = last.PrevDoneNew
	s.DoneReview = last.PrevDoneReview
	s.Revealed = last.PrevRevealed
	s.LastSpokenKey = ""
	return true
}
