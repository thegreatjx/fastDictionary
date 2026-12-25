//go:build android

package main

import (
	"fastDictionary/internal/offline"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

var (
	mobileSettingsScroll ui.ScrollState
	mobileProxyDraft     string
	mobileProxyLoaded    bool
)

func applyMobileSystemBars(_ string) {
	// Daylight themes only across all platforms; always keep dark status bar icons.
	mygo.SystemBars.SetStyle(mygo.BarStyleDark)
}

func renderMobileInfoRow(c *ui.Context, at AppTheme, title, subtitle string) {
	ui.Column(c).FillWidth().Padding(10, 16).Gap(3).Children(func() {
		ui.Text(c, title).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Text).Wrap()
		if subtitle != "" {
			ui.Text(c, subtitle).Font(fontUI).FontSize(FontHelper).FontWeight(400).LineHeight(1.45).TextColor(at.TextMuted).Wrap()
		}
	})
}

func (a *app) renderMobileSettingsView(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, bottomInset float32) {
	targetLabel := langLabels[cfg.TargetLang]
	if targetLabel == "" {
		targetLabel = "简体中文"
	}
	if !mobileProxyLoaded {
		mobileProxyDraft = strings.TrimSpace(cfg.ProxyURL)
		mobileProxyLoaded = true
	}

	padBottom := bottomInset + 32
	ui.Scroll(c).TrackScroll(&mobileSettingsScroll).FillWidth().FillHeight().Padding(12, 0, padBottom, 0).Children(func() {
		ui.Column(c).FillWidth().Gap(20).Children(func() {
			mobile.Section(c, "悬浮翻译方式", func() {
				ui.Column(c).FillWidth().Padding(8, 16, 12, 16).Gap(8).Children(func() {
					for _, opt := range mobileOverlayEntryChoices() {
						active := mobileOverlayEntryMode == opt.ID
						row := ui.ButtonBase(c).Key("mover-mode-"+opt.ID).FillWidth().MinHeight(mobileTouchTarget).
							Padding(10, 12).Radius(RadiusSM).Role(ui.RoleButton).Label(opt.Title)
						if active {
							row.Background(at.AccentSoft).Border(1, at.AccentRing)
						} else {
							row.Background(at.SurfaceSubtle)
						}
						row.Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
								ui.Column(c).Grow(1).Gap(2).Children(func() {
									fg := at.Text
									if active {
										fg = at.Accent
									}
									ui.Text(c, opt.Title).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(fg).Wrap()
									ui.Text(c, opt.Desc).Font(fontUI).FontSize(FontHelper).FontWeight(400).LineHeight(1.45).TextColor(at.TextSec).Wrap()
								})
								if active {
									ui.Icon(c, iconCheck).Size(16, 16).TextColor(at.Accent)
								}
							})
						})
						if row.Clicked() && !active {
							mygo.Haptics.Light()
							a.setAndroidOverlayEntryMode(opt.ID)
						}
					}

					ui.Text(c, "已取消常驻悬浮球，屏幕不再长期挂球遮挡画面；旧配置中的悬浮球模式会自动迁回快捷磁贴单次卡片。").
						Font(fontUI).FontSize(FontHelper).FontWeight(400).LineHeight(1.45).TextColor(at.TextMuted).Wrap().Padding(4, 4, 0, 0)
				})
			})

			mobile.Section(c, "默认翻译引擎", func() {
				ui.Column(c).FillWidth().Padding(8, 16, 12, 16).Gap(8).Children(func() {
					curEngine := normalizeMobileEngineMode(cfg.EngineMode)
					ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
						for _, opt := range mobileEngineChoices() {
							active := curEngine == opt.ID
							b := ui.ButtonBase(c).Key("mengine-"+opt.ID).Height(mobileTouchTarget).Padding(0, 14).
								Radius(RadiusSM).Center().Role(ui.RoleButton).Label(opt.Name)
							fg := at.TextSec
							if active {
								b.Background(at.AccentSoft).Border(1, at.AccentRing)
								fg = at.Accent
							} else {
								b.Background(at.SurfaceSubtle)
							}
							b.Children(func() {
								ui.Text(c, opt.Name).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(fg).SingleLine()
							})
							if b.Clicked() && !active {
								mygo.Haptics.Light()
								nextMode := opt.ID
								a.store.Update(func(c *Config) {
									c.EngineMode = nextMode
								})
								a.syncAndroidOverlayConfig()
								a.settingsRefresh()
							}
						}
					})
					ui.Text(c, "智能竞速会同时请求有道 / 微软 / 谷歌，最快返回者优先显示，全部免费直连。").
						Font(fontUI).FontSize(FontHelper).FontWeight(400).LineHeight(1.45).TextColor(at.TextMuted).Wrap()
				})
			})

			mobile.Section(c, "翻译语言与发音", func() {
				langRow := ui.ButtonBase(c).Key("mset-target-lang").FillWidth().MinHeight(56).Padding(8, 16).
					Background(at.Surface).Role(ui.RoleButton).Label("默认目标语言 " + targetLabel)
				if langRow.Pressed() {
					langRow.Background(at.SurfacePress)
				}
				langRow.Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "默认目标语言").Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Text)
							ui.Text(c, targetLabel).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted)
						})
						ui.Text(c, "更改").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Accent).SingleLine()
					})
				})
				if langRow.Clicked() {
					mygo.Haptics.Light()
					mobileLangSheetOpen = true
					mobileLangSheetScroll.Y = 0
					a.settingsRefresh()
				}

				ui.Row(c).FillWidth().Padding(8, 16, 12, 16).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, "默认英语发音").Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Text).Grow(1)
					for _, acc := range []struct {
						us   bool
						name string
					}{
						{true, "美音"},
						{false, "英音"},
					} {
						active := mobilePreferUS == acc.us
						b := ui.ButtonBase(c).Key("mset-accent-"+acc.name).Height(mobileTouchTarget).Padding(0, 14).
							Radius(RadiusSM).Center().Role(ui.RoleButton).Label("默认" + acc.name)
						fg := at.TextSec
						if active {
							b.Background(at.AccentSoft).Border(1, at.AccentRing)
							fg = at.Accent
						} else {
							b.Background(at.SurfaceSubtle)
						}
						b.Children(func() {
							ui.Text(c, acc.name).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(fg).SingleLine()
						})
						if b.Clicked() && !active {
							mygo.Haptics.Light()
							mobilePreferUS = acc.us
							a.syncAndroidOverlayConfig()
							a.settingsRefresh()
						}
					}
				})
			})

			mobile.Section(c, "外观主题", func() {
				curTheme := normalizeAccentTheme(cfg.AccentTheme)
				ui.Row(c).FillWidth().Wrap().Padding(10, 16, 12, 16).Gap(8).Children(func() {
					for _, themeOpt := range mobileThemeChoices() {
						preview := newAppTheme(accentForTheme(themeOpt.ID))
						active := curTheme == themeOpt.ID
						card := ui.ButtonBase(c).Key("mtheme-"+themeOpt.ID).Width(84).MinHeight(64).Padding(6, 6).
							Radius(RadiusSM).Center().Role(ui.RoleButton).Label("主题 " + themeOpt.Label)
						if active {
							card.Background(at.AccentSoft).Border(1, at.AccentRing)
						} else {
							card.Background(at.SurfaceSubtle)
						}
						card.Children(func() {
							ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
								// Paper-scene mini preview per DESIGN.md §3
								ui.Row(c).FillWidth().Height(20).Radius(RadiusXS).Background(preview.Surface).
									Border(1, preview.BorderSubtle).Clip().AlignItems(ui.Center).Gap(6).Children(func() {
									ui.Box(c).Width(4).FillHeight().Background(preview.Accent)
									ui.Box(c).Grow(1).Height(2).Margin(0, 6, 0, 0).Background(preview.TextMuted)
								})
								fg := at.TextSec
								if active {
									fg = at.Accent
								}
								ui.Text(c, themeOpt.Label).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(fg).SingleLine()
							})
						})
						if card.Clicked() && !active {
							mygo.Haptics.Light()
							nextTheme := themeOpt.ID
							a.store.Update(func(c *Config) { c.AccentTheme = nextTheme })
							applyMobileSystemBars(nextTheme)
							a.syncAndroidOverlayConfig()
							a.settingsRefresh()
						}
					}
				})
			})

			mobile.Section(c, "网络与代理", func() {
				curProxy := normalizeProxyMode(cfg.ProxyMode)
				isCustom := curProxy == proxyModeCustom
				ui.Column(c).FillWidth().Padding(8, 16, 12, 16).Gap(10).Children(func() {
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						directBtn := ui.ButtonBase(c).Key("mproxy-direct").Grow(1).Height(mobileTouchTarget).
							Radius(RadiusSM).Center().Role(ui.RoleButton).Label("跟随系统 VPN / 直连")
						directFg := at.TextSec
						if !isCustom {
							directBtn.Background(at.AccentSoft).Border(1, at.AccentRing)
							directFg = at.Accent
						} else {
							directBtn.Background(at.SurfaceSubtle)
						}
						directBtn.Children(func() {
							ui.Text(c, "系统 VPN / 直连").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(directFg).SingleLine()
						})
						if directBtn.Clicked() && isCustom {
							mygo.Haptics.Light()
							a.store.Update(func(c *Config) { c.ProxyMode = proxyModeDirect })
							invalidateProxyCache()
							a.setActionSavedMsg("已切换为跟随系统 VPN / 网络直连")
							a.settingsRefresh()
						}

						customBtn := ui.ButtonBase(c).Key("mproxy-custom").Grow(1).Height(mobileTouchTarget).
							Radius(RadiusSM).Center().Role(ui.RoleButton).Label("自定义 HTTP 代理")
						customFg := at.TextSec
						if isCustom {
							customBtn.Background(at.AccentSoft).Border(1, at.AccentRing)
							customFg = at.Accent
						} else {
							customBtn.Background(at.SurfaceSubtle)
						}
						customBtn.Children(func() {
							ui.Text(c, "自定义代理").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(customFg).SingleLine()
						})
						if customBtn.Clicked() && !isCustom {
							mygo.Haptics.Light()
							a.store.Update(func(c *Config) { c.ProxyMode = proxyModeCustom })
							invalidateProxyCache()
							a.settingsRefresh()
						}
					})

					if isCustom {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
							ui.TextInput(c, &mobileProxyDraft).Grow(1).Height(mobileTouchTarget).
								FontSize(FontBody).Placeholder("例如 127.0.0.1:7890")
							if PrimaryButton(c, t, "保存").Height(mobileTouchTarget).Padding(0, 16).Radius(RadiusSM).Clicked() {
								mygo.Haptics.Light()
								addr := strings.TrimSpace(mobileProxyDraft)
								a.store.Update(func(c *Config) {
									c.ProxyMode = proxyModeCustom
									c.ProxyURL = addr
								})
								invalidateProxyCache()
								a.setActionSavedMsg("代理配置已保存")
								a.settingsRefresh()
							}
						})
					}

					ui.Text(c, "未配置自定义代理时由系统 VPN 或网络直接接管；Android 不会读取 Wi-Fi 代理。").
						Font(fontUI).FontSize(FontHelper).FontWeight(400).LineHeight(1.45).TextColor(at.TextMuted).Wrap()
				})
			})

			mobile.Section(c, "离线词典与版本", func() {
				dictReady, dictErr := offline.LoadStatus()
				renderMobileInfoRow(c, at, "离线 ECDICT 词典", mobileOfflineStatusText(dictReady, dictErr, offline.Count()))
				renderMobileInfoRow(c, at, "版本", fmt.Sprintf("fastDictionary Android %s (%s)", appVersion, buildStamp))
			})
		})
	})

	a.renderMobileLangSheet(c, at, cfg, func(code string) {
		a.store.Update(func(c *Config) { c.TargetLang = code })
	})
}
