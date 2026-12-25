//go:build android

package main

import (
	"context"
	"fastDictionary/internal/androidlookup"
	"fastDictionary/internal/offline"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type mobileNavItem struct {
	id         string
	label      string
	icon       *ui.SVG
	activeIcon *ui.SVG
}

var mobileNavItems = []mobileNavItem{
	{"home", "查词", iconSearch, iconSearchFill},
	{"split_translate", "翻译", iconTranslate, iconTranslateFill},
	{"vocabulary", "生词", iconBookmark, iconBookmarkFill},
	{"general", "设置", iconGear, iconGearFill},
}

var (
	mobileReady            bool
	mobilePendingLookup    string
	mobileLastURLTS        string
	mobilePreferUS         = true
	mobileOverlayStatus    androidlookup.OverlayStatus
	mobileOverlayEntryMode = overlayEntryTile
)

func fixDoubledLettersAll(text string) string {
	return text
}

func mobileSpeakWord(word string, us bool) {
	w := strings.TrimSpace(word)
	if w == "" {
		return
	}
	go func() {
		defer recoverLog("mobile_android.go:mobileSpeakWord")
		if !androidlookup.Speak(w, us) {
			PlaySpeechLang(w, "en", us)
		}
	}()
}

func stopMobileSpeak() {
	go func() {
		defer recoverLog("mobile_android.go:stopMobileSpeak")
		androidlookup.StopSpeak()
	}()
}

func (a *app) syncAndroidOverlayConfig() {
	cfg := a.store.Get()
	preferUS := mobilePreferUS
	go func() {
		defer recoverLog("mobile_android.go:syncAndroidOverlayConfig")
		_ = androidlookup.SyncConfig(buildOverlayConfig(cfg, preferUS))
	}()
}

func (a *app) refreshAndroidOverlayStatus() {
	go func() {
		defer recoverLog("mobile_android.go:refreshAndroidOverlayStatus")
		st := androidlookup.GetOverlayStatus()
		mode := normalizeOverlayEntryMode(androidlookup.GetOverlayEntryMode())
		mygo.RunOnMain(func() {
			mobileOverlayStatus = st
			mobileOverlayEntryMode = mode
			a.settingsRefresh()
		})
	}()
}

func (a *app) setAndroidOverlayEntryMode(mode string) {
	nextMode := normalizeOverlayEntryMode(mode)
	mobileOverlayEntryMode = nextMode
	go func() {
		defer recoverLog("mobile_android.go:setAndroidOverlayEntryMode")
		st, err := androidlookup.SetOverlayEntryMode(nextMode)
		mygo.RunOnMain(func() {
			mobileOverlayStatus = st
			if err != nil {
				a.setActionSavedMsg("切换悬浮方式失败：" + err.Error())
			} else {
				switch nextMode {
				case overlayEntryTile:
					a.setActionSavedMsg("已切到快捷磁贴单次卡片（用完即收）")
				case overlayEntryOff:
					a.setActionSavedMsg("已关闭悬浮，可使用长按菜单「fast词典」翻译")
				}
			}
			a.settingsRefresh()
		})
	}()
}

func initAndroidDefaults(a *app) {
	cfg := a.store.Get()
	normTheme := normalizeAccentTheme(cfg.AccentTheme)
	changed := cfg.EngineMode == "" || cfg.EngineMode == "tencent" ||
		(cfg.AIEnabled && cfg.AIKey == "" && cfg.AIKeyEnc == "") ||
		cfg.AccentTheme != normTheme
	if changed {
		a.store.Update(func(c *Config) {
			if c.EngineMode == "" || c.EngineMode == "tencent" {
				c.EngineMode = "race"
			}
			if c.AIEnabled && c.AIKey == "" && c.AIKeyEnc == "" {
				c.AIEnabled = false
			}
			c.AccentTheme = normalizeAccentTheme(c.AccentTheme)
		})
	}
}

func (a *app) handleMobileLookupText(raw string) {
	q := strings.TrimSpace(raw)
	if q == "" {
		return
	}
	a.mu.Lock()
	a.vocabReviewing = false
	a.mu.Unlock()
	if mobileSession != nil && mobileSession.Active {
		mobileSession.Active = false
		mobileSession = nil
		stopMobileSpeak()
	}
	if isWordLookupQuery(q) {
		a.mu.Lock()
		a.home.dictQuery = q
		a.mu.Unlock()
		mobileDictShowList = false
		mobileDetailScroll.Y = 0
		a.page = "home"
		a.openMobileDictWord(q)
	} else {
		a.mu.Lock()
		a.home.input = q
		a.home.tab = "translate"
		a.mu.Unlock()
		a.page = "split_translate"
		a.homeSubmit(q)
	}
	a.settingsRefresh()
}

func runMobileApp(a *app) bool {
	setupLogging()
	log.Printf("fastDictionary: android build %s", buildStamp)
	setActiveStore(a.store)
	initAndroidDefaults(a)

	androidlookup.OnLookupRequest(func(req androidlookup.LookupRequest) {
		cfg := a.store.Get()
		go func() {
			defer recoverLog("mobile_android.go:overlayLookup")
			res := executeOverlayLookup(context.Background(), cfg, a.cache, GetVocabularyStore(), req)
			_ = androidlookup.DeliverLookupResult(res)
		}()
	})

	androidlookup.OnVocabToggle(func(req androidlookup.VocabToggleRequest) {
		go func() {
			defer recoverLog("mobile_android.go:overlayVocabToggle")
			res := executeOverlayToggleVocab(GetVocabularyStore(), req)
			_ = androidlookup.DeliverVocabResult(res)
			mygo.RunOnMain(func() {
				a.settingsRefresh()
			})
		}()
	})

	androidlookup.OnOverlayStateChanged(func(st androidlookup.OverlayStatus) {
		mobileOverlayStatus = st
		a.settingsRefresh()
	})

	mygo.App.OnOpenURL(func(rawURL string) {
		u, err := url.Parse(rawURL)
		if err != nil {
			return
		}
		text := strings.TrimSpace(u.Query().Get("text"))
		if text == "" {
			return
		}
		ts := strings.TrimSpace(u.Query().Get("ts"))
		if ts != "" && ts == mobileLastURLTS {
			return
		}
		mobileLastURLTS = ts
		if !mobileReady {
			mobilePendingLookup = text
			return
		}
		a.handleMobileLookupText(text)
	})

	mygo.App.OnDidBecomeActive(func() {
		a.refreshAndroidOverlayStatus()
	})

	mygo.App.OnDidResignActive(func() {
		a.mu.Lock()
		a.home.cancelTranslateLocked()
		a.mu.Unlock()
		stopAudio()
		stopMobileSpeak()
		if a.cache != nil {
			a.cache.flush()
		}
	})

	mygo.App.OnMemoryWarning(func() {
		resetMobileDictCache()
	})

	mygo.App.WhenReady(func() {
		mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			a.isQuitting.Store(true)
			a.flushOnBeforeQuit()
		})

		applyMobileSystemBars(a.store.Get().AccentTheme)

		a.page = "home"
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:   appTitle,
			Content: ui.View(safeView("mobile", a.mobileView)),
		})
		a.mu.Lock()
		a.cfgWin = w
		a.mu.Unlock()
		w.Show()

		mobileReady = true
		if mobilePendingLookup != "" {
			pending := mobilePendingLookup
			mobilePendingLookup = ""
			a.handleMobileLookupText(pending)
		}

		go func() {
			defer recoverLog("mobile_android.go:notifyGoReady")
			_ = androidlookup.NotifyGoReady(buildOverlayConfig(a.store.Get(), mobilePreferUS))
			st := androidlookup.GetOverlayStatus()
			mode := normalizeOverlayEntryMode(androidlookup.GetOverlayEntryMode())
			mygo.RunOnMain(func() {
				mobileOverlayStatus = st
				mobileOverlayEntryMode = mode
				a.settingsRefresh()
			})
		}()

		offline.WarmAsync(func() {
			mygo.RunOnMain(func() {
				resetMobileDictCache()
				a.settingsRefresh()
			})
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Printf("fastDictionary: android app run error: %v", err)
	}
	return true
}

func (a *app) handleMobileBack() bool {
	sheetOpen := mobileLangSheetOpen || mobileSourceSheetOpen || mobileClearSheetOpen
	sessionActive := mobileSession != nil && mobileSession.Active
	a.mu.Lock()
	dictQuery := a.home.dictQuery
	translateIn := a.home.input
	a.mu.Unlock()

	action := mobileResolveBackAction(
		sheetOpen,
		sessionActive,
		a.page,
		mobileVocabSubPage,
		mobileDictShowList,
		dictQuery,
		translateIn,
	)

	switch action {
	case mobileBackCloseSheet:
		mobileLangSheetOpen = false
		mobileSourceSheetOpen = false
		mobileClearSheetOpen = false
		a.settingsRefresh()
		return true
	case mobileBackCloseSession:
		stopMobileSpeak()
		mobileSession = nil
		a.settingsRefresh()
		return true
	case mobileBackVocabHome:
		mobileVocabSubPage = vocabSubHome
		a.settingsRefresh()
		return true
	case mobileBackDictList:
		mobileDictShowList = true
		a.settingsRefresh()
		return true
	case mobileBackClearDictInput:
		mobileDictInput = ""
		a.mu.Lock()
		a.home.dictQuery = ""
		a.mu.Unlock()
		mobileDictScroll.Y = 0
		a.settingsRefresh()
		return true
	case mobileBackClearTranslateInput:
		mobileTranslateInput = ""
		a.homeClear()
		a.settingsRefresh()
		return true
	case mobileBackHomeTab:
		a.page = "home"
		a.settingsRefresh()
		return true
	default:
		return false
	}
}

func (a *app) drainMobileToast(c *ui.Context) {
	a.mu.Lock()
	msg := a.actionSavedMsg
	if msg == "" {
		msg = a.actionSaveFeedback
	}
	a.actionSavedMsg = ""
	a.actionSaveFeedback = ""
	a.mu.Unlock()
	if strings.TrimSpace(msg) != "" {
		c.Toast(msg)
	}
}

func (a *app) mobileView(c *ui.Context) {
	cfg := a.store.Get()
	applyMobileTheme(c, cfg.AccentTheme)
	t := c.Theme()
	at := appTheme(t)
	c.Root().Background(at.Surface)

	if a.page == "" {
		a.page = "home"
	}
	if a.settingsPageSeen != a.page {
		a.settingsPageSeen = a.page
		a.settingsScroll.Y = 0
	}

	if c.Shortcut(0, ui.KeyBack) || c.Shortcut(0, ui.KeyEscape) {
		a.handleMobileBack()
	}
	a.drainMobileToast(c)

	topInset, _, bottomInset, _ := c.SafeArea()
	keyboardOpen := bottomInset > 120
	inStudySession := a.page == "vocabulary" && mobileSession != nil && mobileSession.Active

	ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Padding(topInset, 0, 0, 0).Children(func() {
		ui.Box(c).FillWidth().Grow(1).Background(at.Surface).Clip().Children(func() {
			switch a.page {
			case "home":
				a.renderMobileDictView(c, t, at, cfg, bottomInset)
			case "split_translate":
				a.renderMobileTranslateView(c, t, at, cfg, bottomInset)
			case "vocabulary":
				a.renderMobileVocabView(c, t, at, cfg, bottomInset)
			default:
				a.renderMobileSettingsView(c, t, at, cfg, bottomInset)
			}
		})

		if !inStudySession && !keyboardOpen {
			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			a.renderMobileBottomBar(c, at, bottomInset)
		}
	})
}

func (a *app) renderMobileBottomBar(c *ui.Context, at AppTheme, bottomInset float32) {
	sum := GetStudyPlanStore().TodaySummaryCached(GetVocabularyStore(), time.Now())
	todayRemain := sum.RemainingNew + sum.RemainingReview
	padBottom := bottomInset
	if padBottom < 4 {
		padBottom = 4
	}
	ui.Row(c).FillWidth().Background(at.Surface).
		Padding(0, 4, padBottom, 4).AlignItems(ui.Center).Gap(2).Children(func() {
		for _, item := range mobileNavItems {
			active := a.page == item.id
			if item.id == "general" && isSettingsSubPage(a.page) {
				active = true
			}
			b := ui.ButtonBase(c).Key("mnav-" + item.id).Grow(1).Height(56).Center().
				Role(ui.RoleButton).Label(item.label).Background(ui.Transparent)
			if b.Pressed() {
				b.Background(at.SurfacePress)
			}
			fg := at.TextSec
			if active {
				fg = at.Accent
			}
			b.Children(func() {
				ui.Column(c).FillWidth().FillHeight().AlignItems(ui.Center).Justify(ui.Center).Gap(3).Children(func() {
					barColor := ui.Transparent
					if active {
						barColor = at.Accent
					}
					ui.Box(c).Width(24).Height(2).Background(barColor)
					ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
						navIcon := item.icon
						if active && item.activeIcon != nil {
							navIcon = item.activeIcon
						}
						ui.Icon(c, navIcon).Size(19, 19).TextColor(fg)
						if item.id == "vocabulary" && todayRemain > 0 {
							badge := fmt.Sprintf("%d", todayRemain)
							if todayRemain > 99 {
								badge = "99+"
							}
							ui.Box(c).Padding(0, 5).Radius(RadiusXS).Background(at.AccentSoft).Children(func() {
								ui.Text(c, badge).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.Accent).SingleLine()
							})
						}
					})
					ui.Text(c, item.label).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(fg).SingleLine()
				})
			})
			if b.Clicked() && !active {
				mygo.Haptics.Light()
				a.page = item.id
				a.settingsRefresh()
			}
		}
	})
}
