package grammar

import "strings"

type TreeRow struct {
	Depth     int
	Tag       string
	Text      string
	Target    string
	Kind      string
	ClauseTag string
	PhraseTag string
}

func NodeDepth(clauseID, phraseID string, clauseByID map[string]ClauseInfo, phraseByID map[string]PhraseInfo) int {
	depth := 0
	cur := phraseID
	if cur == "" {
		cur = clauseID
	}
	seen := make(map[string]bool, 8)
	for cur != "" && !seen[cur] && depth < 4 {
		seen[cur] = true
		depth++
		if p, ok := phraseByID[cur]; ok {
			cur = p.ParentID
			continue
		}
		if c, ok := clauseByID[cur]; ok {
			cur = c.ParentID
			continue
		}
		break
	}
	return depth
}

func TreeRows(res *SentenceAnalysisResult) []TreeRow {
	clauseByID := make(map[string]ClauseInfo, len(res.Clauses))
	for _, cl := range res.Clauses {
		clauseByID[cl.ID] = cl
	}
	phraseByID := make(map[string]PhraseInfo, len(res.Phrases))
	for _, ph := range res.Phrases {
		phraseByID[ph.ID] = ph
	}

	var rows []TreeRow
	for i := 0; i < len(res.Segments); {
		seg := res.Segments[i]
		if seg.Role == RolePunct && strings.TrimSpace(seg.Text) != "" && len(rows) > 0 {
			rows[len(rows)-1].Text += strings.TrimSpace(seg.Text)
			i++
			continue
		}
		if strings.TrimSpace(seg.Text) == "" {
			i++
			continue
		}

		isPred := seg.IsBackbone && seg.Role == RolePredicate
		j := i + 1
		for j < len(res.Segments) {
			next := res.Segments[j]
			if next.Role == RolePunct {
				break
			}
			nextPred := next.IsBackbone && next.Role == RolePredicate
			if next.IsBackbone != seg.IsBackbone || nextPred != isPred ||
				(seg.IsBackbone && next.Role != seg.Role) ||
				next.ClauseID != seg.ClauseID || next.PhraseID != seg.PhraseID {
				break
			}
			j++
		}

		var textBuf strings.Builder
		var notes []string
		for k := i; k < j; k++ {
			textBuf.WriteString(res.Segments[k].Text)
			if n := strings.TrimSpace(res.Segments[k].Note); n != "" {
				notes = append(notes, n)
			}
		}
		chunkText := strings.TrimSpace(textBuf.String())
		for j < len(res.Segments) && res.Segments[j].Role == RolePunct {
			p := strings.TrimSpace(res.Segments[j].Text)
			if p != "" {
				chunkText += p
			}
			j++
		}
		i = j
		if chunkText == "" {
			continue
		}

		depth := NodeDepth(seg.ClauseID, seg.PhraseID, clauseByID, phraseByID)
		row := TreeRow{
			Depth:  depth,
			Text:   chunkText,
			Target: strings.Join(notes, " · "),
		}

		switch {
		case seg.PhraseID != "":
			row.Kind = "phrase"
			if p, ok := phraseByID[seg.PhraseID]; ok {
				tag := PhraseShortTag(p)
				row.PhraseTag = tag
				if p.Role != "" {
					tag += "·" + p.Role
				}
				row.Tag = tag
				if p.Target != "" {
					row.Target = p.Target
				}
			} else {
				row.PhraseTag = "短语"
				row.Tag = "短语"
			}
		case seg.ClauseID != "":
			row.Kind = "clause"
			if cl, ok := clauseByID[seg.ClauseID]; ok {
				row.ClauseTag = ClauseLabel(cl)
				row.Tag = row.ClauseTag
				if cl.Target != "" && row.Target == "" {
					row.Target = cl.Target
				}
			} else {
				row.ClauseTag = "从句"
				row.Tag = "从句"
			}
		case seg.IsBackbone && seg.Role == RolePredicate:
			row.Kind = "predicate"
			row.Tag = "谓语"
			row.Depth = 0
		case seg.IsBackbone:
			row.Kind = "backbone"
			row.Tag = RoleLabel(seg.Role)
			if row.Tag == "修饰语" {
				row.Tag = "主干"
			}
			row.Depth = 0
		default:
			row.Kind = "mod"
			row.Tag = "修饰"
			if depth == 0 {
				row.Depth = 1
			}
		}
		rows = append(rows, row)
	}
	return rows
}
