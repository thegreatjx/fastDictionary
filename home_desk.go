package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type deskDayActivity struct {
	Date  time.Time
	Count int
}

func computeDeskPulse14(now time.Time, vocab []VocabularyEntry, notes []NotebookEntry) (days []deskDayActivity, todayCount int) {
	y, m, d := now.Date()
	loc := now.Location()
	todayStart := time.Date(y, m, d, 0, 0, 0, 0, loc)
	days = make([]deskDayActivity, 14)
	for i := 0; i < 14; i++ {
		days[i] = deskDayActivity{Date: todayStart.AddDate(0, 0, i-13)}
	}
	bump := func(ts time.Time) {
		if ts.IsZero() {
			return
		}
		ty, tm, td := ts.In(loc).Date()
		dayStart := time.Date(ty, tm, td, 0, 0, 0, 0, loc)
		diff := int(dayStart.Sub(days[0].Date).Hours() / 24)
		if diff >= 0 && diff < 14 {
			days[diff].Count++
		}
	}
	for _, e := range vocab {
		bump(e.CreatedAt)
	}
	for _, n := range notes {
		bump(n.CreatedAt)
	}
	return days, days[13].Count
}

func (a *app) renderHomeRecentRow(c *ui.Context, t *ui.Theme, at AppTheme, h homeState) {
	vocabStore := GetVocabularyStore()
	recent := h.recent
	if len(recent) == 0 {
		entries := vocabStore.Filter("all", "")
		for i := 0; i < len(entries) && i < 5; i++ {
			term := strings.TrimSpace(entries[i].Term)
			if term != "" && len([]rune(term)) <= 30 {
				recent = append(recent, term)
			}
		}
	}
	if len(recent) == 0 {
		return
	}
	ui.Row(c).FillWidth().Wrap().Justify(ui.Center).AlignItems(ui.Center).Gap(Space2).Children(func() {
		for _, item := range recent {
			term := item
			b := ui.ButtonBase(c).Height(24).Radius(12).Padding(0, Space3).
				Background(ui.Transparent).Border(1, at.BorderSubtle).Center()
			if b.Hovered() {
				b.Background(at.SurfaceHover).Border(1, at.BorderHover)
			}
			b.Children(func() {
				ui.Text(c, TruncateEllipsis(term, 22)).Font(fontUI).FontSize(FontMicro).TextColor(at.TextSec).SingleLine()
			})
			if b.Clicked() {
				a.home.input = term
				a.homeSubmit(term)
			}
		}
	})
}

func (a *app) renderHomeStudyDesk(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, h homeState) {
	ui.Row(c).FillWidth().Gap(Space8).AlignItems(ui.Stretch).Children(func() {
		a.renderDeskWordCard(c, t, at, cfg, h)
		a.renderDeskPulseCard(c, t, at, cfg)
	})
}

func (a *app) pickDeskWord(now time.Time) (entry VocabularyEntry, dueCount int, mode string, hasEntry bool) {
	vocabStore := GetVocabularyStore()
	due := vocabStore.DueEntries(now)
	dueCount = len(due)
	if len(due) > 0 {
		idx := a.home.deskWordOffset % len(due)
		if idx < 0 {
			idx += len(due)
		}
		return due[idx], dueCount, "due", true
	}
	words := vocabStore.Filter("words", "")
	if len(words) > 0 {
		idx := a.home.deskWordOffset % len(words)
		if idx < 0 {
			idx += len(words)
		}
		return words[idx], 0, "history", true
	}
	return VocabularyEntry{
		Term:         "serendipity",
		Phonetic:     "/ˌser.ənˈdɪp.ə.ti/",
		PartOfSpeech: "n.",
		Definition:   "意外发现珍奇事物的运气；机缘凑巧",
		Context:      "Finding this quiet little bookshop was pure serendipity.",
		Difficulty:   "GRE",
	}, 0, "starter", false
}

func (a *app) renderDeskWordCard(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, h homeState) {
	now := time.Now()
	entry, dueCount, mode, hasReal := a.pickDeskWord(now)

	eyebrow := "精选引导词"
	switch mode {
	case "due":
		eyebrow = fmt.Sprintf("今日待复习 %d 词", dueCount)
	case "history":
		eyebrow = "生词本回顾"
	}

	parchmentBg := at.Canvas.Mix(at.Surface, 0.35)
	var watermark string
	for _, r := range strings.TrimSpace(entry.Term) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			watermark = strings.ToUpper(string(r))
			break
		}
	}
	ui.Box(c).Grow(1.55).Radius(RadiusWindow).Background(parchmentBg).
		Border(1, at.BorderSubtle).Padding(Space6, Space6).Clip().Children(func() {
		if watermark != "" {
			ui.Text(c, watermark).Absolute().Right(18).Top(6).
				Font(fontHeadword).FontSize(112).FontWeight(700).
				TextColor(at.Text.Alpha(0.055)).SingleLine()
		}
		ui.Column(c).FillWidth().FillHeight().Gap(Space3).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(at.Accent).Shrink(0)
				ui.Text(c, eyebrow).Font(fontUI).FontSize(FontHelper).FontWeight(600).
					TextColor(at.TextSec).SingleLine().Grow(1)
				if hasReal {
					btnNext := ui.ButtonBase(c).Height(22).Radius(RadiusXS).Padding(0, 6).
						Background(ui.Transparent).Center()
					if btnNext.Hovered() {
						btnNext.Background(at.SurfaceHover)
					}
					btnNext.Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
							ui.Icon(c, iconRefresh).Size(12, 12).TextColor(at.TextMuted)
							ui.Text(c, "换一词").Font(fontUI).FontSize(FontMicro).TextColor(at.TextMuted).SingleLine()
						})
					})
					if btnNext.Clicked() {
						a.mu.Lock()
						a.home.deskWordOffset++
						a.home.deskMaskDef = false
						a.mu.Unlock()
						a.settingsRefresh()
					}
				}
				if dueCount > 0 {
					btnReview := ui.ButtonBase(c).Height(22).Radius(RadiusXS).Padding(0, 6).
						Background(ui.Transparent).Center()
					if btnReview.Hovered() {
						btnReview.Background(at.SurfaceHover)
					}
					btnReview.Children(func() {
						ui.Text(c, "去复习 →").Font(fontUI).FontSize(FontMicro).FontWeight(500).
							TextColor(at.Accent).SingleLine()
					})
					if btnReview.Clicked() {
						a.page = "vocabulary"
						a.startVocabReview()
					}
				}
			})

			ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(Space2).Children(func() {
				ui.Text(c, entry.Term).Font(fontHeadword).FontSize(30).FontWeight(600).
					TextColor(at.Text).SingleLine()
				if ph := strings.TrimSpace(entry.Phonetic); ph != "" {
					ui.Text(c, ph).Font(fontIPA).FontSize(FontHelper).TextColor(at.TextSec).SingleLine()
				}
				btnSpeak := IconButton(c, t, iconSpeak, "朗读发音").Size(24, 24)
				if btnSpeak.Clicked() {
					PlaySpeechLang(entry.Term, a.speechLang(), false)
				}
				if diff := strings.TrimSpace(entry.Difficulty); diff != "" {
					ui.Box(c).Padding(1, 6).Radius(RadiusXS).Background(at.SurfaceHover).Children(func() {
						ui.Text(c, diff).Font(fontMono).FontSize(10).FontWeight(600).
							TextColor(at.TextMuted).SingleLine()
					})
				}
			})

			defText := strings.TrimSpace(entry.Definition)
			if pos := strings.TrimSpace(entry.PartOfSpeech); pos != "" && defText != "" && !strings.HasPrefix(defText, pos) {
				defText = pos + " " + defText
			}
			if defText != "" {
				maskBtn := ui.ButtonBase(c).FillWidth().Radius(RadiusSM).Padding(Space2, Space2+2).
					Justify(ui.Start).AlignItems(ui.Start)
				if h.deskMaskDef {
					maskBtn.Background(at.SurfaceHover)
				} else if maskBtn.Hovered() {
					maskBtn.Background(at.Text.Alpha(0.03))
				} else {
					maskBtn.Background(ui.Transparent)
				}
				maskBtn.Tooltip("点击切换回忆自测遮罩").Children(func() {
					if h.deskMaskDef {
						ui.Text(c, "点击显示释义（回忆自测）").Font(fontUI).FontSize(FontControl).
							TextColor(at.TextMuted).SingleLine()
					} else {
						ui.Text(c, TruncateEllipsis(defText, 84)).Font(fontUI).FontSize(FontControl).
							LineHeight(1.5).TextColor(at.Text).Wrap()
					}
				})
				if maskBtn.Clicked() {
					a.mu.Lock()
					a.home.deskMaskDef = !a.home.deskMaskDef
					a.mu.Unlock()
					a.settingsRefresh()
				}
			}

			if ex := strings.TrimSpace(entry.Context); ex != "" {
				ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(Space2 + 2).Children(func() {
					ui.Box(c).Width(2).Radius(1).Background(at.Accent).Shrink(0)
					ui.Text(c, TruncateEllipsis(ex, 110)).Font(fontUI).FontSize(FontHelper).
						LineHeight(1.55).TextColor(at.TextSec).Wrap().Grow(1)
				})
			}

			ui.Spacer(c).Grow(1)

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
				meta := "示例词条 · 点击试查"
				if hasReal {
					if entry.ReviewCount > 0 {
						meta = fmt.Sprintf("已复习 %d 次", entry.ReviewCount)
					} else {
						meta = "新收录词条"
					}
				}
				ui.Text(c, meta).Font(fontMono).FontFeatures("tnum").FontSize(FontMicro).
					TextColor(at.TextMuted).SingleLine().Grow(1)
				if SecondaryButton(c, t, "查看详解").Height(HeightCompact).Clicked() {
					a.home.tab = "translate"
					a.home.input = entry.Term
					a.homeSubmit(entry.Term)
				}
				if hasReal && entry.ID != "" {
					if PrimaryButton(c, t, "已记牢 ✓").Height(HeightCompact).Clicked() {
						GetVocabularyStore().ApplyReview(entry.ID, reviewGood, time.Now())
						a.mu.Lock()
						a.home.deskWordOffset++
						a.home.deskMaskDef = false
						a.mu.Unlock()
						a.settingsRefresh()
					}
				}
			})
		})
	})
}

func (a *app) renderDeskPulseCard(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config) {
	vocabStore := GetVocabularyStore()
	notebookStore := GetNotebookStore()
	now := time.Now()
	allVocab := vocabStore.List()
	allNotes := notebookStore.Filter("all", "")
	days, todayCount := computeDeskPulse14(now, allVocab, allNotes)
	dueCount := vocabStore.DueCount(now)
	grammarNotes := notebookStore.Filter("grammar", "")

	ui.Box(c).Grow(1.0).Padding(Space2, 0, Space2, Space2).Children(func() {
		ui.Column(c).FillWidth().FillHeight().Gap(Space4).Children(func() {
			ui.Column(c).FillWidth().Gap(Space2).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "14 天伴读轨迹").Font(fontUI).FontSize(FontHelper).FontWeight(600).
						TextColor(at.Text).SingleLine().Grow(1)
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					for i, d := range days {
						var alpha float32
						switch {
						case d.Count == 0:
							alpha = 0.10
						case d.Count <= 2:
							alpha = 0.32
						case d.Count <= 5:
							alpha = 0.62
						default:
							alpha = 0.94
						}
						cell := ui.Box(c).Size(12, 12).Radius(6).
							Background(at.Accent.Alpha(alpha)).
							Tooltip(fmt.Sprintf("%d月%d日 · 收录 %d 条", int(d.Date.Month()), d.Date.Day(), d.Count))
						if i == len(days)-1 {
							cell.Border(1, at.Accent)
						}
					}
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
					ui.Text(c, fmt.Sprintf("%d", todayCount)).Font(fontHeadword).FontSize(18).FontWeight(600).TextColor(at.Text).SingleLine()
					ui.Text(c, "/").Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted).SingleLine()
					ui.Text(c, fmt.Sprintf("%d", len(allVocab))).Font(fontHeadword).FontSize(18).FontWeight(600).TextColor(at.Text).SingleLine()
					ui.Text(c, "/").Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted).SingleLine()
					ui.Text(c, fmt.Sprintf("%d", dueCount)).Font(fontHeadword).FontSize(18).FontWeight(600).TextColor(at.Accent).SingleLine()
					ui.Text(c, "今日 · 生词 · 待复习").Font(fontUI).FontSize(FontMicro).TextColor(at.TextMuted).SingleLine()
				})
			})

			ui.Box(c).FillWidth().Height(1).Background(at.BorderSubtle)

			ui.Column(c).FillWidth().Grow(1).Gap(Space2).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "最近句法便笺").Font(fontUI).FontSize(FontHelper).FontWeight(600).
						TextColor(at.TextSec).SingleLine().Grow(1)
					btnAll := ui.ButtonBase(c).Height(20).Radius(RadiusXS).Padding(0, 4).Background(ui.Transparent)
					if btnAll.Hovered() {
						btnAll.Background(at.SurfaceHover)
					}
					btnAll.Children(func() {
						ui.Text(c, "→").Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted)
					})
					if btnAll.Clicked() {
						a.page = "notebook"
						a.settingsRefresh()
					}
				})

				if len(grammarNotes) > 0 {
					latest := grammarNotes[0]
					noteBtn := ui.ButtonBase(c).FillWidth().Radius(RadiusSM).Padding(Space2, Space2).
						Justify(ui.Start).AlignItems(ui.Start).Background(ui.Transparent)
					if noteBtn.Hovered() {
						noteBtn.Background(at.SurfaceHover)
					}
					noteBtn.Children(func() {
						ui.Column(c).FillWidth().Gap(Space1).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(Space2).Children(func() {
								ui.Box(c).Width(2).Radius(1).Background(at.Accent.Alpha(0.45)).Shrink(0)
								ui.Text(c, TruncateEllipsis(strings.TrimSpace(latest.Source), 86)).
									Font(fontUI).FontSize(FontHelper).LineHeight(1.5).TextColor(at.Text).Wrap().Grow(1)
							})
							if tr := strings.TrimSpace(latest.Translation); tr != "" {
								ui.Text(c, TruncateEllipsis(tr, 48)).Font(fontUI).FontSize(FontMicro).
									TextColor(at.TextMuted).SingleLine()
							}
						})
					})
					if noteBtn.Clicked() {
						a.notebookExpandedID = latest.ID
						a.page = "notebook"
						a.settingsRefresh()
					}
				} else {
					sample := "Although the initial experiment succeeded, several edge cases remain to be verified."
					sampleBtn := ui.ButtonBase(c).FillWidth().Radius(RadiusSM).Padding(Space2, Space2).
						Justify(ui.Start).AlignItems(ui.Start).Background(ui.Transparent)
					if sampleBtn.Hovered() {
						sampleBtn.Background(at.SurfaceHover)
					}
					sampleBtn.Children(func() {
						ui.Column(c).FillWidth().Gap(Space1).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(Space2).Children(func() {
								ui.Box(c).Width(2).Radius(1).Background(at.Accent.Alpha(0.45)).Shrink(0)
								ui.Text(c, sample).Font(fontUI).FontSize(FontHelper).LineHeight(1.5).
									TextColor(at.TextSec).Wrap().Grow(1)
							})
							ui.Text(c, "点击体验手绘句法拆解 →").Font(fontUI).FontSize(FontMicro).
								FontWeight(500).TextColor(at.Accent).SingleLine()
						})
					})
					if sampleBtn.Clicked() {
						a.home.tab = "grammar"
						a.home.input = sample
						a.homeSubmit(sample)
					}
				}
			})
		})
	})
}
