package main

import (
	"context"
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
	errKind  string
	busy     bool
	elapsed  time.Duration
	dict     *YoudaoDict
	gdict    *DictResult

	gen              requestToken
	transCancel      context.CancelFunc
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
	grammarLayer         int
	onlyTrunk            bool
	showSlashes          bool
	showTree             bool

	writingResult *ImproveWritingResult
	writingSaved  bool
	wordSaved     bool
	transSaved    bool

	recent              []string
	recentVer           uint64
	sourceLang          string
	historyQuery        string
	historyClearConfirm bool
	historyScroll       ui.ScrollState
	dictQuery           string
	dictListTab         string
	dictSection         string
	dictSelected        string
	dictListScroll      ui.ScrollState
	dictDetailScroll    ui.ScrollState
	splitResultScroll   ui.ScrollState
	writingOriginSource string
	writingUndoOrig     string
	writingUndoUntil    time.Time
}

const writingUndoWindow = 10 * time.Second

func (h *homeState) cancelTranslateLocked() {
	if h.transCancel != nil {
		h.transCancel()
		h.transCancel = nil
	}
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

func renderInlineErrorRow(c *ui.Context, t *ui.Theme, at AppTheme, errText string, onRetry func()) {
	msg := strings.TrimSpace(errText)
	if msg == "" {
		return
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Padding(Space1, 0).Children(func() {
		ui.Icon(c, iconInfo).Size(14, 14).TextColor(at.Danger).Shrink(0)
		ui.Text(c, msg).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Danger).Wrap().Grow(1)
		if onRetry != nil {
			if SecondaryButton(c, t, "重试").Height(28).Clicked() {
				onRetry()
			}
		}
	})
}

func (a *app) renderHomeTranslateTab(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, h homeState) {
	if h.errText != "" {
		renderInlineErrorRow(c, t, at, h.errText, func() {
			a.homeRetryErrByKind(h.errKind, "translate")
		})
	}
	if h.busy {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Padding(Space2, 0).Children(func() {
			ui.Spinner(c).Size(14, 14).TextColor(at.Accent)
			ui.Text(c, "正在查询与翻译…").Font(fontUI).FontSize(FontControl).TextColor(at.TextMuted)
		})
		return
	}

	if h.dict != nil || h.gdict != nil {
		ui.Column(c).FillWidth().Gap(Space3).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
				headText := strings.TrimSpace(h.source)
				ui.Text(c, headText).Font(fontHeadword).FontSize(FontWordHead).FontWeight(700).
					LineHeight(1.15).LetterSpacing(headwordTracking(headText, TrackWordHead)).
					TextColor(at.Text).Grow(1).Selectable()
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

			ui.Box(c).Width(32).Height(1.5).Radius(1).Background(at.Accent.Alpha(0.35))

			renderDictExplains(c, t, h.dict, h.gdict, Space2)

			if h.target != "" {
				ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(Space3).Padding(Space1, 0, 0, 0).Children(func() {
					ui.Box(c).Width(2).Radius(1).Background(at.BorderCtrl).Shrink(0)
					ui.Row(c).Grow(1).AlignItems(ui.Center).Gap(Space2).Children(func() {
						ui.Text(c, "速译").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).SingleLine()
						ui.Text(c, flattenTranslation(h.target)).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec).Wrap().Grow(1).Selectable()
						if IconButton(c, t, iconCopy, "复制译文").Clicked() {
							mygo.Clipboard.WriteText(h.target)
							a.mu.Lock()
							a.actionSavedMsg = "译文已复制到剪贴板 ✓"
							a.mu.Unlock()
							a.settingsRefresh()
						}
					})
				})
			}

			if h.wordDetail != "" || h.wordDetailBusy || h.wordDetailErr != "" {
				ui.Row(c).FillWidth().AlignItems(ui.Stretch).Radius(RadiusSM).Background(at.TintSurface).Clip().Children(func() {
					ui.Box(c).Width(inkRuleWidth).Background(at.Accent)
					ui.Box(c).Grow(1).Padding(Space2, Space3).Children(func() {
						ui.Column(c).FillWidth().Gap(Space1).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
								ui.Text(c, "AI 详释").Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.Accent).SingleLine()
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
								ui.Text(c, h.wordDetail).Font(fontUI).FontSize(FontBody).FontWeight(400).LineHeight(1.6).
									MaxWidth(MeasureProse).TextColor(at.Text).Wrap().Pretty().Selectable()
							case h.wordDetailBusy:
								ui.Text(c, "正在生成详细释义与口语用法…").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextMuted)
							}
							if h.wordDetailErr != "" {
								renderInlineErrorRow(c, t, at, h.wordDetailErr, func() {
									a.homeRetryWordDetail()
								})
							}
						})
					})
				})
			} else if cfg.AISetupProblem() == "" {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					if SecondaryButton(c, t, "AI 详释（口语/俚语）", iconSparkles).Height(HeightCompact).Clicked() {
						_, to := translateLangs(cfg, h.source)
						a.homeFetchWordDetail(h.source, to, false)
					}
				})
			}
		})
		return
	}

	if h.target != "" {
		ui.Column(c).FillWidth().Gap(Space3).Children(func() {
			ui.Column(c).FillWidth().Gap(Space2).Selectable().Children(func() {
				for _, para := range splitDisplayParagraphs(h.target) {
					ui.Text(c, para).Font(fontUI).FontSize(FontBody).FontWeight(400).
						MaxWidth(MeasureProse).TextColor(at.Text).LineHeight(1.65).Wrap().Pretty()
				}
			})

			if h.aiRefining {
				ui.Row(c).Height(HeightCompact).Gap(Space1).AlignItems(ui.Center).Children(func() {
					ui.Spinner(c).Size(12, 12).TextColor(at.Accent)
					ui.Text(c, "AI 精翻中…").Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted).SingleLine()
				})
			}

			if h.aiRefineErr != "" {
				ui.Text(c, h.aiRefineErr).Font(fontUI).FontSize(FontHelper).TextColor(at.Danger).Wrap()
			}
		})
	}

	if h.wordDetailErr != "" && h.dict == nil && h.gdict == nil {
		renderInlineErrorRow(c, t, at, h.wordDetailErr, func() {
			a.homeRetryWordDetail()
		})
	}
	if h.target == "" && h.dict == nil && h.gdict == nil && h.errText == "" {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Icon(c, iconSearch).Size(IconSize, IconSize).TextColor(at.TextMuted)
			ui.Text(c, "这次没有取到译文，可点「重试」或按 Enter 再试。").
				Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).Wrap().Grow(1)
			if SecondaryButton(c, t, "重试").Height(28).Clicked() {
				a.homeRetryTab("translate")
			}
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
				ui.Text(c, tag).Font(fontUI).FontSize(FontMicro).FontWeight(400).
					LetterSpacing(headwordTracking(tag, TrackBadge)).TextColor(at.TextSec).SingleLine()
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
	if h.errText != "" {
		renderInlineErrorRow(c, t, at, h.errText, func() {
			a.homeRetryErrByKind(h.errKind, "grammar")
		})
		if h.grammarResult == nil && strings.TrimSpace(h.aiText) == "" {
			return
		}
	}
	if prob := cfg.AISetupProblem(); prob != "" {
		ui.Row(c).FillWidth().Padding(Space3, 0).AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Text(c, "长难句拆解需要配置 AI 服务（"+prob+"）").Font(fontUI).FontSize(FontControl).TextColor(at.TextSec).Grow(1)
			if PrimaryButton(c, t, "前往配置").Clicked() {
				a.page = "ai"
				a.settingsRefresh()
			}
		})
		return
	}
	if h.grammarResult != nil {
		text := grammarAnalysisText(h.source)
		layer := h.grammarLayer
		if layer == grammarLayerDefault {
			layer = grammarLayerBackbone
		}
		st := grammarCardState{
			Layer:       layer,
			OnlyTrunk:   h.onlyTrunk,
			ShowSlashes: h.showSlashes,
			ShowTree:    h.showTree,
			Prefill:     h.grammarResultPrefill,
			OnSetLayer: func(next int) {
				a.mu.Lock()
				a.home.grammarLayer = next
				a.home.showTree = false
				a.mu.Unlock()
				a.settingsRefresh()
			},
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
		ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Padding(Space6, 0).Children(func() {
			ui.Spinner(c).Size(20, 20).TextColor(at.Accent)
			ui.Text(c, "正在拆解长难句…").Font(fontUI).FontSize(FontControl).TextColor(at.TextSec)
		})
		return
	}
	if h.aiText != "" && !looksLikeStructuredPayload(h.aiText) {
		renderAiMarkdown(c, h.aiText, false)
		return
	}
	ui.Row(c).FillWidth().Padding(Space3, 0).AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Icon(c, iconSearch).Size(IconSize, IconSize).TextColor(at.TextMuted)
		ui.Text(c, "还没有拆解结果，点「拆解句法」或按 Enter 生成。").
			Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).Wrap().Grow(1)
	})
}

func (a *app) renderHomeWritingTab(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, h homeState) {
	if h.errText != "" {
		renderInlineErrorRow(c, t, at, h.errText, func() {
			a.homeRetryErrByKind(h.errKind, "writing")
		})
		if h.writingResult == nil && strings.TrimSpace(h.aiText) == "" {
			return
		}
	}
	if prob := cfg.AISetupProblem(); prob != "" {
		ui.Row(c).FillWidth().Padding(Space3, 0).AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Text(c, "写作批改需要配置 AI 服务（"+prob+"）").Font(fontUI).FontSize(FontControl).TextColor(at.TextSec).Grow(1)
			if PrimaryButton(c, t, "前往配置").Clicked() {
				a.page = "ai"
				a.settingsRefresh()
			}
		})
		return
	}
	if h.writingResult != nil {
		if h.writingUndoOrig != "" && time.Now().Before(h.writingUndoUntil) {
			ui.Row(c).FillWidth().Padding(Space2, Space3).Radius(RadiusSM).
				Background(at.AccentSoft).AlignItems(ui.Center).Gap(Space2).Children(func() {
				ui.Icon(c, iconInfo).Size(13, 13).TextColor(at.Accent)
				ui.Text(c, "已用改后版本替换左侧原文。").Font(fontUI).FontSize(FontHelper).
					FontWeight(400).TextColor(at.Text).Grow(1)
				btnUndo := ui.ButtonBase(c).Key("writing-undo").Height(28).Padding(0, Space2).
					Radius(RadiusXS).Background(at.Surface).Center()
				btnUndo.Children(func() {
					ui.Text(c, "撤销").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.Accent).SingleLine()
				})
				if btnUndo.Clicked() {
					a.mu.Lock()
					orig := a.home.writingUndoOrig
					a.home.input = orig
					a.home.source = orig
					a.home.writingUndoOrig = ""
					a.home.writingUndoUntil = time.Time{}
					a.mu.Unlock()
					a.settingsRefresh()
				}
			})
		}
		renderImproveWritingCardWithReplace(c, t, h.source, h.writingResult, h.writingSaved, func(txt string) {
			mygo.Clipboard.WriteText(txt)
			a.mu.Lock()
			a.actionSavedMsg = "改后版本已复制 ✓"
			a.mu.Unlock()
			a.settingsRefresh()
		}, func() {
			a.homeSaveWriting()
		}, func(next string) {
			a.mu.Lock()
			if a.home.input == next {
				a.mu.Unlock()
				return
			}
			a.home.writingUndoOrig = a.home.input
			until := time.Now().Add(writingUndoWindow)
			a.home.writingUndoUntil = until
			a.home.input = next
			a.home.source = next
			a.mu.Unlock()
			a.settingsRefresh()
			time.AfterFunc(writingUndoWindow+50*time.Millisecond, func() {
				a.mu.Lock()
				expired := a.home.writingUndoUntil.Equal(until)
				if expired {
					a.home.writingUndoOrig = ""
					a.home.writingUndoUntil = time.Time{}
				}
				a.mu.Unlock()
				if expired {
					a.settingsRefresh()
				}
			})
		})
		return
	}
	if h.aiBusy && (h.aiBusyTab == "" || h.aiBusyTab == "writing") {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Padding(Space6, 0).Children(func() {
			ui.Spinner(c).Size(20, 20).TextColor(at.Accent)
			ui.Text(c, "正在批改与润色…").Font(fontUI).FontSize(FontControl).TextColor(at.TextSec)
		})
		return
	}
	if h.aiText != "" && !looksLikeStructuredPayload(h.aiText) {
		renderAiMarkdown(c, h.aiText, false)
		return
	}
	ui.Row(c).FillWidth().Padding(Space3, 0).AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Icon(c, iconSearch).Size(IconSize, IconSize).TextColor(at.TextMuted)
		ui.Text(c, "还没有批改结果，点「润色改错」或按 Enter 生成。").
			Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).Wrap().Grow(1)
	})
}

func (a *app) homeClear() {
	a.mu.Lock()
	a.home.cancelTranslateLocked()
	if a.home.aiCancel != nil {
		a.home.aiCancel()
	}
	a.home.cancelRefineLocked()
	a.home.cancelWordDetailLocked()
	a.home.gen++
	a.home.aiGen++
	recent := a.home.recent
	recentVer := a.home.recentVer
	sourceLang := a.home.sourceLang
	historyQuery := a.home.historyQuery
	tab := a.home.tab
	if tab == "" {
		tab = "translate"
	}
	a.home = homeState{
		tab:          tab,
		recent:       recent,
		recentVer:    recentVer,
		sourceLang:   sourceLang,
		historyQuery: historyQuery,
	}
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
	a.home.recentVer++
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
	src := strings.TrimSpace(a.home.input)
	if src == "" {
		src = strings.TrimSpace(a.home.source)
	}
	if (tab == "grammar" || tab == "writing") && isWordLookupQuery(src) {
		src = ""
	}
	needGrammar := tab == "grammar" && src != "" && a.home.grammarResult == nil && !(a.home.aiBusy && a.home.aiBusyTab == "grammar")
	needWriting := tab == "writing" && src != "" && a.home.writingResult == nil && !(a.home.aiBusy && a.home.aiBusyTab == "writing")
	needTrans := tab == "translate" && src != "" && a.home.target == "" && !a.home.busy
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

func (a *app) homeRetryTab(tab string) {
	cfg := a.store.Get()
	a.mu.Lock()
	text := strings.TrimSpace(a.home.input)
	if text == "" {
		text = strings.TrimSpace(a.home.source)
	}
	if tab == "" {
		tab = a.home.tab
	}
	if tab != "grammar" && tab != "writing" {
		tab = "translate"
	}
	if !isHomeTabEnabled(cfg, tab) {
		tab = "translate"
	}
	if text == "" {
		a.home.errText = ""
		a.home.errKind = ""
		a.mu.Unlock()
		a.settingsRefresh()
		return
	}
	a.home.tab = tab
	a.home.input = text
	a.home.source = text
	a.home.errText = ""
	a.home.errKind = ""
	a.mu.Unlock()
	a.settingsRefresh()
	a.homeRunTab(tab, text, true)
}

func (a *app) homeRetryErrByKind(errKind, fallbackTab string) {
	switch errKind {
	case "saveWord":
		a.homeSaveWord()
	case "saveTranslate":
		a.homeSaveTranslation()
	case "saveGrammar":
		a.homeSaveGrammar()
	case "saveWriting":
		a.homeSaveWriting()
	default:
		a.homeRetryTab(fallbackTab)
	}
}

func (a *app) homeRetryWordDetail() {
	cfg := a.store.Get()
	a.mu.Lock()
	word := strings.TrimSpace(a.home.source)
	if word == "" {
		word = strings.TrimSpace(a.home.dictSelected)
	}
	manualSource := a.home.sourceLang
	a.mu.Unlock()
	if word == "" {
		return
	}
	_, to := homeTranslateLangs(cfg, word, manualSource)
	a.homeFetchWordDetail(word, to, true)
	a.settingsRefresh()
}

func (a *app) homeUpdateFromInput(tab string) {
	a.mu.Lock()
	txt := a.home.input
	a.home.tab = tab
	a.mu.Unlock()
	a.homeSubmit(txt)
}

func homeTranslateLangs(cfg Config, text, manualSource string) (from, to string) {
	src := strings.TrimSpace(manualSource)
	if src != "" && src != "auto" {
		return src, resolveTargetLang(cfg, src)
	}
	return translateLangs(cfg, text)
}

func (a *app) homeTranslate(text string, fresh bool) {
	cfg := a.store.Get()
	mode := normalizeLayoutMode(cfg.LayoutMode)
	a.mu.Lock()
	manualSource := a.home.sourceLang
	recordHistory := a.page == "split_translate"
	a.mu.Unlock()
	from, to := homeTranslateLangs(cfg, text, manualSource)
	transKey := translationCacheKey(cfg.EngineMode, from, to, mode, false, text)
	qc := a.ensureCache()

	a.mu.Lock()
	a.home.cancelTranslateLocked()
	a.home.gen++
	gen := a.home.gen
	a.home.cancelRefineLocked()
	a.home.cancelWordDetailLocked()
	a.home.errText = ""
	a.home.errKind = ""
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
			if recordHistory && cached.Target != "" {
				srcLang := manualSource
				if srcLang == "" || srcLang == "auto" {
					srcLang = cached.Detected
				}
				if srcLang == "" {
					srcLang = "auto"
				}
				GetTranslateHistoryStore().Record(TranslateHistoryEntry{
					Source:     text,
					Target:     cached.Target,
					SourceLang: srcLang,
					TargetLang: to,
					Engine:     cached.Engine,
					CreatedAt:  time.Now(),
				})
			}
			a.settingsRefresh()
			if !isWord(text) && cfg.AIEnabled && cfg.AISetupProblem() == "" && cfg.AIMode == "always" {
				a.homeRefineWithAI()
			}
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	a.home.transCancel = cancel
	a.home.busy = true
	a.mu.Unlock()
	a.settingsRefresh()

	go func() {
		defer recoverLog("home.go:homeTranslate")
		defer cancel()
		start := time.Now()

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
		a.home.transCancel = nil
		a.home.elapsed = time.Since(start)
		var toCache cachedTranslation
		shouldCache := false
		if r.Err != nil {
			a.home.errText = r.Err.Error()
			a.home.errKind = "request"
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
			if recordHistory {
				srcLang := manualSource
				if srcLang == "" || srcLang == "auto" {
					srcLang = toCache.Detected
				}
				if srcLang == "" {
					srcLang = "auto"
				}
				GetTranslateHistoryStore().Record(TranslateHistoryEntry{
					Source:     text,
					Target:     toCache.Target,
					SourceLang: srcLang,
					TargetLang: to,
					Engine:     toCache.Engine,
					CreatedAt:  time.Now(),
				})
			}
		}
		a.settingsRefresh()
		if r.Err == nil && !isWord(text) && cfg.AIEnabled && cfg.AISetupProblem() == "" && cfg.AIMode == "always" {
			a.homeRefineWithAI()
		}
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
	manualSource := a.home.sourceLang
	recordHistory := a.page == "split_translate"
	if source == "" {
		a.mu.Unlock()
		return
	}
	_, refineTo := translateLangs(cfg, source)
	if manualSource != "" && manualSource != "auto" {
		_, refineTo = homeTranslateLangs(cfg, source, manualSource)
	}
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
		var histEntry *TranslateHistoryEntry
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
				a.storeAIResult(refineKey, txt)
				if recordHistory {
					srcLang := manualSource
					if srcLang == "" || srcLang == "auto" {
						srcLang = a.home.detected
					}
					if srcLang == "" {
						srcLang = "auto"
					}
					e := TranslateHistoryEntry{
						Source:     source,
						Target:     formatted,
						SourceLang: srcLang,
						TargetLang: refineTo,
						Engine:     "AI 精翻",
						CreatedAt:  time.Now(),
					}
					histEntry = &e
				}
			}
		}
		a.mu.Unlock()
		if histEntry != nil {
			GetTranslateHistoryStore().Record(*histEntry)
		}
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
			a.home.errKind = ""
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
	a.home.errKind = ""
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
			a.home.errKind = "request"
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
			a.home.writingOriginSource = strings.TrimSpace(text)
			a.home.writingSaved = nb.Contains("writing", strings.TrimSpace(text))
			a.home.aiBusy = false
			a.home.aiBusyTab = ""
			a.home.aiText = ""
			a.home.errText = ""
			a.home.errKind = ""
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
	a.home.errKind = ""
	a.home.writingResult = nil
	a.home.writingOriginSource = strings.TrimSpace(text)
	a.home.writingSaved = nb.Contains("writing", strings.TrimSpace(text))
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
			a.home.errKind = "request"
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
	a.home.errText = ""
	a.home.errKind = ""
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
		if err != nil {
			if same {
				a.home.wordSaved = false
			}
			a.home.errText = "保存失败：" + err.Error()
			a.home.errKind = "saveWord"
		} else {
			if same {
				a.home.wordSaved = true
			}
			if a.home.errKind == "" || a.home.errKind == "saveWord" {
				a.home.errText = ""
				a.home.errKind = ""
			}
			a.actionSavedMsg = "已保存「" + src + "」到生词本 ✓"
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
	a.home.errText = ""
	a.home.errKind = ""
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
		if err != nil {
			if same {
				a.home.transSaved = false
			}
			a.home.errText = "保存失败：" + err.Error()
			a.home.errKind = "saveTranslate"
		} else {
			if same {
				a.home.transSaved = true
			}
			if a.home.errKind == "" || a.home.errKind == "saveTranslate" {
				a.home.errText = ""
				a.home.errKind = ""
			}
			a.actionSavedMsg = "已保存到生词本 ✓"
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
	a.home.errText = ""
	a.home.errKind = ""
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
		if err != nil {
			if same {
				a.home.grammarSaved = false
			}
			a.home.errText = "保存失败：" + err.Error()
			a.home.errKind = "saveGrammar"
		} else {
			if same {
				a.home.grammarSaved = true
			}
			if a.home.errKind == "" || a.home.errKind == "saveGrammar" {
				a.home.errText = ""
				a.home.errKind = ""
			}
			a.actionSavedMsg = "长难句已存入句法笔记 ✓"
		}
		a.mu.Unlock()
		a.settingsRefresh()
	}()
}

func (a *app) homeSaveWriting() {
	a.mu.Lock()
	res := a.home.writingResult
	curSource := a.home.source
	src := curSource
	if strings.TrimSpace(a.home.writingOriginSource) != "" {
		src = a.home.writingOriginSource
	}
	gen := a.home.gen
	if res == nil {
		a.mu.Unlock()
		return
	}
	a.home.writingSaved = true
	a.home.errText = ""
	a.home.errKind = ""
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
		same := a.home.gen == gen && a.home.source == curSource
		if err != nil {
			if same {
				a.home.writingSaved = false
			}
			a.home.errText = "保存失败：" + err.Error()
			a.home.errKind = "saveWriting"
		} else {
			if same {
				a.home.writingSaved = true
			}
			if a.home.errKind == "" || a.home.errKind == "saveWriting" {
				a.home.errText = ""
				a.home.errKind = ""
			}
			a.actionSavedMsg = "写作润色已存入写作笔记 ✓"
		}
		a.mu.Unlock()
		a.settingsRefresh()
	}()
}
