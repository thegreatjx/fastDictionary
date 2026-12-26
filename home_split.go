package main

import (
	"fmt"
	"strings"
	"sync"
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

func (a *app) buildDictListRows(query, listTab string, now time.Time) []dictListRow {
	q := strings.TrimSpace(query)
	qLower := strings.ToLower(q)
	if listTab == "history" {
		a.mu.Lock()
		recent := append([]string(nil), a.home.recent...)
		a.mu.Unlock()
		var rows []dictListRow
		seen := make(map[string]bool)
		for _, term := range recent {
			t := strings.TrimSpace(term)
			key := strings.ToLower(t)
			if t == "" || seen[key] || len([]rune(t)) > 36 {
				continue
			}
			if qLower != "" && !strings.Contains(key, qLower) {
				continue
			}
			seen[key] = true
			summary := ""
			if e, ok := offline.LookupIfReady(t); ok {
				if ex := e.Explains(); len(ex) > 0 {
					summary = ex[0]
				}
			}
			rows = append(rows, dictListRow{Word: t, Summary: summary, Section: "查词历史"})
		}
		return rows
	}
	if listTab == "saved" {
		vocabStore := GetVocabularyStore()
		var rows []dictListRow
		seen := make(map[string]bool)
		for _, e := range vocabStore.List() {
			t := strings.TrimSpace(e.Term)
			key := strings.ToLower(t)
			if t == "" || seen[key] || len([]rune(t)) > 36 {
				continue
			}
			if qLower != "" && !strings.Contains(key, qLower) && !strings.Contains(strings.ToLower(e.Definition), qLower) {
				continue
			}
			seen[key] = true
			rows = append(rows, dictListRow{
				Word:    t,
				Summary: strings.TrimSpace(e.Definition),
				EntryID: e.ID,
				Section: "已收藏生词",
			})
			if len(rows) >= 40 {
				break
			}
		}
		return rows
	}
	if q != "" && isWordLookupQuery(q) {
		var matches []offline.Entry
		if offline.Ready() {
			matches = offline.PrefixSearch(q, 24)
		}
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
		if pos := strings.TrimSpace(e.PartOfSpeech); pos != "" && def != "" {
			if existingPos, _ := splitPosPrefix(def); existingPos == "" && !strings.HasPrefix(def, pos) {
				def = pos + " " + def
			}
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
		if e, ok := offline.LookupIfReady(t); ok {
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
			if e, ok := offline.LookupIfReady(w); ok {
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
	if changed {
		a.home.source = w
	}
	a.mu.Unlock()
	if changed {
		a.homeTranslate(w, false)
	}
}

func firstExamTag(r dictListRow) string {
	var e offline.Entry
	if r.Offline != nil {
		e = *r.Offline
	} else if found, ok := offline.LookupIfReady(r.Word); ok {
		e = found
	}
	tl := e.TagLabel()
	if tl == "" {
		return ""
	}
	if idx := strings.Index(tl, " · "); idx > 0 {
		return tl[:idx]
	}
	return tl
}

func (a *app) renderDictSplitView(c *ui.Context, t *ui.Theme, cfg Config) {
	at := appTheme(t)
	now := time.Now()
	vocabCount := GetVocabularyStore().Count()

	a.mu.Lock()
	query := a.home.dictQuery
	selected := a.home.dictSelected
	listTab := a.home.dictListTab
	a.mu.Unlock()
	if listTab == "" {
		listTab = "all"
	}

	if query != "" && c.Shortcut(0, ui.KeyEscape) {
		a.mu.Lock()
		a.home.dictQuery = ""
		a.mu.Unlock()
		a.settingsRefresh()
		query = ""
	}

	rows := a.buildDictListRows(query, listTab, now)
	activeIdx := -1
	if selected != "" {
		for i, r := range rows {
			if strings.EqualFold(r.Word, selected) {
				activeIdx = i
				break
			}
		}
	} else if len(rows) > 0 {
		activeIdx = 0
		selected = rows[0].Word
		a.mu.Lock()
		a.home.dictSelected = selected
		needFetch := a.home.source == "" && !a.home.busy
		a.mu.Unlock()
		if needFetch {
			a.homeTranslate(selected, false)
		}
	}

	if len(rows) > 0 {
		if c.Shortcut(0, ui.KeyDown) {
			next := 0
			if activeIdx >= 0 && activeIdx+1 < len(rows) {
				next = activeIdx + 1
			}
			a.selectDictWord(rows[next].Word)
		} else if c.Shortcut(0, ui.KeyUp) {
			prev := len(rows) - 1
			if activeIdx > 0 {
				prev = activeIdx - 1
			}
			a.selectDictWord(rows[prev].Word)
		}
	}

	savedTabLabel := "收藏"
	if vocabCount > 0 {
		savedTabLabel = fmt.Sprintf("收藏 %d", vocabCount)
	}

	ui.Row(c).FillWidth().FillHeight().Children(func() {
		ui.Column(c).Width(ListPaneWidth).FillHeight().Background(at.ListPane).Shrink(0).Children(func() {
			ui.Column(c).FillWidth().FillHeight().Children(func() {
				ui.Column(c).FillWidth().Padding(Space3, Space3, Space3, Space3).Gap(Space2).Children(func() {
					searchBox := ui.Row(c).FillWidth().Height(HeightSearch).Radius(RadiusTrack).
						Background(at.Surface).Border(1, at.BorderSubtle).
						Padding(0, 10).AlignItems(ui.Center).Gap(6)
					searchBox.Children(func() {
						ui.Icon(c, iconSearch).Size(14, 14).TextColor(at.TextMuted)
						ti := ui.TextInput(c, &a.home.dictQuery).Grow(1).Height(HeightSearch - 4).
							BorderWidth(0).Background(ui.Transparent).FocusRing(false).
							FontSize(FontControl).Placeholder("输入英文前缀即时查词").
							OnSubmit(func() {
								q := strings.TrimSpace(a.home.dictQuery)
								if q == "" {
									return
								}
								if isWordLookupQuery(q) {
									a.selectDictWord(q)
								} else {
									a.mu.Lock()
									a.home.input = q
									a.home.tab = "translate"
									a.page = "split_translate"
									a.mu.Unlock()
									a.homeSubmit(q)
									a.settingsRefresh()
								}
							})
						if ti.Focused() {
							searchBox.Background(at.Surface).Border(1, at.AccentRing).
								Shadow(0, 0, 0, 2, at.AccentSoft)
						} else if selected != "" && c.Shortcut(0, ui.KeySpace) {
							PlaySpeechLang(selected, a.speechLang(), false)
						}
						if strings.TrimSpace(a.home.dictQuery) != "" {
							btnClr := IconButton(c, t, iconClose, "清空").Size(20, 20)
							if btnClr.Clicked() {
								a.mu.Lock()
								a.home.dictQuery = ""
								a.mu.Unlock()
								a.settingsRefresh()
							}
						} else {
							ui.Box(c).Size(20, 20).Radius(RadiusXS).Border(1, at.BorderSubtle).Center().Shrink(0).Children(func() {
								ui.Text(c, "/").Font(fontUI).FontSize(FontMicro).TextColor(at.TextMuted).SingleLine()
							})
						}
					})
					SegmentedControlMapped(c, true, listTab, func(next string) {
						a.mu.Lock()
						a.home.dictListTab = next
						a.mu.Unlock()
						a.settingsRefresh()
					},
						SegmentedOption[string]{Value: "all", Label: "联想"},
						SegmentedOption[string]{Value: "history", Label: "历史"},
						SegmentedOption[string]{Value: "saved", Label: savedTabLabel},
					)
				})
				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

				ui.Scroll(c).TrackScroll(&a.home.dictListScroll).Grow(1).FillWidth().
					ScrollbarInsets(0, 0, 2).Children(func() {
					ui.Column(c).FillWidth().Children(func() {
						for _, row := range rows {
							r := row
							isSel := selected != "" && strings.EqualFold(r.Word, selected)
							tag := firstExamTag(r)
							item := ui.ButtonBase(c).Key("dictrow-" + r.Word).FillWidth().Height(60).
								Padding(0).Justify(ui.Start).AlignItems(ui.Center).Label(r.Word)
							if isSel {
								item.Background(at.AccentSoft)
							} else if item.Hovered() {
								item.Background(at.SurfaceHover)
							} else {
								item.Background(ui.Transparent)
							}
							wordCol := at.Text
							if isSel {
								wordCol = at.Accent
							}
							barCol := ui.Transparent
							if isSel {
								barCol = at.Accent
							}
							item.Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
									ui.Box(c).Width(inkRuleWidth).Background(barCol).Shrink(0)
									ui.Column(c).Grow(1).Padding(0, Space2, 0, Space2).Justify(ui.Center).Gap(3).Children(func() {
										ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
											ui.Text(c, r.Word).Font(fontUI).FontSize(FontBody).FontWeight(400).
												TextColor(wordCol).SingleLine().Grow(1)
											if tag != "" {
												ui.Text(c, tag).Font(fontUI).FontSize(FontHelper).FontWeight(400).
													TextColor(at.TextMuted).SingleLine().Shrink(0)
											}
										})
										if r.Summary != "" {
											ui.Text(c, TruncateEllipsis(r.Summary, 24)).Font(fontUI).FontSize(FontHelper).
												FontWeight(400).TextColor(at.TextSec).SingleLine()
										}
									})
								})
							})
							if item.Clicked() {
								a.selectDictWord(r.Word)
							}
							ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
						}
					})
				})
			})
		})

		ui.Box(c).Width(1).FillHeight().Background(at.BorderHairline).Shrink(0)
		ui.Column(c).Grow(1).FillHeight().Background(at.Surface).Children(func() {
			ui.Column(c).FillWidth().FillHeight().Children(func() {
				ui.Scroll(c).TrackScroll(&a.home.dictDetailScroll).Grow(1).FillWidth().
					Padding(Space8, Space8, Space8, Space8).ScrollbarInsets(0, 0, Space2).Children(func() {
					a.renderDictReadingPane(c, t, at, cfg, selected, rows, activeIdx)
				})
				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
				ui.Row(c).FillWidth().Height(34).Padding(0, Space6).AlignItems(ui.Center).
					Background(at.ListPane).Gap(Space3).Children(func() {
					ui.Text(c, "↑↓ 切词  ·  Space 朗读  ·  Esc 清空搜索").Font(fontUI).FontSize(FontMicro).
						TextColor(at.TextMuted).SingleLine().Grow(1)
					ui.Text(c, "离线词库即时响应").Font(fontUI).FontSize(FontMicro).
						TextColor(at.TextMuted).SingleLine()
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
			FontSize(FontBody).FontWeight(400).TextColor(at.TextMuted)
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

	examLabel := ""
	exchangeLabel := ""
	if hasOff {
		examLabel = off.TagLabel()
		exchangeLabel = off.ExchangeLabel()
	}

	ui.Row(c).FillWidth().Wrap().AlignItems(ui.Start).Gap(Space6).Children(func() {
		ui.Column(c).Grow(1).MinWidth(280).MaxWidth(472).Gap(Space4).Children(func() {
			ui.Text(c, word).Font(fontHeadword).FontSize(FontWordHead).FontWeight(400).
				LineHeight(1.15).LetterSpacing(headwordTracking(word, TrackWordHead)).
				TextColor(at.Text).SingleLine()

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
				pbtns = append(pbtns, phoneticBtn{label: "英 /" + off.Phonetic + "/", us: false})
			}
			if len(pbtns) > 0 {
				ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(Space2).Children(func() {
					for _, pb := range pbtns {
						us := pb.us
						btn := ui.ButtonBase(c).Height(28).Radius(RadiusSM).Padding(0, 10).
							Background(at.InputRecessed).Center().Tooltip("点击朗读发音")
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

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
				vocabLabel := "+ 收进生词本"
				if inVocab {
					vocabLabel = "✓ 已收进生词本"
				}
				vocabBtn := ui.ButtonBase(c).Height(32).Radius(RadiusTrack).Padding(0, 14).Center()
				if inVocab {
					vocabBtn.Background(at.AccentSoft)
				} else if vocabBtn.Hovered() {
					vocabBtn.Background(at.AccentSoft)
				} else {
					vocabBtn.Background(at.InputRecessed)
				}
				vocabBtn.Children(func() {
					txtCol := at.TextSec
					if inVocab {
						txtCol = at.Accent
					}
					ui.Text(c, vocabLabel).Font(fontUI).FontSize(FontControl).FontWeight(400).
						TextColor(txtCol).SingleLine()
				})
				if vocabBtn.Clicked() && !inVocab {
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
					if err := vocabStore.LastSaveError(); err != nil {
						showSettingsNotice("保存生词失败（未写入磁盘）："+err.Error(), true, 6*time.Second)
					} else {
						showSettingsNotice("已收进生词本「"+word+"」", false, 2*time.Second)
					}
					a.settingsRefresh()
				}
				workbenchCopyTextButton(c, t, word, "复制单词", nil)
			})

			dictSec := h.dictSection
			if dictSec == "" {
				dictSec = "all"
			}
			hasCollins := yd != nil && len(yd.Collins) > 0
			hasPhrases := yd != nil && len(yd.Phrases) > 0
			hasExamples := yd != nil && len(yd.Examples) > 0
			if hasCollins || hasPhrases || hasExamples {
				type secTab struct {
					val   string
					label string
				}
				tabs := []secTab{{val: "all", label: "全部释义"}}
				if hasCollins {
					tabs = append(tabs, secTab{val: "collins", label: "柯林斯双解"})
				}
				if hasPhrases {
					tabs = append(tabs, secTab{val: "phrases", label: "高频搭配"})
				}
				if hasExamples {
					tabs = append(tabs, secTab{val: "examples", label: "双语例句"})
				}
				validSec := false
				for _, tb := range tabs {
					if tb.val == dictSec {
						validSec = true
						break
					}
				}
				if !validSec {
					dictSec = "all"
				}
				ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(Space2).Padding(Space1, 0, Space1, 0).Children(func() {
					for _, tb := range tabs {
						val := tb.val
						active := val == dictSec
						btn := ui.ButtonBase(c).Key("dictsec-"+val).Height(30).Radius(RadiusSM).Padding(0, 12).Center()
						if active {
							btn.Background(at.AccentSoft)
						} else if btn.Hovered() {
							btn.Background(at.SurfaceHover)
						} else {
							btn.Background(ui.Transparent)
						}
						btn.Children(func() {
							col := at.TextSec
							if active {
								col = at.Accent
							}
							ui.Text(c, tb.label).Font(fontUI).FontSize(FontControl).FontWeight(400).
								TextColor(col).SingleLine()
						})
						if btn.Clicked() {
							a.mu.Lock()
							a.home.dictSection = val
							a.mu.Unlock()
							a.settingsRefresh()
						}
					}
				})
			}

			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			srcMatches := strings.TrimSpace(h.source) == "" || strings.EqualFold(strings.TrimSpace(h.source), word)
			if h.errText != "" && srcMatches && !h.busy {
				renderInlineErrorRow(c, t, at, h.errText, func() {
					if strings.HasPrefix(h.errKind, "save") {
						a.homeRetryErrByKind(h.errKind, "translate")
						return
					}
					a.mu.Lock()
					a.home.input = word
					a.home.source = word
					a.home.errKind = ""
					a.mu.Unlock()
					a.homeTranslate(word, true)
				})
			}
			if h.wordDetailErr != "" && srcMatches {
				renderInlineErrorRow(c, t, at, h.wordDetailErr, func() {
					a.mu.Lock()
					a.home.source = word
					a.mu.Unlock()
					a.homeRetryWordDetail()
				})
			}
			ui.Text(c, "双解释义与例句").Font(fontUI).FontSize(FontSection).FontWeight(600).
				TextColor(at.Text).SingleLine()

			var explains []string
			if yd != nil && len(yd.Explains) > 0 {
				explains = yd.Explains
			} else if hasOff {
				explains = off.Explains()
			}
			if dictSec == "all" && len(explains) > 0 {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					for i, line := range explains {
						pos, rest := splitPosPrefix(line)
						ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(Space2).Children(func() {
							ui.Textf(c, "%d.", i+1).Font(fontUI).FontFeatures("tnum").FontSize(FontBody).FontWeight(400).
								Width(22).TextColor(at.TextMuted).SingleLine().Shrink(0)
							if pos != "" {
								ui.RichText(c,
									ui.Span{Text: pos + "  ", Font: fontHeadword, Size: FontBody, Italic: true, Color: at.Accent},
									ui.Span{Text: rest, Font: fontUI, Size: FontBody, Color: at.Text},
								).LineHeight(1.65).Wrap().Pretty().Grow(1)
							} else {
								ui.Text(c, rest).Font(fontUI).FontSize(FontBody).FontWeight(400).
									LineHeight(1.65).TextColor(at.Text).Wrap().Pretty().Grow(1)
							}
						})
					}
				})
			} else if h.busy && strings.EqualFold(h.source, word) {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
					ui.Spinner(c).Size(14, 14).TextColor(at.Accent)
					ui.Text(c, "正在查询在线词典…").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextMuted)
				})
			}

			if (dictSec == "all" || dictSec == "collins") && hasCollins {
				ui.Column(c).FillWidth().Gap(Space3).Padding(Space2, 0, 0, 0).Children(func() {
					for i, col := range yd.Collins {
						if i >= 3 {
							break
						}
						ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(Space2).Children(func() {
							ui.Textf(c, "%d.", i+1).Font(fontUI).FontFeatures("tnum").FontSize(FontControl).FontWeight(400).
								Width(22).TextColor(at.TextMuted).SingleLine().Shrink(0)
							ui.Column(c).Grow(1).Gap(4).Children(func() {
								body := col.Meaning
								if col.POS != "" {
									body = col.POS + " · " + body
								}
								ui.Text(c, body).Font(fontUI).FontSize(FontBody).FontWeight(400).
									LineHeight(1.65).TextColor(at.Text).Wrap().Pretty()
								if col.Example != "" {
									ui.Text(c, col.Example).Font(fontUI).FontSize(FontControl).FontWeight(400).
										LineHeight(1.55).TextColor(at.TextMuted).Wrap()
								}
							})
						})
					}
				})
			}

			if (dictSec == "all" || dictSec == "phrases") && hasPhrases {
				ui.Column(c).FillWidth().Gap(Space2).Padding(Space2, 0, 0, 0).Children(func() {
					for i, ph := range yd.Phrases {
						if i >= 5 {
							break
						}
						ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(Space3).Children(func() {
							ui.Text(c, ph.Phrase).Font(fontUI).FontSize(FontControl).FontWeight(400).
								TextColor(at.Accent).SingleLine()
							ui.Text(c, ph.Meaning).Font(fontUI).FontSize(FontControl).FontWeight(400).
								TextColor(at.TextSec).Wrap().Grow(1)
						})
					}
				})
			}

			if (dictSec == "all" || dictSec == "examples") && hasExamples {
				ui.Column(c).FillWidth().Gap(Space3).Padding(Space2, 0, 0, 0).Children(func() {
					for i, ex := range yd.Examples {
						if i >= 3 {
							break
						}
						exEn := ex.En
						ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(Space3).Children(func() {
							ui.Box(c).Width(2.5).Radius(1.5).Background(at.BorderCtrl).Shrink(0)
							ui.Column(c).Grow(1).Gap(4).Children(func() {
								ui.RichText(c, buildHighlightSpans(ex.En, word, at)...).
									Font(fontUI).FontSize(FontBody).FontWeight(400).
									LineHeight(1.7).TextColor(at.Text).Wrap().Pretty()
								if ex.Zh != "" {
									ui.Text(c, ex.Zh).Font(fontUI).FontSize(FontControl).FontWeight(400).
										LineHeight(1.55).TextColor(at.TextSec).Wrap()
								}
							})
							if exEn != "" && IconButton(c, t, iconSpeak, "朗读例句").Size(26, 26).Clicked() {
								PlaySpeechLang(exEn, a.speechLang(), false)
							}
						})
					}
				})
			}

			if strings.EqualFold(h.source, word) && strings.TrimSpace(h.wordDetail) != "" {
				ui.Column(c).FillWidth().Gap(Space2).Padding(Space3, 0, 0, 0).Children(func() {
					ui.Text(c, "AI 详释").Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Accent)
					ui.Text(c, h.wordDetail).Font(fontUI).FontSize(FontBody).FontWeight(400).
						LineHeight(1.7).TextColor(at.Text).Wrap()
				})
			}

			ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(Space2).Padding(Space3, 0, 0, 0).Children(func() {
				if cfg.AIEnabled && cfg.AISetupProblem() == "" {
					if LoadingSecondaryButton(c, t, "AI 详释", "生成中…", h.wordDetailBusy && strings.EqualFold(h.source, word), iconSparkles).Height(HeightCompact).Clicked() {
						a.mu.Lock()
						a.home.source = word
						a.mu.Unlock()
						a.homeFetchWordDetail(word, cfg.TargetLang, false)
					}
				}
				if SecondaryButton(c, t, "去翻译对照").Height(HeightCompact).Clicked() {
					a.mu.Lock()
					a.home.input = word
					a.home.tab = "translate"
					a.page = "split_translate"
					a.mu.Unlock()
					a.homeSubmit(word)
					a.settingsRefresh()
				}
				if dueEntryID != "" {
					ui.Spacer(c).Grow(1)
					if SecondaryButton(c, t, "已记牢").Height(HeightCompact).Clicked() {
						snap := reviewSnapshot{ID: dueEntryID}
						hasSnap := false
						if prev, ok := vocabStore.Get(dueEntryID); ok {
							snap = reviewSnapshot{
								ID: dueEntryID, DueAt: prev.ReviewDueAt, IntervalDays: prev.ReviewIntervalDays,
								Count: prev.ReviewCount, Stability: prev.ReviewStability,
								Difficulty: prev.ReviewDifficulty, Lapses: prev.ReviewLapses,
							}
							hasSnap = true
						}
						_, ok := vocabStore.ApplyReview(dueEntryID, reviewGood, time.Now())
						if saveErr := vocabStore.LastSaveError(); !ok || saveErr != nil {
							if ok && hasSnap {
								vocabStore.RestoreReview(snap)
							}
							reason := "词条不存在"
							if saveErr != nil {
								reason = saveErr.Error()
							}
							showSettingsNotice("标记已记牢失败："+reason, true, 6*time.Second)
						} else {
							a.mu.Lock()
							a.home.dictSelected = ""
							a.mu.Unlock()
						}
						a.settingsRefresh()
					}
				}
			})
		})

		if exchangeLabel != "" || examLabel != "" {
			ui.Column(c).Width(156).Shrink(0).Padding(Space4, 0, 0, 0).Gap(Space4).Children(func() {
				if exchangeLabel != "" {
					ui.Column(c).FillWidth().Gap(Space1).Children(func() {
						ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
						ui.Text(c, "词形变化").Font(fontUI).FontSize(FontMicro).FontWeight(400).
							TextColor(at.TextMuted).Padding(Space2, 0, 0, 0)
						ui.Text(c, exchangeLabel).Font(fontUI).FontSize(FontHelper).FontWeight(400).
							LineHeight(1.6).TextColor(at.TextSec).Wrap()
					})
				}
				if examLabel != "" {
					ui.Column(c).FillWidth().Gap(Space1).Children(func() {
						ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
						ui.Text(c, "考纲等级").Font(fontUI).FontSize(FontMicro).FontWeight(400).
							TextColor(at.TextMuted).Padding(Space2, 0, 0, 0)
						ui.Text(c, examLabel).Font(fontUI).FontSize(FontHelper).FontWeight(400).
							LineHeight(1.6).TextColor(at.TextSec).Wrap()
					})
				}
			})
		}
	})
}

func buildHighlightSpans(sentence, target string, at AppTheme) []ui.Span {
	t := strings.TrimSpace(target)
	if t == "" || sentence == "" {
		return []ui.Span{{Text: sentence}}
	}
	lowerS := strings.ToLower(sentence)
	lowerT := strings.ToLower(t)
	var spans []ui.Span
	pos := 0
	for pos < len(sentence) {
		idx := strings.Index(lowerS[pos:], lowerT)
		if idx < 0 {
			spans = append(spans, ui.Span{Text: sentence[pos:]})
			break
		}
		abs := pos + idx
		end := abs + len(lowerT)
		for end < len(sentence) && ((sentence[end] >= 'a' && sentence[end] <= 'z') || (sentence[end] >= 'A' && sentence[end] <= 'Z')) {
			end++
		}
		prevOK := abs == 0 || !((sentence[abs-1] >= 'a' && sentence[abs-1] <= 'z') || (sentence[abs-1] >= 'A' && sentence[abs-1] <= 'Z'))
		if !prevOK {
			spans = append(spans, ui.Span{Text: sentence[pos : abs+1]})
			pos = abs + 1
			continue
		}
		if abs > pos {
			spans = append(spans, ui.Span{Text: sentence[pos:abs]})
		}
		spans = append(spans, ui.Span{
			Text:       sentence[abs:end],
			Color:      at.Accent,
			Weight:     400,
			Background: at.AccentSoft,
			Radius:     5,
			PaddingX:   5,
			PaddingY:   1,
		})
		pos = end
	}
	if len(spans) == 0 {
		return []ui.Span{{Text: sentence}}
	}
	return spans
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

func buildSourceLangMenu(m *ui.Menu, current string, onPick func(tag string)) {
	if current == "" {
		current = "auto"
	}
	if m.Item("自动检测").Checked(current == "auto").Chosen() {
		onPick("auto")
	}
	m.Separator()
	buildLangMenu(m, current, onPick)
}

func currentTranslateEngineChoice(cfg Config) (val, label string) {
	switch cfg.EngineMode {
	case "microsoft":
		return "microsoft", "微软"
	case "youdao":
		return "youdao", "有道"
	case "tencent":
		return "tencent", "腾讯混元"
	default:
		return "race", "智能竞速"
	}
}

var translateHistoryUndoState struct {
	mu    sync.Mutex
	entry TranslateHistoryEntry
	has   bool
	until time.Time
}

func setTranslateHistoryUndo(entry TranslateHistoryEntry) {
	translateHistoryUndoState.mu.Lock()
	translateHistoryUndoState.entry = entry
	translateHistoryUndoState.has = true
	translateHistoryUndoState.until = time.Now().Add(5 * time.Second)
	translateHistoryUndoState.mu.Unlock()
}

func clearTranslateHistoryUndo() {
	translateHistoryUndoState.mu.Lock()
	translateHistoryUndoState.has = false
	translateHistoryUndoState.mu.Unlock()
}

func (a *app) renderTranslateHistoryUndoBar(c *ui.Context, t *ui.Theme, at AppTheme, store *TranslateHistoryStore) {
	translateHistoryUndoState.mu.Lock()
	entry, ok, rem := translateHistoryUndoState.entry, translateHistoryUndoState.has, time.Until(translateHistoryUndoState.until)
	if ok && rem <= 0 {
		translateHistoryUndoState.has = false
		ok = false
	}
	translateHistoryUndoState.mu.Unlock()
	if !ok {
		return
	}
	c.After(rem + 20*time.Millisecond)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Padding(Space1, 0).Children(func() {
		ui.Text(c, "已删除该条翻译记录").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextSec).SingleLine()
		ui.Spacer(c).Grow(1)
		if GhostButton(c, t, "撤销").Height(HeightCompact).Padding(0, Space2).Clicked() {
			store.Record(entry)
			if err := store.LastSaveError(); err != nil {
				store.load()
				showSettingsNotice("恢复翻译记录失败："+err.Error(), true, 6*time.Second)
			} else {
				clearTranslateHistoryUndo()
				showSettingsNotice("已恢复翻译记录", false, 2*time.Second)
			}
			a.settingsRefresh()
		}
	})
}

func (a *app) swapTranslateLanguages(cfg Config, h homeState, showResult bool) {
	oldDst := strings.TrimSpace(cfg.TargetLang)
	if oldDst == "" {
		oldDst = "zh-Hans"
	}
	oldSrc := strings.TrimSpace(h.sourceLang)
	if oldSrc == "" || oldSrc == "auto" {
		oldSrc = strings.TrimSpace(h.detected)
	}
	if oldSrc == "" && strings.TrimSpace(h.source) != "" {
		oldSrc = sourceLangFor(h.source)
	}
	if oldSrc == "" || sameLang(oldSrc, oldDst) {
		if strings.TrimSpace(cfg.SecondLang) != "" && !sameLang(cfg.SecondLang, oldDst) {
			oldSrc = cfg.SecondLang
		} else if langPrefix(oldDst) == "zh" {
			oldSrc = "en"
		} else {
			oldSrc = "zh-Hans"
		}
	}

	a.store.Update(func(c *Config) { c.TargetLang = oldSrc })
	a.mu.Lock()
	a.home.sourceLang = oldDst
	a.mu.Unlock()

	if showResult && strings.TrimSpace(h.target) != "" {
		nextIn := strings.TrimSpace(h.target)
		a.mu.Lock()
		a.home.input = nextIn
		a.home.tab = "translate"
		a.mu.Unlock()
		a.homeSubmit(nextIn)
	} else if strings.TrimSpace(a.home.input) != "" {
		a.homeSubmit(a.home.input)
	} else {
		a.settingsRefresh()
	}
}

func (a *app) renderTranslateEmptyWorkbench(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config) {
	store := GetTranslateHistoryStore()
	total := store.Count()
	if total > 0 {
		a.mu.Lock()
		hq := a.home.historyQuery
		confirmClear := a.home.historyClearConfirm
		a.mu.Unlock()
		rows := store.Filter(hq)
		now := time.Now()

		ui.Column(c).FillWidth().FillHeight().Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Padding(0, 0, Space3, 0).Children(func() {
				ui.Text(c, "最近翻译").Font(fontUI).FontSize(FontBody).FontWeight(600).TextColor(at.Text).SingleLine()
				ui.Text(c, fmt.Sprintf("%d", total)).Font(fontUI).FontFeatures("tnum").
					FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).SingleLine()
				ui.Spacer(c).Grow(1)
				if confirmClear {
					if GhostButton(c, t, "取消").Height(26).Padding(0, 8).Clicked() {
						a.mu.Lock()
						a.home.historyClearConfirm = false
						a.mu.Unlock()
						a.settingsRefresh()
					}
					clr := ui.ButtonBase(c).Key("hist-confirm-clear").Height(26).Padding(0, 8).Radius(RadiusSM).
						Background(at.DangerHoverBg).Center()
					clr.Children(func() {
						ui.Text(c, "确认清空").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.Danger).SingleLine()
					})
					if clr.Clicked() {
						store.Clear()
						if err := store.LastSaveError(); err != nil {
							store.load()
							a.mu.Lock()
							a.home.historyClearConfirm = false
							a.mu.Unlock()
							showSettingsNotice("清空翻译历史失败（数据已保留）："+err.Error(), true, 6*time.Second)
						} else {
							clearTranslateHistoryUndo()
							a.mu.Lock()
							a.home.historyQuery = ""
							a.home.historyClearConfirm = false
							a.mu.Unlock()
							showSettingsNotice("翻译历史已清空", false, 2*time.Second)
						}
						a.settingsRefresh()
					}
				} else if GhostButton(c, t, "清空").Height(26).Padding(0, 8).Clicked() {
					a.mu.Lock()
					a.home.historyClearConfirm = true
					a.mu.Unlock()
					a.settingsRefresh()
				}
			})

			searchBox := ui.Row(c).FillWidth().Height(32).Radius(RadiusSM).
				Background(at.InputRecessed).Border(1, at.BorderSubtle).
				Padding(0, Space2).AlignItems(ui.Center).Gap(6)
			searchBox.Children(func() {
				ui.Icon(c, iconSearch).Size(14, 14).TextColor(at.TextMuted)
				ti := ui.TextInput(c, &a.home.historyQuery).Grow(1).Height(28).
					BorderWidth(0).Background(ui.Transparent).FocusRing(false).
					FontSize(FontControl).Placeholder("搜索原文、译文或引擎…")
				if ti.Focused() {
					searchBox.Background(at.Surface).Border(1, at.AccentRing)
				}
				if strings.TrimSpace(a.home.historyQuery) != "" {
					if IconButton(c, t, iconClose, "清空搜索").Size(20, 20).Clicked() {
						a.home.historyQuery = ""
						a.settingsRefresh()
					}
				}
			})
			ui.Box(c).FillWidth().Height(Space2)
			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			a.renderTranslateHistoryUndoBar(c, t, at, store)

			ui.Scroll(c).TrackScroll(&a.home.historyScroll).Grow(1).FillWidth().
				ScrollbarInsets(0, 0, Space1).Children(func() {
				ui.Column(c).FillWidth().Children(func() {
					if len(rows) == 0 {
						ui.Text(c, "没有匹配的历史记录。").Font(fontUI).FontSize(FontControl).
							FontWeight(400).TextColor(at.TextMuted).Padding(Space4, 0)
						return
					}
					for _, row := range rows {
						entry := row
						item := ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(Space2).
							Padding(Space3, Space1).Radius(RadiusXS)
						item.Children(func() {
							btn := ui.ButtonBase(c).Key("hist-" + entry.ID).Grow(1).Justify(ui.Start)
							if btn.Hovered() {
								item.Background(at.SurfaceHover)
							}
							btn.Children(func() {
								ui.Column(c).FillWidth().Gap(3).Children(func() {
									ui.Text(c, TruncateEllipsis(flattenTranslation(entry.Source), 72)).
										Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).Wrap()
									ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
										ui.Text(c, TruncateEllipsis(flattenTranslation(entry.Target), 56)).
											Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextSec).SingleLine().Grow(1)
										meta := formatHistoryTime(entry.CreatedAt, now)
										if entry.Engine != "" {
											if meta != "" {
												meta = entry.Engine + " · " + meta
											} else {
												meta = entry.Engine
											}
										}
										if meta != "" {
											ui.Text(c, meta).Font(fontUI).FontFeatures("tnum").
												FontSize(FontMicro).FontWeight(400).TextColor(at.TextMuted).SingleLine().Shrink(0)
										}
									})
								})
							})
							if btn.Clicked() {
								a.mu.Lock()
								a.home.cancelTranslateLocked()
								a.home.cancelRefineLocked()
								a.home.gen++
								a.home.busy = false
								a.home.errText = ""
								a.home.errKind = ""
								a.home.input = entry.Source
								a.home.source = entry.Source
								a.home.target = entry.Target
								a.home.engine = entry.Engine
								a.home.detected = entry.SourceLang
								if entry.SourceLang == "auto" {
									a.home.detected = ""
								}
								a.home.dict = nil
								a.home.gdict = nil
								a.home.elapsed = 0
								a.home.transSaved = false
								a.home.tab = "translate"
								a.mu.Unlock()
								a.settingsRefresh()
							}
							if IconButton(c, t, iconClose, "删除此条历史").Size(22, 22).Clicked() {
								store.Delete(entry.ID)
								if err := store.LastSaveError(); err != nil {
									store.load()
									showSettingsNotice("删除翻译历史未写入磁盘："+err.Error(), true, 6*time.Second)
								} else {
									setTranslateHistoryUndo(entry)
								}
								a.settingsRefresh()
							}
						})
						ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
					}
				})
			})
		})
		return
	}

	type translateSample struct {
		title string
		text  string
	}
	samples := []translateSample{
		{title: "一句台词", text: "Finding it was pure serendipity. We had gone there to meet a friend, not to find a job."},
		{title: "一段摘要", text: "The results suggest a strong correlation between clear visual hierarchy and faster reading comprehension on desktop displays."},
		{title: "一封邮件", text: "Could you please review the updated draft and share your feedback before Friday afternoon? Thank you!"},
	}

	ui.Column(c).FillWidth().Gap(Space4).Padding(Space2, 0, 0, 0).Children(func() {
		ui.Column(c).FillWidth().Gap(Space1).Children(func() {
			ui.Text(c, "开始翻译").Font(fontUI).FontSize(FontPageTitle).FontWeight(600).TextColor(at.Text)
			ui.Text(c, "在左侧直接输入或粘贴段落，也可以先选一条例句试试。").
				Font(fontUI).FontSize(FontControl).FontWeight(400).LineHeight(1.6).TextColor(at.TextSec).Wrap()
		})

		ui.Column(c).FillWidth().Children(func() {
			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			for i, s := range samples {
				sample := s
				btn := ui.ButtonBase(c).Key(fmt.Sprintf("tr-sample-%d", i)).FillWidth().
					Padding(Space3, Space2).Justify(ui.Start)
				if btn.Hovered() {
					btn.Background(at.SurfaceHover)
				} else {
					btn.Background(ui.Transparent)
				}
				btn.Children(func() {
					ui.Column(c).FillWidth().Gap(3).Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
							ui.Text(c, sample.title).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).SingleLine()
							ui.Spacer(c).Grow(1)
							ui.Text(c, "填入并翻译 →").Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.Accent).SingleLine()
						})
						ui.Text(c, TruncateEllipsis(sample.text, 74)).Font(fontUI).FontSize(FontHelper).
							FontWeight(400).TextColor(at.TextMuted).SingleLine()
					})
				})
				if btn.Clicked() {
					a.mu.Lock()
					a.home.input = sample.text
					a.home.tab = "translate"
					a.mu.Unlock()
					a.homeSubmit(sample.text)
				}
				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			}
		})

		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(Space3).Padding(Space1, 0, 0, 0).Children(func() {
			renderShortcutPair(c, at, "Ctrl+V", "粘贴")
			renderShortcutPair(c, at, "Enter", "翻译")
			renderShortcutPair(c, at, "Shift+Enter", "换行")
			if hk := strings.TrimSpace(cfg.HotkeyScreenshot); hk != "" {
				renderShortcutPair(c, at, hk, "截图翻译")
			}
		})
	})
}

func renderShortcutPair(c *ui.Context, at AppTheme, keys, desc string) {
	ui.Row(c).AlignItems(ui.Center).Gap(5).Shrink(0).Children(func() {
		Keycap(c, at, keys)
		ui.Text(c, desc).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.TextMuted).SingleLine()
	})
}

func renderDirtyResultBanner(c *ui.Context, at AppTheme, key string, onClick func()) {
	ui.Column(c).FillWidth().Children(func() {
		btn := ui.ButtonBase(c).Key(key).FillWidth().Height(30).Padding(0, Space1).Radius(RadiusXS).Center()
		if btn.Hovered() {
			btn.Background(at.SurfaceHover)
		} else {
			btn.Background(ui.Transparent)
		}
		btn.Children(func() {
			ui.Text(c, "原文已修改 · 点此或 Enter 更新").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Accent).SingleLine()
		})
		if btn.Clicked() && onClick != nil {
			onClick()
		}
		ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
	})
}

func (a *app) renderTranslateSplitView(c *ui.Context, t *ui.Theme, cfg Config) {
	at := appTheme(t)
	a.mu.Lock()
	h := a.home
	a.mu.Unlock()

	placeholder := "输入或粘贴文字，Enter 翻译 · Shift+Enter 换行"
	hasInput := strings.TrimSpace(a.home.input) != ""
	showResult := hasInput && strings.EqualFold(strings.TrimSpace(h.source), strings.TrimSpace(a.home.input))
	hasResult := strings.TrimSpace(h.target) != "" || h.dict != nil || h.gdict != nil
	dirty := hasInput && !strings.EqualFold(strings.TrimSpace(h.source), strings.TrimSpace(a.home.input))
	dirtyHint := hasResult && dirty
	targetLabel := langLabels[cfg.TargetLang]
	if targetLabel == "" {
		targetLabel = "简体中文"
	}
	srcCode := strings.TrimSpace(h.sourceLang)
	if srcCode == "" {
		srcCode = "auto"
	}
	srcLabel := "自动检测"
	if srcCode != "auto" {
		if name := langLabels[srcCode]; name != "" {
			srcLabel = name
		}
	} else if showResult && h.detected != "" {
		if name := langLabels[h.detected]; name != "" {
			srcLabel = "自动检测 · " + name
		}
	}
	aiReady := cfg.AIEnabled && cfg.AISetupProblem() == ""
	engineVal, engineLabel := currentTranslateEngineChoice(cfg)
	copyTarget := ""
	if showResult {
		copyTarget = strings.TrimSpace(h.target)
	}

	ui.Column(c).FillWidth().FillHeight().Gap(Space3).Children(func() {
		ui.Row(c).FillWidth().Height(48).Padding(0, Space4).Background(at.Surface).AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.MenuButton(c, srcLabel, func(m *ui.Menu) {
				buildSourceLangMenu(m, srcCode, func(code string) {
					a.mu.Lock()
					a.home.sourceLang = code
					src := a.home.source
					a.mu.Unlock()
					if showResult && strings.TrimSpace(src) != "" {
						a.homeTranslate(src, false)
					} else {
						a.settingsRefresh()
					}
				})
			}).Height(HeightCompact).FontSize(FontControl).Shrink(0)

			if IconButton(c, t, iconSwap, "互换源语言与目标语言并回填译文").Size(28, 28).Clicked() {
				a.swapTranslateLanguages(cfg, h, showResult)
			}

			ui.MenuButton(c, targetLabel, func(m *ui.Menu) {
				buildLangMenu(m, cfg.TargetLang, func(code string) {
					a.store.Update(func(c *Config) { c.TargetLang = code })
					a.mu.Lock()
					src := a.home.source
					a.mu.Unlock()
					if showResult && strings.TrimSpace(src) != "" {
						a.homeTranslate(src, false)
					} else {
						a.settingsRefresh()
					}
				})
			}).Height(HeightCompact).FontSize(FontControl).Shrink(0)

			ui.Spacer(c).Grow(1)

			ui.MenuButton(c, engineLabel, func(m *ui.Menu) {
				type engOpt struct {
					val   string
					label string
				}
				opts := []engOpt{
					{"race", "智能竞速"},
					{"microsoft", "微软"},
					{"youdao", "有道"},
					{"tencent", "腾讯混元"},
				}
				for _, opt := range opts {
					if m.Item(opt.label).Checked(engineVal == opt.val).Chosen() {
						nextMode := opt.val
						a.store.Update(func(c *Config) {
							c.EngineMode = nextMode
						})
						if showResult && strings.TrimSpace(h.source) != "" {
							a.homeTranslate(h.source, false)
						} else {
							a.settingsRefresh()
						}
					}
				}
				m.Separator()
				aiLabel := "用 AI 精翻本次译文"
				if !aiReady {
					aiLabel = "AI 精翻（未配置）"
				}
				canRefineNow := aiReady && showResult && strings.TrimSpace(h.source) != ""
				aiItem := m.Item(aiLabel).Checked(showResult && h.engine == "AI 精翻")
				if !canRefineNow {
					aiItem.Disabled(true)
				} else if aiItem.Chosen() {
					a.homeRefineWithAI()
				}
			}).Height(HeightCompact).FontSize(FontControl).Shrink(0)

			if copyTarget == "" {
				SecondaryButton(c, t, "复制译文").Height(HeightCompact).Disabled(true).DimDisabled(false).Padding(0, Space3)
			} else {
				copied, _ := workbenchCopyStatus(c, copyTarget)
				shown, icon := "复制译文", iconCopy
				if copied {
					shown, icon = "已复制", iconCheck
				}
				btn := SecondaryButton(c, t, shown, icon).Height(HeightCompact).Padding(0, Space3).Label("复制译文").Tooltip("复制译文")
				if copied {
					btn.TextColor(at.Success)
				}
				if btn.Clicked() {
					mygo.Clipboard.WriteText(copyTarget)
					markWorkbenchCopied(copyTarget)
					c.Invalidate()
					a.settingsRefresh()
				}
			}
		})

		ui.Row(c).FillWidth().Grow(1).Children(func() {
			ui.Column(c).Grow(1).FillHeight().Padding(Space4, Space6, Space3, Space6).Background(at.Surface).Children(func() {
				ui.Column(c).FillWidth().FillHeight().Children(func() {
					ui.Row(c).FillWidth().Height(28).AlignItems(ui.Center).Gap(Space1).Children(func() {
						ui.Text(c, "原文").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).SingleLine()
						ui.Spacer(c).Grow(1)
						if GhostButton(c, t, "粘贴").Height(24).Padding(0, 6).Clicked() {
							if clip := strings.TrimSpace(mygo.Clipboard.ReadText()); clip != "" {
								a.mu.Lock()
								a.home.input = clip
								a.home.tab = "translate"
								a.mu.Unlock()
								a.homeSubmit(clip)
							}
						}
						if GhostButton(c, t, "截图").Height(24).Padding(0, 6).Clicked() {
							a.TriggerScreenshotOCR()
						}
						if hasInput {
							if GhostButton(c, t, "清空").Height(24).Padding(0, 6).Clicked() {
								a.homeClear()
							}
						}
					})
					ui.TextArea(c, &a.home.input).Grow(1).FillWidth().Clip().
						BorderWidth(0).Background(ui.Transparent).FocusRing(false).
						Padding(Space3, 0, Space4, 0).FontSize(FontSection).LineHeight(1.75).
						Placeholder(placeholder).
						OnTextKey(func(k ui.TextKey) bool {
							if k.Key == ui.KeyEnter && k.Mods&ui.Shift == 0 {
								if txt := CleanSelectionText(k.Text()); txt != "" {
									a.mu.Lock()
									a.home.input = k.Text()
									a.home.tab = "translate"
									a.mu.Unlock()
									a.homeSubmit(txt)
								}
								return true
							}
							return false
						})
					ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
					ui.Row(c).FillWidth().Height(38).Padding(0).AlignItems(ui.Center).Gap(Space2).Children(func() {
						trimmedIn := strings.TrimSpace(a.home.input)
						charCount := len([]rune(trimmedIn))
						sentCount := 0
						if trimmedIn != "" {
							sentCount = len(splitGrammarSentences(trimmedIn))
						}
						ui.Text(c, fmt.Sprintf("%d 句 · %d 字符", sentCount, charCount)).Font(fontUI).FontFeatures("tnum").
							FontSize(FontHelper).TextColor(at.TextMuted).SingleLine()
						if hasInput {
							if GhostButton(c, t, "朗读原文").Height(HeightCompact).Clicked() {
								PlaySpeechLang(trimmedIn, a.speechLang(), false)
							}
						}
						ui.Spacer(c).Grow(1)
						if hasInput && !showResult {
							link := ui.ButtonBase(c).Height(HeightCompact).Padding(0, Space2).Radius(RadiusSM).Center()
							if link.Hovered() {
								link.Background(at.AccentSoft)
							} else {
								link.Background(ui.Transparent)
							}
							link.Children(func() {
								ui.Text(c, "翻译 →").Font(fontUI).FontSize(FontHelper).FontWeight(400).
									TextColor(at.Accent).SingleLine()
							})
							if link.Clicked() {
								a.mu.Lock()
								a.home.tab = "translate"
								in := a.home.input
								a.mu.Unlock()
								a.homeSubmit(in)
							}
						} else {
							renderShortcutPair(c, at, "Enter", "翻译")
						}
					})
				})
			})

			ui.Box(c).Width(1).FillHeight().Background(at.BorderHairline).Shrink(0)

			ui.Column(c).Grow(1).FillHeight().Padding(Space4, Space6, Space3, Space6).Background(at.Surface).Children(func() {
				ui.Column(c).FillWidth().FillHeight().Children(func() {
					showEmpty := (!showResult && !hasResult && !h.busy) || !hasInput
					if strings.TrimSpace(h.errText) != "" {
						showEmpty = false
					}
					if showEmpty {
						a.renderTranslateEmptyWorkbench(c, t, at, cfg)
						return
					}
					engineCaption := engineLabel + " · 即时译文"
					if h.busy {
						engineCaption = "正在翻译…"
					} else if h.engine != "" {
						engineCaption = h.engine
					}
					resultTargetLabel := targetLabel
					if showResult {
						fromLang := strings.TrimSpace(h.detected)
						if fromLang == "" {
							fromLang = sourceLangFor(h.source)
						}
						if resolved := resolveTargetLang(cfg, fromLang); resolved != "" {
							if name := langDisplayName(resolved); name != "" {
								resultTargetLabel = name
							}
						}
					}
					ui.Row(c).FillWidth().Height(28).AlignItems(ui.Center).Gap(Space2).Children(func() {
						ui.Text(c, engineCaption).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).SingleLine()
						ui.Spacer(c).Grow(1)
						ui.Text(c, "目标："+resultTargetLabel).Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted).SingleLine()
					})
					if dirtyHint {
						renderDirtyResultBanner(c, at, "dirty-result-hint", func() {
							a.homeUpdateFromInput("translate")
						})
					}
					ui.Scroll(c).TrackScroll(&a.home.splitResultScroll).Grow(1).FillWidth().
						Padding(Space3, 0, Space4, 0).ScrollbarInsets(0, 0, Space2).Children(func() {
						ui.Column(c).FillWidth().Gap(Space4).Children(func() {
							a.renderHomeTranslateTab(c, t, at, cfg, h)
						})
					})
					ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
					ui.Row(c).FillWidth().Height(38).Padding(0).AlignItems(ui.Center).Gap(Space2).Children(func() {
						status := "已就绪"
						if h.engine != "" && showResult {
							status = h.engine
							if h.elapsed > 0 {
								status += fmt.Sprintf(" · %.1f 秒", h.elapsed.Seconds())
							}
						}
						ui.Text(c, status).Font(fontUI).FontFeatures("tnum").FontSize(FontHelper).TextColor(at.TextMuted).SingleLine()
						if showResult && h.target != "" {
							spText, spLang, spTip := primarySpeechTarget(h.source, h.target)
							if spText != "" && IconButton(c, t, iconSpeak, spTip).Clicked() {
								PlaySpeechLang(spText, spLang, false)
							}
							if !h.transSaved && !isWord(h.source) {
								if GhostButton(c, t, "收藏").Height(HeightCompact).Clicked() {
									a.homeSaveTranslation()
								}
							} else if h.transSaved {
								ui.Text(c, "已收藏").Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted).SingleLine()
							}
						}
						ui.Spacer(c).Grow(1)
						if isHomeTabEnabled(cfg, "grammar") && hasInput {
							if GhostButton(c, t, "句法拆解 →").Height(HeightCompact).Padding(0, Space2).Clicked() {
								a.mu.Lock()
								a.home.tab = "grammar"
								a.page = "split_grammar"
								in := a.home.input
								a.mu.Unlock()
								a.homeSubmit(in)
								a.settingsRefresh()
							}
						}
						if isHomeTabEnabled(cfg, "writing") && hasInput {
							if GhostButton(c, t, "润色 →").Height(HeightCompact).Padding(0, Space2).Clicked() {
								a.mu.Lock()
								a.home.tab = "writing"
								a.page = "split_writing"
								in := a.home.input
								a.mu.Unlock()
								a.homeSubmit(in)
								a.settingsRefresh()
							}
						}
					})
				})
			})
		})
	})
}

func (a *app) renderStudioVerticalView(c *ui.Context, t *ui.Theme, cfg Config, mode string) {
	at := appTheme(t)
	a.mu.Lock()
	h := a.home
	a.mu.Unlock()

	headerTitle := "句法拆解"
	placeholder := "粘贴英文长难句（建议 1~2 句），回车生成句法结构图解…"
	submitLabel := "拆解句法"
	sample1 := "Not only did the architectural overhaul, which replaced runtime text parsing with a prebuilt index, cut cold-start latency dramatically, but it also preserved a lean memory footprint without pulling in a heavy browser runtime."
	sample2 := "Although many desktop tools pile on panels to look powerful, what matters most is that the interface stays calm during sustained reading."
	if mode == "writing" {
		headerTitle = "写作润色"
		placeholder = "输入需要润色或检查语法的英文草稿，回车生成红绿对照修改建议…"
		submitLabel = "润色改错"
		sample1 = "I am very agree with your opinion because it make a lot of sense for our team to improve efficiency."
		sample2 = "Despite we faced many difficulties last quarter, the project was finished on time by us."
	}

	hasInput := strings.TrimSpace(a.home.input) != ""
	showResult := hasInput && strings.EqualFold(strings.TrimSpace(h.source), strings.TrimSpace(a.home.input))
	hasAIResultText := strings.TrimSpace(h.aiText) != "" && !looksLikeStructuredPayload(h.aiText)
	hasResult := h.grammarResult != nil || hasAIResultText
	if mode == "writing" {
		hasResult = h.writingResult != nil || hasAIResultText
	}
	dirty := hasInput && !strings.EqualFold(strings.TrimSpace(h.source), strings.TrimSpace(a.home.input))
	dirtyHint := hasResult && dirty

	ui.Column(c).FillWidth().FillHeight().Gap(Space3).Children(func() {
		ui.Row(c).FillWidth().Height(48).Padding(0, Space4).Background(at.Surface).AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Text(c, headerTitle).Font(fontUI).FontSize(FontSection).FontWeight(600).TextColor(at.Text).SingleLine()
			ui.Spacer(c).Grow(1)
			sampleSel := ""
			if strings.TrimSpace(a.home.input) == sample1 {
				sampleSel = "s1"
			} else if strings.TrimSpace(a.home.input) == sample2 {
				sampleSel = "s2"
			}
			SegmentedControlMapped(c, true, sampleSel, func(next string) {
				pick := sample1
				if next == "s2" {
					pick = sample2
				}
				a.mu.Lock()
				a.home.input = pick
				a.home.tab = mode
				a.mu.Unlock()
				a.homeSubmit(pick)
			},
				SegmentedOption[string]{Value: "s1", Label: "例句 1"},
				SegmentedOption[string]{Value: "s2", Label: "例句 2"},
			)
		})

		ui.Row(c).FillWidth().Grow(1).Children(func() {
			ui.Column(c).Grow(38).FillHeight().Padding(Space4, Space6, Space3, Space6).Background(at.Surface).Children(func() {
				ui.Column(c).FillWidth().FillHeight().Gap(Space3).Children(func() {
					ui.Row(c).FillWidth().Height(26).AlignItems(ui.Center).Gap(Space1).Children(func() {
						ui.Text(c, "原文").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).SingleLine()
						ui.Spacer(c).Grow(1)
						if GhostButton(c, t, "粘贴").Height(24).Padding(0, 6).Clicked() {
							if clip := strings.TrimSpace(mygo.Clipboard.ReadText()); clip != "" {
								a.mu.Lock()
								a.home.input = clip
								a.home.tab = mode
								a.mu.Unlock()
								a.homeSubmit(clip)
							}
						}
						if hasInput {
							if GhostButton(c, t, "清空").Height(24).Padding(0, 6).Clicked() {
								a.homeClear()
							}
						}
					})
					ui.TextArea(c, &a.home.input).FillWidth().Grow(1).Clip().
						BorderWidth(0).Background(ui.Transparent).FocusRing(false).
						FontSize(FontBody).LineHeight(1.7).Placeholder(placeholder).
						OnTextKey(func(k ui.TextKey) bool {
							if k.Key == ui.KeyEnter && k.Mods&ui.Shift == 0 {
								if txt := CleanSelectionText(k.Text()); txt != "" {
									a.mu.Lock()
									a.home.input = k.Text()
									a.home.tab = mode
									a.mu.Unlock()
									a.homeSubmit(txt)
								}
								return true
							}
							return false
						})
					ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
					ui.Row(c).FillWidth().Height(36).AlignItems(ui.Center).Gap(Space2).Children(func() {
						renderShortcutPair(c, at, "Enter", submitLabel)
						ui.Spacer(c).Grow(1)
						if PrimaryButton(c, t, submitLabel, !hasInput).Height(HeightCompact).Clicked() {
							a.mu.Lock()
							a.home.tab = mode
							in := a.home.input
							a.mu.Unlock()
							a.homeSubmit(in)
						}
					})
				})
			})
			ui.Box(c).Width(1).FillHeight().Background(at.BorderHairline).Shrink(0)
			ui.Column(c).Grow(62).FillHeight().Background(at.Surface).Children(func() {
				ui.Column(c).FillWidth().FillHeight().Children(func() {
					if dirtyHint {
						renderDirtyResultBanner(c, at, "studio-dirty-result-hint", func() {
							a.homeUpdateFromInput(mode)
						})
					}
					ui.Scroll(c).TrackScroll(&a.home.splitResultScroll).Grow(1).FillWidth().FillHeight().
						Padding(Space6, Space6, Space8, Space6).ScrollbarInsets(0, 0, Space2).Children(func() {
						ui.Column(c).FillWidth().Gap(Space4).Children(func() {
							showEmpty := (!showResult && !hasResult && !(h.aiBusy && h.aiBusyTab == mode)) || !hasInput
							if strings.TrimSpace(h.errText) != "" {
								showEmpty = false
							}
							if showEmpty {
								title := "先抓主干，再逐层看清长难句"
								desc := "在左侧输入英文长难句，默认先突出主干；需要时再切换到从句边界或全览标注。"
								s1Title, s2Title := "倒装与定语从句", "让步与主语从句"
								if mode == "writing" {
									title = "英文写作润色与纠错"
									desc = "在左侧输入你的英文草稿，右侧输出改后版本、逐条细线修订说明与导师总评。"
									s1Title, s2Title = "中式表达与主谓一致", "连词误用与被动语态"
								}
								ui.Column(c).FillWidth().Gap(Space4).Padding(Space2, 0, 0, 0).Children(func() {
									ui.Column(c).FillWidth().Gap(Space1).Children(func() {
										ui.Text(c, title).Font(fontUI).FontSize(FontPageTitle).FontWeight(600).TextColor(at.Text)
										ui.Text(c, desc).Font(fontUI).FontSize(FontControl).FontWeight(400).LineHeight(1.65).TextColor(at.TextSec).Wrap()
									})
									ui.Column(c).FillWidth().Children(func() {
										ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
										for idx, sp := range []struct{ title, text string }{{s1Title, sample1}, {s2Title, sample2}} {
											item := sp
											btn := ui.ButtonBase(c).Key(fmt.Sprintf("%s-empty-%d", mode, idx)).FillWidth().
												Padding(Space3, Space2).Justify(ui.Start)
											if btn.Hovered() {
												btn.Background(at.SurfaceHover)
											}
											btn.Children(func() {
												ui.Column(c).FillWidth().Gap(3).Children(func() {
													ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
														ui.Text(c, item.title).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).SingleLine()
														ui.Spacer(c).Grow(1)
														ui.Text(c, "填入并运行 →").Font(fontUI).FontSize(FontMicro).TextColor(at.Accent).SingleLine()
													})
													ui.Text(c, TruncateEllipsis(item.text, 84)).Font(fontUI).FontSize(FontHelper).
														FontWeight(400).TextColor(at.TextMuted).SingleLine()
												})
											})
											if btn.Clicked() {
												a.mu.Lock()
												a.home.input = item.text
												a.home.tab = mode
												a.mu.Unlock()
												a.homeSubmit(item.text)
											}
											ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
										}
									})
									ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(Space3).Children(func() {
										renderShortcutPair(c, at, "Ctrl+V", "粘贴")
										renderShortcutPair(c, at, "Enter", submitLabel)
										renderShortcutPair(c, at, "Shift+Enter", "换行")
									})
								})
								return
							}
							if mode == "writing" {
								a.renderHomeWritingTab(c, t, at, cfg, h)
							} else {
								a.renderHomeGrammarTab(c, t, at, cfg, h)
							}
						})
					})
				})
			})
		})
	})
}
