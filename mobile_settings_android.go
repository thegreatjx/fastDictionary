//go:build android

package main

import (
	"fastDictionary/internal/offline"
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

var mobileSettingsScroll ui.ScrollState

func applyMobileSystemBars(accentTheme string) {
	if accentTheme == "dark" {
		mygo.SystemBars.SetStyle(mygo.BarStyleLight)
	} else {
		mygo.SystemBars.SetStyle(mygo.BarStyleDark)
	}
}

func renderMobileInfoRow(c *ui.Context, at AppTheme, title, subtitle string) {
	ui.Column(c).FillWidth().Padding(12, 16).Gap(3).Children(func() {
		ui.Text(c, title).Font(fontUI).FontSize(14.5).FontWeight(500).TextColor(at.Text).Wrap()
		if subtitle != "" {
			ui.Text(c, subtitle).Font(fontUI).FontSize(12.5).LineHeight(1.45).TextColor(at.TextMuted).Wrap()
		}
	})
}

func (a *app) renderMobileSettingsView(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config) {
	targetLabel := langLabels[cfg.TargetLang]
	if targetLabel == "" {
		targetLabel = "简体中文"
	}

	ui.Scroll(c).TrackScroll(&mobileSettingsScroll).FillWidth().FillHeight().Padding(14, 0, 32, 0).Children(func() {
		ui.Column(c).FillWidth().Gap(20).Children(func() {
			mobile.Section(c, "免费机器翻译引擎（无需 API Key）", func() {
				ui.Column(c).FillWidth().Padding(10, 16, 14, 16).Gap(10).Children(func() {
					ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
						for _, opt := range []struct{ id, name string }{
							{"race", "自动兜底"},
							{"youdao", "有道翻译"},
							{"microsoft", "微软翻译"},
							{"google", "谷歌翻译"},
						} {
							cur := cfg.EngineMode
							if cur == "" || cur == "tencent" {
								cur = "race"
							}
							active := cur == opt.id
							b := ui.ButtonBase(c).Key("mengine-"+opt.id).Height(44).Padding(0, 14).Radius(18).Center()
							fg := at.TextSec
							weight := 500
							if active {
								b.Background(at.AccentSoft)
								fg = at.Accent
								weight = 600
							} else {
								b.Background(at.SurfaceSubtle)
							}
							b.Children(func() {
								ui.Text(c, opt.name).Font(fontUI).FontSize(13.5).FontWeight(weight).TextColor(fg).SingleLine()
							})
							if b.Clicked() && !active {
								mygo.Haptics.Light()
								nextMode := opt.id
								a.store.Update(func(c *Config) {
									c.EngineMode = nextMode
								})
								a.syncAndroidOverlayConfig()
								a.settingsRefresh()
							}
						}
					})
					ui.Text(c, "自动兜底按「有道 → 微软 → 谷歌」阶梯补位，首位超时或出错时自动无缝切换，全部免费直连。").
						Font(fontUI).FontSize(12.5).LineHeight(1.45).TextColor(at.TextMuted).Wrap()
				})
			})

			mobile.Section(c, "悬浮翻译球与划词弹窗", func() {
				ui.Column(c).FillWidth().Padding(12, 16, 14, 16).Gap(12).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, "屏幕边缘悬浮球").Font(fontUI).FontSize(14.5).FontWeight(500).TextColor(at.Text).Grow(1)
						badgeLabel := "已关闭"
						badgeBg := at.SurfaceSubtle
						badgeFg := at.TextMuted
						if mobileOverlayStatus.Running {
							badgeLabel = "运行中"
							badgeBg = at.AccentSoft
							badgeFg = at.Accent
						} else if !mobileOverlayStatus.HasPermission {
							badgeLabel = "待授权"
						}
						ui.Box(c).Padding(4, 10).Radius(12).Background(badgeBg).Children(func() {
							ui.Text(c, badgeLabel).Font(fontUI).FontSize(12).FontWeight(600).TextColor(badgeFg).SingleLine()
						})
					})

					ui.Text(c, "在任意 App 划词点击「复制」后轻点边缘悬浮球，即可就地弹出原文与译文卡片，无需切换窗口；按住悬浮球拖到底部 ✕ 可随时关闭。").
						Font(fontUI).FontSize(12.5).LineHeight(1.5).TextColor(at.TextMuted).Wrap()

					if mobileOverlayStatus.Running {
						c.Key("moverlay-stop")
						if SecondaryButton(c, t, "关闭悬浮翻译球").FillWidth().Height(44).Radius(12).Clicked() {
							mygo.Haptics.Light()
							a.toggleAndroidFloatingOverlay(false)
						}
					} else if mobileOverlayStatus.HasPermission {
						c.Key("moverlay-start")
						if PrimaryButton(c, t, "开启悬浮翻译球").FillWidth().Height(44).Radius(12).Clicked() {
							mygo.Haptics.Light()
							a.toggleAndroidFloatingOverlay(true)
						}
					} else {
						c.Key("moverlay-perm")
						if PrimaryButton(c, t, "授权并开启悬浮球").FillWidth().Height(44).Radius(12).Clicked() {
							mygo.Haptics.Light()
							a.toggleAndroidFloatingOverlay(true)
						}
					}
				})

				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

				renderMobileInfoRow(c, at,
					"快捷磁贴与划词就地弹窗",
					"• 下拉状态栏编辑快捷开关，添加「fast悬浮译」磁贴，随时一键呼出或关闭。\n• 选中文字后点击系统菜单里的「fast词典」，也会直接弹出悬浮卡片，看完点空白处即可回到原页面。",
				)
			})

			mobile.Section(c, "翻译语言与发音", func() {
				langRow := mobile.ListRow(c, mobile.RowOptions{
					Title:    "默认目标语言",
					Subtitle: targetLabel,
					Trailing: func() {
						ui.Text(c, "更改 ▸").Font(fontUI).FontSize(13).TextColor(at.Accent).SingleLine()
					},
				}).Key("mset-target-lang")
				if langRow.Clicked() {
					mygo.Haptics.Light()
					mobileLangSheetOpen = true
					mobileLangSheetScroll.Y = 0
					a.settingsRefresh()
				}

				ui.Row(c).FillWidth().Padding(10, 16, 12, 16).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, "默认英语发音").Font(fontUI).FontSize(14).TextColor(at.Text).Grow(1)
					for _, acc := range []struct {
						us   bool
						name string
					}{
						{true, "美音"},
						{false, "英音"},
					} {
						active := mobilePreferUS == acc.us
						b := ui.ButtonBase(c).Key("mset-accent-"+acc.name).Height(44).Padding(0, 14).Radius(16).Center()
						fg := at.TextSec
						weight := 500
						if active {
							b.Background(at.AccentSoft)
							fg = at.Accent
							weight = 600
						} else {
							b.Background(at.SurfaceSubtle)
						}
						b.Children(func() {
							ui.Text(c, acc.name).Font(fontUI).FontSize(13.5).FontWeight(weight).TextColor(fg).SingleLine()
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
				ui.Row(c).FillWidth().Wrap().Padding(10, 16, 12, 16).Gap(8).Children(func() {
					for _, themeOpt := range []struct{ id, name string }{
						{"classic", "澄澈白"},
						{"paper", "护眼暖纸"},
						{"dark", "深色"},
					} {
						active := cfg.AccentTheme == themeOpt.id
						if themeOpt.id == "classic" && (cfg.AccentTheme == "" || cfg.AccentTheme == "sky") {
							active = true
						}
						b := ui.ButtonBase(c).Key("mtheme-"+themeOpt.id).Height(44).Padding(0, 14).Radius(18).Center()
						fg := at.TextSec
						weight := 500
						if active {
							b.Background(at.AccentSoft)
							fg = at.Accent
							weight = 600
						} else {
							b.Background(at.SurfaceSubtle)
						}
						b.Children(func() {
							ui.Text(c, themeOpt.name).Font(fontUI).FontSize(13.5).FontWeight(weight).TextColor(fg).SingleLine()
						})
						if b.Clicked() && !active {
							mygo.Haptics.Light()
							nextTheme := themeOpt.id
							a.store.Update(func(c *Config) { c.AccentTheme = nextTheme })
							applyMobileSystemBars(nextTheme)
							a.syncAndroidOverlayConfig()
							a.settingsRefresh()
						}
					}
				})
			})

			mobile.Section(c, "性能与离线词典", func() {
				dictStatus := "后台索引准备中…"
				if offline.Ready() {
					dictStatus = fmt.Sprintf("已就绪（mmap 零拷贝，共收录 %d 词条）", offline.Count())
				}
				renderMobileInfoRow(c, at, "离线 ECDICT 词典", dictStatus)
				renderMobileInfoRow(c, at, "版本", fmt.Sprintf("fastDictionary Android %s (%s)", appVersion, buildStamp))
			})
		})
	})

	a.renderMobileLangSheet(c, at, cfg, func(code string) {
		a.store.Update(func(c *Config) { c.TargetLang = code })
		a.syncAndroidOverlayConfig()
	})
}
