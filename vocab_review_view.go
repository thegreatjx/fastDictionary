package main

import (
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

var vocabReviewErrorState struct {
	mu  sync.Mutex
	msg string
}

func setVocabReviewError(msg string) {
	vocabReviewErrorState.mu.Lock()
	vocabReviewErrorState.msg = msg
	vocabReviewErrorState.mu.Unlock()
}

func getVocabReviewError() string {
	vocabReviewErrorState.mu.Lock()
	defer vocabReviewErrorState.mu.Unlock()
	return vocabReviewErrorState.msg
}

func (a *app) startVocabReview() {
	due := GetVocabularyStore().DueEntries(time.Now())
	ids := make([]string, 0, len(due))
	for _, e := range due {
		ids = append(ids, e.ID)
	}
	a.mu.Lock()
	a.vocabReviewIDs = ids
	a.vocabReviewIdx = 0
	a.vocabReviewRevealed = false
	a.vocabReviewDone = 0
	a.vocabReviewUndo = nil
	a.vocabReviewing = true
	a.mu.Unlock()
	setVocabReviewError("")
	a.settingsRefresh()
}

func (a *app) endVocabReview() {
	a.mu.Lock()
	a.vocabReviewing = false
	a.vocabReviewIDs = nil
	a.vocabReviewIdx = 0
	a.vocabReviewRevealed = false
	a.vocabReviewUndo = nil
	a.mu.Unlock()
	setVocabReviewError("")
	a.settingsRefresh()
}

func (a *app) openVocabReview() {
	a.mu.Lock()
	a.page = "vocabulary"
	a.mu.Unlock()
	a.showSettings()
	a.startVocabReview()
}

func (a *app) gradeVocabReview(grade reviewGrade) {
	a.mu.Lock()
	if a.vocabReviewIdx >= len(a.vocabReviewIDs) {
		a.mu.Unlock()
		return
	}
	idx := a.vocabReviewIdx
	id := a.vocabReviewIDs[idx]
	a.mu.Unlock()

	store := GetVocabularyStore()
	var snap *reviewSnapshot
	if prev, ok := store.Get(id); ok {
		snap = &reviewSnapshot{
			ID:           id,
			Idx:          idx,
			DueAt:        prev.ReviewDueAt,
			IntervalDays: prev.ReviewIntervalDays,
			Count:        prev.ReviewCount,
			Stability:    prev.ReviewStability,
			Difficulty:   prev.ReviewDifficulty,
			Lapses:       prev.ReviewLapses,
		}
	}
	_, ok := store.ApplyReview(id, grade, time.Now())
	saveErr := store.LastSaveError()
	if !ok || saveErr != nil {
		if ok && snap != nil {
			store.RestoreReview(*snap)
		}
		reason := "未找到该词条"
		if saveErr != nil {
			reason = saveErr.Error()
		}
		setVocabReviewError("评分未能保存：" + reason)
		a.settingsRefresh()
		return
	}

	a.mu.Lock()
	a.vocabReviewUndo = snap
	a.vocabReviewDone++
	a.vocabReviewIdx = idx + 1
	a.vocabReviewRevealed = false
	a.mu.Unlock()
	setVocabReviewError("")
	a.settingsRefresh()
}

func (a *app) undoVocabReview() bool {
	a.mu.Lock()
	snap := a.vocabReviewUndo
	if snap == nil {
		a.mu.Unlock()
		return false
	}
	a.mu.Unlock()

	store := GetVocabularyStore()
	prevSnap := reviewSnapshot{ID: snap.ID}
	hasPrev := false
	if cur, ok := store.Get(snap.ID); ok {
		prevSnap = reviewSnapshot{
			ID: snap.ID, DueAt: cur.ReviewDueAt, IntervalDays: cur.ReviewIntervalDays,
			Count: cur.ReviewCount, Stability: cur.ReviewStability,
			Difficulty: cur.ReviewDifficulty, Lapses: cur.ReviewLapses,
		}
		hasPrev = true
	}
	if !store.RestoreReview(*snap) || store.LastSaveError() != nil {
		reason := "未找到该生词"
		if err := store.LastSaveError(); err != nil {
			if hasPrev {
				store.RestoreReview(prevSnap)
			}
			reason = err.Error()
		}
		setVocabReviewError("撤回未保存成功：" + reason)
		a.settingsRefresh()
		return false
	}
	a.mu.Lock()
	a.vocabReviewUndo = nil
	a.vocabReviewIdx = snap.Idx
	if a.vocabReviewDone > 0 {
		a.vocabReviewDone--
	}
	a.vocabReviewRevealed = true
	a.mu.Unlock()
	setVocabReviewError("")
	a.settingsRefresh()
	return true
}

func (a *app) pageVocabReview(c *ui.Context, t *ui.Theme) {
	store := GetVocabularyStore()
	a.mu.Lock()
	total := len(a.vocabReviewIDs)
	var entry VocabularyEntry
	found := false
	for a.vocabReviewIdx < total {
		id := a.vocabReviewIDs[a.vocabReviewIdx]
		a.mu.Unlock()
		e, ok := store.Get(id)
		a.mu.Lock()
		if ok {
			entry, found = e, true
			break
		}
		a.vocabReviewIdx++
		a.vocabReviewRevealed = false
	}
	idx := a.vocabReviewIdx
	revealed := a.vocabReviewRevealed
	hasUndo := a.vocabReviewUndo != nil
	a.mu.Unlock()

	if !found || idx >= total {
		a.reviewSummary(c, t)
		return
	}

	if c.Shortcut(ui.Ctrl, ui.KeyZ) {
		a.undoVocabReview()
		return
	}
	if c.Shortcut(0, ui.KeyR) {
		PlaySpeechLang(entry.Term, "", false)
	}
	if !revealed {
		if c.Shortcut(0, ui.KeySpace) || c.Shortcut(0, ui.KeyEnter) {
			a.mu.Lock()
			a.vocabReviewRevealed = true
			a.mu.Unlock()
			revealed = true
			a.settingsRefresh()
		}
	} else if c.Shortcut(0, ui.Key1) {
		a.gradeVocabReview(reviewAgain)
		return
	} else if c.Shortcut(0, ui.Key2) {
		a.gradeVocabReview(reviewHard)
		return
	} else if c.Shortcut(0, ui.Key3) {
		a.gradeVocabReview(reviewGood)
		return
	}

	againLbl, hardLbl, goodLbl := previewReviewIntervals(entry, time.Now())
	reviewErr := getVocabReviewError()

	at := appTheme(t)
	ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
		ui.Row(c).FillWidth().MaxWidth(580).AlignItems(ui.Center).Gap(Space3).Children(func() {
			ui.Text(c, "今日间隔复习").Font(fontUI).FontSize(FontPageTitle).FontWeight(400).TextColor(at.Text).SingleLine()
			ui.Spacer(c).Grow(1)
			ui.Textf(c, "%d / %d", idx+1, total).Font(fontUI).FontFeatures("tnum").
				FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).SingleLine()
		})
		ui.Box(c).FillWidth().MaxWidth(580).Children(func() {
			ui.Progress(c, float64(idx)/float64(total)).FillWidth()
		})
		if reviewErr != "" {
			ui.Row(c).FillWidth().MaxWidth(580).AlignItems(ui.Center).Gap(Space2).Padding(Space2, Space3).
				Background(at.DangerHoverBg).Children(func() {
				ui.Box(c).Width(inkRuleWidth).Background(at.Danger).Shrink(0)
				ui.Icon(c, iconInfo).Size(IconSize, IconSize).TextColor(at.Danger).Shrink(0)
				ui.Text(c, reviewErr).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.Danger).Wrap().Grow(1)
				if GhostButton(c, t, "知道了").Height(HeightCompact).Label("知道了").Clicked() {
					setVocabReviewError("")
					a.settingsRefresh()
				}
			})
		}

		cardTag := entry.Difficulty
		if cardTag == "" {
			cardTag = entry.PartOfSpeech
		}
		ui.Column(c).Key("vocab-review-card").FillWidth().MaxWidth(580).
			Padding(Space6, Space6).Gap(Space4).Background(at.Surface).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
					if cardTag != "" {
						ui.Text(c, cardTag).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).SingleLine()
					}
					ui.Spacer(c).Grow(1)
					if IconButton(c, t, iconSpeak, "朗读发音").Label("朗读发音").Clicked() {
						PlaySpeechLang(entry.Term, "", false)
					}
				})

				ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Padding(Space4, 0, Space4, 0).Children(func() {
					ui.Text(c, entry.Term).Font(fontHeadword).FontSize(FontWordHead).FontWeight(400).TextColor(at.Text).Wrap()
					if entry.Phonetic != "" {
						ui.Text(c, entry.Phonetic).Font(fontIPA).FontSize(FontControl).FontWeight(400).TextColor(at.TextMuted).SingleLine()
					}
				})

				if !revealed {
					revealArea := ui.Box(c).Padding(Space2, Space4).Center().Focusable().Label("查看释义")
					revealArea.Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(Space2).Children(func() {
							ui.Text(c, "按 Space 或点击此处").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).SingleLine()
							Keycap(c, at, "Space")
							ui.Text(c, "查看释义").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.Accent).SingleLine()
						})
					})
					if revealArea.Clicked() {
						a.mu.Lock()
						a.vocabReviewRevealed = true
						a.mu.Unlock()
						a.settingsRefresh()
						return
					}
					ui.Text(c, "先在脑中回想词义").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).SingleLine()
					return
				}

				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
				if entry.Definition != "" {
					ui.Text(c, entry.Definition).Font(fontUI).FontSize(FontSection).FontWeight(400).LineHeight(1.6).TextColor(at.Text).Wrap()
				} else {
					ui.Text(c, "这个词没有保存释义。").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextMuted)
				}
				if entry.Context != "" {
					ui.Row(c).FillWidth().AlignItems(ui.Stretch).Background(at.SurfaceSubtle).Children(func() {
						ui.Box(c).Width(inkRuleWidth).Background(at.AccentRing).Shrink(0)
						ui.Column(c).Grow(1).Gap(Space1).Padding(Space2, Space3).Children(func() {
							ui.Text(c, entry.Context).Font(fontUI).FontSize(FontControl).FontWeight(400).LineHeight(1.5).TextColor(at.TextSec).Wrap()
							if entry.ContextTranslation != "" {
								ui.Text(c, entry.ContextTranslation).Font(fontUI).FontSize(FontHelper).FontWeight(400).LineHeight(1.5).TextColor(at.TextMuted).Wrap()
							}
						})
					})
				}
				if entry.MemoryTips != "" {
					ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconInfo).Size(13, 13).TextColor(at.Accent)
						ui.Text(c, entry.MemoryTips).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextSec).Wrap()
					})
				}
				ui.Textf(c, "FSRS 间隔：1 %s · 2 %s · 3 %s · R 朗读", againLbl, hardLbl, goodLbl).
					Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted)
			})
		})

		if !revealed {
			if PrimaryButton(c, t, "显示答案").FillWidth().MaxWidth(580).Height(HeightControl).Clicked() {
				a.mu.Lock()
				a.vocabReviewRevealed = true
				a.mu.Unlock()
				a.settingsRefresh()
			}
		} else {
			ui.Row(c).FillWidth().MaxWidth(580).Gap(Space2).AlignItems(ui.Center).Children(func() {
				if SecondaryButton(c, t, fmt.Sprintf("1 忘记（%s）", againLbl)).Grow(1).Height(HeightControl).Clicked() {
					a.gradeVocabReview(reviewAgain)
				}
				if SecondaryButton(c, t, fmt.Sprintf("2 模糊（%s）", hardLbl)).Grow(1).Height(HeightControl).Clicked() {
					a.gradeVocabReview(reviewHard)
				}
				if PrimaryButton(c, t, fmt.Sprintf("3 记得（%s）", goodLbl)).Grow(1).Height(HeightControl).Clicked() {
					a.gradeVocabReview(reviewGood)
				}
			})
		}

		ui.Row(c).FillWidth().MaxWidth(580).AlignItems(ui.Center).Gap(Space2).Children(func() {
			if GhostButton(c, t, "结束本轮复习").Height(HeightCompact).Label("结束本轮复习").Clicked() {
				a.endVocabReview()
			}
			if hasUndo {
				if GhostButton(c, t, "撤回上一词（Ctrl+Z）").Height(HeightCompact).Label("撤回上一词").Clicked() {
					a.undoVocabReview()
				}
			}
		})
	})
}

func (a *app) reviewSummary(c *ui.Context, t *ui.Theme) {
	a.mu.Lock()
	done := a.vocabReviewDone
	totalIDs := len(a.vocabReviewIDs)
	a.mu.Unlock()

	at := appTheme(t)
	ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(Space4).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(580).Gap(Space4).Children(func() {
			PageTitle(c, t, "复习完成", fmt.Sprintf("本轮复习了 %d 个词。到期的词会重新回到这里。", done))
			ui.Column(c).FillWidth().Padding(Space6, Space4).Gap(Space4).Background(at.SurfaceSubtle).Children(func() {
				ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					if done == 0 && totalIDs == 0 {
						ui.Text(c, "今天没有到期的生词。").Font(fontUI).FontSize(FontSection).FontWeight(400).TextColor(at.Text)
						ui.Text(c, "新保存的词会立即进入复习队列；已经复习过的词会按间隔回来。").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).Wrap()
					} else {
						ui.Box(c).Size(40, 40).Radius(RadiusTrack).Center().Background(at.SuccessSoft).Children(func() {
							ui.Icon(c, iconCheck).Size(20, 20).TextColor(at.Success)
						})
						ui.Text(c, "今天的词复习完了").Font(fontUI).FontSize(FontSection).FontWeight(400).TextColor(at.Text)
					}
					ui.Row(c).Gap(8).Children(func() {
						if SecondaryButton(c, t, "返回生词本").Height(HeightCompact).Clicked() {
							a.endVocabReview()
						}
						if SecondaryButton(c, t, "再来一轮").Height(HeightCompact).Clicked() {
							a.startVocabReview()
						}
					})
				})
			})
		})
	})
}
