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
	mobileLibMsg         string
	mobileLibIsErr       bool
	mobileLibUndoEntry   *VocabularyEntry
	mobileLibUndoUntil   time.Time
	mobileClearSheetOpen bool
	mobileClearSheetMode string // "all" or "book"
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

func (a *app) renderMobileVocabView(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, bottomInset float32) {
	if mobileSession != nil && mobileSession.Active {
		a.renderMobileStudySession(c, t, at, bottomInset)
		return
	}
	switch mobileVocabSubPage {
	case vocabSubPlan:
		a.renderMobileStudyPlanPage(c, t, at, bottomInset)
	case vocabSubScreen:
		a.renderMobileScreenPage(c, t, at, bottomInset)
	case vocabSubLibrary:
		a.renderMobileLibraryPage(c, t, at, bottomInset)
	default:
		a.renderMobileVocabDashboard(c, t, at, bottomInset)
	}
}

func (a *app) renderMobileVocabDashboard(c *ui.Context, t *ui.Theme, at AppTheme, bottomInset float32) {
	now := time.Now()
	planStore := GetStudyPlanStore()
	vocabStore := GetVocabularyStore()
	sum := planStore.TodaySummaryCached(vocabStore, now)
	todayTotal := sum.RemainingNew + sum.RemainingReview
	dictReady, dictErr := offline.LoadStatus()
	dictReadyOk := dictReady && offline.Count() > 0
	bookEntryCount := CountBookEntries(vocabStore)
	padBottom := bottomInset + 28

	ui.Scroll(c).TrackScroll(&mobileDashScroll).FillWidth().FillHeight().Padding(14, 16, padBottom, 16).Children(func() {
		ui.Column(c).FillWidth().Gap(16).Children(func() {
			// Avoid showing three stacked zeros for first-time empty users
			if sum.VocabTotalCount == 0 && sum.BookTotalCount == 0 && sum.TodayNewDone == 0 && sum.TodayReviewDone == 0 {
				ui.Column(c).FillWidth().Padding(24, 0).Gap(12).Children(func() {
					ui.Text(c, "生词本还没有内容").Font(fontUI).FontSize(FontPageTitle).FontWeight(600).TextColor(at.Text)
					ui.Text(c, "查词详情页点击「+ 生词本」收藏，或选择一本词书开始每日复习。").
						Font(fontUI).FontSize(FontBody).FontWeight(400).LineHeight(1.55).TextColor(at.TextSec).Wrap()
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						if PrimaryButton(c, t, "选择词书").Grow(1).Height(mobileTouchTarget).Radius(RadiusSM).Clicked() {
							mygo.Haptics.Light()
							mobileVocabSubPage = vocabSubPlan
							mobilePlanScroll.Y = 0
							a.settingsRefresh()
						}
						if SecondaryButton(c, t, "去查词收藏").Grow(1).Height(mobileTouchTarget).Radius(RadiusSM).Clicked() {
							mygo.Haptics.Light()
							a.page = "home"
							a.settingsRefresh()
						}
					})
				})
				return
			}

			ui.Row(c).FillWidth().Padding(12, 14).Radius(RadiusTrack).Background(at.SurfaceSubtle).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).AlignItems(ui.Center).Gap(2).Children(func() {
					ui.Text(c, fmt.Sprintf("%d 天", sum.StreakDays)).Font(fontUI).FontFeatures("tnum").FontSize(FontSection).FontWeight(600).TextColor(at.Text)
					ui.Text(c, "连续打卡").Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.TextMuted)
				})
				ui.Box(c).Width(1).Height(28).Background(at.BorderHairline)
				ui.Column(c).Grow(1).AlignItems(ui.Center).Gap(2).Children(func() {
					ui.Text(c, fmt.Sprintf("%d 词", sum.TodayNewDone+sum.TodayReviewDone)).Font(fontUI).FontFeatures("tnum").FontSize(FontSection).FontWeight(600).TextColor(at.Accent)
					ui.Text(c, "今日已背").Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.TextMuted)
				})
				ui.Box(c).Width(1).Height(28).Background(at.BorderHairline)
				ui.Column(c).Grow(1).AlignItems(ui.Center).Gap(2).Children(func() {
					ui.Text(c, fmt.Sprintf("%d", sum.MasteredTotal)).Font(fontUI).FontFeatures("tnum").FontSize(FontSection).FontWeight(600).TextColor(at.Text)
					ui.Text(c, "已标熟").Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.TextMuted)
				})
			})

			// Active book panel: soft wash + left 3px accent bar, NO nested rounded bordered cards inside
			ui.Row(c).FillWidth().AlignItems(ui.Stretch).Background(at.AccentSoft).Padding(16, 16).Gap(12).Children(func() {
				ui.Box(c).Width(3).Background(at.Accent)
				ui.Column(c).Grow(1).Gap(12).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, sum.Book.Title).Font(fontUI).FontSize(FontSection).FontWeight(600).TextColor(at.Text)
							meta := fmt.Sprintf("进度 %d / %d", sum.BookLearnedCount, sum.BookTotalCount)
							if sum.EstDaysRemaining > 0 {
								meta += fmt.Sprintf(" · 约 %d 天学完", sum.EstDaysRemaining)
							}
							ui.Text(c, meta).Font(fontUI).FontFeatures("tnum").FontSize(FontHelper).FontWeight(400).TextColor(at.TextSec)
						})
						changeBtn := ui.ButtonBase(c).Key("mdash-changebook").Height(mobileTouchTarget).Padding(0, 14).
							Radius(RadiusSM).Background(at.Surface).Center().Shrink(0).Role(ui.RoleButton).Label("换词书")
						changeBtn.Children(func() {
							ui.Text(c, "换词书").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Accent).SingleLine()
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
					ui.Row(c).FillWidth().Height(6).Radius(RadiusXS).Background(at.Surface).Clip().Children(func() {
						if pct > 0.005 {
							ui.Box(c).Grow(pct).FillHeight().Background(at.Accent)
						}
						if rest := 1 - pct; rest > 0.005 {
							ui.Spacer(c).Grow(rest)
						}
					})

					ui.Row(c).FillWidth().Gap(16).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "今日新词").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted)
							ui.Text(c, fmt.Sprintf("%d", sum.RemainingNew)).Font(fontUI).FontFeatures("tnum").FontSize(FontPageTitle).FontWeight(600).TextColor(at.Text)
						})
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "今日复习").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted)
							ui.Text(c, fmt.Sprintf("%d", sum.RemainingReview)).Font(fontUI).FontFeatures("tnum").FontSize(FontPageTitle).FontWeight(600).TextColor(at.Accent)
						})
					})

					waitingDict := !dictReadyOk && sum.RemainingReview == 0
					btnDisabled := todayTotal == 0 || waitingDict
					btnText := fmt.Sprintf("开始学习（共 %d 词）", todayTotal)
					if waitingDict {
						btnText = mobileOfflineStatusText(dictReady, dictErr, offline.Count())
					} else if todayTotal == 0 {
						btnText = "今日计划已完成"
					}
					if PrimaryButton(c, t, btnText, btnDisabled).FillWidth().Height(mobileTouchTarget).Radius(RadiusSM).Clicked() {
						mygo.Haptics.Light()
						mobileSession = StartStudySession(planStore, vocabStore, time.Now())
						mobileCardScroll.Y = 0
						a.settingsRefresh()
					}
				})
			})

			ui.Row(c).FillWidth().Gap(8).Children(func() {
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
					mobileClearSheetOpen = false
					mobileLibMsg = ""
					mobileLibIsErr = false
					mobileLibLimit = 40
					mobileVocabSubPage = vocabSubLibrary
					mobileLibScroll.Y = 0
					a.settingsRefresh()
				})
			})

			if bookEntryCount > 0 {
				ui.Row(c).FillWidth().Padding(10, 12).Background(at.SurfaceSubtle).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, fmt.Sprintf("含 %d 个词书导入词，可在词库管理清理", bookEntryCount)).
						Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextSec).Grow(1).Wrap()
					goLib := ui.ButtonBase(c).Key("mdash-clean").Height(mobileTouchTarget).Padding(0, 14).
						Radius(RadiusSM).Background(at.Surface).Center().Shrink(0).Role(ui.RoleButton).Label("去清理")
					goLib.Children(func() {
						ui.Text(c, "去清理").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Accent).SingleLine()
					})
					if goLib.Clicked() {
						mygo.Haptics.Light()
						mobileClearSheetOpen = false
						mobileLibMsg = ""
						mobileLibIsErr = false
						mobileLibLimit = 40
						mobileVocabSubPage = vocabSubLibrary
						mobileLibScroll.Y = 0
						a.settingsRefresh()
					}
				})
			}
		})
	})
}

func (a *app) renderMobileDashAction(c *ui.Context, at AppTheme, key, title, sub string, onClick func()) {
	b := ui.ButtonBase(c).Key("mdash-"+key).Grow(1).MinHeight(60).Padding(10, 8).Radius(RadiusSM).
		Background(at.SurfaceSubtle).Center().Role(ui.RoleButton).Label(title + " " + sub)
	if b.Pressed() {
		b.Background(at.SurfacePress)
	}
	b.Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(3).Children(func() {
			ui.Text(c, title).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).SingleLine()
			ui.Text(c, sub).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.TextMuted).SingleLine()
		})
	})
	if b.Clicked() {
		mygo.Haptics.Light()
		onClick()
	}
}

func (a *app) renderMobileStudySession(c *ui.Context, t *ui.Theme, at AppTheme, bottomInset float32) {
	sess := mobileSession
	if sess == nil || !sess.Active {
		return
	}
	planStore := GetStudyPlanStore()
	vocabStore := GetVocabularyStore()
	now := time.Now()
	plan := planStore.Get(now)

	if sess.Finished() {
		ui.Column(c).FillWidth().FillHeight().Padding(32, 24, bottomInset+24, 24).AlignItems(ui.Center).Justify(ui.Center).Gap(16).Children(func() {
			ui.Text(c, "本轮学习完成").Font(fontUI).FontSize(FontPageTitle).FontWeight(600).TextColor(at.Text)
			ui.Text(c, fmt.Sprintf("完成新词 %d 个，复习 %d 个，已排好下次复习时间。", sess.DoneNew, sess.DoneReview)).
				Font(fontUI).FontSize(FontBody).FontWeight(400).LineHeight(1.55).TextColor(at.TextSec).Wrap()
			if PrimaryButton(c, t, "返回生词首页").FillWidth().Height(mobileTouchTarget).Radius(RadiusSM).Clicked() {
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
		ui.Row(c).FillWidth().Height(54).Padding(0, 8).AlignItems(ui.Center).Gap(4).Children(func() {
			exitBtn := ui.ButtonBase(c).Key("msess-exit").Height(mobileTouchTarget).Padding(0, 12).
				Radius(RadiusSM).Center().Shrink(0).Role(ui.RoleButton).Label("退出学习")
			exitBtn.Children(func() {
				ui.Text(c, "← 退出").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec).SingleLine()
			})
			if exitBtn.Clicked() {
				mygo.Haptics.Light()
				stopMobileSpeak()
				mobileSession = nil
				a.settingsRefresh()
			}

			ui.Spacer(c).Grow(1)
			ui.Text(c, fmt.Sprintf("新 %d/%d · 复 %d/%d", sess.DoneNew, sess.TotalNew, sess.DoneReview, sess.TotalReview)).
				Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextSec).SingleLine().Shrink(0)
			ui.Spacer(c).Grow(1)

			if sess.CanUndo() {
				undoBtn := ui.ButtonBase(c).Key("msess-undo").Height(mobileTouchTarget).Padding(0, 10).
					Radius(RadiusSM).Center().Shrink(0).Role(ui.RoleButton).Label("撤销")
				undoBtn.Children(func() {
					ui.Text(c, "撤销").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Accent).SingleLine()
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
			muteBtn := ui.ButtonBase(c).Key("msess-mute").Height(mobileTouchTarget).Padding(0, 12).
				Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Shrink(0).Role(ui.RoleButton).Label(muteLbl)
			muteBtn.Children(func() {
				ui.Text(c, muteLbl).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextSec).SingleLine()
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

		// Flashcard container — NO nested ButtonBase wrapping speak/reveal buttons!
		ui.Scroll(c).TrackScroll(&mobileCardScroll).FillWidth().Grow(1).Padding(24, 20, 16, 20).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
				badge := card.SourceTag
				if card.Requeued {
					badge = "本轮重现巩固"
				}
				if badge != "" {
					ui.Box(c).Padding(2, 10).Radius(RadiusXS).Background(at.SurfaceSubtle).Children(func() {
						ui.Text(c, badge).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.TextMuted).SingleLine()
					})
				}

				ui.Text(c, card.Word).Font(fontHeadword).FontSize(FontWordHead).FontWeight(700).
					LineHeight(1.15).LetterSpacing(headwordTracking(card.Word, TrackWordHead)).
					TextColor(at.Text).Wrap()

				if card.Phonetic != "" {
					phonBtn := ui.ButtonBase(c).Key("msess-phon").MinHeight(mobileTouchTarget).Padding(0, 12).
						Background(ui.Transparent).Center().Role(ui.RoleButton).Label("点击音标朗读")
					phonBtn.Children(func() {
						ui.Text(c, "/"+strings.Trim(card.Phonetic, "/")+"/").Font(fontIPA).FontSize(FontIPASize).FontWeight(400).TextColor(at.TextMuted)
					})
					if phonBtn.Clicked() {
						mygo.Haptics.Light()
						mobileSpeakWord(card.Word, mobilePreferUS)
					}
				}

				if card.Context != "" {
					ui.Row(c).FillWidth().AlignItems(ui.Stretch).Background(at.SurfaceSubtle).Padding(10, 12).Gap(10).Children(func() {
						ui.Box(c).Width(3).Background(at.BorderCtrl)
						ui.Text(c, card.Context).Font(fontUI).FontSize(FontBody).FontWeight(400).LineHeight(1.55).TextColor(at.TextSec).Grow(1).Wrap()
					})
				}

				if sess.Revealed {
					ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						if card.Definition != "" {
							renderMobileExplainLine(c, at, card.Definition)
						}
						if card.MemoryTips != "" {
							ui.Text(c, card.MemoryTips).Font(fontUI).FontSize(FontControl).FontWeight(400).LineHeight(1.5).TextColor(at.TextMuted).Wrap()
						}
					})
				} else {
					ui.Text(c, "回想词义后点击下方「查看释义」").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted)
				}
			})
		})

		// Independent card action row (each button >= 48dp)
		ui.Row(c).FillWidth().Padding(8, 16, 4, 16).Gap(8).Children(func() {
			speakLbl := "美音"
			if !mobilePreferUS {
				speakLbl = "英音"
			}
			speakBtn := ui.ButtonBase(c).Key("msess-speak").Height(mobileTouchTarget).Padding(0, 14).
				Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Role(ui.RoleButton).Label("朗读" + speakLbl)
			speakBtn.Children(func() {
				ui.Text(c, speakLbl).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).SingleLine()
			})
			if speakBtn.Clicked() {
				mygo.Haptics.Light()
				mobileSpeakWord(card.Word, mobilePreferUS)
			}

			revLbl := "查看释义"
			if sess.Revealed {
				revLbl = "隐藏释义"
			}
			revBtn := ui.ButtonBase(c).Key("msess-reveal").Grow(1).Height(mobileTouchTarget).
				Radius(RadiusSM).Background(at.AccentSoft).Center().Role(ui.RoleButton).Label(revLbl)
			revBtn.Children(func() {
				ui.Text(c, revLbl).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Accent).SingleLine()
			})
			if revBtn.Clicked() && mobileSession == sess {
				mygo.Haptics.Light()
				sess.Revealed = !sess.Revealed
				a.settingsRefresh()
			}

			easyBtn := ui.ButtonBase(c).Key("msess-master").Height(mobileTouchTarget).Padding(0, 14).
				Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Role(ui.RoleButton).Label("太简单标熟")
			easyBtn.Children(func() {
				ui.Text(c, "太简单").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec).SingleLine()
			})
			if easyBtn.Clicked() && mobileSession == sess {
				mygo.Haptics.Light()
				sess.MarkMastered(planStore, vocabStore, time.Now())
				mobileCardScroll.Y = 0
				a.settingsRefresh()
			}
		})

		// Rating buttons
		padBottom := bottomInset + 16
		ui.Box(c).FillWidth().Padding(8, 16, padBottom, 16).Children(func() {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				a.renderSessionGradeBtn(c, sess, "不认识", againLbl, at.Danger, at.DangerHoverBg, reviewAgain, planStore, vocabStore)
				a.renderSessionGradeBtn(c, sess, "模糊", hardLbl, at.Text, at.SurfaceSubtle, reviewHard, planStore, vocabStore)
				a.renderSessionGradeBtn(c, sess, "认识", goodLbl, at.Accent, at.AccentSoft, reviewGood, planStore, vocabStore)
			})
		})
	})
}

func (a *app) renderSessionGradeBtn(c *ui.Context, sess *StudySession, title, sub string, fg, bg ui.Color, grade reviewGrade, planStore *StudyPlanStore, vocabStore *VocabularyStore) {
	b := ui.ButtonBase(c).Key("msgrade-" + grade.String()).Grow(1).Height(60).Radius(RadiusSM).
		Background(bg).Center().Role(ui.RoleButton).Label(title + " " + sub)
	b.Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(2).Children(func() {
			ui.Text(c, title).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(fg).SingleLine()
			ui.Text(c, sub).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(fg).SingleLine()
		})
	})
	if b.Clicked() && mobileSession == sess {
		mygo.Haptics.Light()
		sess.Grade(grade, planStore, vocabStore, time.Now())
		mobileCardScroll.Y = 0
		a.settingsRefresh()
	}
}

func (a *app) renderMobileStudyPlanPage(c *ui.Context, t *ui.Theme, at AppTheme, bottomInset float32) {
	planStore := GetStudyPlanStore()
	now := time.Now()
	plan := planStore.Get(now)
	padBottom := bottomInset + 28

	ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
		a.renderVocabSubHeader(c, at, "学习计划与词书")

		ui.Scroll(c).TrackScroll(&mobilePlanScroll).FillWidth().Grow(1).Padding(14, 0, padBottom, 0).Children(func() {
			ui.Column(c).FillWidth().Gap(20).Children(func() {
				mobile.Section(c, "每日学习配额", func() {
					ui.Column(c).FillWidth().Padding(12, 16, 14, 16).Gap(12).Children(func() {
						ui.Column(c).FillWidth().Gap(6).Children(func() {
							ui.Text(c, "每日新词数").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec)
							ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
								for _, n := range mobileNewLimitOpts {
									active := plan.DailyNewLimit == n
									b := ui.ButtonBase(c).Key(fmt.Sprintf("mplan-new-%d", n)).Height(mobileTouchTarget).Padding(0, 14).
										Radius(RadiusSM).Center().Role(ui.RoleButton).Label(fmt.Sprintf("每日%d词", n))
									fg := at.TextSec
									if active {
										b.Background(at.AccentSoft).Border(1, at.AccentRing)
										fg = at.Accent
									} else {
										b.Background(at.SurfaceSubtle)
									}
									b.Children(func() {
										ui.Text(c, fmt.Sprintf("%d 词", n)).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(fg).SingleLine()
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
							ui.Text(c, "每日复习上限").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec)
							ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
								for _, n := range mobileRevLimitOpts {
									active := plan.DailyReviewLimit == n
									lbl := fmt.Sprintf("%d 词", n)
									if n == 0 {
										lbl = "不限"
									}
									b := ui.ButtonBase(c).Key(fmt.Sprintf("mplan-rev-%d", n)).Height(mobileTouchTarget).Padding(0, 14).
										Radius(RadiusSM).Center().Role(ui.RoleButton).Label("复习上限" + lbl)
									fg := at.TextSec
									if active {
										b.Background(at.AccentSoft).Border(1, at.AccentRing)
										fg = at.Accent
									} else {
										b.Background(at.SurfaceSubtle)
									}
									b.Children(func() {
										ui.Text(c, lbl).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(fg).SingleLine()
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
					ui.Row(c).FillWidth().MinHeight(56).Padding(8, 16).AlignItems(ui.Center).Gap(12).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "翻卡自动发音").Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Text)
							ui.Text(c, "切到新单词时按设置口音自动朗读").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted)
						})
						if mobile.Switch(c, &autoSpeak).Changed() {
							val := autoSpeak
							planStore.Update(time.Now(), func(p *StudyPlan) { p.AutoSpeak = val })
						}
					})
				})

				mobile.Section(c, "选择当前主攻词书", func() {
					for _, bk := range AllStudyBooks {
						book := bk
						active := plan.ActiveBookID == book.ID
						row := ui.ButtonBase(c).Key("mplan-book-"+book.ID).FillWidth().MinHeight(56).Padding(10, 16).
							Background(at.Surface).Role(ui.RoleButton).Label(book.Title)
						if active {
							row.Background(at.AccentSoft)
						} else if row.Pressed() {
							row.Background(at.SurfacePress)
						}
						row.Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
								ui.Column(c).Grow(1).Gap(2).Children(func() {
									ui.Text(c, book.Title).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Text)
									ui.Text(c, book.Desc).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).Wrap()
								})
								if active {
									ui.Box(c).Padding(2, 8).Radius(RadiusXS).Background(at.Surface).Shrink(0).Children(func() {
										ui.Text(c, "当前").Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.Accent).SingleLine()
									})
								}
							})
						})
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

func (a *app) renderMobileScreenPage(c *ui.Context, t *ui.Theme, at AppTheme, bottomInset float32) {
	planStore := GetStudyPlanStore()
	vocabStore := GetVocabularyStore()
	dictReady, dictErr := offline.LoadStatus()
	dictReadyOk := dictReady && offline.Count() > 0

	ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
		ui.Row(c).FillWidth().Height(54).Padding(0, 8).AlignItems(ui.Center).Gap(4).Children(func() {
			back := ui.ButtonBase(c).Key("mscr-back").Height(mobileTouchTarget).Padding(0, 12).
				Radius(RadiusSM).Center().Shrink(0).Role(ui.RoleButton).Label("返回")
			back.Children(func() {
				ui.Text(c, "← 返回").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec).SingleLine()
			})
			if back.Clicked() {
				mygo.Haptics.Light()
				mobileVocabSubPage = vocabSubHome
				mobileScreenScroll.Y = 0
				a.settingsRefresh()
			}
			ui.Text(c, "快速筛词").Font(fontUI).FontSize(FontSection).FontWeight(600).TextColor(at.Text).Grow(1).SingleLine()
			if mobileScreenLastWord != nil {
				undoBtn := ui.ButtonBase(c).Key("mscr-undo").Height(mobileTouchTarget).Padding(0, 12).
					Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Shrink(0).Role(ui.RoleButton).Label("撤销上词")
				undoBtn.Children(func() {
					ui.Text(c, "撤销上词").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextSec).SingleLine()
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
			toggleDef := ui.ButtonBase(c).Key("mscr-def").Height(mobileTouchTarget).Padding(0, 12).
				Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Shrink(0).Role(ui.RoleButton).Label(defLbl)
			toggleDef.Children(func() {
				ui.Text(c, defLbl).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.Accent).SingleLine()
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
			if !dictReadyOk {
				_, isLoading, text := mobileOfflineBannerState(dictReady, dictErr, offline.Count())
				ui.Box(c).FillWidth().Padding(36, 20).Center().Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						if isLoading {
							ui.Spinner(c).Size(16, 16).TextColor(at.Accent)
						}
						ui.Text(c, text).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.TextSec).Wrap()
					})
				})
				return
			}
			if len(mobileScreenItems) == 0 {
				ui.Box(c).FillWidth().Padding(36, 20).Center().Children(func() {
					ui.Text(c, "当前批次已筛完，点击下方「换下一批」继续").Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.TextMuted).Wrap()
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
					row := ui.ButtonBase(c).Key(fmt.Sprintf("mscr-%d-%s", idx, it.Word)).FillWidth().MinHeight(56).
						Padding(10, 16).Background(at.Surface).Role(ui.RoleButton).Label(it.Word + " 标熟")
					if row.Pressed() {
						row.Background(at.SurfacePress)
					}
					row.Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, it.Word).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Text).SingleLine()
								if sub != "" {
									ui.Text(c, sub).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec).SingleLine()
								}
							})
							ui.Box(c).Padding(2, 10).Radius(RadiusXS).Background(at.AccentSoft).Shrink(0).Children(func() {
								ui.Text(c, "标熟").Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.Accent).SingleLine()
							})
						})
					})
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
		padBottom := bottomInset + 12
		ui.Row(c).FillWidth().Padding(10, 16, padBottom, 16).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, fmt.Sprintf("本次已标熟 %d 词", mobileScreenSkipped)).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec).Grow(1)
			if PrimaryButton(c, t, "换下一批", !dictReadyOk).Height(mobileTouchTarget).Padding(0, 18).Radius(RadiusSM).Clicked() {
				mygo.Haptics.Light()
				mobileLoadScreenBatch(planStore, vocabStore, false)
				mobileScreenScroll.Y = 0
				a.settingsRefresh()
			}
		})
	})
}

func (a *app) renderMobileLibraryPage(c *ui.Context, t *ui.Theme, at AppTheme, bottomInset float32) {
	vocabStore := GetVocabularyStore()
	allEntries := vocabStore.List()
	bookCount := CountBookEntries(vocabStore)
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

	showUndo := mobileLibUndoEntry != nil && time.Now().Before(mobileLibUndoUntil)
	if !showUndo && mobileLibUndoEntry != nil {
		mobileLibUndoEntry = nil
	}

	padBottom := bottomInset + 28
	ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
		a.renderVocabSubHeader(c, at, fmt.Sprintf("词库管理（共 %d 词）", len(allEntries)))

		ui.Scroll(c).TrackScroll(&mobileLibScroll).FillWidth().Grow(1).Padding(12, 16, padBottom, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				ui.Row(c).FillWidth().Height(mobileTouchTarget).Radius(RadiusSM).Background(at.SurfaceSubtle).
					Border(1, at.BorderSubtle).Padding(0, 4, 0, 12).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, iconSearch).Size(15, 15).TextColor(at.TextMuted)
					ti := ui.TextInput(c, &mobileLibQuery).Grow(1).Height(mobileTouchTarget).
						BorderWidth(0).Background(ui.Transparent).FocusRing(false).
						FontSize(FontBody).Placeholder("搜索已收录单词或释义")
					if ti.Changed() {
						mobileLibLimit = 40
					}
					if mobileLibQuery != "" {
						clr := ui.ButtonBase(c).Key("mlib-q-clr").Size(mobileTouchTarget, mobileTouchTarget).
							Radius(RadiusSM).Center().Role(ui.RoleButton).Label("清空搜索")
						clr.Children(func() {
							ui.Icon(c, iconClose).Size(16, 16).TextColor(at.TextMuted)
						})
						if clr.Clicked() {
							mobileLibQuery = ""
							mobileLibLimit = 40
							a.settingsRefresh()
						}
					}
				})

				ui.Row(c).FillWidth().Gap(8).Children(func() {
					if SecondaryButton(c, t, "清理词书词").Grow(1).Height(mobileTouchTarget).Radius(RadiusSM).
						Label("清理词书导入词").Clicked() {
						mygo.Haptics.Light()
						if bookCount == 0 {
							mobileLibMsg = "当前没有可清理的词书导入词"
							mobileLibIsErr = false
						} else {
							mobileClearSheetMode = "book"
							mobileClearSheetOpen = true
						}
						a.settingsRefresh()
					}
					clrBtn := ui.ButtonBase(c).Key("mlib-clear-all").Height(mobileTouchTarget).Padding(0, 16).
						Radius(RadiusSM).Background(at.DangerHoverBg).Center().Shrink(0).
						Role(ui.RoleButton).Label("清空全部生词")
					clrBtn.Children(func() {
						ui.Text(c, "清空全部").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Danger).SingleLine()
					})
					if clrBtn.Clicked() {
						mygo.Haptics.Light()
						if len(allEntries) == 0 {
							mobileLibMsg = "生词本已为空"
							mobileLibIsErr = false
						} else {
							mobileClearSheetMode = "all"
							mobileClearSheetOpen = true
						}
						a.settingsRefresh()
					}
				})

				if showUndo && mobileLibUndoEntry != nil {
					undoEntry := *mobileLibUndoEntry
					ui.Row(c).FillWidth().Padding(6, 12).Background(at.AccentSoft).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, "已删除「"+undoEntry.Term+"」").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.Text).Grow(1).SingleLine()
						undoBtn := ui.ButtonBase(c).Key("mlib-undo-del").Height(mobileTouchTarget).Padding(0, 12).
							Radius(RadiusSM).Center().Role(ui.RoleButton).Label("撤销删除")
						undoBtn.Children(func() {
							ui.Text(c, "撤销").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Accent).SingleLine()
						})
						if undoBtn.Clicked() {
							mygo.Haptics.Light()
							vocabStore.AddLocal(undoEntry)
							mobileLibUndoEntry = nil
							mobileLibMsg = "已恢复「" + undoEntry.Term + "」"
							mobileLibIsErr = false
							a.settingsRefresh()
						}
					})
				}

				if mobileLibMsg != "" {
					fg := at.Success
					if mobileLibIsErr {
						fg = at.Danger
					}
					ui.Text(c, mobileLibMsg).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(fg).Wrap()
				}

				if len(filtered) == 0 {
					ui.Column(c).FillWidth().Padding(24, 0).Gap(12).Children(func() {
						msg := "生词本目前为空，查词收藏后会自动记录在这里。"
						if q != "" {
							msg = "未找到匹配词条"
						}
						ui.Text(c, msg).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.TextSec).Wrap()
						if q == "" {
							if PrimaryButton(c, t, "去查词收藏").Height(mobileTouchTarget).Radius(RadiusSM).Clicked() {
								mygo.Haptics.Light()
								a.page = "home"
								a.settingsRefresh()
							}
						}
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

				ui.Column(c).FillWidth().Dividers(0.5, at.BorderHairline).Children(func() {
					for i := 0; i < limit; i++ {
						e := filtered[i]
						entryCopy := e
						id := e.ID
						term := e.Term
						// Separate row button + delete button (NO nested ButtonBase!)
						ui.Row(c).FillWidth().MinHeight(56).AlignItems(ui.Center).Gap(8).Children(func() {
							openBtn := ui.ButtonBase(c).Key("mlib-row-"+id).Grow(1).MinHeight(56).
								Padding(8, 4).Background(at.Surface).Role(ui.RoleButton).Label(term + " " + e.Definition)
							if openBtn.Pressed() {
								openBtn.Background(at.SurfacePress)
							}
							openBtn.Children(func() {
								ui.Column(c).FillWidth().Gap(2).Children(func() {
									ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
										ui.Text(c, e.Term).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Text).SingleLine()
										if e.Phonetic != "" {
											ui.Text(c, "/"+strings.Trim(e.Phonetic, "/")+"/").Font(fontIPA).FontSize(FontIPASize).FontWeight(400).TextColor(at.TextMuted).SingleLine()
										}
									})
									if e.Definition != "" {
										ui.Text(c, e.Definition).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec).SingleLine()
									}
								})
							})
							if openBtn.Clicked() {
								mygo.Haptics.Light()
								a.mu.Lock()
								a.home.dictQuery = term
								a.mu.Unlock()
								a.page = "home"
								a.openMobileDictWord(term)
								a.settingsRefresh()
							}

							delBtn := ui.ButtonBase(c).Key("mlib-del-"+id).Size(mobileTouchTarget, mobileTouchTarget).
								Radius(RadiusSM).Center().Shrink(0).Role(ui.RoleButton).Label("删除 " + term)
							if delBtn.Pressed() {
								delBtn.Background(at.DangerHoverBg)
							}
							delBtn.Children(func() {
								ui.Text(c, "删除").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.Danger).SingleLine()
							})
							if delBtn.Clicked() {
								mygo.Haptics.Light()
								if vocabStore.Delete(id) {
									saved := entryCopy
									mobileLibUndoEntry = &saved
									mobileLibUndoUntil = time.Now().Add(5 * time.Second)
									mobileLibMsg = ""
									mobileLibIsErr = false
								} else {
									mobileLibMsg = "删除失败，请重试"
									mobileLibIsErr = true
								}
								a.settingsRefresh()
							}
						})
					}
				})

				if limit < len(filtered) {
					if SecondaryButton(c, t, fmt.Sprintf("加载更多（剩余 %d 词）", len(filtered)-limit)).FillWidth().Height(mobileTouchTarget).Radius(RadiusSM).Clicked() {
						mygo.Haptics.Light()
						mobileLibLimit += 40
						a.settingsRefresh()
					}
				}
			})
		})
	})

	// Explicit confirmation sheet for destructive bulk clear actions
	bg := at.Surface
	mobile.Sheet(c, &mobileClearSheetOpen, mobile.SheetOptions{
		Detents:    []float32{0.34},
		Background: &bg,
		Label:      "确认清空",
	}, func() {
		title := "确认清空全部生词"
		desc := fmt.Sprintf("将永久删除全部 %d 条生词本记录，此操作无法批量撤销。", len(allEntries))
		confirmText := "确认清空全部"
		if mobileClearSheetMode == "book" {
			title = "确认清理词书导入词"
			desc = fmt.Sprintf("将删除 %d 个词书导入词，手动划词与查词收藏会保留。", bookCount)
			confirmText = "确认清理词书词"
		}
		ui.Column(c).FillWidth().Padding(16, 16, bottomInset+20, 16).Gap(14).Children(func() {
			ui.Text(c, title).Font(fontUI).FontSize(FontSection).FontWeight(600).TextColor(at.Text)
			ui.Text(c, desc).Font(fontUI).FontSize(FontBody).FontWeight(400).LineHeight(1.5).TextColor(at.TextSec).Wrap()
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				if SecondaryButton(c, t, "取消").Grow(1).Height(mobileTouchTarget).Radius(RadiusSM).Clicked() {
					mobileClearSheetOpen = false
					a.settingsRefresh()
				}
				confirmBtn := ui.ButtonBase(c).Key("mlib-confirm-clear").Grow(1).Height(mobileTouchTarget).
					Radius(RadiusSM).Background(at.Danger).Center().Role(ui.RoleButton).Label(confirmText)
				confirmBtn.Children(func() {
					ui.Text(c, confirmText).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.AccentText).SingleLine()
				})
				if confirmBtn.Clicked() {
					mygo.Haptics.Light()
					mobileClearSheetOpen = false
					if mobileClearSheetMode == "book" {
						n := ClearBookEntriesKeepManual(vocabStore)
						mobileLibMsg = fmt.Sprintf("已清理 %d 个词书导入词，手动收藏已保留", n)
						mobileLibIsErr = false
					} else {
						if err := vocabStore.Clear(); err != nil {
							mobileLibMsg = "清空失败：" + err.Error()
							mobileLibIsErr = true
						} else {
							mobileLibUndoEntry = nil
							mobileLibMsg = "已清空全部生词本记录"
							mobileLibIsErr = false
						}
					}
					a.settingsRefresh()
				}
			})
		})
	})
}

func (a *app) renderVocabSubHeader(c *ui.Context, at AppTheme, title string) {
	ui.Row(c).FillWidth().Height(54).Padding(0, 8).AlignItems(ui.Center).Gap(4).Children(func() {
		back := ui.ButtonBase(c).Key("mvsub-back").Height(mobileTouchTarget).Padding(0, 12).
			Radius(RadiusSM).Center().Shrink(0).Role(ui.RoleButton).Label("返回")
		back.Children(func() {
			ui.Text(c, "← 返回").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec).SingleLine()
		})
		if back.Clicked() {
			mygo.Haptics.Light()
			mobileVocabSubPage = vocabSubHome
			a.settingsRefresh()
		}
		ui.Text(c, title).Font(fontUI).FontSize(FontSection).FontWeight(600).TextColor(at.Text).SingleLine()
	})
	ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
}
