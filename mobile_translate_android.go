//go:build android

package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

var (
	mobileTranslateScroll ui.ScrollState
	mobileTranslateInput  string
	mobileLangSheetOpen   bool
	mobileSourceSheetOpen bool
	mobileLangSheetScroll ui.ScrollState
	mobileSrcSheetScroll  ui.ScrollState
)

func (a *app) renderMobileLangSheet(c *ui.Context, at AppTheme, cfg Config, onPicked func(code string)) {
	bg := at.Surface
	mobile.Sheet(c, &mobileLangSheetOpen, mobile.SheetOptions{
		Detents:    []float32{0.6, 0.9},
		Background: &bg,
		Label:      "选择目标语言",
	}, func() {
		ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
			ui.Row(c).FillWidth().Height(52).Padding(0, 8, 0, 16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "选择目标语言").Font(fontUI).FontSize(FontSection).FontWeight(600).TextColor(at.Text).Grow(1)
				closeBtn := ui.ButtonBase(c).Key("mlang-close").Height(mobileTouchTarget).MinWidth(mobileTouchTarget).
					Padding(0, 12).Radius(RadiusSM).Center().Role(ui.RoleButton).Label("关闭")
				closeBtn.Children(func() {
					ui.Text(c, "关闭").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec).SingleLine()
				})
				if closeBtn.Clicked() {
					mobileLangSheetOpen = false
					a.settingsRefresh()
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			ui.Scroll(c).TrackScroll(&mobileLangSheetScroll).FillWidth().Grow(1).Padding(4, 0, 24, 0).Children(func() {
				ui.Column(c).FillWidth().Dividers(0.5, at.BorderHairline).Children(func() {
					for _, code := range langOptions {
						langCode := code
						name := langLabels[langCode]
						if name == "" {
							name = langCode
						}
						active := cfg.TargetLang == langCode
						row := ui.ButtonBase(c).Key("mlang-opt-"+langCode).FillWidth().Height(mobileTouchTarget).
							Padding(0, 16).AlignItems(ui.Center).Role(ui.RoleButton).Label(name)
						if active {
							row.Background(at.AccentSoft)
						} else if row.Pressed() {
							row.Background(at.SurfacePress)
						}
						row.Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
								fg := at.Text
								if active {
									fg = at.Accent
								}
								ui.Text(c, name).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(fg).Grow(1).SingleLine()
								if active {
									ui.Icon(c, iconCheck).Size(16, 16).TextColor(at.Accent)
								}
							})
						})
						if row.Clicked() {
							mygo.Haptics.Light()
							mobileLangSheetOpen = false
							onPicked(langCode)
							a.syncAndroidOverlayConfig()
							a.settingsRefresh()
						}
					}
				})
			})
		})
	})
}

func (a *app) renderMobileSourceLangSheet(c *ui.Context, at AppTheme, currentSrc string, onPicked func(code string)) {
	bg := at.Surface
	mobile.Sheet(c, &mobileSourceSheetOpen, mobile.SheetOptions{
		Detents:    []float32{0.6, 0.9},
		Background: &bg,
		Label:      "选择源语言",
	}, func() {
		ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
			ui.Row(c).FillWidth().Height(52).Padding(0, 8, 0, 16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "选择源语言").Font(fontUI).FontSize(FontSection).FontWeight(600).TextColor(at.Text).Grow(1)
				closeBtn := ui.ButtonBase(c).Key("msrc-close").Height(mobileTouchTarget).MinWidth(mobileTouchTarget).
					Padding(0, 12).Radius(RadiusSM).Center().Role(ui.RoleButton).Label("关闭")
				closeBtn.Children(func() {
					ui.Text(c, "关闭").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec).SingleLine()
				})
				if closeBtn.Clicked() {
					mobileSourceSheetOpen = false
					a.settingsRefresh()
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			ui.Scroll(c).TrackScroll(&mobileSrcSheetScroll).FillWidth().Grow(1).Padding(4, 0, 24, 0).Children(func() {
				ui.Column(c).FillWidth().Dividers(0.5, at.BorderHairline).Children(func() {
					items := append([]string{"auto"}, langOptions...)
					for _, code := range items {
						langCode := code
						name := "自动检测"
						if langCode != "auto" {
							name = langLabels[langCode]
							if name == "" {
								name = langCode
							}
						}
						active := (currentSrc == "" || currentSrc == "auto") && langCode == "auto" || currentSrc == langCode
						row := ui.ButtonBase(c).Key("msrc-opt-"+langCode).FillWidth().Height(mobileTouchTarget).
							Padding(0, 16).AlignItems(ui.Center).Role(ui.RoleButton).Label(name)
						if active {
							row.Background(at.AccentSoft)
						} else if row.Pressed() {
							row.Background(at.SurfacePress)
						}
						row.Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
								fg := at.Text
								if active {
									fg = at.Accent
								}
								ui.Text(c, name).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(fg).Grow(1).SingleLine()
								if active {
									ui.Icon(c, iconCheck).Size(16, 16).TextColor(at.Accent)
								}
							})
						})
						if row.Clicked() {
							mygo.Haptics.Light()
							mobileSourceSheetOpen = false
							onPicked(langCode)
							a.settingsRefresh()
						}
					}
				})
			})
		})
	})
}

func (a *app) renderMobileTranslateView(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, bottomInset float32) {
	a.mu.Lock()
	h := a.home
	a.mu.Unlock()
	mobileTranslateInput = h.input

	trimmedInput := strings.TrimSpace(mobileTranslateInput)
	hasInput := trimmedInput != ""
	showResult := hasInput && strings.EqualFold(strings.TrimSpace(h.source), trimmedInput)
	targetLabel := langLabels[cfg.TargetLang]
	if targetLabel == "" {
		targetLabel = "简体中文"
	}

	srcCode := strings.TrimSpace(h.sourceLang)
	srcLabel := "自动检测"
	if srcCode != "" && srcCode != "auto" {
		if name := langLabels[srcCode]; name != "" {
			srcLabel = name
		}
	} else if showResult && h.detected != "" {
		if name := langLabels[h.detected]; name != "" {
			srcLabel = name + "（自动）"
		}
	}

	ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
		// Language bar: source picker + always-visible swap + target picker
		ui.Row(c).FillWidth().Padding(4, 12).AlignItems(ui.Center).Gap(6).Children(func() {
			srcBtn := ui.ButtonBase(c).Key("mtrans-src-lang").Grow(1).Height(mobileTouchTarget).Padding(0, 10).
				Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Role(ui.RoleButton).Label("选择源语言，当前" + srcLabel)
			srcBtn.Children(func() {
				ui.Text(c, srcLabel+" ▾").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).SingleLine()
			})
			if srcBtn.Clicked() {
				mygo.Haptics.Light()
				mobileSourceSheetOpen = true
				mobileSrcSheetScroll.Y = 0
				a.settingsRefresh()
			}

			swapBtn := ui.ButtonBase(c).Key("mtrans-swap").Size(mobileTouchTarget, mobileTouchTarget).
				Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Shrink(0).
				Role(ui.RoleButton).Label("互换源语言和目标语言")
			swapBtn.Children(func() {
				ui.Icon(c, iconSwap).Size(18, 18).TextColor(at.Accent)
			})
			if swapBtn.Clicked() {
				mygo.Haptics.Light()
				a.swapTranslateLanguages(cfg, h, showResult)
				a.syncAndroidOverlayConfig()
				a.settingsRefresh()
			}

			dstBtn := ui.ButtonBase(c).Key("mtrans-lang").Grow(1).Height(mobileTouchTarget).Padding(0, 10).
				Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Role(ui.RoleButton).Label("选择目标语言，当前" + targetLabel)
			dstBtn.Children(func() {
				ui.Text(c, targetLabel+" ▾").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).SingleLine()
			})
			if dstBtn.Clicked() {
				mygo.Haptics.Light()
				mobileLangSheetOpen = true
				mobileLangSheetScroll.Y = 0
				a.settingsRefresh()
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

		// Vertical input block
		ui.Column(c).FillWidth().Padding(12, 16, 12, 16).Gap(10).Children(func() {
			ti := ui.TextInput(c, &mobileTranslateInput).FillWidth().Height(112).Multiline(true).
				FontSize(FontBody).Placeholder("输入或粘贴文本开始翻译").
				OnSubmit(func() {
					q := strings.TrimSpace(mobileTranslateInput)
					if q != "" {
						a.mu.Lock()
						a.home.input = mobileTranslateInput
						a.home.tab = "translate"
						a.mu.Unlock()
						a.homeSubmit(q)
					}
				})
			if ti.Changed() {
				a.mu.Lock()
				a.home.input = mobileTranslateInput
				a.mu.Unlock()
			}

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				if SecondaryButton(c, t, "粘贴").Height(mobileTouchTarget).Padding(0, 14).Radius(RadiusSM).
					Label("粘贴剪贴板").Clicked() {
					clip := strings.TrimSpace(mygo.Clipboard.ReadText())
					if clip == "" {
						a.setActionSavedMsg("剪贴板为空")
						a.settingsRefresh()
					} else {
						mygo.Haptics.Light()
						mobileTranslateInput = clip
						a.mu.Lock()
						a.home.input = clip
						a.home.tab = "translate"
						a.mu.Unlock()
						a.homeSubmit(clip)
					}
				}
				if hasInput {
					if SecondaryButton(c, t, "清空").Height(mobileTouchTarget).Padding(0, 14).Radius(RadiusSM).
						Label("清空输入").Clicked() {
						mygo.Haptics.Light()
						mobileTranslateInput = ""
						a.homeClear()
					}
					ui.Text(c, fmt.Sprintf("%d 字", utf8.RuneCountInString(trimmedInput))).
						Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).SingleLine()
				}
				ui.Spacer(c).Grow(1)
				if PrimaryButton(c, t, "翻译", !hasInput || h.busy).Height(mobileTouchTarget).Padding(0, 20).Radius(RadiusSM).
					Label("翻译").Clicked() {
					mygo.Haptics.Light()
					q := strings.TrimSpace(mobileTranslateInput)
					a.mu.Lock()
					a.home.input = mobileTranslateInput
					a.home.tab = "translate"
					a.mu.Unlock()
					a.homeSubmit(q)
				}
			})
		})
		ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

		// Vertical result stage
		padBottom := bottomInset + 28
		ui.Scroll(c).TrackScroll(&mobileTranslateScroll).FillWidth().Grow(1).Padding(16, 16, padBottom, 16).Children(func() {
			if !showResult {
				if strings.TrimSpace(h.target) != "" {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						ui.Text(c, "上次译文（点击「翻译」更新）").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted)
						ui.Text(c, h.target).Font(fontUI).FontSize(FontBody).FontWeight(400).LineHeight(1.6).TextColor(at.TextSec).Wrap()
					})
					return
				}
				ui.Column(c).FillWidth().Padding(24, 0).Gap(6).Children(func() {
					ui.Text(c, "输入或粘贴文本开始翻译").Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.TextSec).Wrap()
					ui.Text(c, fmt.Sprintf("当前引擎：%s（可在「设置」切换微软 / 有道 / 谷歌）", mobileEngineLabel(cfg.EngineMode))).
						Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).Wrap()
				})
				return
			}

			ui.Column(c).FillWidth().Gap(12).Children(func() {
				if h.busy {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Spinner(c).Size(16, 16).TextColor(at.Accent)
						ui.Text(c, "正在翻译…").Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.TextSec)
					})
					return
				}
				if strings.TrimSpace(h.errText) != "" {
					ui.Text(c, h.errText).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Danger).Wrap()
					if SecondaryButton(c, t, "重试").Height(mobileTouchTarget).Padding(0, 18).Radius(RadiusSM).
						Label("重试翻译").Clicked() {
						mygo.Haptics.Light()
						a.homeTranslate(trimmedInput, true)
					}
					return
				}
				if strings.TrimSpace(h.target) != "" {
					meta := "译文"
					if h.engine != "" {
						meta = fmt.Sprintf("%s · %dms", h.engine, h.elapsed.Milliseconds())
					}
					ui.Text(c, meta).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).SingleLine()

					ui.Row(c).FillWidth().AlignItems(ui.Stretch).Background(at.AccentSoft).Padding(12, 14).Gap(10).Children(func() {
						ui.Box(c).Width(3).Background(at.Accent)
						ui.Text(c, h.target).Font(fontUI).FontSize(FontBody).FontWeight(400).LineHeight(1.6).TextColor(at.Text).Grow(1).Wrap()
					})

					ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
						copyBtn := ui.ButtonBase(c).Key("mtrans-copy").Height(mobileTouchTarget).Padding(0, 14).
							Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Role(ui.RoleButton).Label("复制译文")
						copyBtn.Children(func() {
							ui.Text(c, "复制译文").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).SingleLine()
						})
						if copyBtn.Clicked() {
							mygo.Haptics.Light()
							a.copyToClipboard(strings.TrimSpace(h.target))
							a.setActionSavedMsg("已复制译文")
							a.settingsRefresh()
						}

						srcSpeak := ui.ButtonBase(c).Key("mtrans-speak-src").Height(mobileTouchTarget).Padding(0, 14).
							Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Role(ui.RoleButton).Label("读原文")
						srcSpeak.Children(func() {
							ui.Text(c, "读原文").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec).SingleLine()
						})
						if srcSpeak.Clicked() {
							mygo.Haptics.Light()
							if h.detected == "" || langPrefix(h.detected) == "en" {
								mobileSpeakWord(trimmedInput, mobilePreferUS)
							} else {
								PlaySpeechLang(trimmedInput, h.detected, mobilePreferUS)
							}
						}

						dstSpeak := ui.ButtonBase(c).Key("mtrans-speak-dst").Height(mobileTouchTarget).Padding(0, 14).
							Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Role(ui.RoleButton).Label("读译文")
						dstSpeak.Children(func() {
							ui.Text(c, "读译文").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Accent).SingleLine()
						})
						if dstSpeak.Clicked() {
							mygo.Haptics.Light()
							if langPrefix(cfg.TargetLang) == "en" {
								mobileSpeakWord(h.target, mobilePreferUS)
							} else {
								PlaySpeechLang(h.target, cfg.TargetLang, mobilePreferUS)
							}
						}
					})
				}
			})
		})
	})

	a.renderMobileLangSheet(c, at, cfg, func(code string) {
		a.store.Update(func(c *Config) { c.TargetLang = code })
		a.mu.Lock()
		src := strings.TrimSpace(a.home.input)
		if src == "" {
			src = strings.TrimSpace(a.home.source)
		}
		a.mu.Unlock()
		if src != "" {
			a.homeTranslate(src, false)
		}
	})

	a.renderMobileSourceLangSheet(c, at, srcCode, func(code string) {
		a.mu.Lock()
		a.home.sourceLang = code
		src := strings.TrimSpace(a.home.input)
		a.mu.Unlock()
		if src != "" {
			a.homeTranslate(src, false)
		}
	})
}
