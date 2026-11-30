package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *app) startVocabReview() {
	due := GetVocabularyStore().DueEntries(time.Now())
	ids := make([]string, 0, len(due))
	for _, e := range due {
		ids = append(ids, e.ID)
	}
	a.vocabReviewIDs = ids
	a.vocabReviewIdx = 0
	a.vocabReviewRevealed = false
	a.vocabReviewDone = 0
	a.vocabReviewUndo = nil
	a.vocabReviewing = true
	a.settingsRefresh()
}

func (a *app) endVocabReview() {
	a.vocabReviewing = false
	a.vocabReviewIDs = nil
	a.vocabReviewIdx = 0
	a.vocabReviewRevealed = false
	a.vocabReviewUndo = nil
	a.settingsRefresh()
}

func (a *app) openVocabReview() {
	a.page = "vocabulary"
	a.showSettings()
	a.startVocabReview()
}

func (a *app) gradeVocabReview(grade reviewGrade) {
	if a.vocabReviewIdx >= len(a.vocabReviewIDs) {
		return
	}
	id := a.vocabReviewIDs[a.vocabReviewIdx]
	store := GetVocabularyStore()
	if prev, ok := store.Get(id); ok {
		a.vocabReviewUndo = &reviewSnapshot{
			ID:           id,
			Idx:          a.vocabReviewIdx,
			DueAt:        prev.ReviewDueAt,
			IntervalDays: prev.ReviewIntervalDays,
			Count:        prev.ReviewCount,
		}
	}
	if _, ok := store.ApplyReview(id, grade, time.Now()); ok {
		a.vocabReviewDone++
	}
	a.vocabReviewIdx++
	a.vocabReviewRevealed = false
	a.settingsRefresh()
}

func (a *app) undoVocabReview() bool {
	snap := a.vocabReviewUndo
	if snap == nil {
		return false
	}
	if !GetVocabularyStore().RestoreReview(*snap) {
		a.vocabReviewUndo = nil
		return false
	}
	a.vocabReviewUndo = nil
	a.vocabReviewIdx = snap.Idx
	if a.vocabReviewDone > 0 {
		a.vocabReviewDone--
	}
	a.vocabReviewRevealed = true
	a.settingsRefresh()
	return true
}

func (a *app) pageVocabReview(c *ui.Context, t *ui.Theme) {
	total := len(a.vocabReviewIDs)
	if a.vocabReviewIdx >= total {
		a.reviewSummary(c, t)
		return
	}

	store := GetVocabularyStore()
	var entry VocabularyEntry
	found := false
	for a.vocabReviewIdx < total {
		if e, ok := store.Get(a.vocabReviewIDs[a.vocabReviewIdx]); ok {
			entry, found = e, true
			break
		}
		a.vocabReviewIdx++
		a.vocabReviewRevealed = false
	}
	if !found {
		a.reviewSummary(c, t)
		return
	}

	if c.Shortcut(ui.Ctrl, ui.KeyZ) {
		a.undoVocabReview()
	}
	if c.Shortcut(0, ui.KeyR) {
		PlaySpeechLang(entry.Term, "", false)
	}
	if !a.vocabReviewRevealed {
		if c.Shortcut(0, ui.KeySpace) || c.Shortcut(0, ui.KeyEnter) {
			a.vocabReviewRevealed = true
			a.settingsRefresh()
		}
	} else if c.Shortcut(0, ui.Key1) {
		a.gradeVocabReview(reviewAgain)
	} else if c.Shortcut(0, ui.Key2) {
		a.gradeVocabReview(reviewHard)
	} else if c.Shortcut(0, ui.Key3) {
		a.gradeVocabReview(reviewGood)
	}

	at := appTheme(t)
	ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(Space4).Children(func() {
		ui.Row(c).FillWidth().MaxWidth(580).AlignItems(ui.Center).Gap(Space3).Children(func() {
			ui.Text(c, "生词复习").Font(fontUI).FontSize(FontPageTitle).FontWeight(700).TextColor(at.Text).SingleLine()
			ui.Spacer(c).Grow(1)
			ui.Textf(c, "剩余 %d / %d", total-a.vocabReviewIdx, total).Font(fontUI).FontFeatures("tnum").
				FontSize(FontHelper).TextColor(at.TextMuted).SingleLine()
		})
		ui.Box(c).FillWidth().MaxWidth(580).Children(func() {
			ui.Progress(c, float64(a.vocabReviewIdx)/float64(total)).FillWidth()
		})

		ui.Box(c).FillWidth().MaxWidth(580).Padding(36, 40).Radius(RadiusSheet).Background(at.Surface).
			Border(1, at.BorderSubtle).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
				ui.Text(c, entry.Term).Font(fontHeadword).FontSize(34).FontWeight(700).TextColor(at.Text).Wrap()
				ui.Row(c).AlignItems(ui.Center).Gap(Space2).Children(func() {
					if entry.Phonetic != "" {
						ui.Text(c, entry.Phonetic).Font(fontIPA).FontSize(FontControl).TextColor(at.TextSec)
					}
					if renderIconButton(c, iconSpeak, "朗读发音", 26, 13, false).Clicked() {
						PlaySpeechLang(entry.Term, "", false)
					}
				})
				if entry.PartOfSpeech != "" || entry.Difficulty != "" {
					ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(func() {
						if entry.PartOfSpeech != "" {
							ui.Box(c).Padding(2, 8).Radius(RadiusXS).Background(at.AccentSoft).Children(func() {
								ui.Text(c, entry.PartOfSpeech).Font(fontUI).FontSize(FontHelper).FontWeight(600).TextColor(at.Accent)
							})
						}
						if entry.Difficulty != "" {
							d := entry.Difficulty
							bg, fg := cefrColors(t, d)
							ui.Box(c).Padding(2, 8).Radius(RadiusXS).Background(bg).Children(func() {
								ui.Text(c, d).Font(fontUI).FontSize(FontHelper).FontWeight(600).TextColor(fg)
							})
						}
					})
				}

				if !a.vocabReviewRevealed {
					ui.Text(c, "先回想释义，按 Space 或点击下方按钮翻面").Font(fontUI).FontSize(FontControl).TextColor(at.TextMuted)
					if PrimaryButton(c, t, "显示答案").Height(36).Padding(0, 24).Clicked() {
						a.vocabReviewRevealed = true
						a.settingsRefresh()
					}
					return
				}

				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
				if entry.Definition != "" {
					ui.Text(c, entry.Definition).Font(fontUI).FontSize(15).LineHeight(1.65).TextColor(at.Text).Wrap()
				} else {
					ui.Text(c, "这个词没有保存释义。").Font(fontUI).FontSize(FontControl).TextColor(at.TextMuted)
				}
				if entry.Context != "" {
					ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(Space3).Children(func() {
						ui.Box(c).Width(2.5).Radius(1.5).Background(at.BorderCtrl).Shrink(0)
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Text(c, entry.Context).Font(fontUI).FontSize(13.5).LineHeight(1.55).TextColor(at.TextSec).Wrap()
							if entry.ContextTranslation != "" {
								ui.Text(c, entry.ContextTranslation).Font(fontUI).FontSize(FontHelper).LineHeight(1.5).TextColor(at.TextMuted).Wrap()
							}
						})
					})
				}
				if entry.MemoryTips != "" {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconInfo).Size(13, 13).TextColor(at.Accent)
						ui.Text(c, entry.MemoryTips).Font(fontUI).FontSize(FontHelper).TextColor(at.TextSec).Wrap()
					})
				}

				ui.Row(c).FillWidth().Gap(Space2).Padding(Space2, 0, 0, 0).AlignItems(ui.Center).Children(func() {
					if SecondaryButton(c, t, "忘记").Grow(1).Height(36).Clicked() {
						a.gradeVocabReview(reviewAgain)
					}
					if SecondaryButton(c, t, "模糊").Grow(1).Height(36).Clicked() {
						a.gradeVocabReview(reviewHard)
					}
					if PrimaryButton(c, t, "记得").Grow(1).Height(36).Clicked() {
						a.gradeVocabReview(reviewGood)
					}
				})
				ui.Text(c, "1：10 分钟后 · 2：小幅延长 · 3：间隔翻倍 · R 朗读").Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted)
			})
		})

		ui.Row(c).FillWidth().MaxWidth(580).AlignItems(ui.Center).Gap(Space2).Children(func() {
			if GhostButton(c, t, "结束本轮复习").Height(HeightCompact).Clicked() {
				a.endVocabReview()
			}
			if a.vocabReviewUndo != nil {
				if GhostButton(c, t, "撤回上一词（Ctrl+Z）").Height(HeightCompact).Clicked() {
					a.undoVocabReview()
				}
			}
		})
	})
}

func (a *app) reviewSummary(c *ui.Context, t *ui.Theme) {
	at := appTheme(t)
	PageTitle(c, t, "复习完成", fmt.Sprintf("本轮复习了 %d 个词。到期的词会重新回到这里。", a.vocabReviewDone))
	ui.Box(c).FillWidth().Padding(32, 24).Radius(RadiusTrack).Background(at.Surface).Border(1, at.BorderSubtle).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			if a.vocabReviewDone == 0 && len(a.vocabReviewIDs) == 0 {
				ui.Text(c, "今天没有到期的生词。").FontSize(15).FontWeight(600).TextColor(at.Text)
				ui.Text(c, "新保存的词会立即进入复习队列；已经复习过的词会按间隔回来。").FontSize(12).TextColor(at.TextMuted).Wrap()
			} else {
				ui.Box(c).Size(40, 40).Radius(RadiusTrack).Center().Background(at.SuccessSoft).Children(func() {
					ui.Icon(c, iconCheck).Size(20, 20).TextColor(at.Success)
				})
				ui.Text(c, "今天的词复习完了").FontSize(16).FontWeight(600).TextColor(at.Text)
			}
			ui.Row(c).Gap(8).Children(func() {
				if PrimaryButton(c, t, "再来一轮").Height(HeightCompact).Clicked() {
					a.startVocabReview()
				}
				if SecondaryButton(c, t, "返回生词本").Height(HeightCompact).Clicked() {
					a.endVocabReview()
				}
			})
		})
	})
}
