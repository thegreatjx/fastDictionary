package grammar

import (
	"sync"
	"testing"
)

func TestSplitSentences(t *testing.T) {
	got := SplitSentences("Dr. Smith scored 98.5 points. He smiled! Next?")
	if len(got) != 3 {
		t.Fatalf("SplitSentences len = %d, want 3: %#v", len(got), got)
	}
}

func TestParseSentenceAnalysisDetailedAndTreeRows(t *testing.T) {
	raw := "```json\n" + `{
		"backbone_summary": "The committee approved the proposal",
		"segments": [
			{"text":"The committee","role":"subject","is_backbone":true},
			{"text":" that reviewed the draft","role":"modifier","clause_id":"c1"},
			{"text":" approved","role":"predicate","is_backbone":true},
			{"text":" the proposal.","role":"object","is_backbone":true}
		],
		"clauses": [{"id":"c1","type":"定语从句","short_tag":"定从","target":"修饰 committee"}],
		"translation": "审查草案的委员会批准了该提案。"
	}` + "\n```"
	src := "The committee that reviewed the draft approved the proposal."
	parsed := ParseSentenceAnalysisDetailed(raw, src)
	if parsed.Outcome != OutcomeStructured || parsed.Result == nil {
		t.Fatalf("outcome = %v, err = %v", parsed.Outcome, parsed.Cause)
	}
	if ConcatSegments(parsed.Result.Segments) != src {
		t.Fatalf("reconstructed = %q, want %q", ConcatSegments(parsed.Result.Segments), src)
	}

	rows := TreeRows(parsed.Result)
	if len(rows) < 4 {
		t.Fatalf("TreeRows len = %d, want >= 4", len(rows))
	}
	if rows[1].Kind != "clause" || rows[1].Depth != 1 {
		t.Fatalf("clause row = %+v", rows[1])
	}
	if rows[2].Kind != "predicate" || rows[2].Depth != 0 {
		t.Fatalf("predicate row = %+v", rows[2])
	}
}

func TestExtractPartialPreview(t *testing.T) {
	raw := `{"backbone_summary":"She\u0020wins","translation":"她赢了`
	b, tr := ExtractPartialPreview(raw)
	if b != "She wins" || tr != "她赢了" {
		t.Fatalf("ExtractPartialPreview = (%q, %q)", b, tr)
	}
}

func TestConcurrentParse(t *testing.T) {
	raw := `{"segments":[{"text":"She","role":"subject","is_backbone":true},{"text":" cooked","role":"predicate","is_backbone":true}],"translation":"她做饭"}`
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				res := ParseSentenceAnalysisDetailed(raw, "She cooked")
				if res.Outcome != OutcomeStructured {
					t.Errorf("unexpected outcome: %v", res.Outcome)
				}
			}
		}()
	}
	wg.Wait()
}
