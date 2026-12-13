package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStudyPlanQueueRespectsLimitsAndMastered(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	vocab := &VocabularyStore{path: filepath.Join(dir, "vocabulary.json")}
	vocab.Add(VocabularyEntry{ID: "r1", Term: "alpha", Definition: "a", Source: "dict", ReviewCount: 2, ReviewDueAt: now.Add(-2 * time.Hour)})
	vocab.Add(VocabularyEntry{ID: "r2", Term: "beta", Definition: "b", Source: "dict", ReviewCount: 1, ReviewDueAt: now.Add(-time.Hour)})
	vocab.Add(VocabularyEntry{ID: "r3", Term: "gamma", Definition: "g", Source: "dict", ReviewCount: 1, ReviewDueAt: now.Add(-time.Minute)})
	vocab.Add(VocabularyEntry{ID: "n1", Term: "delta", Definition: "d", Source: "dict", ReviewCount: 0})
	vocab.Add(VocabularyEntry{ID: "n2", Term: "epsilon", Definition: "e", Source: "dict", ReviewCount: 0})

	plan := newStudyPlanStore(filepath.Join(dir, "study_plan.json"))
	plan.Update(now, func(p *StudyPlan) {
		p.ActiveBookID = "saved-only"
		p.DailyReviewLimit = 2
		p.DailyNewLimit = 1
	})
	plan.MarkMastered("alpha", now)

	q := plan.BuildTodayQueue(vocab, now)
	if len(q) != 3 {
		t.Fatalf("queue len = %d, want 3 (2 reviews + 1 new)", len(q))
	}
	// alpha was mastered, so review cards must be beta and gamma, followed by most recently added new card epsilon
	if q[0].Word != "beta" || q[1].Word != "gamma" || q[2].Word != "epsilon" {
		t.Fatalf("unexpected queue order: %s, %s, %s", q[0].Word, q[1].Word, q[2].Word)
	}
}

func TestStudySessionRequeueMasteredAndUndo(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	vocab := &VocabularyStore{path: filepath.Join(dir, "vocabulary.json")}
	vocab.Add(VocabularyEntry{ID: "w1", Term: "ephemeral", Definition: "短暂的", Source: "dict"})
	vocab.Add(VocabularyEntry{ID: "w2", Term: "pragmatic", Definition: "务实的", Source: "dict"})
	vocab.Add(VocabularyEntry{ID: "w3", Term: "coherent", Definition: "连贯的", Source: "dict"})

	plan := newStudyPlanStore(filepath.Join(dir, "study_plan.json"))
	plan.Update(now, func(p *StudyPlan) {
		p.ActiveBookID = "saved-only"
		p.DailyNewLimit = 10
	})

	sess := StartStudySession(plan, vocab, now)
	if len(sess.Cards) != 3 {
		t.Fatalf("session cards = %d, want 3", len(sess.Cards))
	}

	// VocabularyStore.Add prepends newest entries, so initial order is coherent, pragmatic, ephemeral.
	firstWord := sess.Cards[0].Word
	secondWord := sess.Cards[1].Word

	// Mark first word "Again" -> should requeue later in same session
	sess.Grade(reviewAgain, plan, vocab, now)
	if len(sess.Cards) != 3 {
		t.Fatalf("after Again, cards len = %d, want 3 (requeued)", len(sess.Cards))
	}
	if sess.Cards[0].Word != secondWord {
		t.Fatalf("next card = %s, want %s", sess.Cards[0].Word, secondWord)
	}
	if sess.Cards[2].Word != firstWord || !sess.Cards[2].Requeued {
		t.Fatalf("expected %s requeued at end, got %+v", firstWord, sess.Cards[2])
	}

	// Mark secondWord as mastered -> permanently skipped
	sess.MarkMastered(plan, vocab, now)
	if !plan.IsMastered(secondWord) {
		t.Fatalf("%s should be mastered", secondWord)
	}
	if len(sess.Cards) != 2 {
		t.Fatalf("after MarkMastered, cards len = %d, want 2", len(sess.Cards))
	}

	// Undo MarkMastered -> secondWord restored and unmastered
	if !sess.Undo(plan, vocab, now) {
		t.Fatal("Undo failed")
	}
	if plan.IsMastered(secondWord) {
		t.Fatalf("%s should be unmastered after Undo", secondWord)
	}
	if len(sess.Cards) != 3 || sess.Cards[0].Word != secondWord {
		t.Fatalf("after Undo, head card = %+v", sess.Cards)
	}

	// Verify ClearBookEntriesKeepManual keeps manual dict words
	vocab.Add(VocabularyEntry{ID: "b1", Term: "bookword", Definition: "x", Difficulty: "四级词书", Source: "dict"})
	removed := ClearBookEntriesKeepManual(vocab)
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if !vocab.HasTerm("ephemeral") || vocab.HasTerm("bookword") {
		t.Fatal("ClearBookEntriesKeepManual did not preserve manual words cleanly")
	}
}
