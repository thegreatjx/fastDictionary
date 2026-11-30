package grammar

import (
	"encoding/json"
	"math/rand"
	"strings"
	"testing"
	"testing/quick"
	"unicode"
)

func TestPropertyGrammarParserNeverPanics(t *testing.T) {
	prop := func(raw, orig string) bool {
		if len(raw) > 2048 {
			raw = raw[:2048]
		}
		if len(orig) > 512 {
			orig = orig[:512]
		}
		res := ParseSentenceAnalysisDetailed(raw, orig)
		if res.Outcome == OutcomeStructured && res.Result != nil && strings.TrimSpace(orig) != "" {
			if ConcatSegments(res.Result.Segments) != strings.TrimSpace(orig) {
				return false
			}
		}
		c1 := CleanJSONText(raw)
		c2 := CleanJSONText(c1)
		return c1 == c2
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyAlignSegmentsPreservesSource(t *testing.T) {
	words := []string{"The", "quick", "brown", "fox", "jumps", "over", "the", "lazy", "dog", "however", "which", "was", "seen", "yesterday", "测试", "文本"}
	puncts := []string{",", ".", ";", "—", "’s", "\""}
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		n := 2 + rng.Intn(10)
		var parts []string
		for i := 0; i < n; i++ {
			w := words[rng.Intn(len(words))]
			if rng.Intn(4) == 0 {
				w += puncts[rng.Intn(len(puncts))]
			}
			parts = append(parts, w)
		}
		source := strings.Join(parts, " ")

		// Build segments with random grouping, extra whitespace, or random shuffling/mutation.
		segs := make([]Segment, 0, len(parts))
		for i := 0; i < len(parts); {
			step := 1 + rng.Intn(3)
			if i+step > len(parts) {
				step = len(parts) - i
			}
			chunk := strings.Join(parts[i:i+step], "  ")
			if rng.Intn(5) == 0 {
				chunk = strings.ToLower(chunk)
			}
			segs = append(segs, Segment{Text: chunk, Role: RoleModifier})
			i += step
		}
		if rng.Intn(3) == 0 && len(segs) > 1 {
			rng.Shuffle(len(segs), func(i, j int) { segs[i], segs[j] = segs[j], segs[i] })
		}
		if rng.Intn(4) == 0 && len(segs) > 0 {
			segs[0].Text = "rewritten_noise " + segs[0].Text
		}

		aligned, ok := AlignSegmentsToSource(segs, source)
		if ok {
			return ConcatSegments(aligned) == source
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertySplitSentencesPreservesNonSpaceRunes(t *testing.T) {
	alphabet := []rune("abcABC123 .?!。？！\r\n\t\"'()（）中文测试")
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		n := rng.Intn(160)
		buf := make([]rune, n)
		for i := range buf {
			buf[i] = alphabet[rng.Intn(len(alphabet))]
		}
		text := string(buf)
		sents := SplitSentences(text)
		for _, s := range sents {
			if strings.TrimSpace(s) == "" {
				return false
			}
		}
		stripSpace := func(s string) string {
			var b strings.Builder
			for _, r := range s {
				if !unicode.IsSpace(r) {
					b.WriteRune(r)
				}
			}
			return b.String()
		}
		return stripSpace(text) == stripSpace(strings.Join(sents, ""))
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyTreeRowsBoundedDepthAndNoPanic(t *testing.T) {
	roles := []SegmentRole{RoleSubject, RolePredicate, RoleObject, RoleConnector, RoleModifier, RolePunct, "unknown"}
	ids := []string{"", "c1", "c2", "c3", "p1", "p2", "missing"}
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		res := &SentenceAnalysisResult{
			Clauses: []ClauseInfo{
				{ID: "c1", ParentID: ids[rng.Intn(len(ids))], Type: "定语从句", ShortTag: "定从"},
				{ID: "c2", ParentID: ids[rng.Intn(len(ids))], Type: "状语从句", ShortTag: "状从"},
				{ID: "c3", ParentID: "c1", Type: "主句"},
			},
			Phrases: []PhraseInfo{
				{ID: "p1", ParentID: ids[rng.Intn(len(ids))], Type: "介词短语", ShortTag: "介短"},
				{ID: "p2", ParentID: "p1", Type: "分词短语", ShortTag: "分词"},
			},
		}
		segCount := rng.Intn(16)
		for i := 0; i < segCount; i++ {
			txt := "word"
			if rng.Intn(5) == 0 {
				txt = "   "
			} else if rng.Intn(5) == 0 {
				txt = ","
			}
			res.Segments = append(res.Segments, Segment{
				Text:       txt,
				Role:       roles[rng.Intn(len(roles))],
				IsBackbone: rng.Intn(2) == 0,
				ClauseID:   ids[rng.Intn(len(ids))],
				PhraseID:   ids[rng.Intn(len(ids))],
			})
		}
		NormalizeClauses(res)
		rows := TreeRows(res)
		for _, r := range rows {
			if r.Depth < 0 || r.Depth > 4 || strings.TrimSpace(r.Text) == "" {
				return false
			}
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

func TestPropertyExtractPartialPreviewRoundTripAndSafety(t *testing.T) {
	prop := func(backbone, translation, noise string) bool {
		// Safety on arbitrary raw/truncated inputs.
		_, _ = ExtractPartialPreview(noise)

		// Round-trip on valid JSON payload.
		payload := struct {
			BackboneSummary string `json:"backbone_summary"`
			Translation     string `json:"translation"`
		}{
			BackboneSummary: backbone,
			Translation:     translation,
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return true
		}
		gotB, gotT := ExtractPartialPreview(string(raw))
		if gotB != strings.TrimSpace(backbone) || gotT != strings.TrimSpace(translation) {
			return false
		}
		// Truncated prefix must never panic.
		if len(raw) > 1 {
			cut := len(raw) / 2
			_, _ = ExtractPartialPreview(string(raw[:cut]))
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}
