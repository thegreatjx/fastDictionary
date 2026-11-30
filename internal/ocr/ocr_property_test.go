package ocr

import (
	"math/rand"
	"strings"
	"testing"
	"testing/quick"
)

func TestPropertyCleanTextIdempotentAndNoZeroWidth(t *testing.T) {
	alphabet := []rune("abc XYZ 123 \r\n\t.,!?中 文 测 试 。 ，\u200B\u200C\u200D\u2060\uFEFF\uFFFC\u00AD")
	zeroWidths := "\u200B\u200C\u200D\u2060\uFEFF\uFFFC\u00AD"
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		n := rng.Intn(160)
		buf := make([]rune, n)
		for i := range buf {
			buf[i] = alphabet[rng.Intn(len(alphabet))]
		}
		s := string(buf)
		c1 := CleanText(s)
		c2 := CleanText(c1)
		if c1 != c2 {
			return false
		}
		if strings.ContainsAny(c1, zeroWidths) {
			return false
		}
		if strings.ContainsRune(c1, '\r') {
			return false
		}
		if strings.HasPrefix(c1, "\n") || strings.HasSuffix(c1, "\n") {
			return false
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyBoxSortAndDropNestedInvariants(t *testing.T) {
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		n := rng.Intn(24)
		boxes := make([]LineBox, n)
		for i := range boxes {
			x0 := float64(rng.Intn(400))
			y0 := float64(rng.Intn(400))
			w := float64(1 + rng.Intn(120))
			h := float64(1 + rng.Intn(40))
			boxes[i] = LineBox{X0: x0, Y0: y0, X1: x0 + w, Y1: y0 + h, Score: rng.Float64()}
		}

		// DropNestedBoxes must never increase length and every kept box must come from input.
		kept := DropNestedBoxes(boxes)
		if len(kept) > len(boxes) {
			return false
		}
		counts := make(map[LineBox]int, len(boxes))
		for _, b := range boxes {
			counts[b]++
		}
		for _, b := range kept {
			if counts[b] == 0 {
				return false
			}
		}

		// SortBoxesByY must preserve exact multiset of boxes.
		sorted := append([]LineBox(nil), boxes...)
		SortBoxesByY(sorted)
		if len(sorted) != len(boxes) {
			return false
		}
		after := make(map[LineBox]int, len(sorted))
		for _, b := range sorted {
			after[b]++
		}
		if len(after) != len(counts) {
			return false
		}
		for k, v := range counts {
			if after[k] != v {
				return false
			}
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertySpellFixIdempotentAndSplitPunctExact(t *testing.T) {
	tokens := []string{"the", "thhe", "quickk", "dictionary", "HELLO", "World", "中文", "test...", "a,", "", "123%", "foo'"}
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		n := rng.Intn(12)
		var b strings.Builder
		for i := 0; i < n; i++ {
			tok := tokens[rng.Intn(len(tokens))]
			core, tail := SplitTrailingPunct(tok)
			if core+tail != tok {
				return false
			}
			if i > 0 {
				if rng.Intn(4) == 0 {
					b.WriteByte('\n')
				} else {
					b.WriteByte(' ')
				}
			}
			b.WriteString(tok)
		}
		s := b.String()
		f1 := FixDoubledLettersAll(s)
		f2 := FixDoubledLettersAll(f1)
		return f1 == f2
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}
