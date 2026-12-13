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
	mobileLangSheetScroll ui.ScrollState
)

func mobileEngineLabel(mode string) string {
	switch mode {
	case "microsoft":
		return "微软"
	case "youdao":
		return "有道"
	case "google":
		return "谷歌"
	default:
		return "自动兜底"
	}
}

func (a *app) renderMobileLangSheet(c *ui.Context, at AppTheme, cfg Config, onPicked func(code string)) {
	bg := at.Surface
	mobile.Sheet(c, &mobileLangSheetOpen, mobile.SheetOptions{
		Detents:    []float32{0.58, 0.9},
		Background: &bg,
		Label:      "选择目标语言",
	}, func() {
		ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
			ui.Row(c).FillWidth().Height(48).Padding(0, 18).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "选择目标语言").Font(fontUI).FontSize(16).FontWeight(600).TextColor(at.Text).Grow(1)
				closeBtn := ui.ButtonBase(c).Key("mlang-close").Height(40).Padding(0, 10).Radius(10).Center()
				closeBtn.Children(func() {
					ui.Text(c, "关闭").Font(fontUI).FontSize(13.5).TextColor(at.TextSec).SingleLine()
				})
				if closeBtn.Clicked() {
					mobileLangSheetOpen = false
					a.settingsRefresh()
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			ui.Scroll(c).TrackScroll(&mobileLangSheetScroll).FillWidth().Grow(1).Padding(6, 0, 24, 0).Children(func() {
				ui.Column(c).FillWidth().Dividers(0.5, at.BorderHairline).Children(func() {
					for _, code := range langOptions {
						langCode := code
						name := langLabels[langCode]
						if name == "" {
							name = langCode
						}
						active := cfg.TargetLang == langCode
						row := ui.ButtonBase(c).Key("mlang-opt-"+langCode).FillWidth().Height(48).Padding(0, 20).AlignItems(ui.Center)
						if active {
							row.Background(at.AccentSoft)
						} else if row.Pressed() {
							row.Background(at.SurfacePress)
						}
						row.Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
								fg := at.Text
								weight := 400
								if active {
									fg = at.Accent
									weight = 600
								}
								ui.Text(c, name).Font(fontUI).FontSize(15).FontWeight(weight).TextColor(fg).Grow(1).SingleLine()
								if active {
									ui.Icon(c, iconCheck).Size(16, 16).TextColor(at.Accent)
								}
							})
						})
						if row.Clicked() {
							mygo.Haptics.Light()
							mobileLangSheetOpen = false
							onPicked(langCode)
							a.settingsRefresh()
						}
					}
				})
			})
		})
	})
}

func (a *app) renderMobileTranslateView(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config) {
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

	canSwap := showResult && h.detected != "" && h.detected != cfg.TargetLang && strings.TrimSpace(h.target) != ""

	ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
		ui.Row(c).FillWidth().Height(54).Padding(0, 14).AlignItems(ui.Center).Gap(8).Children(func() {
			srcLabel := "自动检测"
			if showResult && h.detected != "" {
				if name := langLabels[h.detected]; name != "" {
					srcLabel = name
				}
			}
			ui.Text(c, srcLabel).Font(fontUI).FontSize(13.5).TextColor(at.TextSec).SingleLine()

			if canSwap {
				swapBtn := ui.ButtonBase(c).Key("mtrans-swap").Height(40).Padding(0, 10).Radius(12).
					Background(at.SurfaceSubtle).Center().Shrink(0)
				swapBtn.Children(func() {
					ui.Text(c, "⇄").Font(fontUI).FontSize(15).FontWeight(600).TextColor(at.Accent).SingleLine()
				})
				if swapBtn.Clicked() {
					mygo.Haptics.Light()
					nextTarget := h.detected
					nextInput := strings.TrimSpace(h.target)
					a.store.Update(func(c *Config) { c.TargetLang = nextTarget })
					mobileTranslateInput = nextInput
					a.mu.Lock()
					a.home.input = nextInput
					a.home.tab = "translate"
					a.mu.Unlock()
					a.homeSubmit(nextInput)
					a.settingsRefresh()
				}
			} else {
				ui.Text(c, "→").Font(fontUI).FontSize(14).TextColor(at.TextMuted).SingleLine()
			}

			langBtn := ui.ButtonBase(c).Key("mtrans-lang").Height(40).Padding(0, 12).Radius(12).
				Background(at.SurfaceSubtle).Border(1, at.BorderSubtle).Center().Shrink(0)
			langBtn.Children(func() {
				ui.Text(c, targetLabel+" ▾").Font(fontUI).FontSize(13.5).FontWeight(500).TextColor(at.Text).SingleLine()
			})
			if langBtn.Clicked() {
				mygo.Haptics.Light()
				mobileLangSheetOpen = true
				mobileLangSheetScroll.Y = 0
				a.settingsRefresh()
			}

			ui.Spacer(c).Grow(1)
			copyTarget := ""
			if showResult {
				copyTarget = strings.TrimSpace(h.target)
			}
			if PrimaryButton(c, t, "复制", copyTarget == "").Height(40).Padding(0, 14).Radius(12).Clicked() {
				mygo.Haptics.Light()
				a.copyToClipboard(copyTarget)
				a.setActionSavedMsg("已复制译文")
				a.settingsRefresh()
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

		ui.Column(c).FillWidth().Padding(12, 16, 12, 16).Gap(10).Children(func() {
			ti := ui.TextInput(c, &mobileTranslateInput).FillWidth().Height(112).Multiline(true).
				FontSize(15).Placeholder("输入或粘贴文本（有道 / 微软 / 谷歌免费直连）").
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
				if SecondaryButton(c, t, "粘贴").Height(44).Padding(0, 14).Radius(12).Clicked() {
					if clip := strings.TrimSpace(mygo.Clipboard.ReadText()); clip != "" {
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
					if SecondaryButton(c, t, "清空").Height(44).Padding(0, 14).Radius(12).Clicked() {
						mygo.Haptics.Light()
						mobileTranslateInput = ""
						a.homeClear()
					}
					ui.Text(c, fmt.Sprintf("%d 字", utf8.RuneCountInString(trimmedInput))).
						Font(fontUI).FontSize(12).TextColor(at.TextMuted).SingleLine()
				}
				ui.Spacer(c).Grow(1)
				if PrimaryButton(c, t, "翻译", !hasInput || h.busy).Height(44).Padding(0, 22).Radius(12).Clicked() {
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

		ui.Scroll(c).TrackScroll(&mobileTranslateScroll).FillWidth().Grow(1).Padding(16, 16, 28, 16).Children(func() {
			if !showResult {
				if strings.TrimSpace(h.target) != "" {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						ui.Text(c, "上次译文（点击「翻译」更新）").Font(fontUI).FontSize(12).TextColor(at.TextMuted)
						ui.Text(c, h.target).Font(fontUI).FontSize(16).LineHeight(1.6).TextColor(at.TextMuted).Wrap()
					})
					return
				}
				ui.Box(c).FillWidth().Padding(28, 12).Center().Children(func() {
					ui.Text(c, fmt.Sprintf("当前引擎：%s（可在「设置」切换有道 / 微软 / 谷歌）", mobileEngineLabel(cfg.EngineMode))).
						Font(fontUI).FontSize(13.5).TextColor(at.TextMuted).Wrap()
				})
				return
			}

			ui.Column(c).FillWidth().Gap(12).Children(func() {
				if h.busy {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Spinner(c).Size(16, 16).TextColor(at.Accent)
						ui.Text(c, "正在翻译…").Font(fontUI).FontSize(14).TextColor(at.TextMuted)
					})
					return
				}
				if strings.TrimSpace(h.errText) != "" {
					ui.Text(c, h.errText).Font(fontUI).FontSize(14).TextColor(t.Danger).Wrap()
					if SecondaryButton(c, t, "重试").Height(44).Padding(0, 18).Radius(12).Clicked() {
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
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, meta).Font(fontUI).FontSize(12.5).TextColor(at.TextMuted).Grow(1).SingleLine()
						srcSpeak := ui.ButtonBase(c).Key("mtrans-speak-src").Height(36).Padding(0, 12).Radius(12).
							Background(at.SurfaceSubtle).Center().Shrink(0)
						srcSpeak.Children(func() {
							ui.Text(c, "读原文").Font(fontUI).FontSize(12.5).TextColor(at.TextSec).SingleLine()
						})
						if srcSpeak.Clicked() {
							mygo.Haptics.Light()
							if h.detected == "" || langPrefix(h.detected) == "en" {
								mobileSpeakWord(trimmedInput, mobilePreferUS)
							} else {
								PlaySpeechLang(trimmedInput, h.detected, mobilePreferUS)
							}
						}

						dstSpeak := ui.ButtonBase(c).Key("mtrans-speak-dst").Height(36).Padding(0, 12).Radius(12).
							Background(at.SurfaceSubtle).Center().Shrink(0)
						dstSpeak.Children(func() {
							ui.Text(c, "读译文").Font(fontUI).FontSize(12.5).TextColor(at.Accent).SingleLine()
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
					ui.Text(c, h.target).Font(fontUI).FontSize(17).LineHeight(1.65).TextColor(at.Text).Wrap()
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
}
