package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type homeState struct {
	input    string
	tab      string
	source   string
	target   string
	engine   string
	detected string
	errText  string
	busy     bool
	elapsed  time.Duration
	dict     *YoudaoDict
	gdict    *DictResult

	gen              requestToken
	aiGen            requestToken
	aiCancel         context.CancelFunc
	aiBusy           bool
	aiBusyTab        string
	aiText           string
	aiRefining       bool
	aiRefineErr      string
	aiRefineGen      requestToken
	aiRefineCancel   context.CancelFunc
	wordDetail       string
	wordDetailBusy   bool
	wordDetailErr    string
	wordDetailGen    requestToken
	wordDetailCancel context.CancelFunc

	grammarResult        *SentenceAnalysisResult
	grammarResultPrefill bool
	grammarSaved         bool
	onlyTrunk            bool
	showSlashes          bool
	showTree             bool

	writingResult *ImproveWritingResult
	writingSaved  bool
	wordSaved     bool
	transSaved    bool

	recent []string
}

func (h *homeState) cancelRefineLocked() {
	if h.aiRefineCancel != nil {
		h.aiRefineCancel()
		h.aiRefineCancel = nil
	}
	h.aiRefineGen++
	h.aiRefining = false
	h.aiRefineErr = ""
}

func (h *homeState) cancelWordDetailLocked() {
	if h.wordDetailCancel != nil {
		h.wordDetailCancel()
		h.wordDetailCancel = nil
	}
	h.wordDetailGen++
	h.wordDetailBusy = false
	h.wordDetail = ""
	h.wordDetailErr = ""
}

func enabledHomeTabs(cfg Config) []SegmentedOption[string] {
	opts := []SegmentedOption[string]{
		{Value: "translate", Label: "翻译与词典"},
	}
	if isPopupModeEnabled(cfg, modeGrammar) {
		opts = append(opts, SegmentedOption[string]{Value: "grammar", Label: "长难句拆解"})
	}
	if isPopupModeEnabled(cfg, modeWriting) {
		opts = append(opts, SegmentedOption[string]{Value: "writing", Label: "写作润色"})
	}
	return opts
}

func isHomeTabEnabled(cfg Config, tab string) bool {
	switch tab {
	case "grammar":
		return isPopupModeEnabled(cfg, modeGrammar)
	case "writing":
		return isPopupModeEnabled(cfg, modeWriting)
	default:
		return true
	}
}

func (a *app) pageHome(c *ui.Context, t *ui.Theme, cfg Config) {
	at := appTheme(t)

	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
		ui.Column(c).Grow(1).Gap(Space1).Children(func() {
			PageTitle(c, t, "查词与翻译", "输入单词或段落即查；划词与截图随时可用。")
		})
		ui.Row(c).Gap(Space1).AlignItems(ui.Center).Shrink(0).Children(func() {
			btnPaste := ui.ButtonBase(c).Height(HeightCompact).Radius(RadiusSM).Padding(0, Space2+2).
				Background(ui.Transparent).Center()
			if btnPaste.Hovered() {
				btnPaste.Background(at.SurfaceHover)
			}
			btnPaste.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, iconCopy).Size(14, 14).TextColor(at.TextSec)
					ui.Text(c, "粘贴并翻译").Font(fontUI).FontSize(FontHelper).FontWeight(500).TextColor(at.TextSec).SingleLine()
				})
			})
			if btnPaste.Clicked() {
				if clip := strings.TrimSpace(mygo.Clipboard.ReadText()); clip != "" {
					a.home.input = clip
					a.homeSubmit(clip)
				}
			}

			btnShot := ui.ButtonBase(c).Height(HeightCompact).Radius(RadiusSM).Padding(0, Space2+2).
				Background(ui.Transparent).Center().
				Tooltip("框选屏幕区域并识别翻译 (" + cfg.HotkeyScreenshot + ")")
			if btnShot.Hovered() {
				btnShot.Background(at.SurfaceHover)
			}
			btnShot.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, iconScreenshot).Size(14, 14).TextColor(at.TextSec)
					ui.Text(c, "截图翻译").Font(fontUI).FontSize(FontHelper).FontWeight(500).TextColor(at.TextSec).SingleLine()
				})
			})
			if btnShot.Clicked() {
				a.TriggerScreenshotOCR()
			}
		})
	})

	a.mu.Lock()
	h := a.home
	a.mu.Unlock()

	if h.tab == "" || !isHomeTabEnabled(cfg, h.tab) {
		h.tab = "translate"
	}

	a.mu.Lock()
	a.noteFeedbackLocked()
	feedback := ""
	if a.feedbackVisibleLocked() {
		feedback = a.actionSavedMsg
	}
	a.mu.Unlock()
	if feedback != "" {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Icon(c, iconInfo).Size(FontHelper, FontHelper).TextColor(at.TextMuted)
			ui.Text(c, feedback).Font(fontUI).FontSize(FontHelper).TextColor(at.TextSec).Wrap().Grow(1)
		})
	}

	hasResult := strings.TrimSpace(h.source) != "" || h.busy
	inputH := float32(116)
	if hasResult {
		inputH = 84
	}

	ui.Column(c).FillWidth().Gap(Space4).Children(func() {
		inputCard := ui.Box(c).FillWidth().Radius(RadiusTrack).
			Background(at.Surface).Border(1, at.BorderCtrl).Clip()
		inputCard.Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				ta := ui.TextArea(c, &a.home.input).Height(inputH).FillWidth().
					BorderWidth(0).Background(ui.Transparent).FocusRing(false).
					Padding(Space3, Space4).FontSize(14).LineHeight(1.55).
					Placeholder("输入单词、短语或段落 · 回车翻译 · Shift+回车换行").
					OnTextKey(func(k ui.TextKey) bool {
						if k.Key == ui.KeyEnter && k.Mods&ui.Shift == 0 {
							if txt := CleanSelectionText(k.Text()); txt != "" {
								a.home.input = k.Text()
								a.homeSubmit(txt)
							}
							return true
						}
						return false
					})
				if ta.Focused() {
					inputCard.Border(1, at.AccentRing)
				}

				ui.Box(c).FillWidth().Height(1).Background(at.BorderSubtle)

				ui.Box(c).FillWidth().Padding(Space2, Space3).Background(at.Canvas.Alpha(0.6)).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
						targetLabel := langLabels[cfg.TargetLang]
						if targetLabel == "" {
							targetLabel = "简体中文"
						}
						ui.Text(c, "自动检测").Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted).SingleLine()
						ui.MenuButton(c, "→ "+targetLabel, func(m *ui.Menu) {
							buildLangMenu(m, cfg.TargetLang, func(code string) {
								a.store.Update(func(c *Config) { c.TargetLang = code })
								a.mu.Lock()
								src := a.home.source
								a.mu.Unlock()
								if src != "" {
									a.homeTranslate(src, false)
								}
							})
						}).Height(24).FontSize(FontHelper).Shrink(0)
						runeCount := len([]rune(strings.TrimSpace(a.home.input)))
						if runeCount > 0 {
							ui.Text(c, fmt.Sprintf("%d 字", runeCount)).Font(fontMono).
								FontFeatures("tnum").FontSize(FontMicro).TextColor(at.TextMuted)
						}
						if prob := cfg.AISetupProblem(); prob != "" {
							btnAI := ui.ButtonBase(c).Height(24).Radius(RadiusXS).Padding(0, Space2).
								Background(at.TintSurface).Border(1, at.TintBorder)
							if btnAI.Hovered() {
								btnAI.Background(at.AccentSoft)
							}
							btnAI.Children(func() {
								ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
									ui.Icon(c, iconSparkles).Size(12, 12).TextColor(at.Accent)
									ui.Text(c, "配置 AI 服务后可解锁精翻与拆解（"+prob+"）").
										Font(fontUI).FontSize(FontMicro).FontWeight(500).TextColor(at.Accent).SingleLine()
								})
							})
							if btnAI.Clicked() {
								a.page = "ai"
								a.settingsRefresh()
							}
						}
						ui.Spacer(c).Grow(1)
						if strings.TrimSpace(a.home.input) != "" || h.source != "" {
							if GhostButton(c, t, "清空").Height(HeightCompact).Clicked() {
								a.homeClear()
							}
						}
						if PrimaryButton(c, t, "翻译", strings.TrimSpace(a.home.input) == "").Height(HeightCompact).Clicked() {
							a.homeSubmit(a.home.input)
						}
					})
				})
			})
		})

		if !hasResult {
			a.renderHomeIdleStrip(c, t, at, cfg, h)
			return
		}

		tabs := enabledHomeTabs(cfg)
		if len(tabs) > 1 || h.source != "" {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
				if len(tabs) > 1 {
					SegmentedControlMapped(c, false, h.tab, func(tab string) {
						a.homeSwitchTab(tab)
					}, tabs...)
				}
				ui.Spacer(c).Grow(1)
				if h.source != "" {
					if GhostButton(c, t, "重新生成").Clicked() {
						a.homeRunTab(h.tab, h.source, true)
					}
				}
			})
		}

		if h.errText != "" {
			SurfaceCard(c, t).Background(dangerSoft(t)).Border(1, dangerLine(t)).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
					ui.Icon(c, iconInfo).Size(IconSize, IconSize).TextColor(at.Danger)
					ui.Text(c, h.errText).Font(fontUI).FontSize(FontHelper).TextColor(at.Danger).Wrap().Grow(1)
				})
			})
		}

		switch h.tab {
		case "grammar":
			a.renderHomeGrammarTab(c, t, at, cfg, h)
		case "writing":
			a.renderHomeWritingTab(c, t, at, cfg, h)
		default:
			a.renderHomeTranslateTab(c, t, at, cfg, h)
		}
	})
}

func (a *app) renderHomeIdleStrip(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, h homeState) {
	vocabStore := GetVocabularyStore()
	recent := h.recent
	if len(recent) == 0 {
		entries := vocabStore.Filter("all", "")
		for i := 0; i < len(entries) && i < 8; i++ {
			term := strings.TrimSpace(entries[i].Term)
			if term != "" && len([]rune(term)) <= 40 {
				recent = append(recent, term)
			}
		}
	}
	if len(recent) > 0 {
		ui.Column(c).FillWidth().Gap(Space2).Padding(0, 2).Children(func() {
			ui.Text(c, "快捷复查").Font(fontUI).FontSize(FontHelper).FontWeight(600).TextColor(at.TextMuted)
			ui.Row(c).FillWidth().Wrap().Gap(Space2).Children(func() {
				for _, item := range recent {
					term := item
					b := ui.ButtonBase(c).Height(HeightCompact).Radius(RadiusSM).Padding(0, Space3).
						Background(at.Surface).Border(1, at.BorderSubtle).Center()
					if b.Hovered() {
						b.Background(at.SurfaceHover).Border(1, at.BorderHover)
					}
					b.Children(func() {
						ui.Text(c, TruncateEllipsis(term, 24)).Font(fontUI).FontSize(FontHelper).TextColor(at.TextSec).SingleLine()
					})
					if b.Clicked() {
						a.home.input = term
						a.homeSubmit(term)
					}
				}
			})
		})
	} else {
		examples := []struct {
			label string
			query string
		}{
			{label: "serendipity", query: "serendipity"},
			{label: "长难句示例", query: "Although the initial experiment succeeded, several edge cases remain to be verified."},
			{label: "中译英示例", query: "请帮我把这段技术方案总结成简洁英文"},
		}
		ui.Column(c).FillWidth().Gap(Space2).Padding(0, 2).Children(func() {
			ui.Text(c, "快速试一试").Font(fontUI).FontSize(FontHelper).FontWeight(600).TextColor(at.TextMuted)
			ui.Row(c).FillWidth().Wrap().Gap(Space2).Children(func() {
				for _, ex := range examples {
					q := ex.query
					b := ui.ButtonBase(c).Height(HeightCompact).Radius(RadiusSM).Padding(0, Space3).
						Background(at.Surface).Border(1, at.BorderSubtle).Center()
					if b.Hovered() {
						b.Background(at.SurfaceHover).Border(1, at.BorderHover)
					}
					b.Children(func() {
						ui.Text(c, ex.label).Font(fontUI).FontSize(FontHelper).TextColor(at.TextSec).SingleLine()
					})
					if b.Clicked() {
						a.home.input = q
						a.homeSubmit(q)
					}
				}
			})
		})
	}

	extraHints := []shortcutHint{
		{"输入弹窗", strings.TrimSpace(cfg.HotkeyInput)},
		{"截图翻译", strings.TrimSpace(cfg.HotkeyScreenshot)},
	}
	hasHint := false
	for _, h := range extraHints {
		if h.key != "" {
			hasHint = true
			break
		}
	}
	if hasHint {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Padding(0, 2).Children(func() {
			for _, h := range extraHints {
				if h.key == "" {
					continue
				}
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, h.label).Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted).SingleLine()
					KeycapBadge(c, t, h.key)
				})
			}
		})
	}
}

type shortcutHint struct {
	label string
	key   string
}

func formatShortcutHints(items ...shortcutHint) string {
	var parts []string
	for _, it := range items {
		k := strings.TrimSpace(it.key)
		if k != "" {
			parts = append(parts, it.label+" "+k)
		}
	}
	return strings.Join(parts, "  ·  ")
}

func (a *app) renderHomeTranslateTab(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, h homeState) {
	if h.busy {
		SurfaceCard(c, t).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Padding(Space2, 0).Children(func() {
				ui.Spinner(c).Size(14, 14).TextColor(at.Accent)
				ui.Text(c, "正在查询与翻译…").Font(fontUI).FontSize(FontControl).TextColor(at.TextMuted)
			})
		})
		return
	}

	if h.dict != nil || h.gdict != nil {
		SurfaceCard(c, t).Children(func() {
			ui.Column(c).FillWidth().Gap(Space3).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
					ui.Text(c, strings.TrimSpace(h.source)).Font(fontHeadword).FontSize(22).FontWeight(700).TextColor(at.Text).Grow(1)
					if IconButton(c, t, iconCopy, "复制单词").Clicked() {
						mygo.Clipboard.WriteText(h.source)
						a.mu.Lock()
						a.actionSavedMsg = "已复制到剪贴板 ✓"
						a.mu.Unlock()
						a.settingsRefresh()
					}
					if h.wordSaved {
						ui.Row(c).Height(HeightCompact).Gap(Space1).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconCheck).Size(12, 12).TextColor(at.TextMuted)
							ui.Text(c, "已存入生词本").Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted)
						})
					} else if PrimaryButton(c, t, "存生词本").Height(HeightCompact).Clicked() {
						a.homeSaveWord()
					}
				})

				hasPhones := (h.dict != nil && (h.dict.UKPhone != "" || h.dict.USPhone != "")) || (h.gdict != nil && h.gdict.Pron != "")
				if hasPhones {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Wrap().Children(func() {
						if h.dict != nil && h.dict.UKPhone != "" {
							renderHomePhonePill(c, at, "UK", h.dict.UKPhone, func() {
								PlaySpeechLang(h.source, h.detected, false)
							})
						}
						if h.dict != nil && h.dict.USPhone != "" {
							renderHomePhonePill(c, at, "US", h.dict.USPhone, func() {
								PlaySpeechLang(h.source, h.detected, true)
							})
						} else if h.gdict != nil && h.gdict.Pron != "" {
							renderHomePhonePill(c, at, "", h.gdict.Pron, func() {
								PlaySpeechLang(h.source, h.detected, false)
							})
						}
					})
				}

				ui.Divider(c).FillWidth()

				renderDictExplains(c, t, h.dict, h.gdict, Space2)

				if h.target != "" {
					ui.Row(c).FillWidth().AlignItems(ui.Stretch).Radius(RadiusSM).Background(at.SurfaceHover).Clip().Children(func() {
						ui.Box(c).Width(inkRuleWidth).Background(at.Accent)
						ui.Box(c).Grow(1).Padding(Space2, Space3).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
								ui.Text(c, "速译").Font(fontUI).FontSize(FontMicro).FontWeight(600).TextColor(at.TextMuted).SingleLine()
								ui.Text(c, flattenTranslation(h.target)).Font(fontUI).FontSize(13.5).FontWeight(500).TextColor(at.TextSec).Wrap().Grow(1)
								if IconButton(c, t, iconCopy, "复制译文").Clicked() {
									mygo.Clipboard.WriteText(h.target)
									a.mu.Lock()
									a.actionSavedMsg = "译文已复制到剪贴板 ✓"
									a.mu.Unlock()
									a.settingsRefresh()
								}
							})
						})
					})
				}

				if h.wordDetail != "" || h.wordDetailBusy || h.wordDetailErr != "" {
					ui.Row(c).FillWidth().AlignItems(ui.Stretch).Radius(RadiusSM).Background(at.TintSurface).Clip().Children(func() {
						ui.Box(c).Width(inkRuleWidth).Background(at.Accent)
						ui.Box(c).Grow(1).Padding(Space2, Space3).Children(func() {
							ui.Column(c).FillWidth().Gap(Space1).Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
									ui.Text(c, "AI 详释").Font(fontUI).FontSize(FontMicro).FontWeight(700).TextColor(at.Accent).SingleLine()
									ui.Spacer(c).Grow(1)
									if h.wordDetail != "" {
										if IconButton(c, t, iconCopy, "复制详释").Clicked() {
											mygo.Clipboard.WriteText(h.wordDetail)
											a.mu.Lock()
											a.actionSavedMsg = "详释已复制到剪贴板 ✓"
											a.mu.Unlock()
											a.settingsRefresh()
										}
									}
								})
								switch {
								case h.wordDetail != "":
									ui.Text(c, h.wordDetail).Font(fontUI).FontSize(13.5).LineHeight(1.6).TextColor(at.Text).Wrap().Selectable()
								case h.wordDetailBusy:
									ui.Text(c, "正在生成详细释义与口语用法…").Font(fontUI).FontSize(13).TextColor(at.TextMuted)
								case h.wordDetailErr != "":
									ui.Text(c, h.wordDetailErr).Font(fontUI).FontSize(FontHelper).TextColor(at.Danger).Wrap()
								}
							})
						})
					})
				} else if cfg.AISetupProblem() == "" {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						if SecondaryButton(c, t, "AI 详释（口语/俚语）", iconSparkles).Clicked() {
							_, to := translateLangs(cfg, h.source)
							a.homeFetchWordDetail(h.source, to, false)
						}
					})
				}
			})
		})
		return
	}

	if h.target != "" {
		SurfaceCard(c, t).Children(func() {
			ui.Column(c).FillWidth().Gap(Space3).Children(func() {
				ui.Column(c).FillWidth().Gap(Space2).Children(func() {
					for _, para := range splitDisplayParagraphs(h.target) {
						ui.Text(c, para).Font(fontUI).FontSize(15.5).FontWeight(500).
							TextColor(at.Text).LineHeight(1.6).Wrap()
					}
				})

				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
					spText, spLang, spTip := primarySpeechTarget(h.source, h.target)
					if spText != "" {
						if IconButton(c, t, iconSpeak, spTip).Clicked() {
							PlaySpeechLang(spText, spLang, false)
						}
					}
					if IconButton(c, t, iconCopy, "复制译文").Clicked() {
						mygo.Clipboard.WriteText(h.target)
						a.mu.Lock()
						a.actionSavedMsg = "译文已复制到剪贴板 ✓"
						a.mu.Unlock()
						a.settingsRefresh()
					}
					if LoadingSecondaryButton(c, t, "AI 精翻", "精翻中…", h.aiRefining, iconSparkles).Clicked() {
						a.homeRefineWithAI()
					}
					if !h.transSaved && !isWord(h.source) {
						if SecondaryButton(c, t, "收藏", iconBookmark).Clicked() {
							a.homeSaveTranslation()
						}
					} else if h.transSaved {
						ui.Text(c, "已收藏").Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted)
					}

					ui.Spacer(c).Grow(1)
					capText := h.engine
					if h.elapsed > 0 {
						if capText != "" {
							capText += " · "
						}
						capText += fmt.Sprintf("%.1fs", h.elapsed.Seconds())
					}
					if capText != "" {
						ui.Text(c, capText).Font(fontUI).FontSize(FontMicro).TextColor(at.TextMuted).SingleLine()
					}
				})

				if h.aiRefineErr != "" {
					ui.Text(c, h.aiRefineErr).Font(fontUI).FontSize(FontHelper).TextColor(at.Danger).Wrap()
				}
			})
		})
	}

	if h.target == "" && h.dict == nil && h.gdict == nil {
		SurfaceCard(c, t).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
				ui.Icon(c, iconSearch).Size(IconSize, IconSize).TextColor(at.TextMuted)
				ui.Text(c, "这次没有取到译文，换一段文字或点「翻译」再试一次。").
					Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted).Wrap().Grow(1)
			})
		})
	}
}

func renderHomePhonePill(c *ui.Context, at AppTheme, tag, phone string, onSpeak func()) {
	b := ui.ButtonBase(c).Height(24).Radius(RadiusXS).Padding(0, Space2).
		Background(at.SurfaceHover).Border(1, at.BorderSubtle).Center()
	if b.Hovered() {
		b.Background(at.SurfacePress).Border(1, at.BorderHover)
	}
	b.Children(func() {
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			if tag != "" {
				ui.Text(c, tag).Font(fontMono).FontSize(9.5).FontWeight(700).TextColor(at.TextSec).SingleLine()
			}
			ui.Text(c, "/"+strings.Trim(phone, "/")+"/").Font(fontIPA).FontSize(FontIPASize).TextColor(at.TextMuted).SingleLine()
			ui.Icon(c, iconSpeak).Size(12, 12).TextColor(at.TextSec)
		})
	})
	if b.Clicked() && onSpeak != nil {
		onSpeak()
	}
}

func (a *app) renderHomeGrammarTab(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, h homeState) {
	if prob := cfg.AISetupProblem(); prob != "" {
		SurfaceCard(c, t).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
				ui.Text(c, "长难句拆解需要配置 AI 服务（"+prob+"）").Font(fontUI).FontSize(FontControl).TextColor(at.TextSec).Grow(1)
				if PrimaryButton(c, t, "前往配置").Clicked() {
					a.page = "ai"
					a.settingsRefresh()
				}
			})
		})
		return
	}
	if h.grammarResult != nil {
		text := grammarAnalysisText(h.source)
		st := grammarCardState{
			OnlyTrunk:   h.onlyTrunk,
			ShowSlashes: h.showSlashes,
			ShowTree:    h.showTree,
			Prefill:     h.grammarResultPrefill,
			OnToggleTrunk: func() {
				a.mu.Lock()
				a.home.onlyTrunk = !a.home.onlyTrunk
				if a.home.onlyTrunk {
					a.home.showTree = false
				}
				a.mu.Unlock()
				a.settingsRefresh()
			},
			OnToggleSlash: func() {
				a.mu.Lock()
				a.home.showSlashes = !a.home.showSlashes
				a.mu.Unlock()
				a.settingsRefresh()
			},
			OnToggleTree: func() {
				a.mu.Lock()
				a.home.showTree = !a.home.showTree
				if a.home.showTree {
					a.home.onlyTrunk = false
				}
				a.mu.Unlock()
				a.settingsRefresh()
			},
			OnSpeak: func() {
				PlaySpeechLang(text, h.detected, false)
			},
			OnSave: func() {
				a.homeSaveGrammar()
			},
		}
		renderGrammarVisualCardEx(c, t, text, h.grammarResult, h.grammarSaved, st)
		return
	}
	if h.aiBusy && (h.aiBusyTab == "" || h.aiBusyTab == "grammar") {
		SurfaceCard(c, t).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Padding(Space6, 0).Children(func() {
				ui.Spinner(c).Size(20, 20).TextColor(at.Accent)
				ui.Text(c, "正在拆解长难句…").Font(fontUI).FontSize(FontControl).TextColor(at.TextSec)
			})
		})
		return
	}
	if h.aiText != "" && !looksLikeStructuredPayload(h.aiText) {
		SurfaceCard(c, t).Children(func() {
			renderAiMarkdown(c, h.aiText, false)
		})
		return
	}
	SurfaceCard(c, t).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Icon(c, iconSearch).Size(IconSize, IconSize).TextColor(at.TextMuted)
			ui.Text(c, "还没有拆解结果，点「重新生成」再跑一次。").
				Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted).Wrap().Grow(1)
		})
	})
}

func (a *app) renderHomeWritingTab(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, h homeState) {
	if prob := cfg.AISetupProblem(); prob != "" {
		SurfaceCard(c, t).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
				ui.Text(c, "写作批改需要配置 AI 服务（"+prob+"）").Font(fontUI).FontSize(FontControl).TextColor(at.TextSec).Grow(1)
				if PrimaryButton(c, t, "前往配置").Clicked() {
					a.page = "ai"
					a.settingsRefresh()
				}
			})
		})
		return
	}
	if h.writingResult != nil {
		renderImproveWritingCard(c, t, h.source, h.writingResult, h.writingSaved, func(txt string) {
			mygo.Clipboard.WriteText(txt)
			a.mu.Lock()
			a.actionSavedMsg = "改后版本已复制 ✓"
			a.mu.Unlock()
			a.settingsRefresh()
		}, func() {
			a.homeSaveWriting()
		})
		return
	}
	if h.aiBusy && (h.aiBusyTab == "" || h.aiBusyTab == "writing") {
		SurfaceCard(c, t).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Padding(Space6, 0).Children(func() {
				ui.Spinner(c).Size(20, 20).TextColor(at.Accent)
				ui.Text(c, "正在批改与润色…").Font(fontUI).FontSize(FontControl).TextColor(at.TextSec)
			})
		})
		return
	}
	if h.aiText != "" && !looksLikeStructuredPayload(h.aiText) {
		SurfaceCard(c, t).Children(func() {
			renderAiMarkdown(c, h.aiText, false)
		})
		return
	}
	SurfaceCard(c, t).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Icon(c, iconSearch).Size(IconSize, IconSize).TextColor(at.TextMuted)
			ui.Text(c, "还没有批改结果，点「重新生成」再跑一次。").
				Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted).Wrap().Grow(1)
		})
	})
}

func (a *app) homeClear() {
	a.mu.Lock()
	if a.home.aiCancel != nil {
		a.home.aiCancel()
	}
	a.home.cancelRefineLocked()
	a.home.gen++
	a.home.aiGen++
	recent := a.home.recent
	tab := a.home.tab
	if tab == "" {
		tab = "translate"
	}
	a.home = homeState{tab: tab, recent: recent}
	a.mu.Unlock()
	a.settingsRefresh()
}

func (a *app) homeSubmit(raw string) {
	text := cleanSourceForLayout(raw, a.store.Get().LayoutMode, false)
	if text == "" {
		return
	}
	a.mu.Lock()
	if a.home.tab == "" {
		a.home.tab = "translate"
	}
	if a.home.source != text {
		a.home.grammarResult = nil
		a.home.writingResult = nil
		a.home.grammarSaved = false
		a.home.writingSaved = false
		a.home.wordSaved = false
		a.home.transSaved = false
		a.home.cancelRefineLocked()
		a.actionSavedMsg, a.copiedMsg = "", ""
	}
	a.home.source = text
	var nextRecent []string
	nextRecent = append(nextRecent, text)
	for _, item := range a.home.recent {
		if item != text && len(nextRecent) < 6 {
			nextRecent = append(nextRecent, item)
		}
	}
	a.home.recent = nextRecent
	tab := a.home.tab
	a.mu.Unlock()

	a.homeRunTab(tab, text, false)
}

func (a *app) homeSwitchTab(tab string) {
	if !isHomeTabEnabled(a.store.Get(), tab) {
		tab = "translate"
	}
	a.mu.Lock()
	a.home.tab = tab
	src := a.home.source
	needGrammar := tab == "grammar" && a.home.grammarResult == nil && !(a.home.aiBusy && a.home.aiBusyTab == "grammar")
	needWriting := tab == "writing" && a.home.writingResult == nil && !(a.home.aiBusy && a.home.aiBusyTab == "writing")
	needTrans := tab == "translate" && a.home.target == "" && !a.home.busy
	a.mu.Unlock()
	a.settingsRefresh()
	if src == "" {
		return
	}
	if needGrammar || needWriting || needTrans {
		a.homeRunTab(tab, src, false)
	}
}

func (a *app) homeRunTab(tab, text string, fresh bool) {
	if !isHomeTabEnabled(a.store.Get(), tab) {
		tab = "translate"
		a.mu.Lock()
		a.home.tab = tab
		a.mu.Unlock()
	}
	switch tab {
	case "grammar":
		a.homeRunGrammar(text, fresh)
	case "writing":
		a.homeRunWriting(text, fresh)
	default:
		a.homeTranslate(text, fresh)
	}
}

func (a *app) homeTranslate(text string, fresh bool) {
	cfg := a.store.Get()
	mode := normalizeLayoutMode(cfg.LayoutMode)
	from, to := translateLangs(cfg, text)
	transKey := translationCacheKey(cfg.EngineMode, from, to, mode, false, text)
	qc := a.ensureCache()

	a.mu.Lock()
	a.home.gen++
	gen := a.home.gen
	a.home.cancelRefineLocked()
	a.home.cancelWordDetailLocked()
	a.home.errText = ""
	a.home.target = ""
	a.home.dict = nil
	a.home.gdict = nil
	a.home.transSaved = false
	if !fresh {
		if cached, hit := qc.getTranslation(transKey); hit && (!isWord(text) || !cfg.DictEnabled || cached.Dict != nil || cached.GDict != nil) {
			a.home.busy = false
			a.home.elapsed = 0
			a.home.target = cached.Target
			a.home.engine = cached.Engine
			a.home.detected = cached.Detected
			a.home.dict = cached.Dict
			a.home.gdict = cached.GDict
			a.mu.Unlock()
			a.settingsRefresh()
			return
		}
	}
	a.home.busy = true
	a.mu.Unlock()
	a.settingsRefresh()

	go func() {
		defer recoverLog("home.go:homeTranslate")
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		r := TranslateRace(ctx, text, from, to, cfg.EngineMode)
		if r.Err == nil && r.Untranslated && cfg.EngineMode != "race" {
			if alt, ok := pickEchoAnswer(r, TranslateRace(ctx, text, from, to, "race")); ok {
				r = alt
			}
		}

		var yd *YoudaoDict
		var gd *DictResult
		if r.Err == nil && isWord(text) && cfg.DictEnabled {
			yd, gd = fetchWordDicts(ctx, text, from, to, "home.go")
		} else if r.Err != nil && isWord(text) && cfg.DictEnabled {
			if off := lookupOfflineDict(text); off != nil {
				yd = off
				r = raceResult{Engine: "离线词典", Detected: "en"}
			}
		}

		a.mu.Lock()
		if gen != a.home.gen {
			a.mu.Unlock()
			return
		}
		a.home.busy = false
		a.home.elapsed = time.Since(start)
		var toCache cachedTranslation
		shouldCache := false
		if r.Err != nil {
			a.home.errText = r.Err.Error()
		} else {
			a.home.target = formatTranslationForLayout(r.Text, mode, false)
			a.home.engine = r.Engine
			a.home.detected = r.Detected
			a.home.dict = yd
			a.home.gdict = gd
			if a.home.target != "" {
				toCache = cachedTranslation{
					Target:   a.home.target,
					Engine:   a.home.engine,
					Detected: a.home.detected,
					Dict:     yd,
					GDict:    gd,
				}
				shouldCache = true
			}
		}
		a.mu.Unlock()
		if shouldCache {
			qc.putTranslation(transKey, toCache)
		}
		a.settingsRefresh()
	}()
}

func (a *app) homeFetchWordDetail(word, targetLang string, fresh bool) {
	word = strings.TrimSpace(word)
	if word == "" {
		return
	}
	cfg := a.store.Get()
	if cfg.AISetupProblem() != "" {
		return
	}
	cacheKey := aiResultCacheKey("word-detail", cfg.AIModel, targetLang, word,
		normalizeAIProvider(cfg.AIProvider), cfg.AIURL, cfg.AIReasoningEffortFor(cfg.AIModel))

	a.mu.Lock()
	a.home.cancelWordDetailLocked()
	if !fresh {
		if cached := a.cachedAIResult(cacheKey); cached != "" {
			a.home.wordDetail = strings.TrimSpace(cached)
			a.mu.Unlock()
			a.settingsRefresh()
			return
		}
	}
	gen := a.home.wordDetailGen
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	a.home.wordDetailCancel = cancel
	a.home.wordDetailBusy = true
	a.mu.Unlock()
	a.settingsRefresh()

	go func() {
		defer recoverLog("home.go:homeFetchWordDetail")
		defer cancel()
		sys, usr := wordDetailPrompts(word, targetLang)
		var buf strings.Builder
		var lastPaint time.Time
		out, err := StreamAI(ctx, cfg.AIConn(cfg.AIModel), sys, usr, cfg.AIReasoningEffortFor(cfg.AIModel), func(chunk string) {
			buf.WriteString(chunk)
			if time.Since(lastPaint) < 50*time.Millisecond {
				return
			}
			lastPaint = time.Now()
			partial := strings.TrimSpace(buf.String())
			a.mu.Lock()
			if gen != a.home.wordDetailGen {
				a.mu.Unlock()
				return
			}
			a.home.wordDetail = partial
			a.mu.Unlock()
			a.settingsRefresh()
		})
		a.mu.Lock()
		if gen != a.home.wordDetailGen {
			a.mu.Unlock()
			return
		}
		a.home.wordDetailBusy = false
		a.home.wordDetailCancel = nil
		if err != nil {
			a.home.wordDetailErr = friendlyAIError(err)
			a.mu.Unlock()
			a.settingsRefresh()
			return
		}
		final := strings.TrimSpace(out)
		a.home.wordDetail = final
		a.mu.Unlock()
		if final != "" {
			a.ensureCache().putAI(cacheKey, final)
		}
		a.settingsRefresh()
	}()
}

func (a *app) homeRefineWithAI() {
	cfg := a.store.Get()
	mode := normalizeLayoutMode(cfg.LayoutMode)
	if prob := cfg.AISetupProblem(); prob != "" {
		a.mu.Lock()
		a.home.aiRefineErr = prob
		a.mu.Unlock()
		a.settingsRefresh()
		return
	}
	a.mu.Lock()
	source := a.home.source
	if source == "" {
		a.mu.Unlock()
		return
	}
	_, refineTo := translateLangs(cfg, source)
	if a.home.aiRefineCancel != nil {
		a.home.aiRefineCancel()
	}
	a.home.aiRefineGen++
	gen := a.home.aiRefineGen
	refineKey := aiResultCacheKey("ai-refine", cfg.AIModel, refineTo, source,
		normalizeAIProvider(cfg.AIProvider), cfg.AIURL, cfg.AIReasoningEffortFor(cfg.AIModel))
	if a.home.engine != "AI 精翻" {
		if cached := a.cachedAIResult(refineKey); cached != "" {
			a.home.target = formatTranslationForLayout(cached, mode, false)
			a.home.engine = "AI 精翻"
			a.home.aiRefining = false
			a.home.aiRefineErr = ""
			a.home.elapsed = 0
			a.mu.Unlock()
			a.settingsRefresh()
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	a.home.aiRefineCancel = cancel
	a.home.aiRefining = true
	a.home.aiRefineErr = ""
	a.mu.Unlock()
	a.settingsRefresh()

	go func() {
		defer recoverLog("home.go:homeRefineWithAI")
		defer cancel()
		started := time.Now()
		sys := "You are a translator. Translate the text into " + langPromptName(refineTo) +
			". Keep terminology accurate, keep the original's tone and structure, and output only the translation with no explanation."
		out, err := StreamAI(ctx, cfg.AIConn(cfg.AIModel), sys, source, cfg.AIReasoningEffortFor(cfg.AIModel), nil)
		a.mu.Lock()
		if gen != a.home.aiRefineGen {
			a.mu.Unlock()
			return
		}
		a.home.aiRefining = false
		a.home.aiRefineCancel = nil
		if err != nil {
			a.home.aiRefineErr = friendlyAIError(err)
		} else if txt := strings.TrimSpace(out); txt != "" {
			if refineEchoedInput(source, txt) {
				a.home.aiRefineErr = "模型把原文原样返回了，换个目标语言再试"
			} else {
				formatted := formatTranslationForLayout(txt, mode, false)
				a.home.target = formatted
				a.home.engine = "AI 精翻"
				a.home.elapsed = time.Since(started)
				a.storeAIResult(refineKey, formatted)
			}
		}
		a.mu.Unlock()
		a.settingsRefresh()
	}()
}

func (a *app) homeRunGrammar(text string, fresh bool) {
	cfg := a.store.Get()
	if cfg.AISetupProblem() != "" || strings.TrimSpace(text) == "" {
		return
	}
	act := cfg.GetAction("default-sentence-analysis")
	if act == nil {
		return
	}
	model := act.Model
	if model == "" {
		model = cfg.AIModel
	}
	analysis := grammarAnalysisText(text)
	nb := GetNotebookStore()
	a.mu.Lock()
	if a.home.aiCancel != nil {
		a.home.aiCancel()
	}
	a.home.aiGen++
	gen := a.home.aiGen
	cacheKey := aiResultCacheKey(act.ID, model, cfg.TargetLang, analysis, actionCacheVariant(act, cfg))
	raw := ""
	if !fresh {
		raw = a.cachedAIResult(cacheKey)
	}
	if raw != "" {
		parsed := ParseSentenceAnalysisDetailed(raw, analysis)
		if parsed.Result != nil {
			a.home.grammarResult = parsed.Result
			a.home.grammarResultPrefill = false
			a.home.grammarSaved = nb.Contains("grammar", analysis)
			a.home.aiBusy = false
			a.home.aiBusyTab = ""
			a.home.aiText = ""
			a.home.errText = ""
			a.mu.Unlock()
			a.settingsRefresh()
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	a.home.aiCancel = cancel
	a.home.aiBusy = true
	a.home.aiBusyTab = "grammar"
	a.home.aiText = ""
	a.home.errText = ""
	a.home.grammarResult = nil
	a.home.grammarSaved = nb.Contains("grammar", analysis)
	a.mu.Unlock()
	a.settingsRefresh()

	go func() {
		defer recoverLog("home.go:homeRunGrammar")
		defer cancel()
		targetLangName := langLabels[cfg.TargetLang]
		if targetLangName == "" {
			targetLangName = "简体中文"
		}
		userPrompt := FormatActionPrompt(act.Prompt, analysis, "", targetLangName)
		out, err := StreamAI(ctx, cfg.AIConn(model), act.SystemPrompt, userPrompt, cfg.AIReasoningEffortFor(model), nil)
		a.mu.Lock()
		if gen != a.home.aiGen {
			a.mu.Unlock()
			return
		}
		a.home.aiBusy = false
		a.home.aiBusyTab = ""
		a.home.aiCancel = nil
		if err != nil {
			a.home.errText = friendlyAIError(err)
		} else {
			a.home.aiText = out
			if parsed := ParseSentenceAnalysisDetailed(out, analysis); parsed.Result != nil {
				a.home.grammarResult = parsed.Result
				a.home.grammarResultPrefill = false
				a.storeAIResult(cacheKey, out)
			}
		}
		a.mu.Unlock()
		a.settingsRefresh()
	}()
}

func (a *app) homeRunWriting(text string, fresh bool) {
	cfg := a.store.Get()
	if cfg.AISetupProblem() != "" || strings.TrimSpace(text) == "" {
		return
	}
	act := cfg.GetAction("default-improve-writing")
	if act == nil {
		return
	}
	model := act.Model
	if model == "" {
		model = cfg.AIModel
	}
	nb := GetNotebookStore()
	a.mu.Lock()
	if a.home.aiCancel != nil {
		a.home.aiCancel()
	}
	a.home.aiGen++
	gen := a.home.aiGen
	cacheKey := aiResultCacheKey(act.ID, model, cfg.TargetLang, text, actionCacheVariant(act, cfg))
	raw := ""
	if !fresh {
		raw = a.cachedAIResult(cacheKey)
	}
	if raw != "" {
		if res := ParseImproveWritingResult(raw); res != nil {
			a.home.writingResult = res
			a.home.writingSaved = nb.Contains("writing", text)
			a.home.aiBusy = false
			a.home.aiBusyTab = ""
			a.home.aiText = ""
			a.home.errText = ""
			a.mu.Unlock()
			a.settingsRefresh()
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	a.home.aiCancel = cancel
	a.home.aiBusy = true
	a.home.aiBusyTab = "writing"
	a.home.aiText = ""
	a.home.errText = ""
	a.home.writingResult = nil
	a.home.writingSaved = nb.Contains("writing", text)
	a.mu.Unlock()
	a.settingsRefresh()

	go func() {
		defer recoverLog("home.go:homeRunWriting")
		defer cancel()
		targetLangName := langLabels[cfg.TargetLang]
		if targetLangName == "" {
			targetLangName = "简体中文"
		}
		userPrompt := FormatActionPrompt(act.Prompt, text, "", targetLangName)
		out, err := StreamAI(ctx, cfg.AIConn(model), act.SystemPrompt, userPrompt, cfg.AIReasoningEffortFor(model), nil)
		a.mu.Lock()
		if gen != a.home.aiGen {
			a.mu.Unlock()
			return
		}
		a.home.aiBusy = false
		a.home.aiBusyTab = ""
		a.home.aiCancel = nil
		if err != nil {
			a.home.errText = friendlyAIError(err)
		} else {
			a.home.aiText = out
			if res := ParseImproveWritingResult(out); res != nil {
				a.home.writingResult = res
				a.storeAIResult(cacheKey, out)
			}
		}
		a.mu.Unlock()
		a.settingsRefresh()
	}()
}

func (a *app) homeSaved(flag *bool, msg string, err error) {
	a.mu.Lock()
	*flag = err == nil
	if err != nil {
		a.home.errText = "保存失败：" + err.Error()
	} else {
		a.actionSavedMsg = msg
	}
	a.mu.Unlock()
	a.settingsRefresh()
}

func (a *app) homeSaveWord() {
	a.mu.Lock()
	h := a.home
	if h.source == "" {
		a.mu.Unlock()
		return
	}
	gen := h.gen
	src := h.source
	a.home.wordSaved = true
	a.mu.Unlock()
	phone, pos, explanation := extractWordVocabFields(h.dict, h.gdict, h.target)
	a.settingsRefresh()

	entry := VocabularyEntry{
		Term: src, Phonetic: phone, PartOfSpeech: pos,
		Definition: explanation, Source: "dict", CreatedAt: time.Now(),
	}
	go func() {
		defer recoverLog("home.go:homeSaveWord")
		vocabStore := GetVocabularyStore()
		vocabStore.Add(entry)
		err := vocabStore.LastSaveError()
		a.mu.Lock()
		same := a.home.gen == gen && a.home.source == src
		if same {
			a.home.wordSaved = err == nil
			if err != nil {
				a.home.errText = "保存失败：" + err.Error()
			} else {
				a.actionSavedMsg = "已保存「" + src + "」到生词本 ✓"
			}
		} else if err != nil {
			a.home.errText = "保存失败：" + err.Error()
		}
		a.mu.Unlock()
		a.settingsRefresh()
	}()
}

func (a *app) homeSaveTranslation() {
	a.mu.Lock()
	src, dst, gen := a.home.source, a.home.target, a.home.gen
	if src == "" || dst == "" {
		a.mu.Unlock()
		return
	}
	a.home.transSaved = true
	a.mu.Unlock()
	a.settingsRefresh()

	entry := VocabularyEntry{
		Term: TruncateEllipsis(src, 80), Context: src, ContextTranslation: dst, Source: "translate", CreatedAt: time.Now(),
	}
	go func() {
		defer recoverLog("home.go:homeSaveTranslation")
		vocabStore := GetVocabularyStore()
		vocabStore.Add(entry)
		err := vocabStore.LastSaveError()
		a.mu.Lock()
		same := a.home.gen == gen && a.home.source == src
		if same {
			a.home.transSaved = err == nil
			if err != nil {
				a.home.errText = "保存失败：" + err.Error()
			} else {
				a.actionSavedMsg = "已保存到生词本 ✓"
			}
		} else if err != nil {
			a.home.errText = "保存失败：" + err.Error()
		}
		a.mu.Unlock()
		a.settingsRefresh()
	}()
}

func (a *app) homeSaveGrammar() {
	a.mu.Lock()
	res := a.home.grammarResult
	src := a.home.source
	gen := a.home.gen
	if res == nil {
		a.mu.Unlock()
		return
	}
	a.home.grammarSaved = true
	a.mu.Unlock()
	a.settingsRefresh()

	text := grammarAnalysisText(src)
	if text == "" {
		text = src
	}
	entry := NotebookEntry{
		Kind:        "grammar",
		Source:      text,
		Translation: res.Translation,
		Grammar:     res,
		CreatedAt:   time.Now(),
	}
	go func() {
		defer recoverLog("home.go:homeSaveGrammar")
		notebookStore := GetNotebookStore()
		notebookStore.Add(entry)
		err := notebookStore.LastSaveError()
		a.mu.Lock()
		same := a.home.gen == gen && a.home.source == src
		if same {
			a.home.grammarSaved = err == nil
			if err != nil {
				a.home.errText = "保存失败：" + err.Error()
			} else {
				a.actionSavedMsg = "长难句已存入句法笔记 ✓"
			}
		} else if err != nil {
			a.home.errText = "保存失败：" + err.Error()
		}
		a.mu.Unlock()
		a.settingsRefresh()
	}()
}

func (a *app) homeSaveWriting() {
	a.mu.Lock()
	res := a.home.writingResult
	src := a.home.source
	gen := a.home.gen
	if res == nil {
		a.mu.Unlock()
		return
	}
	a.home.writingSaved = true
	a.mu.Unlock()
	a.settingsRefresh()

	entry := NotebookEntry{
		Kind:        "writing",
		Source:      src,
		Translation: res.Improved,
		Writing:     res,
		CreatedAt:   time.Now(),
	}
	go func() {
		defer recoverLog("home.go:homeSaveWriting")
		notebookStore := GetNotebookStore()
		notebookStore.Add(entry)
		err := notebookStore.LastSaveError()
		a.mu.Lock()
		same := a.home.gen == gen && a.home.source == src
		if same {
			a.home.writingSaved = err == nil
			if err != nil {
				a.home.errText = "保存失败：" + err.Error()
			} else {
				a.actionSavedMsg = "写作润色已存入写作笔记 ✓"
			}
		} else if err != nil {
			a.home.errText = "保存失败：" + err.Error()
		}
		a.mu.Unlock()
		a.settingsRefresh()
	}()
}
