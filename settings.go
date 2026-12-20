package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var langOptions = func() []string {
	out := append([]string(nil), langPrimary...)
	for _, group := range langMoreGroups {
		out = append(out, group...)
	}
	return out
}()

var langPrimary = []string{"zh-Hans", "zh-Hant", "en", "ja", "ko"}

var langMoreGroups = [][]string{
	{"th", "vi", "id", "ms", "tl"},
	{"fr", "de", "es", "pt", "it", "nl", "ru", "uk", "pl", "sv", "da", "no", "fi", "cs", "ro", "hu", "el", "tr"},
	{"ar", "he", "fa", "hi", "bn", "ur"},
}

var langLabels = map[string]string{
	"zh-Hans": "简体中文", "zh-Hant": "繁体中文", "en": "英语", "ja": "日语",
	"ko": "韩语", "th": "泰语", "vi": "越南语", "id": "印尼语", "ms": "马来语",
	"tl": "菲律宾语", "fr": "法语", "de": "德语", "es": "西班牙语",
	"pt": "葡萄牙语", "it": "意大利语", "nl": "荷兰语", "ru": "俄语",
	"uk": "乌克兰语", "pl": "波兰语", "sv": "瑞典语", "da": "丹麦语",
	"no": "挪威语", "fi": "芬兰语", "cs": "捷克语", "ro": "罗马尼亚语",
	"hu": "匈牙利语", "el": "希腊语", "tr": "土耳其语", "ar": "阿拉伯语",
	"he": "希伯来语", "fa": "波斯语", "hi": "印地语", "bn": "孟加拉语",
	"ur": "乌尔都语",
}

func langList() []string {
	out := make([]string, 0, len(langOptions))
	for _, l := range langOptions {
		out = append(out, langLabels[l])
	}
	return out
}

func langFromLabel(label string) string {
	for code, name := range langLabels {
		if name == label {
			return code
		}
	}
	return "zh-Hans"
}

func buildLangMenu(m *ui.Menu, current string, onPick func(tag string)) {
	for _, tag := range langPrimary {
		if m.Item(langLabels[tag]).Checked(tag == current).Chosen() {
			onPick(tag)
		}
	}
	if inLangMore(current) {
		m.Separator()
		m.Submenu("更多语言（"+langLabels[current]+"）", func(sub *ui.Menu) {
			addMoreLangItems(sub, current, onPick)
		})
		return
	}
	m.Separator()
	m.Submenu("更多语言", func(sub *ui.Menu) {
		addMoreLangItems(sub, current, onPick)
	})
}

func addMoreLangItems(sub *ui.Menu, current string, onPick func(tag string)) {
	for i, group := range langMoreGroups {
		if i > 0 {
			sub.Separator()
		}
		for _, tag := range group {
			if sub.Item(langLabels[tag]).Checked(tag == current).Chosen() {
				onPick(tag)
			}
		}
	}
}

func inLangMore(tag string) bool {
	for _, group := range langMoreGroups {
		for _, t := range group {
			if t == tag {
				return true
			}
		}
	}
	return false
}

func (a *app) settingsRefresh() {
	a.mu.Lock()
	win := a.cfgWin
	a.mu.Unlock()
	if win != nil && !win.IsDestroyed() {
		win.Update(func() {})
	}
}

func (a *app) refreshThemeWindows() {
	a.mu.Lock()
	win, cfgWin := a.win, a.cfgWin
	a.mu.Unlock()
	for _, w := range []*mygo.Window{win, cfgWin} {
		if w != nil && !w.IsDestroyed() {
			w.Update(func() {})
		}
	}
}

type settingsNavEntry struct {
	id    string
	label string
	icon  *ui.SVG
}

type settingsNavGroup struct {
	title string
	items []settingsNavEntry
}

var workbenchToolNavItems = []settingsNavEntry{
	{"split_translate", "翻译", iconTranslate},
	{"home", "查词", iconSearch},
	{"vocabulary", "生词", iconBookmark},
	{"split_grammar", "句法", iconGrammar},
	{"split_writing", "写作", iconPolish},
}

var workbenchLibraryNavItems = []settingsNavEntry{
	{"notebook", "笔记", iconLayout},
}

var settingsNavGroups = []settingsNavGroup{
	{
		title: "常规",
		items: []settingsNavEntry{
			{"general", "通用", iconGear},
			{"hotkey", "快捷键", iconKeyboard},
			{"selection", "划词", iconSearch},
		},
	},
	{
		title: "翻译与 AI",
		items: []settingsNavEntry{
			{"translate", "翻译", iconSwap},
			{"dict", "词典", iconDict},
			{"ai", "AI 精翻", iconPolish},
			{"actions", "AI 指令", iconSparkles},
		},
	},
	{
		title: "其他",
		items: []settingsNavEntry{
			{"about", "关于", iconInfo},
		},
	},
}

var settingsSubTabs = []settingsNavEntry{
	{"general", "通用", iconGear},
	{"hotkey", "快捷键", iconKeyboard},
	{"selection", "划词", iconSearch},
	{"translate", "翻译", iconSwap},
	{"dict", "词典", iconDict},
	{"ai", "AI 精翻", iconPolish},
	{"actions", "AI 指令", iconSparkles},
	{"about", "关于", iconInfo},
}

func isSettingsSubPage(page string) bool {
	switch page {
	case "home", "split_translate", "split_grammar", "split_writing", "vocabulary", "notebook":
		return false
	default:
		return true
	}
}

func navFullTitle(id, fallback string) string {
	switch id {
	case "split_translate":
		return "翻译"
	case "home":
		return "查词"
	case "vocabulary":
		if n := GetVocabularyStore().Count(); n > 0 {
			return fmt.Sprintf("生词本 (%d)", n)
		}
		return "生词本"
	case "split_grammar":
		return "长难句拆解"
	case "split_writing":
		return "写作润色"
	case "notebook":
		if n := GetNotebookStore().Count(); n > 0 {
			return fmt.Sprintf("句法笔记 (%d)", n)
		}
		return "句法笔记"
	case "general":
		return "设置"
	default:
		return fallback
	}
}

func (a *app) railNavItem(c *ui.Context, at AppTheme, item settingsNavEntry, forceActive ...bool) {
	active := a.page == item.id
	if len(forceActive) > 0 {
		active = forceActive[0]
	}
	tip := navFullTitle(item.id, item.label)
	ui.Row(c).FillWidth().Height(52).Padding(0, 6).AlignItems(ui.Center).Children(func() {
		b := ui.ButtonBase(c).Key("nav-" + item.id).FillWidth().Height(48).Radius(RadiusTrack).
			Role(ui.RoleTreeItem).Focusable().Label(item.label).Tooltip(tip).Center()
		if active {
			b.Background(at.AccentSoft)
		} else if b.Pressed() {
			b.Background(at.SurfacePress)
		} else if b.Hovered() {
			b.Background(at.SurfaceHover)
		} else {
			b.Background(ui.Transparent)
		}
		fg := at.TextSec
		weight := 400
		if active {
			fg = at.Accent
			weight = 600
		} else if b.Hovered() {
			fg = at.Text
		}
		b.Children(func() {
			ui.Row(c).FillWidth().FillHeight().AlignItems(ui.Center).Children(func() {
				if active {
					ui.Box(c).Width(3).Height(20).Radius(2).Background(at.Accent).Shrink(0)
				} else {
					ui.Box(c).Width(3).Height(20).Background(ui.Transparent).Shrink(0)
				}
				ui.Column(c).Grow(1).AlignItems(ui.Center).Gap(3).Padding(0, 3, 0, 0).Children(func() {
					ui.Icon(c, item.icon).Size(17, 17).TextColor(fg)
					ui.Text(c, item.label).Font(fontUI).FontSize(FontMicro).FontWeight(weight).TextColor(fg).SingleLine()
				})
			})
		})
		if b.Clicked() && !active {
			a.page = item.id
			a.settingsRefresh()
		}
	})
}

func (a *app) renderSidebarRail(c *ui.Context, at AppTheme, cfg Config) {
	ui.Column(c).Width(NavWidth).FillHeight().Background(at.ListPane).Shrink(0).Children(func() {
		brand := ui.ButtonBase(c).Key("rail-brand").FillWidth().Height(44).
			Background(ui.Transparent).Tooltip("fastDictionary · 翻译").Label("fastDictionary").
			Center().DragWindow()
		brand.Children(func() {
			ui.Box(c).Size(10, 10).Radius(5).Background(at.Accent)
		})
		if brand.Clicked() {
			a.page = "split_translate"
			a.settingsRefresh()
		}

		ui.Column(c).FillWidth().Gap(Space1).Padding(Space1, 0, 0, 0).Children(func() {
			for _, item := range workbenchToolNavItems {
				if item.id == "split_grammar" && !isHomeTabEnabled(cfg, "grammar") {
					continue
				}
				if item.id == "split_writing" && !isHomeTabEnabled(cfg, "writing") {
					continue
				}
				a.railNavItem(c, at, item)
			}
		})

		ui.Spacer(c).Grow(1)

		ui.Column(c).FillWidth().Gap(Space1).Padding(0, 0, Space3, 0).Children(func() {
			ui.Row(c).FillWidth().Padding(0, Space3, Space2, Space3).Children(func() {
				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			})
			for _, item := range workbenchLibraryNavItems {
				a.railNavItem(c, at, item)
			}
			a.railNavItem(c, at, settingsNavEntry{"general", "设置", iconGear}, isSettingsSubPage(a.page))
		})
	})
	ui.Box(c).Width(1).FillHeight().Background(at.BorderHairline).Shrink(0)
}

func (a *app) renderSettingsDirectory(c *ui.Context, at AppTheme) {
	ui.Column(c).Width(164).FillHeight().Background(at.ListPane).
		Padding(Space4, Space3, Space4, Space3).Gap(Space4).Shrink(0).Children(func() {
		for _, grp := range settingsNavGroups {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				ui.Text(c, grp.title).Font(fontUI).FontSize(FontMicro).FontWeight(400).
					TextColor(at.TextMuted).Padding(0, Space2, Space1, Space2).SingleLine()
				for _, tab := range grp.items {
					active := a.page == tab.id
					btn := ui.ButtonBase(c).Key("subtab-"+tab.id).FillWidth().Height(32).
						Radius(RadiusSM).Padding(0, Space2).Label(tab.label).Role(ui.RoleTreeItem).Focusable()
					fg := at.TextSec
					weight := 400
					if active {
						btn.Background(at.AccentSoft)
						fg = at.Accent
						weight = 600
					} else if btn.Pressed() {
						btn.Background(at.SurfacePress)
						fg = at.Text
					} else if btn.Hovered() {
						btn.Background(at.SurfaceHover)
						fg = at.Text
					} else {
						btn.Background(ui.Transparent)
					}
					btn.Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
							ui.Icon(c, tab.icon).Size(15, 15).TextColor(fg).Shrink(0)
							ui.Text(c, tab.label).Font(fontUI).FontSize(FontControl).
								FontWeight(weight).TextColor(fg).SingleLine()
						})
					})
					if btn.Clicked() && !active {
						a.page = tab.id
						a.settingsRefresh()
					}
				}
			})
		}
		ui.Spacer(c).Grow(1)
		ui.Text(c, "修改即时生效").Font(fontUI).FontSize(FontMicro).FontWeight(400).
			TextColor(at.TextMuted).Padding(0, Space2, 0, Space2).SingleLine()
	})
	ui.Box(c).Width(1).FillHeight().Background(at.BorderHairline).Shrink(0)
}

func (a *app) currentWindowSubtitle() string {
	switch a.page {
	case "split_translate":
		return "翻译"
	case "home":
		return "查词"
	case "vocabulary":
		return "生词本"
	case "split_grammar":
		return "句法拆解"
	case "split_writing":
		return "写作润色"
	case "notebook":
		return "句法笔记"
	default:
		for _, tab := range settingsSubTabs {
			if tab.id == a.page {
				return "设置 / " + tab.label
			}
		}
		return "设置"
	}
}

func (a *app) settingsView(c *ui.Context) {
	cfg := a.store.Get()
	applyTheme(c, cfg.AccentTheme)
	t := c.Theme()
	at := appTheme(t)

	if a.page == "" {
		a.page = "general"
	}
	if a.settingsPageSeen != a.page {
		a.settingsPageSeen = a.page
		a.settingsScroll.Y = 0
	}

	if c.Shortcut(ui.Ctrl, ui.Key1) {
		a.page = "split_translate"
		a.settingsRefresh()
	} else if c.Shortcut(ui.Ctrl, ui.Key2) {
		a.page = "home"
		a.settingsRefresh()
	} else if c.Shortcut(ui.Ctrl, ui.Key3) {
		a.page = "vocabulary"
		a.settingsRefresh()
	} else if c.Shortcut(ui.Ctrl, ui.Key4) && isHomeTabEnabled(cfg, "grammar") {
		a.page = "split_grammar"
		a.settingsRefresh()
	} else if c.Shortcut(ui.Ctrl, ui.Key5) && isHomeTabEnabled(cfg, "writing") {
		a.page = "split_writing"
		a.settingsRefresh()
	}

	ui.Row(c).FillWidth().FillHeight().Background(at.Canvas).Children(func() {
		a.renderSidebarRail(c, at, cfg)

		ui.Column(c).Grow(1).FillHeight().Background(at.Canvas).Clip().Children(func() {
			// Top 34px stays reserved for the native hidden-titlebar caption buttons on the right.
			ui.Row(c).FillWidth().Height(34).Padding(0, 148, 0, Space4).AlignItems(ui.Center).
				Gap(Space2).DragWindow().Shrink(0).Children(func() {
				ui.Text(c, a.currentWindowSubtitle()).Font(fontUI).FontSize(FontMicro).FontWeight(400).
					TextColor(at.TextMuted).SingleLine()
			})

			ui.Box(c).FillWidth().Grow(1).Padding(0, Space3, Space3, Space3).Clip().Children(func() {
				switch a.page {
				case "home":
					a.renderDictSplitView(c, t, cfg)
				case "split_translate":
					a.renderTranslateSplitView(c, t, cfg)
				case "split_grammar":
					a.renderStudioVerticalView(c, t, cfg, "grammar")
				case "split_writing":
					a.renderStudioVerticalView(c, t, cfg, "writing")
				default:
					inSettings := isSettingsSubPage(a.page)
					PaperPane(c, t).FillWidth().FillHeight().Children(func() {
						ui.Row(c).FillWidth().FillHeight().Children(func() {
							if inSettings {
								a.renderSettingsDirectory(c, at)
							}
							ui.Scroll(c).TrackScroll(&a.settingsScroll).Grow(1).FillHeight().
								Background(at.Surface).
								Padding(Space6, Space6, Space8, Space6).ScrollbarInsets(0, 0, Space2).Children(func() {
								ui.Column(c).FillWidth().MaxWidth(ContentMaxWidth).Gap(Space6).Children(func() {
									if saveErr := a.store.LastSaveError(); saveErr != nil {
										SurfaceCard(c, t).Background(dangerSoft(t)).Border(1, dangerLine(t)).Children(func() {
											ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
												ui.Icon(c, iconInfo).Size(IconSize, IconSize).TextColor(t.Danger)
												HelperText(c, t, "设置未保存：磁盘写入失败。"+saveErr.Error()).
													TextColor(t.Danger).Grow(1)
												if SecondaryButton(c, t, "重试").Clicked() {
													a.retryConfigSave()
												}
												if SecondaryButton(c, t, "查看日志").Clicked() {
													a.copyToClipboard(settingsLogPath())
													a.setActionSavedMsg("日志路径已复制到剪贴板")
													a.settingsRefresh()
												}
											})
										})
									}
									switch a.page {
									case "general":
										a.pageGeneral(c, t, cfg)
									case "selection":
										a.pageSelection(c, t, cfg)
									case "actions":
										a.pageCustomActions(c, t, cfg)
									case "vocabulary":
										a.pageVocabulary(c, t, cfg)
									case "notebook":
										a.pageNotebook(c, t, cfg)
									case "translate":
										a.pageTranslate(c, t, cfg)
									case "dict":
										a.pageDict(c, t, cfg)
									case "ai":
										a.pageAI(c, t, cfg)
									case "hotkey":
										a.pageHotkey(c, t, cfg)
									default:
										a.pageAbout(c, t, cfg)
									}
								})
							})
						})
					})
				}
			})
		})
	})

	a.mu.Lock()
	feedback := a.actionSaveFeedback
	a.actionSaveFeedback = ""
	var savedMsg string
	if a.page != "home" {
		savedMsg = a.actionSavedMsg
		a.actionSavedMsg = ""
	}
	a.mu.Unlock()
	if feedback != "" {
		c.Toast(feedback)
	}
	if savedMsg != "" {
		c.Toast(savedMsg)
	}
}

func (a *app) retryConfigSave() {
	a.mu.Lock()
	a.actionSaveFeedback = "正在重试保存设置…"
	a.mu.Unlock()
	a.settingsRefresh()
	go func() {
		defer recoverLog("settings.go:retryConfigSave")
		err := a.store.RetrySave()
		a.mu.Lock()
		if err != nil {
			a.actionSaveFeedback = "设置仍未保存：" + err.Error()
		} else {
			a.actionSaveFeedback = "设置已保存"
		}
		a.mu.Unlock()
		a.settingsRefresh()
	}()
}

func settingsLogPath() string {
	dir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil || dir == "" {
		dir = os.Getenv("APPDATA")
		if dir != "" {
			dir = dir + string(os.PathSeparator) + appName
		}
	}
	return dir + string(os.PathSeparator) + logFile
}

func canonicalHotkey(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return ""
	}
	parts := strings.Split(s, "+")
	var mods []string
	var key string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		switch p {
		case "CTRL", "CONTROL", "MOD":
			mods = append(mods, "CTRL")
		case "ALT", "MENU":
			mods = append(mods, "ALT")
		case "SHIFT":
			mods = append(mods, "SHIFT")
		case "WIN", "WINDOWS", "SUPER":
			mods = append(mods, "WIN")
		default:
			key = p
		}
	}
	uniqueMods := make(map[string]bool)
	var orderedMods []string
	for _, m := range []string{"ALT", "CTRL", "SHIFT", "WIN"} {
		for _, mod := range mods {
			if mod == m && !uniqueMods[m] {
				uniqueMods[m] = true
				orderedMods = append(orderedMods, m)
			}
		}
	}
	if key != "" {
		orderedMods = append(orderedMods, key)
	}
	return strings.Join(orderedMods, "+")
}

func checkHotkeyConflict(sel, inp, ocr string) string {
	nSel := canonicalHotkey(sel)
	nInp := canonicalHotkey(inp)
	nOcr := canonicalHotkey(ocr)

	if nSel != "" && nInp != "" && nSel == nInp {
		return fmt.Sprintf("快捷键冲突：划词快捷键与输入快捷键相同 (%s)，请分别指定不同按键", strings.TrimSpace(sel))
	}
	if nSel != "" && nOcr != "" && nSel == nOcr {
		return fmt.Sprintf("快捷键冲突：划词快捷键与截图快捷键相同 (%s)，请分别指定不同按键", strings.TrimSpace(sel))
	}
	if nInp != "" && nOcr != "" && nInp == nOcr {
		return fmt.Sprintf("快捷键冲突：输入快捷键与截图快捷键相同 (%s)，请分别指定不同按键", strings.TrimSpace(inp))
	}
	return ""
}

func (a *app) applyHotkeys() {
	if !a.hotkeyDraftsInit {
		a.initHotkeyDrafts()
	}
	sel := strings.TrimSpace(a.pendingHotkeySelection)
	inp := strings.TrimSpace(a.pendingHotkeyInput)
	ocr := strings.TrimSpace(a.pendingHotkeyScreenshot)
	if conflict := checkHotkeyConflict(sel, inp, ocr); conflict != "" {
		a.setHotkeyMsg(hotkeyMsgError, conflict)
		return
	}
	prev := a.store.Get()
	msg := registerHotkeys(sel, inp, ocr, a)
	if msg == "" {
		a.store.Update(func(c *Config) {
			c.HotkeySelection = sel
			c.HotkeyInput = inp
			c.HotkeyScreenshot = ocr
		})
		a.pendingHotkeySelection = sel
		a.pendingHotkeyInput = inp
		a.pendingHotkeyScreenshot = ocr
		a.setHotkeyMsg(hotkeyMsgSuccess, "快捷键已成功生效 ✓")
		go a.rebuildTray()
		return
	}

	log.Printf("fastDictionary: shortcut update rejected: %s", msg)
	if rollback := registerHotkeys(prev.HotkeySelection, prev.HotkeyInput, prev.HotkeyScreenshot, a); rollback != "" {
		msg += "原快捷键也未能恢复：" + rollback
	}
	a.setHotkeyMsg(hotkeyMsgError, msg)
}

func (a *app) setHotkeyMsg(kind hotkeyMsgKind, msg string) {
	a.mu.Lock()
	a.setHotkeyMsgLocked(kind, msg)
	a.mu.Unlock()
	if a.cfgWin != nil {
		a.cfgWin.Update(func() {})
	}
}

func (a *app) initHotkeyDrafts() {
	if a.hotkeyDraftsInit {
		return
	}
	cfg := a.store.Get()
	a.pendingHotkeySelection = cfg.HotkeySelection
	a.pendingHotkeyInput = cfg.HotkeyInput
	a.pendingHotkeyScreenshot = cfg.HotkeyScreenshot
	a.hotkeyDraftsInit = true
}

func (a *app) resetHotkeysToDefault() {
	def := DefaultConfig()
	a.pendingHotkeySelection = def.HotkeySelection
	a.pendingHotkeyScreenshot = def.HotkeyScreenshot
	a.pendingHotkeyInput = def.HotkeyInput
	a.applyHotkeys()
}

func (a *app) openAISettings() {
	a.showMainWindow("ai")
}

func clampMainWindowSize(w, h int) (int, int) {
	if w < 740 || w > 2400 {
		w = 960
	}
	if h < 520 || h > 1600 {
		h = 680
	}
	return w, h
}

func (a *app) saveMainWindowBounds(win *mygo.Window) {
	if win == nil || win.IsDestroyed() {
		return
	}
	w, h := win.Size()
	x, y := win.Position()
	if w < 740 || h < 520 {
		return
	}
	a.store.Update(func(c *Config) {
		c.MainWinW = w
		c.MainWinH = h
		c.MainWinX = x
		c.MainWinY = y
		c.MainWinHasPos = true
	})
}

func (a *app) showMainWindow(page string) {
	if page != "" {
		a.page = page
	} else if a.page == "" {
		a.page = "split_translate"
	}
	if a.cfgWin != nil && !a.cfgWin.IsDestroyed() {
		a.resetVocabularyConfirmations()
		a.resetNotebookConfirmations()
		if a.page == "ai" {
			a.loadAIModels()
		}
		a.mainWinVisible = true
		a.cfgWin.Show()
		a.cfgWin.Focus()
		a.cfgWin.Update(func() {})
		return
	}
	a.hotkeyDraftsInit = false
	a.initHotkeyDrafts()
	a.loadAIModels()
	a.resetVocabularyViewState()
	a.resetNotebookViewState()
	cfg := a.store.Get()
	winW, winH := clampMainWindowSize(cfg.MainWinW, cfg.MainWinH)
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:          appTitle,
		Width:          winW,
		Height:         winH,
		MinWidth:       740,
		MinHeight:      520,
		TitleBarStyle:  mygo.TitleBarHidden,
		TitleBarHeight: 34,
		Content:        ui.View(safeView("settings", a.settingsView)),
	})
	if cfg.MainWinHasPos {
		d := mygo.Screen.DisplayNearestPoint(mygo.Point{X: cfg.MainWinX + winW/2, Y: cfg.MainWinY + winH/2})
		wa := d.WorkArea
		if wa.Width > 0 && wa.Height > 0 {
			x, y := cfg.MainWinX, cfg.MainWinY
			if x+100 > wa.X+wa.Width || x+winW-100 < wa.X {
				x = wa.X + (wa.Width-winW)/2
			}
			if y+60 > wa.Y+wa.Height || y < wa.Y-20 {
				y = wa.Y + (wa.Height-winH)/2
			}
			win.SetPosition(x, y)
		}
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		a.saveMainWindowBounds(win)
		if a.isQuitting.Load() {
			return
		}
		e.PreventDefault()
		a.mainWinVisible = false
		win.Hide()
	})
	a.mu.Lock()
	a.cfgWin = win
	a.mainWinVisible = true
	a.mu.Unlock()
	win.Show()
	win.Focus()
}

func (a *app) toggleMainWindow() {
	a.mu.Lock()
	cfgWin := a.cfgWin
	visible := a.mainWinVisible
	a.mu.Unlock()
	if cfgWin != nil && !cfgWin.IsDestroyed() && visible {
		a.saveMainWindowBounds(cfgWin)
		a.mu.Lock()
		a.mainWinVisible = false
		a.mu.Unlock()
		cfgWin.Hide()
		return
	}
	a.showMainWindow("split_translate")
}

func (a *app) showSettings() {
	if a.page == "" || a.page == "home" || a.page == "split_translate" {
		a.page = "general"
	}
	a.showMainWindow(a.page)
}
