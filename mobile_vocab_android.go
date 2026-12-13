//go:build android

package main

import (
	"fastDictionary/internal/offline"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

const (
	vocabSubHome    = "home"
	vocabSubPlan    = "plan"
	vocabSubScreen  = "screen"
	vocabSubLibrary = "library"
)

var (
	mobileVocabSubPage   = vocabSubHome
	mobileDashScroll     ui.ScrollState
	mobilePlanScroll     ui.ScrollState
	mobileScreenScroll   ui.ScrollState
	mobileLibScroll      ui.ScrollState
	mobileCardScroll     ui.ScrollState
	mobileSession        *StudySession
	mobileScreenItems    []ScreenWordItem
	mobileScreenSeen     map[string]struct{}
	mobileScreenBookID   string
	mobileScreenLastWord *ScreenWordItem
	mobileScreenShowDef  bool
	mobileScreenSkipped  int
	mobileLibQuery       string
	mobileLibLimit       = 40
	mobileLibConfirmDel  string
	mobileLibMsg         string
	mobileConfirmClear   bool
	mobileNewLimitOpts   = []int{10, 15, 20, 30, 50}
	mobileRevLimitOpts   = []int{30, 60, 100, 0}
)

func mobileLoadScreenBatch(planStore *StudyPlanStore, vocabStore *VocabularyStore, reset bool) {
	bookID := planStore.Get(time.Now()).ActiveBookID
	if reset || mobileScreenSeen == nil || mobileScreenBookID != bookID {
		mobileScreenSeen = make(map[string]struct{})
		mobileScreenBookID = bookID
		mobileScreenLastWord = nil
	} else {
		for _, it := range mobileScreenItems {
			mobileScreenSeen[strings.ToLower(strings.TrimSpace(it.Word))] = struct{}{}
		}
	}
	batch := planStore.NextScreenBatch(vocabStore, 30, mobileScreenSeen)
	if len(batch) == 0 && len(mobileScreenSeen) > 0 {
		mobileScreenSeen = make(map[string]struct{})
		batch = planStore.NextScreenBatch(vocabStore, 30, mobileScreenSeen)
	}
	mobileScreenItems = batch
}

func (a *app) renderMobileVocabView(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config) {
	if mobileSession != nil && mobileSession.Active {
		a.renderMobileStudySession(c, t, at)
		return
	}
	switch mobileVocabSubPage {
	case vocabSubPlan:
		a.renderMobileStudyPlanPage(c, t, at)
	case vocabSubScreen:
		a.renderMobileScreenPage(c, t, at)
	case vocabSubLibrary:
		a.renderMobileLibraryPage(c, t, at)
	default:
		a.renderMobileVocabDashboard(c, t, at)
	}
}

func (a *app) renderMobileVocabDashboard(c *ui.Context, t *ui.Theme, at AppTheme) {
	now := time.Now()
	planStore := GetStudyPlanStore()
	vocabStore := GetVocabularyStore()
	sum := planStore.TodaySummaryCached(vocabStore, now)
	todayTotal := sum.RemainingNew + sum.RemainingReview
	dictReady := offline.Ready()
	bookEntryCount := CountBookEntries(vocabStore)

	ui.Scroll(c).TrackScroll(&mobileDashScroll).FillWidth().FillHeight().Padding(14, 16, 28, 16).Children(func() {
		ui.Column(c).FillWidth().Gap(16).Children(func() {
			ui.Row(c).FillWidth().Padding(10, 14).Radius(14).Background(at.SurfaceSubtle).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).AlignItems(ui.Center).Gap(2).Children(func() {
					ui.Text(c, fmt.Sprintf("%d 天", sum.StreakDays)).Font(fontUI).FontSize(16).FontWeight(700).TextColor(at.Text)
					ui.Text(c, "连续打卡").Font(fontUI).FontSize(11.5).TextColor(at.TextMuted)
				})
				ui.Box(c).Width(1).Height(26).Background(at.BorderHairline)
				ui.Column(c).Grow(1).AlignItems(ui.Center).Gap(2).Children(func() {
					ui.Text(c, fmt.Sprintf("%d 词", sum.TodayNewDone+sum.TodayReviewDone)).Font(fontUI).FontSize(16).FontWeight(700).TextColor(at.Accent)
					ui.Text(c, "今日已背").Font(fontUI).FontSize(11.5).TextColor(at.TextMuted)
				})
				ui.Box(c).Width(1).Height(26).Background(at.BorderHairline)
				ui.Column(c).Grow(1).AlignItems(ui.Center).Gap(2).Children(func() {
					ui.Text(c, fmt.Sprintf("%d", sum.MasteredTotal)).Font(fontUI).FontSize(16).FontWeight(700).TextColor(at.Text)
					ui.Text(c, "已标熟").Font(fontUI).FontSize(11.5).TextColor(at.TextMuted)
				})
			})

			ui.Box(c).FillWidth().Padding(20, 18).Radius(18).Background(at.AccentSoft).Children(func() {
				ui.Column(c).FillWidth().Gap(14).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, sum.Book.Title).Font(fontUI).FontSize(16).FontWeight(700).TextColor(at.Text)
							meta := fmt.Sprintf("进度 %d / %d", sum.BookLearnedCount, sum.BookTotalCount)
							if sum.EstDaysRemaining > 0 {
								meta += fmt.Sprintf(" · 约 %d 天学完", sum.EstDaysRemaining)
							}
							ui.Text(c, meta).Font(fontUI).FontSize(12).TextColor(at.TextSec)
						})
						changeBtn := ui.ButtonBase(c).Key("mdash-changebook").Height(40).Padding(0, 14).Radius(16).
							Background(at.Surface).Center().Shrink(0)
						changeBtn.Children(func() {
							ui.Text(c, "换词书").Font(fontUI).FontSize(13).FontWeight(500).TextColor(at.Accent).SingleLine()
						})
						if changeBtn.Clicked() {
							mygo.Haptics.Light()
							mobileVocabSubPage = vocabSubPlan
							mobilePlanScroll.Y = 0
							a.settingsRefresh()
						}
					})

					pct := float32(0)
					if sum.BookTotalCount > 0 {
						pct = float32(sum.BookLearnedCount) / float32(sum.BookTotalCount)
						if pct > 1 {
							pct = 1
						}
					}
					ui.Row(c).FillWidth().Height(6).Radius(3).Background(at.Surface).Clip().Children(func() {
						if pct > 0.005 {
							ui.Box(c).Grow(pct).FillHeight().Radius(3).Background(at.Accent)
						}
						if rest := 1 - pct; rest > 0.005 {
							ui.Spacer(c).Grow(rest)
						}
					})

					ui.Row(c).FillWidth().Gap(12).Children(func() {
						ui.Column(c).Grow(1).Padding(12, 14).Radius(12).Background(at.Surface).Gap(2).Children(func() {
							ui.Text(c, "今日新词").Font(fontUI).FontSize(12).TextColor(at.TextMuted)
							ui.Text(c, fmt.Sprintf("%d", sum.RemainingNew)).Font(fontUI).FontSize(26).FontWeight(700).TextColor(at.Text)
						})
						ui.Column(c).Grow(1).Padding(12, 14).Radius(12).Background(at.Surface).Gap(2).Children(func() {
							ui.Text(c, "今日复习").Font(fontUI).FontSize(12).TextColor(at.TextMuted)
							ui.Text(c, fmt.Sprintf("%d", sum.RemainingReview)).Font(fontUI).FontSize(26).FontWeight(700).TextColor(at.Accent)
						})
					})

					waitingDict := !dictReady && sum.RemainingReview == 0
					btnDisabled := todayTotal == 0 || waitingDict
					btnText := fmt.Sprintf("开始学习（共 %d 词）", todayTotal)
					if waitingDict {
						btnText = "离线词典索引准备中…"
					} else if todayTotal == 0 {
						btnText = "今日计划已完成"
					}
					if PrimaryButton(c, t, btnText, btnDisabled).FillWidth().Height(50).Radius(14).Clicked() {
						mygo.Haptics.Light()
						mobileSession = StartStudySession(planStore, vocabStore, time.Now())
						mobileCardScroll.Y = 0
						a.settingsRefresh()
					}
				})
			})

			ui.Row(c).FillWidth().Gap(10).Children(func() {
				a.renderMobileDashAction(c, at, "plan", "学习计划", fmt.Sprintf("新%d / 复%d", sum.DailyNewLimit, sum.DailyReviewLimit), func() {
					mobileVocabSubPage = vocabSubPlan
					mobilePlanScroll.Y = 0
					a.settingsRefresh()
				})
				a.renderMobileDashAction(c, at, "screen", "快速筛词", "批量标熟", func() {
					mobileLoadScreenBatch(planStore, vocabStore, true)
					mobileScreenSkipped = 0
					mobileVocabSubPage = vocabSubScreen
					mobileScreenScroll.Y = 0
					a.settingsRefresh()
				})
				a.renderMobileDashAction(c, at, "lib", "词库管理", fmt.Sprintf("%d 词", sum.VocabTotalCount), func() {
					mobileConfirmClear = false
					mobileLibConfirmDel = ""
					mobileLibMsg = ""
					mobileLibLimit = 40
					mobileVocabSubPage = vocabSubLibrary
					mobileLibScroll.Y = 0
					a.settingsRefresh()
				})
			})

			if bookEntryCount > 0 {
				ui.Box(c).FillWidth().Padding(12, 14).Radius(12).Background(at.SurfaceSubtle).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Text(c, fmt.Sprintf("生词本内含 %d 个词书导入词，可在词库管理中一键清理并保留手动收藏", bookEntryCount)).
							Font(fontUI).FontSize(12.5).TextColor(at.TextSec).Grow(1).Wrap()
						goLib := ui.ButtonBase(c).Key("mdash-clean").Height(40).Padding(0, 12).Radius(16).
							Background(at.Surface).Center().Shrink(0)
						goLib.Children(func() {
							ui.Text(c, "去清理").Font(fontUI).FontSize(12.5).TextColor(at.Accent).SingleLine()
						})
						if goLib.Clicked() {
							mygo.Haptics.Light()
							mobileConfirmClear = false
							mobileLibConfirmDel = ""
							mobileLibMsg = ""
							mobileLibLimit = 40
							mobileVocabSubPage = vocabSubLibrary
							mobileLibScroll.Y = 0
							a.settingsRefresh()
						}
					})
				})
			}
		})
	})
}

func (a *app) renderMobileDashAction(c *ui.Context, at AppTheme, key, title, sub string, onClick func()) {
	b := ui.ButtonBase(c).Key("mdash-"+key).Grow(1).Padding(14, 10).Radius(14).
		Background(at.SurfaceSubtle).Border(1, at.BorderSubtle).Center()
	b.Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Text(c, title).Font(fontUI).FontSize(14).FontWeight(600).TextColor(at.Text).SingleLine()
			ui.Text(c, sub).Font(fontUI).FontSize(11.5).TextColor(at.TextMuted).SingleLine()
		})
	})
	if b.Clicked() {
		mygo.Haptics.Light()
		onClick()
	}
}

func (a *app) renderMobileStudySession(c *ui.Context, t *ui.Theme, at AppTheme) {
	sess := mobileSession
	if sess == nil || !sess.Active {
		return
	}
	planStore := GetStudyPlanStore()
	vocabStore := GetVocabularyStore()
	now := time.Now()
	plan := planStore.Get(now)

	if sess.Finished() {
		ui.Column(c).FillWidth().FillHeight().Padding(32, 24).AlignItems(ui.Center).Justify(ui.Center).Gap(18).Children(func() {
			ui.Text(c, "本轮学习完成").Font(fontUI).FontSize(28).FontWeight(700).TextColor(at.Text)
			ui.Text(c, fmt.Sprintf("完成新词 %d 个，复习 %d 个。FSRS 已为你排好下次遗忘临界点。", sess.DoneNew, sess.DoneReview)).
				Font(fontUI).FontSize(14.5).TextColor(at.TextSec).Wrap()
			if PrimaryButton(c, t, "返回背词首页").FillWidth().Height(50).Radius(14).Clicked() {
				mygo.Haptics.Light()
				stopMobileSpeak()
				mobileSession = nil
				a.settingsRefresh()
			}
		})
		return
	}

	card, ok := sess.Current()
	if !ok {
		return
	}

	spokenKey := fmt.Sprintf("%s#%d#%d", card.Word, sess.DoneNew+sess.DoneReview, card.WrongCount)
	if plan.AutoSpeak && sess.LastSpokenKey != spokenKey {
		sess.LastSpokenKey = spokenKey
		mobileSpeakWord(card.Word, mobilePreferUS)
	}

	againLbl, hardLbl, goodLbl := previewReviewIntervals(card.Entry, now)
	againLbl = "本轮重现"
	if card.IsNew || card.WrongCount > 0 {
		hardLbl = "本轮再考"
	}

	totalCards := sess.TotalNew + sess.TotalReview
	doneCards := sess.DoneNew + sess.DoneReview
	pct := float32(0)
	if totalCards > 0 {
		pct = float32(doneCards) / float32(totalCards)
		if pct > 1 {
			pct = 1
		}
	}

	ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
		ui.Row(c).FillWidth().Height(54).Padding(0, 10).AlignItems(ui.Center).Gap(6).Children(func() {
			exitBtn := ui.ButtonBase(c).Key("msess-exit").Height(44).Padding(0, 10).Radius(10).Center().Shrink(0)
			exitBtn.Children(func() {
				ui.Text(c, "← 退出").Font(fontUI).FontSize(14).TextColor(at.TextSec).SingleLine()
			})
			if exitBtn.Clicked() {
				mygo.Haptics.Light()
				stopMobileSpeak()
				mobileSession = nil
				a.settingsRefresh()
			}

			ui.Spacer(c).Grow(1)
			ui.Text(c, fmt.Sprintf("新 %d/%d · 复 %d/%d", sess.DoneNew, sess.TotalNew, sess.DoneReview, sess.TotalReview)).
				Font(fontUI).FontSize(12.5).FontWeight(600).TextColor(at.Text).SingleLine().Shrink(0)
			ui.Spacer(c).Grow(1)

			if sess.CanUndo() {
				undoBtn := ui.ButtonBase(c).Key("msess-undo").Height(44).Padding(0, 8).Radius(10).Center().Shrink(0)
				undoBtn.Children(func() {
					ui.Text(c, "撤销").Font(fontUI).FontSize(13).TextColor(at.Accent).SingleLine()
				})
				if undoBtn.Clicked() && mobileSession == sess {
					mygo.Haptics.Light()
					sess.Undo(planStore, vocabStore, time.Now())
					mobileCardScroll.Y = 0
					a.settingsRefresh()
				}
			}

			muteLbl := "自动读"
			if !plan.AutoSpeak {
				muteLbl = "已静音"
			}
			muteBtn := ui.ButtonBase(c).Key("msess-mute").Height(38).Padding(0, 10).Radius(14).
				Background(at.SurfaceSubtle).Center().Shrink(0)
			muteBtn.Children(func() {
				ui.Text(c, muteLbl).Font(fontUI).FontSize(12).TextColor(at.TextSec).SingleLine()
			})
			if muteBtn.Clicked() {
				mygo.Haptics.Light()
				nextAuto := !plan.AutoSpeak
				planStore.Update(time.Now(), func(p *StudyPlan) {
					p.AutoSpeak = nextAuto
				})
				a.settingsRefresh()
			}
		})

		ui.Row(c).FillWidth().Height(3).Background(at.SurfaceSubtle).Clip().Children(func() {
			if pct > 0.005 {
				ui.Box(c).Grow(pct).FillHeight().Background(at.Accent)
			}
			if rest := 1 - pct; rest > 0.005 {
				ui.Spacer(c).Grow(rest)
			}
		})

		ui.Scroll(c).TrackScroll(&mobileCardScroll).FillWidth().Grow(1).Padding(22, 22, 16, 22).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
				badge := card.SourceTag
				if card.Requeued {
					badge = "本轮重现巩固"
				}
				if badge != "" {
					ui.Box(c).Padding(4, 12).Radius(12).Background(at.SurfaceSubtle).Children(func() {
						ui.Text(c, badge).Font(fontUI).FontSize(11.5).TextColor(at.TextMuted).SingleLine()
					})
				}

				wordTap := ui.ButtonBase(c).Key("msess-word-tap").FillWidth().Padding(10, 8).Radius(14).Center()
				wordTap.Children(func() {
					ui.Column(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, card.Word).Font(fontHeadword).FontSize(36).FontWeight(700).TextColor(at.Text).Wrap()
						if card.Phonetic != "" {
							ui.Text(c, "/"+strings.Trim(card.Phonetic, "/")+"/").Font(fontUI).FontSize(16).TextColor(at.TextMuted)
						}
					})
				})
				if wordTap.Clicked() && mobileSession == sess {
					mygo.Haptics.Light()
					sess.Revealed = !sess.Revealed
					a.settingsRefresh()
				}

				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					speakLbl := "美音"
					if !mobilePreferUS {
						speakLbl = "英音"
					}
					speakBtn := ui.ButtonBase(c).Key("msess-speak").Height(44).Padding(0, 16).Radius(16).
						Background(at.SurfaceSubtle).Center()
					speakBtn.Children(func() {
						ui.Text(c, speakLbl).Font(fontUI).FontSize(13).TextColor(at.Accent).SingleLine()
					})
					if speakBtn.Clicked() {
						mygo.Haptics.Light()
						mobileSpeakWord(card.Word, mobilePreferUS)
					}

					revLbl := "查看释义"
					if sess.Revealed {
						revLbl = "隐藏释义"
					}
					revBtn := ui.ButtonBase(c).Key("msess-reveal").Height(44).Padding(0, 16).Radius(16).
						Background(at.AccentSoft).Center()
					revBtn.Children(func() {
						ui.Text(c, revLbl).Font(fontUI).FontSize(13).FontWeight(500).TextColor(at.Accent).SingleLine()
					})
					if revBtn.Clicked() && mobileSession == sess {
						mygo.Haptics.Light()
						sess.Revealed = !sess.Revealed
						a.settingsRefresh()
					}

					easyBtn := ui.ButtonBase(c).Key("msess-master").Height(44).Padding(0, 14).Radius(16).
						Background(at.SurfaceSubtle).Center()
					easyBtn.Children(func() {
						ui.Text(c, "太简单").Font(fontUI).FontSize(13).TextColor(at.TextSec).SingleLine()
					})
					if easyBtn.Clicked() && mobileSession == sess {
						mygo.Haptics.Light()
						sess.MarkMastered(planStore, vocabStore, time.Now())
						mobileCardScroll.Y = 0
						a.settingsRefresh()
					}
				})

				if card.Context != "" {
					ui.Box(c).FillWidth().Padding(12, 16).Radius(12).Background(at.SurfaceSubtle).Children(func() {
						ui.Text(c, card.Context).Font(fontUI).FontSize(14).LineHeight(1.5).TextColor(at.TextSec).Wrap()
					})
				}

				if sess.Revealed {
					ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
					ui.Column(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						if card.Definition != "" {
							ui.Text(c, card.Definition).Font(fontUI).FontSize(17.5).FontWeight(500).LineHeight(1.6).TextColor(at.Text).Wrap()
						}
						if card.MemoryTips != "" {
							ui.Text(c, card.MemoryTips).Font(fontUI).FontSize(13).LineHeight(1.5).TextColor(at.TextMuted).Wrap()
						}
					})
				} else {
					ui.Text(c, "点击单词或「查看释义」核对答案").Font(fontUI).FontSize(12.5).TextColor(at.TextMuted)
				}
			})
		})

		ui.Box(c).FillWidth().Padding(12, 16, 20, 16).Children(func() {
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				a.renderSessionGradeBtn(c, sess, "不认识", againLbl, t.Danger, t.Danger.Alpha(0.12), reviewAgain, planStore, vocabStore)
				a.renderSessionGradeBtn(c, sess, "模糊", hardLbl, at.Text, at.SurfaceSubtle, reviewHard, planStore, vocabStore)
				a.renderSessionGradeBtn(c, sess, "认识", goodLbl, at.Accent, at.AccentSoft, reviewGood, planStore, vocabStore)
			})
		})
	})
}

func (a *app) renderSessionGradeBtn(c *ui.Context, sess *StudySession, title, sub string, fg, bg ui.Color, grade reviewGrade, planStore *StudyPlanStore, vocabStore *VocabularyStore) {
	b := ui.ButtonBase(c).Key("msgrade-" + grade.String()).Grow(1).Height(62).Radius(16).Background(bg).Center()
	b.Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(3).Children(func() {
			ui.Text(c, title).Font(fontUI).FontSize(16).FontWeight(600).TextColor(fg).SingleLine()
			ui.Text(c, sub).Font(fontUI).FontSize(11.5).TextColor(fg.Alpha(0.8)).SingleLine()
		})
	})
	if b.Clicked() && mobileSession == sess {
		mygo.Haptics.Light()
		sess.Grade(grade, planStore, vocabStore, time.Now())
		mobileCardScroll.Y = 0
		a.settingsRefresh()
	}
}

func (a *app) renderMobileStudyPlanPage(c *ui.Context, t *ui.Theme, at AppTheme) {
	planStore := GetStudyPlanStore()
	now := time.Now()
	plan := planStore.Get(now)

	ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
		a.renderVocabSubHeader(c, at, "学习计划与词书")

		ui.Scroll(c).TrackScroll(&mobilePlanScroll).FillWidth().Grow(1).Padding(14, 0, 28, 0).Children(func() {
			ui.Column(c).FillWidth().Gap(20).Children(func() {
				mobile.Section(c, "每日学习配额", func() {
					ui.Column(c).FillWidth().Padding(12, 16, 14, 16).Gap(12).Children(func() {
						ui.Column(c).FillWidth().Gap(6).Children(func() {
							ui.Text(c, "每日新词数").Font(fontUI).FontSize(13).TextColor(at.TextSec)
							ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
								for _, n := range mobileNewLimitOpts {
									active := plan.DailyNewLimit == n
									b := ui.ButtonBase(c).Key(fmt.Sprintf("mplan-new-%d", n)).Height(44).Padding(0, 14).Radius(18).Center()
									fg := at.TextSec
									if active {
										b.Background(at.AccentSoft)
										fg = at.Accent
									} else {
										b.Background(at.SurfaceSubtle)
									}
									b.Children(func() {
										ui.Text(c, fmt.Sprintf("%d 词", n)).Font(fontUI).FontSize(13).FontWeight(600).TextColor(fg).SingleLine()
									})
									if b.Clicked() && !active {
										mygo.Haptics.Light()
										val := n
										planStore.Update(time.Now(), func(p *StudyPlan) { p.DailyNewLimit = val })
										a.settingsRefresh()
									}
								}
							})
						})

						ui.Column(c).FillWidth().Gap(6).Children(func() {
							ui.Text(c, "每日复习上限").Font(fontUI).FontSize(13).TextColor(at.TextSec)
							ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
								for _, n := range mobileRevLimitOpts {
									active := plan.DailyReviewLimit == n
									lbl := fmt.Sprintf("%d 词", n)
									if n == 0 {
										lbl = "不限"
									}
									b := ui.ButtonBase(c).Key(fmt.Sprintf("mplan-rev-%d", n)).Height(44).Padding(0, 14).Radius(18).Center()
									fg := at.TextSec
									if active {
										b.Background(at.AccentSoft)
										fg = at.Accent
									} else {
										b.Background(at.SurfaceSubtle)
									}
									b.Children(func() {
										ui.Text(c, lbl).Font(fontUI).FontSize(13).FontWeight(600).TextColor(fg).SingleLine()
									})
									if b.Clicked() && !active {
										mygo.Haptics.Light()
										val := n
										planStore.Update(time.Now(), func(p *StudyPlan) { p.DailyReviewLimit = val })
										a.settingsRefresh()
									}
								}
							})
						})
					})

					autoSpeak := plan.AutoSpeak
					mobile.ListRow(c, mobile.RowOptions{
						Title:    "翻卡自动发音",
						Subtitle: "切到新单词时自动朗读（按设置中的默认口音）",
						Trailing: func() {
							if mobile.Switch(c, &autoSpeak).Changed() {
								val := autoSpeak
								planStore.Update(time.Now(), func(p *StudyPlan) { p.AutoSpeak = val })
							}
						},
					})
				})

				mobile.Section(c, "选择当前主攻词书（切换不会撑爆生词本）", func() {
					for _, bk := range AllStudyBooks {
						book := bk
						active := plan.ActiveBookID == book.ID
						row := mobile.ListRow(c, mobile.RowOptions{
							Title:    book.Title,
							Subtitle: book.Desc,
							Trailing: func() {
								if active {
									ui.Box(c).Padding(4, 10).Radius(12).Background(at.AccentSoft).Children(func() {
										ui.Text(c, "当前").Font(fontUI).FontSize(12).FontWeight(600).TextColor(at.Accent).SingleLine()
									})
								}
							},
						}).Key("mplan-book-" + book.ID)
						if row.Clicked() && !active {
							mygo.Haptics.Light()
							planStore.Update(time.Now(), func(p *StudyPlan) { p.ActiveBookID = book.ID })
							a.settingsRefresh()
						}
					}
				})
			})
		})
	})
}

func (a *app) renderMobileScreenPage(c *ui.Context, t *ui.Theme, at AppTheme) {
	planStore := GetStudyPlanStore()
	vocabStore := GetVocabularyStore()
	dictReady := offline.Ready()

	ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
		ui.Row(c).FillWidth().Height(54).Padding(0, 12).AlignItems(ui.Center).Gap(8).Children(func() {
			back := ui.ButtonBase(c).Key("mscr-back").Height(44).Padding(0, 10).Radius(10).Center().Shrink(0)
			back.Children(func() {
				ui.Text(c, "← 返回").Font(fontUI).FontSize(14).TextColor(at.TextSec).SingleLine()
			})
			if back.Clicked() {
				mygo.Haptics.Light()
				mobileVocabSubPage = vocabSubHome
				mobileScreenScroll.Y = 0
				a.settingsRefresh()
			}
			ui.Text(c, "快速筛词").Font(fontUI).FontSize(15).FontWeight(600).TextColor(at.Text).Grow(1).SingleLine()
			if mobileScreenLastWord != nil {
				undoBtn := ui.ButtonBase(c).Key("mscr-undo").Height(40).Padding(0, 10).Radius(14).
					Background(at.SurfaceSubtle).Center().Shrink(0)
				undoBtn.Children(func() {
					ui.Text(c, "撤销上词").Font(fontUI).FontSize(12).TextColor(at.TextSec).SingleLine()
				})
				if undoBtn.Clicked() {
					mygo.Haptics.Light()
					last := *mobileScreenLastWord
					planStore.UnmarkMastered(last.Word)
					if mobileScreenSkipped > 0 {
						mobileScreenSkipped--
					}
					mobileScreenItems = append([]ScreenWordItem{last}, mobileScreenItems...)
					mobileScreenLastWord = nil
					a.settingsRefresh()
				}
			}
			defLbl := "显释义"
			if mobileScreenShowDef {
				defLbl = "隐释义"
			}
			toggleDef := ui.ButtonBase(c).Key("mscr-def").Height(40).Padding(0, 12).Radius(14).
				Background(at.SurfaceSubtle).Center().Shrink(0)
			toggleDef.Children(func() {
				ui.Text(c, defLbl).Font(fontUI).FontSize(12.5).TextColor(at.Accent).SingleLine()
			})
			if toggleDef.Clicked() {
				mygo.Haptics.Light()
				mobileScreenShowDef = !mobileScreenShowDef
				a.settingsRefresh()
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

		removeIdx := -1
		ui.Scroll(c).TrackScroll(&mobileScreenScroll).FillWidth().Grow(1).Padding(8, 0, 20, 0).Children(func() {
			if !dictReady {
				ui.Box(c).FillWidth().Padding(36, 20).Center().Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Spinner(c).Size(16, 16).TextColor(at.Accent)
						ui.Text(c, "离线词典索引准备中，就绪后自动可筛词…").Font(fontUI).FontSize(14).TextColor(at.TextMuted).Wrap()
					})
				})
				return
			}
			if len(mobileScreenItems) == 0 {
				ui.Box(c).FillWidth().Padding(36, 20).Center().Children(func() {
					ui.Text(c, "当前批次已筛完，点击下方「换下一批」继续").Font(fontUI).FontSize(14).TextColor(at.TextMuted).Wrap()
				})
				return
			}
			ui.Column(c).FillWidth().Dividers(0.5, at.BorderHairline).Children(func() {
				for i, item := range mobileScreenItems {
					it := item
					idx := i
					sub := ""
					if mobileScreenShowDef {
						sub = it.Definition
					} else if it.Phonetic != "" {
						sub = "/" + it.Phonetic + "/"
					}
					row := mobile.ListRow(c, mobile.RowOptions{
						Title:    it.Word,
						Subtitle: sub,
						Trailing: func() {
							ui.Box(c).Padding(4, 10).Radius(12).Background(at.AccentSoft).Children(func() {
								ui.Text(c, "标熟").Font(fontUI).FontSize(12).TextColor(at.Accent).SingleLine()
							})
						},
					}).Key(fmt.Sprintf("mscr-%d-%s", idx, it.Word))
					if row.Clicked() {
						mygo.Haptics.Light()
						planStore.MarkMastered(it.Word, time.Now())
						mobileScreenSkipped++
						savedLast := it
						mobileScreenLastWord = &savedLast
						removeIdx = idx
					}
				}
			})
		})
		if removeIdx >= 0 && removeIdx < len(mobileScreenItems) {
			mobileScreenItems = append(mobileScreenItems[:removeIdx], mobileScreenItems[removeIdx+1:]...)
			a.settingsRefresh()
		}

		ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
		ui.Row(c).FillWidth().Padding(10, 16, 14, 16).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, fmt.Sprintf("本次已标熟跳过 %d 词", mobileScreenSkipped)).Font(fontUI).FontSize(13).TextColor(at.TextSec).Grow(1)
			if PrimaryButton(c, t, "换下一批", !dictReady).Height(44).Padding(0, 18).Radius(12).Clicked() {
				mygo.Haptics.Light()
				mobileLoadScreenBatch(planStore, vocabStore, false)
				mobileScreenScroll.Y = 0
				a.settingsRefresh()
			}
		})
	})
}

func (a *app) renderMobileLibraryPage(c *ui.Context, t *ui.Theme, at AppTheme) {
	vocabStore := GetVocabularyStore()
	allEntries := vocabStore.List()
	q := strings.ToLower(strings.TrimSpace(mobileLibQuery))
	var filtered []VocabularyEntry
	if q == "" {
		filtered = allEntries
	} else {
		for _, e := range allEntries {
			if strings.Contains(strings.ToLower(e.Term), q) || strings.Contains(strings.ToLower(e.Definition), q) {
				filtered = append(filtered, e)
			}
		}
	}

	ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
		a.renderVocabSubHeader(c, at, fmt.Sprintf("词库管理（共 %d 词）", len(allEntries)))

		ui.Scroll(c).TrackScroll(&mobileLibScroll).FillWidth().Grow(1).Padding(12, 16, 28, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				ui.Row(c).FillWidth().Height(44).Radius(12).Background(at.SurfaceSubtle).
					Border(1, at.BorderSubtle).Padding(0, 12).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Icon(c, iconSearch).Size(15, 15).TextColor(at.TextMuted)
					ti := ui.TextInput(c, &mobileLibQuery).Grow(1).Height(40).
						BorderWidth(0).Background(ui.Transparent).FocusRing(false).
						FontSize(14).Placeholder("搜索已收录单词或释义")
					if ti.Changed() {
						mobileLibLimit = 40
						mobileLibConfirmDel = ""
					}
					if mobileLibQuery != "" {
						clr := ui.ButtonBase(c).Key("mlib-q-clr").Size(34, 34).Radius(17).Center()
						clr.Children(func() {
							ui.Text(c, "×").Font(fontUI).FontSize(16).TextColor(at.TextMuted)
						})
						if clr.Clicked() {
							mobileLibQuery = ""
							mobileLibLimit = 40
							a.settingsRefresh()
						}
					}
				})

				ui.Row(c).FillWidth().Gap(8).Children(func() {
					if SecondaryButton(c, t, "清理词书词（保留划词）").Grow(1).Height(44).Radius(12).Clicked() {
						mygo.Haptics.Light()
						n := ClearBookEntriesKeepManual(vocabStore)
						mobileConfirmClear = false
						mobileLibConfirmDel = ""
						mobileLibMsg = fmt.Sprintf("已清理 %d 个词书导入词，手动划词收藏已保留", n)
						a.settingsRefresh()
					}
					clrLbl := "清空全部"
					clrFg := at.TextSec
					clrBg := at.SurfaceSubtle
					if mobileConfirmClear {
						clrLbl = "再点确认清空"
						clrFg = t.Danger
						clrBg = t.Danger.Alpha(0.12)
					}
					clrBtn := ui.ButtonBase(c).Key("mlib-clear-all").Height(44).Padding(0, 14).Radius(12).
						Background(clrBg).Center().Shrink(0)
					clrBtn.Children(func() {
						ui.Text(c, clrLbl).Font(fontUI).FontSize(13).FontWeight(500).TextColor(clrFg).SingleLine()
					})
					if clrBtn.Clicked() {
						mygo.Haptics.Light()
						if mobileConfirmClear {
							_ = vocabStore.Clear()
							mobileConfirmClear = false
							mobileLibConfirmDel = ""
							mobileLibMsg = "已清空全部生词本记录"
						} else {
							mobileConfirmClear = true
						}
						a.settingsRefresh()
					}
				})

				if mobileLibMsg != "" {
					ui.Text(c, mobileLibMsg).Font(fontUI).FontSize(12.5).TextColor(at.Accent).Wrap()
				}

				if len(filtered) == 0 {
					ui.Box(c).FillWidth().Padding(32, 16).Center().Children(func() {
						msg := "生词本目前为空。查词收藏或开始背词后会自动记录在这里。"
						if q != "" {
							msg = "未找到匹配词条"
						}
						ui.Text(c, msg).Font(fontUI).FontSize(13.5).TextColor(at.TextMuted).Wrap()
					})
					return
				}

				limit := mobileLibLimit
				if limit <= 0 {
					limit = 40
				}
				if limit > len(filtered) {
					limit = len(filtered)
				}
				mobile.Section(c, fmt.Sprintf("词条列表（展示 %d / %d）", limit, len(filtered)), func() {
					for i := 0; i < limit; i++ {
						e := filtered[i]
						id := e.ID
						term := e.Term
						confirming := mobileLibConfirmDel == id
						row := mobile.ListRow(c, mobile.RowOptions{
							Title:    e.Term,
							Subtitle: e.Definition,
							Trailing: func() {
								delBg := at.SurfaceSubtle
								delFg := at.TextSec
								delLbl := "删"
								if confirming {
									delBg = t.Danger.Alpha(0.14)
									delFg = t.Danger
									delLbl = "确认删"
								}
								del := ui.ButtonBase(c).Key("mlib-del-"+id).Height(36).Padding(0, 12).Radius(14).
									Background(delBg).Center()
								del.Children(func() {
									ui.Text(c, delLbl).Font(fontUI).FontSize(12).FontWeight(500).TextColor(delFg).SingleLine()
								})
								if del.Clicked() {
									mygo.Haptics.Light()
									if confirming {
										vocabStore.Delete(id)
										mobileLibConfirmDel = ""
									} else {
										mobileLibConfirmDel = id
									}
									a.settingsRefresh()
								}
							},
						}).Key("mlib-row-" + id)
						if row.Clicked() {
							mygo.Haptics.Light()
							mobileLibConfirmDel = ""
							a.mu.Lock()
							a.home.dictQuery = term
							a.mu.Unlock()
							a.page = "home"
							a.openMobileDictWord(term)
							a.settingsRefresh()
						}
					}
				})

				if limit < len(filtered) {
					if SecondaryButton(c, t, fmt.Sprintf("加载更多（剩余 %d 词）", len(filtered)-limit)).FillWidth().Height(44).Radius(12).Clicked() {
						mygo.Haptics.Light()
						mobileLibLimit += 40
						a.settingsRefresh()
					}
				}
			})
		})
	})
}

func (a *app) renderVocabSubHeader(c *ui.Context, at AppTheme, title string) {
	ui.Row(c).FillWidth().Height(54).Padding(0, 12).AlignItems(ui.Center).Gap(8).Children(func() {
		back := ui.ButtonBase(c).Key("mvsub-back").Height(44).Padding(0, 10).Radius(10).Center().Shrink(0)
		back.Children(func() {
			ui.Text(c, "← 返回").Font(fontUI).FontSize(14).TextColor(at.TextSec).SingleLine()
		})
		if back.Clicked() {
			mygo.Haptics.Light()
			mobileVocabSubPage = vocabSubHome
			a.settingsRefresh()
		}
		ui.Text(c, title).Font(fontUI).FontSize(16).FontWeight(600).TextColor(at.Text).SingleLine()
	})
	ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
}
