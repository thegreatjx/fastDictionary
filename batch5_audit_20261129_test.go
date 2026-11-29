package main

import (
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVocabReviewUndoRestoresScheduleAndIndex(t *testing.T) {
	prev := globalVocabStore
	st := newMemoryVocabularyStore()
	origDue := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	st.entries = []VocabularyEntry{
		{
			ID:                 "w1",
			Term:               "ephemeral",
			Definition:         "短暂的",
			ReviewDueAt:        origDue,
			ReviewIntervalDays: 30,
			ReviewCount:        5,
		},
	}
	globalVocabStore = st
	t.Cleanup(func() { globalVocabStore = prev })

	a := &app{store: newMemoryStore()}
	a.startVocabReview()
	a.vocabReviewRevealed = true
	a.gradeVocabReview(reviewAgain)

	after, ok := st.Get("w1")
	if !ok || after.ReviewIntervalDays != 0 || after.ReviewCount != 6 {
		t.Fatalf("after grade again: %+v", after)
	}
	if a.vocabReviewIdx != 1 || a.vocabReviewDone != 1 {
		t.Fatalf("idx=%d done=%d, want 1, 1", a.vocabReviewIdx, a.vocabReviewDone)
	}

	if !a.undoVocabReview() {
		t.Fatal("expected undoVocabReview to succeed")
	}
	restored, ok := st.Get("w1")
	if !ok || restored.ReviewIntervalDays != 30 || restored.ReviewCount != 5 || !restored.ReviewDueAt.Equal(origDue) {
		t.Fatalf("restored entry = %+v, want interval=30 count=5 due=%v", restored, origDue)
	}
	if a.vocabReviewIdx != 0 || a.vocabReviewDone != 0 || !a.vocabReviewRevealed {
		t.Fatalf("after undo: idx=%d done=%d revealed=%v", a.vocabReviewIdx, a.vocabReviewDone, a.vocabReviewRevealed)
	}
	if a.undoVocabReview() {
		t.Fatal("second undo without new grade must return false")
	}
}

func TestCompressedImageFileDataURLRejectsOversizedDimensions(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "huge.png")

	sig := []byte{137, 80, 78, 71, 13, 10, 26, 10}
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], 20000)
	binary.BigEndian.PutUint32(ihdr[4:8], 20000)
	ihdr[8] = 8
	ihdr[9] = 2

	var chunk []byte
	lenBuf := make([]byte, 4)
	binary.BigEndian.PutUint32(lenBuf, uint32(len(ihdr)))
	chunk = append(chunk, lenBuf...)
	chunk = append(chunk, []byte("IHDR")...)
	chunk = append(chunk, ihdr...)
	crcBuf := make([]byte, 4)
	binary.BigEndian.PutUint32(crcBuf, crc32.ChecksumIEEE(append([]byte("IHDR"), ihdr...)))
	chunk = append(chunk, crcBuf...)

	if err := os.WriteFile(p, append(sig, chunk...), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := compressedImageFileDataURL(p)
	if err == nil || !strings.Contains(err.Error(), "尺寸过大") {
		t.Fatalf("compressedImageFileDataURL(20000x20000) err = %v, want oversized error", err)
	}
}
