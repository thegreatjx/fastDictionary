package grammar

import (
	"testing"
	"testing/quick"
)

func TestPropertyGrammarParserNeverPanics(t *testing.T) {
	prop := func(raw, orig string) bool {
		if len(raw) > 2048 {
			raw = raw[:2048]
		}
		if len(orig) > 512 {
			orig = orig[:512]
		}
		_ = ParseSentenceAnalysisDetailed(raw, orig)
		c1 := CleanJSONText(raw)
		c2 := CleanJSONText(c1)
		return c1 == c2
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}
