package main

import (
	"fastDictionary/internal/grammar"

	"github.com/egoist/mygo/ui"
)

type grammarTreeRow = grammar.TreeRow

func grammarTreeRows(res *SentenceAnalysisResult) []grammarTreeRow {
	return grammar.TreeRows(res)
}

func renderGrammarTreeView(c *ui.Context, t *ui.Theme, at AppTheme, ink grammarInk, res *SentenceAnalysisResult, st grammarCardState) {
	rows := grammarTreeRows(res)
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		for _, row := range rows {
			indent := float32(row.Depth) * 16
			ui.Row(c).FillWidth().AlignItems(ui.Start).Padding(0, 0, 0, indent).Gap(Space2).Children(func() {
				if row.Depth > 0 {
					barCol := at.BorderCtrl
					switch row.Kind {
					case "clause":
						barCol = at.Accent
					case "phrase":
						barCol = grammarPhrasePalette(t, row.PhraseTag).text
					}
					ui.Box(c).Width(2).Height(18).Background(barCol).Shrink(0)
				}

				tagBg, tagText := at.SurfaceSubtle, at.TextSec
				switch row.Kind {
				case "predicate":
					tagBg, tagText = at.AccentSoft, at.AccentPress
				case "backbone":
					tagBg, tagText = at.SurfaceSubtle, at.Text
				case "clause":
					cc := grammarClausePalette(t, row.ClauseTag)
					tagBg, tagText = at.SurfaceSubtle, cc.badgeText
				case "phrase":
					pc := grammarPhrasePalette(t, row.PhraseTag)
					tagBg, tagText = at.SurfaceSubtle, pc.badgeText
				}
				ui.Box(c).Padding(1, 6).Radius(RadiusXS).Shrink(0).Background(tagBg).Children(func() {
					ui.Text(c, row.Tag).FontSize(FontMicro).FontWeight(400).TextColor(tagText).SingleLine()
				})

				ui.Column(c).Grow(1).Gap(2).Children(func() {
					el := ui.Text(c, row.Text).FontSize(FontControl).FontWeight(400).LineHeight(1.5).Wrap().Selectable()
					switch row.Kind {
					case "predicate":
						el.TextColor(ink.predicate).Underline().DecorationColor(ink.predicateLine).DecorationThickness(1.2).UnderlineOffset(2)
					case "backbone":
						el.TextColor(ink.body)
					case "clause":
						el.TextColor(ink.body)
					case "phrase":
						pc := grammarPhrasePalette(t, row.PhraseTag)
						el.TextColor(pc.text)
						if grammarPhraseFamily(row.PhraseTag) == "nonfinite" {
							el.DottedUnderline().DecorationColor(pc.text).DecorationThickness(1.2).UnderlineOffset(2)
						}
					default:
						el.TextColor(at.TextSec)
					}
					if row.Target != "" {
						ui.Text(c, "↳ "+row.Target).FontSize(FontMicro).FontWeight(400).TextColor(at.TextSec).Wrap()
					}
				})
			})
		}
	})
	renderGrammarHintBar(c, t, at, grammarDefaultHint(res, st.Prefill))
}
