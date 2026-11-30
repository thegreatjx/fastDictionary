package main

import (
	"fmt"
	"testing"
)

func BenchmarkVocabAddBatch2000(b *testing.B) {
	batch := make([]VocabularyEntry, 2000)
	for i := range batch {
		batch[i] = VocabularyEntry{
			Term:       fmt.Sprintf("word%d", i),
			Phonetic:   "/w/",
			Difficulty: "B1",
			Definition: "meaning",
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st := newMemoryVocabularyStore()
		st.AddBatch(batch)
	}
}

func BenchmarkVocabAdd1000(b *testing.B) {
	entries := make([]VocabularyEntry, 1000)
	for i := range entries {
		entries[i] = VocabularyEntry{
			Term:       fmt.Sprintf("term%d", i),
			Phonetic:   "/t/",
			Difficulty: "B2",
			Definition: "definition",
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st := newMemoryVocabularyStore()
		for _, e := range entries {
			st.Add(e)
		}
	}
}
