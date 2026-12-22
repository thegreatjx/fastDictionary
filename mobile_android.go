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
	id    string
	label string
	icon  *ui.SVG
}

var mobileNavItems = []mobileNavItem{
	{"home", "查词", iconSearch},
	{"split_translate", "翻译", iconTranslate},
	{"vocabulary", "背词", iconBookmark},
	{"general", "设置", iconGear},
}

var (
	mobileReady            bool
	mobilePendingLookup    string
	mobileLastURLTS        string
	mobilePreferUS         = true
	mobileOverlayStatus    androidlookup.OverlayStatus
	mobileOverlayAutoStart bool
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
		mygo.RunOnMain(func() {
			mobileOverlayStatus = st
			if mobileOverlayAutoStart && st.HasPermission && !st.Running {
				mobileOverlayAutoStart = false
				a.toggleAndroidFloatingOverlay(true)
				return
			}
			a.settingsRefresh()
		})
	}()
}

func (a *app) toggleAndroidFloatingOverlay(enable bool) {
	if enable {
		go func() {
			defer recoverLog("mobile_android.go:enableFloatingOverlay")
			st := androidlookup.GetOverlayStatus()
			if !st.HasPermission {
				mygo.RunOnMain(func() {
					mobileOverlayStatus = st
					mobileOverlayAutoStart = true
					a.setActionSavedMsg("请开启「显示在其他应用上层」权限")
					a.settingsRefresh()
				})
				_ = androidlookup.RequestOverlayPermission()
				return
			}
			next, err := androidlookup.SetFloatingEnabled(true)
			mygo.RunOnMain(func() {
				mobileOverlayAutoStart = false
				mobileOverlayStatus = next
				if err == nil && next.Running {
					a.setActionSavedMsg("悬浮翻译球已开启")
				}
				a.settingsRefresh()
			})
		}()
		return
	}
	mobileOverlayAutoStart = false
	go func() {
		defer recoverLog("mobile_android.go:disableFloatingOverlay")
		next, _ := androidlookup.SetFloatingEnabled(false)
		mygo.RunOnMain(func() {
			mobileOverlayStatus = next
			a.setActionSavedMsg("悬浮翻译球已关闭")
			a.settingsRefresh()
		})
	}()
}

func initAndroidDefaults(a *app) {
	cfg := a.store.Get()
	changed := false
	if cfg.EngineMode == "" || cfg.EngineMode == "tencent" {
		changed = true
	}
	if cfg.AIEnabled && cfg.AIKey == "" && cfg.AIKeyEnc == "" {
		changed = true
	}
	if changed {
		a.store.Update(func(c *Config) {
			if c.EngineMode == "" || c.EngineMode == "tencent" {
				c.EngineMode = "race"
			}
			if c.AIEnabled && c.AIKey == "" && c.AIKeyEnc == "" {
				c.AIEnabled = false
			}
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
		if st.Running {
			mobileOverlayAutoStart = false
		}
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
			mygo.RunOnMain(func() {
				mobileOverlayStatus = st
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
	if mobileLangSheetOpen {
		mobileLangSheetOpen = false
		a.settingsRefresh()
		return true
	}
	if mobileSession != nil && mobileSession.Active {
		stopMobileSpeak()
		mobileSession = nil
		a.settingsRefresh()
		return true
	}
	if a.page == "vocabulary" && mobileVocabSubPage != vocabSubHome {
		mobileVocabSubPage = vocabSubHome
		a.settingsRefresh()
		return true
	}
	if a.page == "home" && !mobileDictShowList {
		mobileDictShowList = true
		a.settingsRefresh()
		return true
	}
	if a.page != "" && a.page != "home" {
		a.page = "home"
		a.settingsRefresh()
		return true
	}
	return false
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

	_, _, bottomInset, _ := c.SafeArea()
	keyboardOpen := bottomInset > 120
	inStudySession := a.page == "vocabulary" && mobileSession != nil && mobileSession.Active

	ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
		ui.Box(c).FillWidth().Grow(1).Background(at.Surface).Clip().Children(func() {
			switch a.page {
			case "home":
				a.renderMobileDictView(c, t, at, cfg)
			case "split_translate":
				a.renderMobileTranslateView(c, t, at, cfg)
			case "vocabulary":
				a.renderMobileVocabView(c, t, at, cfg)
			default:
				a.renderMobileSettingsView(c, t, at, cfg)
			}
		})

		if !inStudySession && !keyboardOpen {
			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			a.renderMobileBottomBar(c, at)
		}
	})
}

func (a *app) renderMobileBottomBar(c *ui.Context, at AppTheme) {
	sum := GetStudyPlanStore().TodaySummaryCached(GetVocabularyStore(), time.Now())
	todayRemain := sum.RemainingNew + sum.RemainingReview
	ui.Row(c).FillWidth().Height(62).Background(at.Surface).
		Padding(4, 8, 6, 8).AlignItems(ui.Center).Gap(4).Children(func() {
		for _, item := range mobileNavItems {
			active := a.page == item.id
			if item.id == "general" && isSettingsSubPage(a.page) {
				active = true
			}
			b := ui.ButtonBase(c).Key("mnav-" + item.id).Grow(1).Height(50).Radius(14).Center()
			if active {
				b.Background(at.AccentSoft)
			} else if b.Pressed() {
				b.Background(at.SurfacePress)
			} else {
				b.Background(ui.Transparent)
			}
			fg := at.TextSec
			weight := 400
			if active {
				fg = at.Accent
				weight = 600
			}
			b.Children(func() {
				ui.Column(c).AlignItems(ui.Center).Gap(3).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(3).Children(func() {
						ui.Icon(c, item.icon).Size(19, 19).TextColor(fg)
						if item.id == "vocabulary" && todayRemain > 0 {
							badge := fmt.Sprintf("%d", todayRemain)
							if todayRemain > 99 {
								badge = "99+"
							}
							ui.Box(c).Padding(1, 5).Radius(8).Background(at.Accent).Children(func() {
								ui.Text(c, badge).Font(fontUI).FontSize(10.5).FontWeight(600).TextColor(at.AccentText).SingleLine()
							})
						}
					})
					ui.Text(c, item.label).Font(fontUI).FontSize(12).FontWeight(weight).TextColor(fg).SingleLine()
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
