package main

import (
	"fastDictionary/internal/grammar"

	"github.com/egoist/mygo/ui"
)

type grammarTreeRow = grammar.TreeRow

func grammarNodeDepth(clauseID, phraseID string, clauseByID map[string]ClauseInfo, phraseByID map[string]PhraseInfo) int {
	return grammar.NodeDepth(clauseID, phraseID, clauseByID, phraseByID)
}

func grammarTreeRows(res *SentenceAnalysisResult) []grammarTreeRow {
	return grammar.TreeRows(res)
}

func renderGrammarTreeView(c *ui.Context, t *ui.Theme, at AppTheme, ink grammarInk, res *SentenceAnalysisResult, st grammarCardState) {
	rows := grammarTreeRows(res)
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		for _, row := range rows {
			indent := float32(row.Depth) * 14
			ui.Row(c).FillWidth().AlignItems(ui.Start).Padding(0, 0, 0, indent).Gap(6).Children(func() {
				if row.Depth > 0 {
					barCol := at.BorderCtrl
					switch row.Kind {
					case "clause":
						barCol = at.Accent.Alpha(0.55)
					case "phrase":
						barCol = grammarPhrasePalette(t, row.PhraseTag).bracket
					}
					ui.Box(c).Width(2).Height(18).Radius(1).Background(barCol).Shrink(0)
				}

				tagBg, tagBorder, tagText := at.Surface, at.BorderSubtle, at.TextSec
				switch row.Kind {
				case "predicate":
					tagBg, tagBorder, tagText = at.Accent, at.Accent, at.AccentText
				case "backbone":
					tagBg, tagBorder, tagText = at.AccentSoft, at.AccentRing, at.Accent
				case "clause":
					cc := grammarClausePalette(t, row.ClauseTag)
					tagBg, tagBorder, tagText = cc.badgeBg, cc.badgeBg, cc.badgeText
				case "phrase":
					pc := grammarPhrasePalette(t, row.PhraseTag)
					tagBg, tagBorder, tagText = pc.badgeBg, pc.border, pc.badgeText
				}
				ui.Box(c).Padding(1, 6).Radius(RadiusXS).Shrink(0).Background(tagBg).Border(1, tagBorder).Children(func() {
					ui.Text(c, row.Tag).FontSize(10).FontWeight(600).TextColor(tagText).SingleLine()
				})

				ui.Column(c).Grow(1).Gap(2).Children(func() {
					el := ui.Text(c, row.Text).FontSize(13).LineHeight(1.45).Wrap().Selectable()
					switch row.Kind {
					case "predicate":
						el.TextColor(ink.predicate).FontWeight(700).Underline().DecorationColor(ink.predicateLine).DecorationThickness(1.1).UnderlineOffset(2)
					case "backbone":
						el.TextColor(ink.body).FontWeight(600)
					case "clause":
						el.TextColor(ink.body).FontWeight(500)
					case "phrase":
						pc := grammarPhrasePalette(t, row.PhraseTag)
						el.TextColor(pc.text).FontWeight(500)
						if grammarPhraseFamily(row.PhraseTag) == "nonfinite" {
							el.DottedUnderline().DecorationColor(pc.underline).DecorationThickness(1.2).UnderlineOffset(2)
						}
					default:
						el.TextColor(at.TextSec).FontWeight(500)
					}
					if row.Target != "" {
						ui.Text(c, "↳ "+row.Target).FontSize(11).TextColor(at.TextMuted).Wrap()
					}
				})
			})
		}
	})
	renderGrammarHintBar(c, t, at, grammarDefaultHint(res, st.Prefill))
}
