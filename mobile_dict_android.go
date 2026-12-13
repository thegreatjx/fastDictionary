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
	mobileDictShowList = true
	mobileDictScroll   ui.ScrollState
	mobileDetailScroll ui.ScrollState
	mobileDictInput    string
)

func (a *app) openMobileDictWord(word string) {
	w := strings.TrimSpace(word)
	if w == "" {
		return
	}
	_, hasOffline := offline.LookupIfReady(w)
	a.mu.Lock()
	a.home.dictSelected = w
	var nextRecent []string
	nextRecent = append(nextRecent, w)
	for _, item := range a.home.recent {
		if !strings.EqualFold(item, w) && len(nextRecent) < 12 {
			nextRecent = append(nextRecent, item)
		}
	}
	a.home.recent = nextRecent
	a.home.recentVer++
	a.mu.Unlock()

	mobileDictShowList = false
	mobileDetailScroll.Y = 0
	if !hasOffline {
		a.selectDictWord(w)
	}
}

func (a *app) renderMobileDictView(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config) {
	a.mu.Lock()
	query := a.home.dictQuery
	selected := a.home.dictSelected
	listTab := a.home.dictListTab
	a.mu.Unlock()
	if listTab == "" {
		listTab = "all"
	}
	mobileDictInput = query

	rows := a.cachedMobileDictRows(query, listTab)

	ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
		ui.Row(c).FillWidth().Padding(10, 14, 10, 14).AlignItems(ui.Center).Gap(8).Children(func() {
			if !mobileDictShowList && selected != "" {
				backBtn := ui.ButtonBase(c).Key("mdict-back").Height(44).Padding(0, 12).
					Radius(12).Background(at.SurfaceSubtle).Center().Shrink(0)
				backBtn.Children(func() {
					ui.Text(c, "← 返回").Font(fontUI).FontSize(13.5).FontWeight(500).TextColor(at.Text).SingleLine()
				})
				if backBtn.Clicked() {
					mygo.Haptics.Light()
					mobileDictShowList = true
					a.settingsRefresh()
				}
			}

			searchBox := ui.Row(c).Grow(1).Height(44).Radius(14).
				Background(at.SurfaceSubtle).Border(1, at.BorderSubtle).
				Padding(0, 12).AlignItems(ui.Center).Gap(8)
			searchBox.Children(func() {
				ui.Icon(c, iconSearch).Size(16, 16).TextColor(at.TextMuted)
				ti := ui.TextInput(c, &mobileDictInput).Grow(1).Height(40).
					BorderWidth(0).Background(ui.Transparent).FocusRing(false).
					FontSize(15).Placeholder("查词（离线秒出）").
					OnSubmit(func() {
						q := strings.TrimSpace(mobileDictInput)
						if q == "" {
							return
						}
						if isWordLookupQuery(q) {
							a.mu.Lock()
							a.home.dictQuery = q
							a.mu.Unlock()
							a.openMobileDictWord(q)
							a.settingsRefresh()
						} else {
							a.mu.Lock()
							a.home.input = q
							a.home.tab = "translate"
							a.mu.Unlock()
							a.page = "split_translate"
							a.homeSubmit(q)
							a.settingsRefresh()
						}
					})
				if ti.Changed() {
					a.mu.Lock()
					a.home.dictQuery = mobileDictInput
					a.mu.Unlock()
					mobileDictShowList = true
					mobileDictScroll.Y = 0
				}
				if strings.TrimSpace(mobileDictInput) != "" {
					clr := ui.ButtonBase(c).Key("mdict-clear").Size(36, 36).Radius(18).Center().Shrink(0)
					clr.Children(func() {
						ui.Text(c, "×").Font(fontUI).FontSize(18).TextColor(at.TextMuted)
					})
					if clr.Clicked() {
						mobileDictInput = ""
						a.mu.Lock()
						a.home.dictQuery = ""
						a.mu.Unlock()
						mobileDictShowList = true
						mobileDictScroll.Y = 0
						a.settingsRefresh()
					}
				} else {
					pasteBtn := ui.ButtonBase(c).Key("mdict-paste").Height(36).Padding(0, 10).Radius(8).Center().Shrink(0)
					pasteBtn.Children(func() {
						ui.Text(c, "粘贴").Font(fontUI).FontSize(13).TextColor(at.Accent).SingleLine()
					})
					if pasteBtn.Clicked() {
						if clip := strings.TrimSpace(mygo.Clipboard.ReadText()); clip != "" {
							mygo.Haptics.Light()
							if isWordLookupQuery(clip) {
								mobileDictInput = clip
								a.mu.Lock()
								a.home.dictQuery = clip
								a.mu.Unlock()
								a.openMobileDictWord(clip)
								a.settingsRefresh()
							} else {
								a.mu.Lock()
								a.home.input = clip
								a.home.tab = "translate"
								a.mu.Unlock()
								a.page = "split_translate"
								a.homeSubmit(clip)
								a.settingsRefresh()
							}
						}
					}
				}
			})
		})

		if mobileDictShowList || selected == "" {
			ui.Row(c).FillWidth().Padding(0, 14, 8, 14).AlignItems(ui.Center).Gap(8).Children(func() {
				for _, tabOpt := range []struct{ id, name string }{
					{"all", "联想"},
					{"history", "历史"},
					{"saved", "收藏"},
				} {
					active := listTab == tabOpt.id
					tb := ui.ButtonBase(c).Key("mdict-tab-"+tabOpt.id).Height(36).Padding(0, 14).Radius(18).Center()
					fg := at.TextSec
					weight := 500
					if active {
						tb.Background(at.AccentSoft)
						fg = at.Accent
						weight = 600
					} else {
						tb.Background(at.SurfaceSubtle)
					}
					tb.Children(func() {
						ui.Text(c, tabOpt.name).Font(fontUI).FontSize(13).FontWeight(weight).TextColor(fg).SingleLine()
					})
					if tb.Clicked() && !active {
						mygo.Haptics.Light()
						nextTab := tabOpt.id
						a.mu.Lock()
						a.home.dictListTab = nextTab
						a.mu.Unlock()
						mobileDictScroll.Y = 0
						a.settingsRefresh()
					}
				}
			})
		}

		ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

		if !offline.Ready() {
			ui.Row(c).FillWidth().Padding(8, 16).Background(at.AccentSoft).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Spinner(c).Size(14, 14).TextColor(at.Accent)
				ui.Text(c, "正在后台建立本地离线词典索引，几秒后永久秒开…").
					Font(fontUI).FontSize(12.5).TextColor(at.Accent).Wrap()
			})
		}

		if mobileDictShowList || selected == "" {
			a.renderMobileDictList(c, at, query, listTab, rows)
		} else {
			a.renderMobileDictDetail(c, t, at, cfg, selected)
		}
	})
}

func (a *app) renderMobileDictList(c *ui.Context, at AppTheme, query, listTab string, rows []dictListRow) {
	ui.Scroll(c).TrackScroll(&mobileDictScroll).FillWidth().Grow(1).Padding(4, 0, 20, 0).Children(func() {
		ui.Column(c).FillWidth().Dividers(0.5, at.BorderHairline).Children(func() {
			if len(rows) == 0 {
				ui.Box(c).FillWidth().Padding(44, 24).Center().Children(func() {
					msg := "输入英文前缀即时离线查词"
					switch {
					case listTab == "history":
						msg = "暂无查词历史"
					case listTab == "saved":
						msg = "暂无收藏生词，查词详情页可一键加入"
					case strings.TrimSpace(query) != "":
						msg = "未找到匹配词条，按回车可联网查词或翻译"
					}
					ui.Text(c, msg).Font(fontUI).FontSize(14).TextColor(at.TextMuted).Wrap()
				})
				return
			}
			for i, r := range rows {
				sub := r.Summary
				if r.Offline != nil && r.Offline.Phonetic != "" {
					if sub != "" {
						sub = "/" + r.Offline.Phonetic + "/  " + sub
					} else {
						sub = "/" + r.Offline.Phonetic + "/"
					}
				}
				tag := ""
				if r.Offline != nil {
					tag = r.Offline.TagLabel()
				}
				word := r.Word
				row := mobile.ListRow(c, mobile.RowOptions{
					Title:    word,
					Subtitle: sub,
					Trailing: func() {
						if r.IsDue {
							ui.Box(c).Padding(3, 8).Radius(10).Background(at.AccentSoft).Children(func() {
								ui.Text(c, "待复习").Font(fontUI).FontSize(11).TextColor(at.Accent).SingleLine()
							})
						} else if tag != "" {
							ui.Text(c, tag).Font(fontUI).FontSize(11.5).TextColor(at.TextMuted).SingleLine()
						}
					},
				}).Key(fmt.Sprintf("mdict-%d-%s", i, word))
				if row.Clicked() {
					mygo.Haptics.Light()
					a.openMobileDictWord(word)
					a.settingsRefresh()
				}
			}
		})
	})
}

func (a *app) renderMobileDictDetail(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, word string) {
	entry, hasOffline := offline.LookupIfReady(word)
	store := GetVocabularyStore()
	saved := store.HasTerm(word)

	a.mu.Lock()
	h := a.home
	a.mu.Unlock()
	matchHome := strings.EqualFold(strings.TrimSpace(h.source), strings.TrimSpace(word))
	onlineDict := (*YoudaoDict)(nil)
	if matchHome && h.dict != nil && !h.dict.Offline {
		onlineDict = h.dict
	}

	ui.Scroll(c).TrackScroll(&mobileDetailScroll).FillWidth().Grow(1).Padding(18, 18, 32, 18).Children(func() {
		ui.Column(c).FillWidth().Gap(16).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, word).Font(fontHeadword).FontSize(30).FontWeight(700).TextColor(at.Text).Grow(1).Wrap()
					copyBtn := ui.ButtonBase(c).Key("mdict-copy").Height(44).Padding(0, 12).Radius(14).
						Background(at.SurfaceSubtle).Center().Shrink(0)
					copyBtn.Children(func() {
						ui.Text(c, "复制").Font(fontUI).FontSize(13).TextColor(at.TextSec).SingleLine()
					})
					if copyBtn.Clicked() {
						mygo.Haptics.Light()
						a.copyToClipboard(word)
						a.setActionSavedMsg("已复制单词")
						a.settingsRefresh()
					}

					saveBtn := ui.ButtonBase(c).Key("mdict-save").Height(44).Padding(0, 14).Radius(14).Center().Shrink(0)
					if saved {
						saveBtn.Background(at.AccentSoft)
					} else {
						saveBtn.Background(at.SurfaceSubtle).Border(1, at.BorderSubtle)
					}
					saveBtn.Children(func() {
						lbl := "+ 生词本"
						fg := at.Text
						if saved {
							lbl = "已收藏"
							fg = at.Accent
						}
						ui.Text(c, lbl).Font(fontUI).FontSize(13).FontWeight(500).TextColor(fg).SingleLine()
					})
					if saveBtn.Clicked() {
						mygo.Haptics.Light()
						if saved {
							store.DeleteByTerm(word)
							a.setActionSavedMsg("已移出生词本")
						} else {
							def := ""
							phon := ""
							if hasOffline {
								def = strings.Join(entry.Explains(), "；")
								phon = entry.Phonetic
							} else if onlineDict != nil && len(onlineDict.Explains) > 0 {
								def = strings.Join(onlineDict.Explains, "；")
								if onlineDict.USPhone != "" {
									phon = onlineDict.USPhone
								} else {
									phon = onlineDict.UKPhone
								}
							} else if matchHome {
								def = h.target
							}
							store.AddLocal(VocabularyEntry{
								Term:       word,
								Phonetic:   phon,
								Definition: def,
								Source:     "dict",
							})
							a.setActionSavedMsg("已加入生词本")
						}
						a.settingsRefresh()
					}
				})

				phonetic := ""
				if onlineDict != nil && (onlineDict.USPhone != "" || onlineDict.UKPhone != "") {
					var parts []string
					if onlineDict.UKPhone != "" {
						parts = append(parts, "英 /"+strings.Trim(onlineDict.UKPhone, "/")+"/")
					}
					if onlineDict.USPhone != "" {
						parts = append(parts, "美 /"+strings.Trim(onlineDict.USPhone, "/")+"/")
					}
					phonetic = strings.Join(parts, "  ")
				} else if hasOffline && entry.Phonetic != "" {
					phonetic = "/" + strings.Trim(entry.Phonetic, "/") + "/"
				}

				if phonetic != "" {
					ui.Text(c, phonetic).Font(fontUI).FontSize(14).TextColor(at.TextMuted).Wrap()
				}

				ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
					usBtn := ui.ButtonBase(c).Key("mdict-us").Height(44).Padding(0, 14).Radius(14).
						Background(at.SurfaceSubtle).Center()
					usBtn.Children(func() {
						ui.Text(c, "美音").Font(fontUI).FontSize(13).TextColor(at.Text).SingleLine()
					})
					if usBtn.Clicked() {
						mygo.Haptics.Light()
						mobileSpeakWord(word, true)
					}

					ukBtn := ui.ButtonBase(c).Key("mdict-uk").Height(44).Padding(0, 14).Radius(14).
						Background(at.SurfaceSubtle).Center()
					ukBtn.Children(func() {
						ui.Text(c, "英音").Font(fontUI).FontSize(13).TextColor(at.Text).SingleLine()
					})
					if ukBtn.Clicked() {
						mygo.Haptics.Light()
						mobileSpeakWord(word, false)
					}

					if hasOffline {
						if tag := entry.TagLabel(); tag != "" {
							ui.Box(c).Padding(5, 10).Radius(12).Background(at.AccentSoft).Children(func() {
								ui.Text(c, tag).Font(fontUI).FontSize(12).TextColor(at.Accent).SingleLine()
							})
						}
					}
				})
			})

			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

			if hasOffline {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					ui.Text(c, "离线释义").Font(fontUI).FontSize(12.5).FontWeight(600).TextColor(at.TextMuted)
					for _, line := range entry.Explains() {
						ui.Text(c, line).Font(fontUI).FontSize(16).LineHeight(1.55).TextColor(at.Text).Wrap()
					}
					if ex := entry.ExchangeLabel(); ex != "" {
						ui.Text(c, "词形变化："+ex).Font(fontUI).FontSize(13).TextColor(at.TextSec).Wrap()
					}
				})

				if onlineDict == nil && !(matchHome && h.busy) {
					if SecondaryButton(c, t, "联网查例句与详释").Height(44).Radius(12).Clicked() {
						mygo.Haptics.Light()
						a.homeTranslate(word, false)
						a.settingsRefresh()
					}
				}
			}

			if matchHome && h.busy {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(4, 0).Children(func() {
					ui.Spinner(c).Size(16, 16).TextColor(at.Accent)
					ui.Text(c, "正在联网查询详释与例句…").Font(fontUI).FontSize(14).TextColor(at.TextMuted)
				})
			} else if matchHome && strings.TrimSpace(h.errText) != "" && !hasOffline {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					ui.Text(c, h.errText).Font(fontUI).FontSize(14).TextColor(t.Danger).Wrap()
					if SecondaryButton(c, t, "重试联网查词").Height(44).Radius(12).Clicked() {
						mygo.Haptics.Light()
						a.homeTranslate(word, true)
						a.settingsRefresh()
					}
				})
			} else if onlineDict != nil {
				if !hasOffline && len(onlineDict.Explains) > 0 {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						ui.Text(c, "在线释义").Font(fontUI).FontSize(12.5).FontWeight(600).TextColor(at.TextMuted)
						for _, line := range onlineDict.Explains {
							ui.Text(c, line).Font(fontUI).FontSize(16).LineHeight(1.55).TextColor(at.Text).Wrap()
						}
					})
				}
				if len(onlineDict.Phrases) > 0 {
					ui.Column(c).FillWidth().Gap(6).Children(func() {
						ui.Text(c, "常见搭配").Font(fontUI).FontSize(12.5).FontWeight(600).TextColor(at.TextMuted)
						limit := len(onlineDict.Phrases)
						if limit > 5 {
							limit = 5
						}
						for _, p := range onlineDict.Phrases[:limit] {
							ui.Text(c, p.Phrase+"  "+p.Meaning).Font(fontUI).FontSize(14).LineHeight(1.5).TextColor(at.TextSec).Wrap()
						}
					})
				}
				if len(onlineDict.Examples) > 0 {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						ui.Text(c, "双语例句").Font(fontUI).FontSize(12.5).FontWeight(600).TextColor(at.TextMuted)
						limit := len(onlineDict.Examples)
						if limit > 3 {
							limit = 3
						}
						for _, ex := range onlineDict.Examples[:limit] {
							ui.Column(c).FillWidth().Gap(2).Padding(8, 12).Radius(10).Background(at.SurfaceSubtle).Children(func() {
								ui.Text(c, ex.En).Font(fontUI).FontSize(14).LineHeight(1.5).TextColor(at.Text).Wrap()
								if ex.Zh != "" {
									ui.Text(c, ex.Zh).Font(fontUI).FontSize(13).LineHeight(1.5).TextColor(at.TextSec).Wrap()
								}
							})
						}
					})
				}
			} else if !hasOffline && matchHome && strings.TrimSpace(h.target) != "" {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					meta := "在线释义"
					if h.engine != "" {
						meta = fmt.Sprintf("%s · %dms", h.engine, h.elapsed.Milliseconds())
					}
					ui.Text(c, meta).Font(fontUI).FontSize(12.5).FontWeight(600).TextColor(at.TextMuted)
					ui.Text(c, h.target).Font(fontUI).FontSize(16).LineHeight(1.6).TextColor(at.Text).Wrap()
				})
			} else if !hasOffline {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					msg := "离线词典未收录该词条"
					if !offline.Ready() {
						msg = "离线词典索引准备中，可直接联网翻译"
					}
					ui.Text(c, msg).Font(fontUI).FontSize(14).TextColor(at.TextMuted)
					if PrimaryButton(c, t, "用免费引擎翻译").FillWidth().Height(46).Radius(12).Clicked() {
						mygo.Haptics.Light()
						a.mu.Lock()
						a.home.input = word
						a.home.tab = "translate"
						a.mu.Unlock()
						a.page = "split_translate"
						a.homeSubmit(word)
						a.settingsRefresh()
					}
				})
			}
		})
	})
}
