package main

import (
	"fmt"
	"strings"
	"time"

	"fastDictionary/internal/offline"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type dictListRow struct {
	Word    string
	Summary string
	EntryID string
	IsDue   bool
	Section string
	Offline *offline.Entry
}

func isWordLookupQuery(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len([]rune(s)) > 36 {
		return false
	}
	if strings.ContainsAny(s, "\n\r") {
		return false
	}
	if len(strings.Fields(s)) > 2 {
		return false
	}
	for _, r := range s {
		if r > 0x7F {
			return false
		}
	}
	return true
}

func (a *app) buildDictListRows(query string, now time.Time) []dictListRow {
	q := strings.TrimSpace(query)
	if q != "" && isWordLookupQuery(q) {
		matches := offline.PrefixSearch(q, 24)
		rows := make([]dictListRow, 0, len(matches))
		for i := range matches {
			e := matches[i]
			summary := ""
			if ex := e.Explains(); len(ex) > 0 {
				summary = ex[0]
			}
			rows = append(rows, dictListRow{
				Word:    e.Word,
				Summary: summary,
				Section: "词典联想",
				Offline: &e,
			})
		}
		if len(rows) == 0 {
			rows = append(rows, dictListRow{
				Word:    q,
				Summary: "按回车在线查词或翻译",
				Section: "搜索",
			})
		}
		return rows
	}

	var rows []dictListRow
	seen := make(map[string]bool)
	vocabStore := GetVocabularyStore()
	due := vocabStore.DueEntries(now)
	for i, e := range due {
		if i >= 10 {
			break
		}
		key := strings.ToLower(strings.TrimSpace(e.Term))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		def := strings.TrimSpace(e.Definition)
		if pos := strings.TrimSpace(e.PartOfSpeech); pos != "" && def != "" && !strings.HasPrefix(def, pos) {
			def = pos + " " + def
		}
		rows = append(rows, dictListRow{
			Word:    e.Term,
			Summary: def,
			EntryID: e.ID,
			IsDue:   true,
			Section: fmt.Sprintf("待复习 · %d", len(due)),
		})
	}

	a.mu.Lock()
	recent := append([]string(nil), a.home.recent...)
	a.mu.Unlock()
	for _, term := range recent {
		t := strings.TrimSpace(term)
		key := strings.ToLower(t)
		if t == "" || seen[key] || len([]rune(t)) > 36 {
			continue
		}
		seen[key] = true
		summary := ""
		if e, ok := offline.Lookup(t); ok {
			if ex := e.Explains(); len(ex) > 0 {
				summary = ex[0]
			}
		}
		rows = append(rows, dictListRow{
			Word:    t,
			Summary: summary,
			Section: "最近查词",
		})
	}

	if len(rows) < 6 {
		allWords := vocabStore.Filter("words", "")
		for _, e := range allWords {
			if len(rows) >= 14 {
				break
			}
			key := strings.ToLower(strings.TrimSpace(e.Term))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			rows = append(rows, dictListRow{
				Word:    e.Term,
				Summary: strings.TrimSpace(e.Definition),
				EntryID: e.ID,
				Section: "生词本",
			})
		}
	}

	if len(rows) == 0 {
		for _, w := range []string{"enlightening", "serendipity", "inference", "resilient", "ephemeral"} {
			summary := ""
			if e, ok := offline.Lookup(w); ok {
				if ex := e.Explains(); len(ex) > 0 {
					summary = ex[0]
				}
			}
			rows = append(rows, dictListRow{
				Word:    w,
				Summary: summary,
				Section: "精选词条",
			})
		}
	}
	return rows
}

func (a *app) selectDictWord(word string) {
	w := strings.TrimSpace(word)
	if w == "" {
		return
	}
	a.mu.Lock()
	changed := !strings.EqualFold(a.home.dictSelected, w)
	a.home.dictSelected = w
	a.home.dictDetailScroll.Y = 0
	a.mu.Unlock()
	if changed {
		a.home.tab = "translate"
		a.home.input = w
		a.homeSubmit(w)
	}
}

func (a *app) renderDictSplitView(c *ui.Context, t *ui.Theme, cfg Config) {
	at := appTheme(t)
	now := time.Now()

	a.mu.Lock()
	query := a.home.dictQuery
	selected := a.home.dictSelected
	a.mu.Unlock()

	rows := a.buildDictListRows(query, now)
	activeIdx := 0
	if selected != "" {
		for i, r := range rows {
			if strings.EqualFold(r.Word, selected) {
				activeIdx = i
				break
			}
		}
	} else if len(rows) > 0 {
		selected = rows[0].Word
		a.mu.Lock()
		a.home.dictSelected = selected
		a.mu.Unlock()
	}

	if len(rows) > 0 {
		if c.Shortcut(0, ui.KeyDown) {
			next := activeIdx + 1
			if next >= len(rows) {
				next = 0
			}
			a.selectDictWord(rows[next].Word)
		} else if c.Shortcut(0, ui.KeyUp) {
			prev := activeIdx - 1
			if prev < 0 {
				prev = len(rows) - 1
			}
			a.selectDictWord(rows[prev].Word)
		}
	}

	ui.Row(c).Grow(1).FillHeight().Children(func() {
		ui.Column(c).Width(ListPaneWidth).FillHeight().Background(at.ListPane).Children(func() {
			ui.Box(c).FillWidth().Height(34).DragWindow()
			ui.Box(c).FillWidth().Padding(0, Space3, Space2, Space3).Children(func() {
				searchBox := ui.Row(c).FillWidth().Height(HeightControl).Radius(RadiusSM).
					Background(at.Surface).Border(1, at.BorderCtrl).
					Padding(0, Space2).AlignItems(ui.Center).Gap(6)
				searchBox.Children(func() {
					ui.Icon(c, iconSearch).Size(14, 14).TextColor(at.TextMuted)
					ti := ui.TextInput(c, &a.home.dictQuery).Grow(1).Height(HeightControl - 4).
						BorderWidth(0).Background(ui.Transparent).FocusRing(false).
						FontSize(FontControl).Placeholder("查词或粘贴句子…").
						OnSubmit(func() {
							q := strings.TrimSpace(a.home.dictQuery)
							if q == "" {
								return
							}
							if isWordLookupQuery(q) {
								a.selectDictWord(q)
							} else {
								a.home.input = q
								a.home.tab = "translate"
								a.page = "split_translate"
								a.homeSubmit(q)
								a.settingsRefresh()
							}
						})
					if ti.Focused() {
						searchBox.Border(1, at.AccentRing)
					} else if selected != "" && c.Shortcut(0, ui.KeySpace) {
						PlaySpeechLang(selected, a.speechLang(), false)
					}
					if strings.TrimSpace(a.home.dictQuery) != "" {
						btnClr := IconButton(c, t, iconClose, "清空").Size(20, 20)
						if btnClr.Clicked() {
							a.home.dictQuery = ""
							a.settingsRefresh()
						}
					}
				})
			})

			ui.Scroll(c).TrackScroll(&a.home.dictListScroll).Grow(1).FillWidth().
				Padding(Space1, Space2, Space4, Space2).ScrollbarInsets(0, 0, 2).Children(func() {
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					lastSec := ""
					for i, row := range rows {
						if row.Section != lastSec {
							topPad := Space2
							if lastSec == "" {
								topPad = 2
							}
							lastSec = row.Section
							ui.Text(c, row.Section).Font(fontUI).FontSize(FontHelper).FontWeight(400).
								Padding(topPad, Space2, 4, Space2).TextColor(at.TextMuted).SingleLine()
						}
						r := row
						isSel := i == activeIdx && strings.EqualFold(r.Word, selected)
						item := ui.ButtonBase(c).Key("dictrow-"+r.Word).FillWidth().Radius(RadiusSM).
							Padding(Space2, Space2+2).Justify(ui.Start).AlignItems(ui.Start)
						if isSel {
							item.Background(at.Text.Alpha(0.065))
						} else if item.Hovered() {
							item.Background(at.Text.Alpha(0.03))
						} else {
							item.Background(ui.Transparent)
						}
						item.Children(func() {
							ui.Column(c).FillWidth().Gap(2).Children(func() {
								ui.Text(c, r.Word).Font(fontUI).FontSize(13.5).FontWeight(600).
									TextColor(at.Text).SingleLine()
								if r.Summary != "" {
									ui.Text(c, TruncateEllipsis(r.Summary, 26)).Font(fontUI).FontSize(FontHelper).
										FontWeight(400).TextColor(at.TextMuted).SingleLine()
								}
							})
						})
						if item.Clicked() {
							a.selectDictWord(r.Word)
						}
					}
				})
			})
		})

		ui.Box(c).Width(1).FillHeight().Background(at.BorderHairline)

		ui.Column(c).Grow(1).FillHeight().Background(at.Surface).Children(func() {
			ui.Box(c).FillWidth().Height(34).DragWindow()
			ui.Scroll(c).TrackScroll(&a.home.dictDetailScroll).Grow(1).FillWidth().
				Padding(Space2, Space8, Space8+Space4, Space8).ScrollbarInsets(0, 0, Space2).Children(func() {
				ui.Column(c).FillWidth().MaxWidth(620).Gap(Space4).Children(func() {
					a.renderDictReadingPane(c, t, at, cfg, selected, rows, activeIdx)
				})
			})
		})
	})
}

func (a *app) renderDictReadingPane(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, word string, rows []dictListRow, activeIdx int) {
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
			ui.Text(c, feedback).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextSec).Wrap().Grow(1)
		})
	}
	if strings.TrimSpace(word) == "" {
		ui.Text(c, "在左侧输入单词，即刻查阅离线与在线精编词典。").Font(fontUI).
			FontSize(14).FontWeight(400).TextColor(at.TextMuted)
		return
	}

	a.mu.Lock()
	h := a.home
	a.mu.Unlock()

	var yd *YoudaoDict
	if strings.EqualFold(strings.TrimSpace(h.source), word) && h.dict != nil {
		yd = h.dict
	}
	var off offline.Entry
	hasOff := false
	if e, ok := offline.Lookup(word); ok {
		off = e
		hasOff = true
	}

	vocabStore := GetVocabularyStore()
	inVocab := false
	for _, e := range vocabStore.List() {
		if strings.EqualFold(strings.TrimSpace(e.Term), word) {
			inVocab = true
			break
		}
	}
	var dueEntryID string
	if activeIdx >= 0 && activeIdx < len(rows) && rows[activeIdx].IsDue && strings.EqualFold(rows[activeIdx].Word, word) {
		dueEntryID = rows[activeIdx].EntryID
	}

	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Text(c, word).Font(fontHeadword).FontSize(28).FontWeight(700).
			LineHeight(1.2).TextColor(at.Text).SingleLine().Grow(1)
		if IconButton(c, t, iconCopy, "复制单词").Clicked() {
			a.copyToClipboard(word)
			a.setActionSavedMsg("已复制「" + word + "」")
			a.settingsRefresh()
		}
		if IconButton(c, t, iconSpeak, "朗读发音 (Space)").Clicked() {
			PlaySpeechLang(word, a.speechLang(), false)
		}
		starTip := "加入生词本"
		if inVocab {
			starTip = "已在生词本中"
		}
		if IconButton(c, t, iconBookmark, starTip).Clicked() && !inVocab {
			def := ""
			ph := ""
			if yd != nil {
				if len(yd.Explains) > 0 {
					def = strings.Join(yd.Explains, "；")
				}
				ph = yd.UKPhone
				if ph == "" {
					ph = yd.USPhone
				}
			} else if hasOff {
				def = strings.Join(off.Explains(), "；")
				ph = off.Phonetic
			}
			vocabStore.Add(VocabularyEntry{
				Term:       word,
				Phonetic:   ph,
				Definition: def,
				Source:     "dict",
				CreatedAt:  time.Now(),
			})
			a.setActionSavedMsg("已加入生词本「" + word + "」")
			a.settingsRefresh()
		}
	})

	type phoneticBtn struct {
		label string
		us    bool
	}
	var pbtns []phoneticBtn
	if yd != nil {
		if yd.UKPhone != "" {
			pbtns = append(pbtns, phoneticBtn{label: "英 /" + yd.UKPhone + "/", us: false})
		}
		if yd.USPhone != "" {
			pbtns = append(pbtns, phoneticBtn{label: "美 /" + yd.USPhone + "/", us: true})
		}
	} else if hasOff && off.Phonetic != "" {
		pbtns = append(pbtns, phoneticBtn{label: "/" + off.Phonetic + "/", us: false})
	}
	if len(pbtns) > 0 {
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(Space2).Children(func() {
			for _, pb := range pbtns {
				us := pb.us
				btn := ui.ButtonBase(c).Height(26).Radius(RadiusSM).Padding(0, Space2).
					Background(at.Canvas).Center().Tooltip("点击朗读发音")
				if btn.Hovered() {
					btn.Background(at.SurfaceHover)
				}
				btn.Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
						ui.Text(c, pb.label).Font(fontIPA).FontSize(FontHelper).FontWeight(400).
							TextColor(at.TextSec).SingleLine()
						ui.Icon(c, iconSpeak).Size(12, 12).TextColor(at.Accent)
					})
				})
				if btn.Clicked() {
					PlaySpeechLang(word, a.speechLang(), us)
				}
			}
		})
	}

	var metaTags []string
	if hasOff {
		if tl := off.TagLabel(); tl != "" {
			metaTags = append(metaTags, tl)
		}
		if el := off.ExchangeLabel(); el != "" {
			metaTags = append(metaTags, el)
		}
	}
	if len(metaTags) > 0 {
		ui.Text(c, strings.Join(metaTags, "  ·  ")).Font(fontUI).FontSize(FontHelper).
			FontWeight(400).TextColor(at.TextMuted).Wrap()
	}

	ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

	var explains []string
	if yd != nil && len(yd.Explains) > 0 {
		explains = yd.Explains
	} else if hasOff {
		explains = off.Explains()
	}
	if len(explains) > 0 {
		ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			for _, line := range explains {
				pos, rest := splitPosPrefix(line)
				ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(Space2).Children(func() {
					if pos != "" {
						ui.Text(c, pos).Font(fontHeadword).FontSize(13.5).FontWeight(400).
							TextColor(at.Accent).Width(42).SingleLine()
					}
					ui.Text(c, rest).Font(fontUI).FontSize(14.5).FontWeight(400).
						LineHeight(1.65).TextColor(at.Text).Wrap().Grow(1)
				})
			}
		})
	} else if h.busy && strings.EqualFold(h.source, word) {
		ui.Row(c).AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Spinner(c).Size(14, 14).TextColor(at.Accent)
			ui.Text(c, "正在查询在线词典…").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextMuted)
		})
	}

	if yd != nil && len(yd.Phrases) > 0 {
		ui.Column(c).FillWidth().Gap(Space2).Padding(Space2, 0, 0, 0).Children(func() {
			ui.Text(c, "常用词组").Font(fontUI).FontSize(FontHelper).FontWeight(600).TextColor(at.TextMuted)
			for i, ph := range yd.Phrases {
				if i >= 5 {
					break
				}
				ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(Space3).Children(func() {
					ui.Text(c, ph.Phrase).Font(fontUI).FontSize(13.5).FontWeight(600).
						TextColor(at.Text).SingleLine()
					ui.Text(c, ph.Meaning).Font(fontUI).FontSize(13.5).FontWeight(400).
						TextColor(at.TextSec).Wrap().Grow(1)
				})
			}
		})
	}

	if yd != nil && len(yd.Examples) > 0 {
		ui.Column(c).FillWidth().Gap(Space3).Padding(Space2, 0, 0, 0).Children(func() {
			ui.Text(c, "双语例句").Font(fontUI).FontSize(FontHelper).FontWeight(600).TextColor(at.TextMuted)
			for i, ex := range yd.Examples {
				if i >= 3 {
					break
				}
				ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(Space3).Children(func() {
					ui.Box(c).Width(2).Radius(1).Background(at.BorderCtrl).Shrink(0)
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Text(c, ex.En).Font(fontUI).FontSize(13.5).FontWeight(400).
							LineHeight(1.55).TextColor(at.Text).Wrap()
						if ex.Zh != "" {
							ui.Text(c, ex.Zh).Font(fontUI).FontSize(13).FontWeight(400).
								LineHeight(1.5).TextColor(at.TextSec).Wrap()
						}
					})
				})
			}
		})
	}

	if strings.EqualFold(h.source, word) && strings.TrimSpace(h.wordDetail) != "" {
		ui.Column(c).FillWidth().Gap(Space2).Padding(Space2, 0, 0, 0).Children(func() {
			ui.Text(c, "AI 详释").Font(fontUI).FontSize(FontHelper).FontWeight(600).TextColor(at.Accent)
			ui.Text(c, h.wordDetail).Font(fontUI).FontSize(14).FontWeight(400).
				LineHeight(1.65).TextColor(at.Text).Wrap()
		})
	}

	ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

	ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(Space2).Children(func() {
		if cfg.AIEnabled && cfg.AISetupProblem() == "" {
			if LoadingSecondaryButton(c, t, "AI 详释", "生成中…", h.wordDetailBusy && strings.EqualFold(h.source, word), iconSparkles).Height(HeightCompact).Clicked() {
				a.home.source = word
				a.homeFetchWordDetail(word, cfg.TargetLang, false)
			}
		}
		if SecondaryButton(c, t, "去翻译对照").Height(HeightCompact).Clicked() {
			a.home.input = word
			a.home.tab = "translate"
			a.page = "split_translate"
			a.homeSubmit(word)
			a.settingsRefresh()
		}
		if dueEntryID != "" {
			ui.Spacer(c).Grow(1)
			if PrimaryButton(c, t, "已记牢 ✓").Height(HeightCompact).Clicked() {
				vocabStore.ApplyReview(dueEntryID, reviewGood, time.Now())
				a.mu.Lock()
				a.home.dictSelected = ""
				a.mu.Unlock()
				a.settingsRefresh()
			}
		}
	})
}

func splitPosPrefix(line string) (pos, rest string) {
	line = strings.TrimSpace(line)
	for _, p := range []string{"adj.", "adv.", "prep.", "conj.", "pron.", "int.", "num.", "art.", "vt.", "vi.", "n.", "v."} {
		if strings.HasPrefix(line, p) {
			return p, strings.TrimSpace(strings.TrimPrefix(line, p))
		}
	}
	return "", line
}

func (a *app) renderTranslateSplitView(c *ui.Context, t *ui.Theme, cfg Config) {
	at := appTheme(t)
	a.mu.Lock()
	h := a.home
	a.mu.Unlock()

	if h.tab == "" || !isHomeTabEnabled(cfg, h.tab) {
		h.tab = "translate"
	}
	if c.Shortcut(ui.Ctrl, ui.Key1) {
		a.homeSwitchTab("translate")
	} else if c.Shortcut(ui.Ctrl, ui.Key2) {
		a.homeSwitchTab("grammar")
	} else if c.Shortcut(ui.Ctrl, ui.Key3) {
		a.homeSwitchTab("writing")
	}

	placeholder := "输入或粘贴需要翻译的段落 · 回车即译 · Shift+回车换行"
	submitLabel := "翻译"
	switch h.tab {
	case "grammar":
		placeholder = "粘贴英文长难句 · 回车生成手绘句法结构图"
		submitLabel = "拆解"
	case "writing":
		placeholder = "输入英文句子 · 回车润色与语法纠错"
		submitLabel = "润色"
	}

	ui.Column(c).Grow(1).FillHeight().Background(at.Surface).Children(func() {
		ui.Box(c).FillWidth().Height(34).DragWindow()
		ui.Row(c).FillWidth().Height(44).Padding(0, Space6).AlignItems(ui.Center).Gap(Space3).Children(func() {
			tabs := enabledHomeTabs(cfg)
			if len(tabs) > 1 {
				SegmentedControlMapped(c, true, h.tab, func(tab string) {
					a.homeSwitchTab(tab)
				}, tabs...)
			}
			ui.Spacer(c).Grow(1)
			targetLabel := langLabels[cfg.TargetLang]
			if targetLabel == "" {
				targetLabel = "简体中文"
			}
			ui.Text(c, "自动检测").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).SingleLine()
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
			}).Height(HeightCompact).FontSize(FontHelper).Shrink(0)
		})
		ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

		ui.Row(c).FillWidth().Grow(1).Children(func() {
			ui.Column(c).Grow(1).FillHeight().Children(func() {
				ui.TextArea(c, &a.home.input).Grow(1).FillWidth().
					BorderWidth(0).Background(ui.Transparent).FocusRing(false).
					Padding(Space6, Space6).FontSize(14.5).LineHeight(1.65).
					Placeholder(placeholder).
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
				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
				ui.Row(c).FillWidth().Height(44).Padding(0, Space4).AlignItems(ui.Center).Gap(Space2).Children(func() {
					n := len([]rune(strings.TrimSpace(a.home.input)))
					ui.Text(c, fmt.Sprintf("%d 字", n)).Font(fontMono).FontFeatures("tnum").
						FontSize(FontHelper).TextColor(at.TextMuted).SingleLine()
					if GhostButton(c, t, "粘贴").Height(HeightCompact).Clicked() {
						if clip := strings.TrimSpace(mygo.Clipboard.ReadText()); clip != "" {
							a.home.input = clip
							a.homeSubmit(clip)
						}
					}
					if GhostButton(c, t, "截图").Height(HeightCompact).Clicked() {
						a.TriggerScreenshotOCR()
					}
					if strings.TrimSpace(a.home.input) != "" || h.source != "" {
						if GhostButton(c, t, "清空").Height(HeightCompact).Clicked() {
							a.homeClear()
						}
					}
					ui.Spacer(c).Grow(1)
					if PrimaryButton(c, t, submitLabel, strings.TrimSpace(a.home.input) == "").Height(HeightCompact).Clicked() {
						a.homeSubmit(a.home.input)
					}
				})
			})

			ui.Box(c).Width(1).FillHeight().Background(at.BorderHairline)

			ui.Column(c).Grow(1).FillHeight().Children(func() {
				ui.Scroll(c).TrackScroll(&a.home.splitResultScroll).Grow(1).FillWidth().
					Padding(Space6, Space6).ScrollbarInsets(0, 0, Space2).Children(func() {
					ui.Column(c).FillWidth().Gap(Space4).Children(func() {
						if strings.TrimSpace(h.source) == "" && !h.busy {
							ui.Text(c, "在左侧输入文本并按回车，译文、句法结构图或写作润色将在此处水平对照呈现。").
								Font(fontUI).FontSize(14).FontWeight(400).LineHeight(1.65).
								TextColor(at.TextMuted).Wrap()
							return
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
				})
			})
		})
	})
}
