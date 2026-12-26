//go:build android

package main

import (
	"fastDictionary/internal/offline"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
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
}

func (a *app) submitMobileDictOnline(word string) {
	w := strings.TrimSpace(word)
	if w == "" {
		return
	}
	a.openMobileDictWord(w)
	a.selectDictWord(w)
	a.settingsRefresh()
}

func (a *app) renderMobileDictView(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, bottomInset float32) {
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
	dictReady, dictErr := offline.LoadStatus()
	showBanner, bannerLoading, bannerText := mobileOfflineBannerState(dictReady, dictErr, offline.Count())

	ui.Column(c).FillWidth().FillHeight().Background(at.Surface).Children(func() {
		ui.Row(c).FillWidth().Padding(8, 12, 8, 12).AlignItems(ui.Center).Gap(8).Children(func() {
			if !mobileDictShowList && selected != "" {
				backBtn := ui.ButtonBase(c).Key("mdict-back").Height(mobileTouchTarget).Padding(0, 12).
					Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Shrink(0).
					Role(ui.RoleButton).Label("返回联想列表")
				backBtn.Children(func() {
					ui.Text(c, "← 返回").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).SingleLine()
				})
				if backBtn.Clicked() {
					mygo.Haptics.Light()
					mobileDictShowList = true
					a.settingsRefresh()
				}
			}

			searchBox := ui.Row(c).Grow(1).Height(mobileTouchTarget).Radius(RadiusSM).
				Background(at.SurfaceSubtle).Border(1, at.BorderSubtle).
				Padding(0, 4, 0, 12).AlignItems(ui.Center).Gap(6)
			searchBox.Children(func() {
				ui.Icon(c, iconSearch).Size(16, 16).TextColor(at.TextMuted)
				ti := ui.TextInput(c, &mobileDictInput).Grow(1).Height(mobileTouchTarget).
					BorderWidth(0).Background(ui.Transparent).FocusRing(false).
					FontSize(FontBody).Placeholder("输入英文单词或前缀").
					OnSubmit(func() {
						q := strings.TrimSpace(mobileDictInput)
						if q == "" {
							return
						}
						if isWordLookupQuery(q) {
							a.mu.Lock()
							a.home.dictQuery = q
							a.mu.Unlock()
							a.submitMobileDictOnline(q)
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
					clr := ui.ButtonBase(c).Key("mdict-clear").Size(mobileTouchTarget, mobileTouchTarget).
						Radius(RadiusSM).Center().Shrink(0).Role(ui.RoleButton).Label("清空搜索")
					clr.Children(func() {
						ui.Icon(c, iconClose).Size(16, 16).TextColor(at.TextMuted)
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
					pasteBtn := ui.ButtonBase(c).Key("mdict-paste").Height(mobileTouchTarget).Padding(0, 12).
						Radius(RadiusSM).Center().Shrink(0).Role(ui.RoleButton).Label("粘贴并查询")
					pasteBtn.Children(func() {
						ui.Text(c, "粘贴").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Accent).SingleLine()
					})
					if pasteBtn.Clicked() {
						clip := strings.TrimSpace(mygo.Clipboard.ReadText())
						if clip == "" {
							a.setActionSavedMsg("剪贴板为空")
							a.settingsRefresh()
						} else if isWordLookupQuery(clip) {
							mygo.Haptics.Light()
							mobileDictInput = clip
							a.mu.Lock()
							a.home.dictQuery = clip
							a.mu.Unlock()
							a.submitMobileDictOnline(clip)
						} else {
							mygo.Haptics.Light()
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
			})
		})

		if mobileDictShowList || selected == "" {
			ui.Row(c).FillWidth().Padding(0, 12, 0, 12).AlignItems(ui.Center).Gap(4).Children(func() {
				for _, tabOpt := range []struct{ id, name string }{
					{"all", "联想"},
					{"history", "历史"},
					{"saved", "收藏"},
				} {
					active := listTab == tabOpt.id
					tb := ui.ButtonBase(c).Key("mdict-tab-"+tabOpt.id).Height(mobileTouchTarget).Padding(0, 14).
						Center().Role(ui.RoleButton).Label(tabOpt.name).Background(ui.Transparent)
					fg := at.TextSec
					bar := ui.Transparent
					if active {
						fg = at.Accent
						bar = at.Accent
					}
					tb.Children(func() {
						ui.Column(c).FillHeight().AlignItems(ui.Center).Justify(ui.Center).Gap(4).Children(func() {
							ui.Text(c, tabOpt.name).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(fg).SingleLine()
							ui.Box(c).Width(20).Height(2).Background(bar)
						})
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

		if showBanner {
			bg := at.SurfaceSubtle
			fg := at.TextSec
			if bannerLoading {
				bg = at.AccentSoft
				fg = at.Accent
			}
			ui.Row(c).FillWidth().Padding(8, 16).Background(bg).AlignItems(ui.Center).Gap(8).Children(func() {
				if bannerLoading {
					ui.Spinner(c).Size(14, 14).TextColor(at.Accent)
				}
				ui.Text(c, bannerText).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(fg).Wrap()
			})
			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
		}

		if mobileDictShowList || selected == "" {
			a.renderMobileDictList(c, t, at, query, listTab, rows, bottomInset)
		} else {
			a.renderMobileDictDetail(c, t, at, cfg, selected, bottomInset)
		}
	})
}

func (a *app) renderMobileDictList(c *ui.Context, t *ui.Theme, at AppTheme, query, listTab string, rows []dictListRow, bottomInset float32) {
	padBottom := bottomInset + 24
	ui.Scroll(c).TrackScroll(&mobileDictScroll).FillWidth().Grow(1).Padding(0, 0, padBottom, 0).Children(func() {
		ui.Column(c).FillWidth().Dividers(0.5, at.BorderHairline).Children(func() {
			if len(rows) == 0 {
				ui.Column(c).FillWidth().Padding(32, 16).Gap(12).Children(func() {
					msg := "输入英文前缀即可查词"
					switch {
					case listTab == "history":
						msg = "暂无查词历史"
					case listTab == "saved":
						msg = "暂无收藏生词，查词详情页可一键加入"
					case strings.TrimSpace(query) != "":
						msg = "本地未找到匹配词条，可直接联网查词或翻译"
					}
					ui.Text(c, msg).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.TextSec).Wrap()
					if strings.TrimSpace(query) != "" && listTab == "all" {
						if PrimaryButton(c, t, "联网查询「"+strings.TrimSpace(query)+"」").Height(mobileTouchTarget).Radius(RadiusSM).Clicked() {
							mygo.Haptics.Light()
							a.submitMobileDictOnline(query)
						}
					} else if listTab == "all" {
						ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
							for _, ex := range []string{"ephemeral", "ubiquitous", "resilient"} {
								sample := ex
								chip := ui.ButtonBase(c).Key("mdict-sample-"+sample).Height(mobileTouchTarget).Padding(0, 14).
									Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Role(ui.RoleButton).Label(sample)
								chip.Children(func() {
									ui.Text(c, sample).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).SingleLine()
								})
								if chip.Clicked() {
									mygo.Haptics.Light()
									mobileDictInput = sample
									a.mu.Lock()
									a.home.dictQuery = sample
									a.mu.Unlock()
									a.openMobileDictWord(sample)
									a.settingsRefresh()
								}
							}
						})
					}
				})
				return
			}
			for i, r := range rows {
				word := r.Word
				phon := ""
				if r.Offline != nil && r.Offline.Phonetic != "" {
					phon = "/" + strings.Trim(r.Offline.Phonetic, "/") + "/"
				}
				summary := r.Summary
				tag := ""
				if r.Offline != nil {
					tag = r.Offline.TagLabel()
				}
				row := ui.ButtonBase(c).Key(fmt.Sprintf("mdict-%d-%s", i, word)).
					FillWidth().MinHeight(56).Padding(10, 16).Background(at.Surface).
					Role(ui.RoleButton).Label(word + " " + summary)
				if row.Pressed() {
					row.Background(at.SurfacePress)
				}
				row.Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Text(c, word).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Text).SingleLine()
								if phon != "" {
									ui.Text(c, phon).Font(fontIPA).FontSize(FontIPASize).FontWeight(400).TextColor(at.TextMuted).SingleLine()
								}
							})
							if summary != "" {
								ui.Text(c, summary).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec).SingleLine()
							}
						})
						if r.IsDue {
							ui.Box(c).Padding(2, 8).Radius(RadiusXS).Background(at.AccentSoft).Shrink(0).Children(func() {
								ui.Text(c, "待复习").Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.Accent).SingleLine()
							})
						} else if tag != "" {
							ui.Text(c, tag).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.TextMuted).SingleLine().Shrink(0)
						}
					})
				})
				if row.Clicked() {
					mygo.Haptics.Light()
					a.openMobileDictWord(word)
					a.settingsRefresh()
				}
			}
		})
	})
}

func (a *app) renderMobileDictDetail(c *ui.Context, t *ui.Theme, at AppTheme, cfg Config, word string, bottomInset float32) {
	entry, hasOffline := offline.LookupIfReady(word)
	dictReady, _ := offline.LoadStatus()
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

	padBottom := bottomInset + 28
	ui.Scroll(c).TrackScroll(&mobileDetailScroll).FillWidth().Grow(1).Padding(16, 16, padBottom, 16).Children(func() {
		ui.Column(c).FillWidth().Gap(16).Children(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, word).Font(fontHeadword).FontSize(FontWordHead).FontWeight(700).
					LineHeight(1.15).LetterSpacing(headwordTracking(word, TrackWordHead)).
					TextColor(at.Text).Wrap()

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
					phonBtn := ui.ButtonBase(c).Key("mdict-phon-speak").MinHeight(mobileTouchTarget).
						Padding(0, 4).Background(ui.Transparent).Role(ui.RoleButton).Label("点击音标朗读 " + word)
					phonBtn.Children(func() {
						ui.Text(c, phonetic).Font(fontIPA).FontSize(FontIPASize).FontWeight(400).TextColor(at.TextMuted).Wrap()
					})
					if phonBtn.Clicked() {
						mygo.Haptics.Light()
						mobileSpeakWord(word, mobilePreferUS)
					}
				}

				ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
					ukBtn := ui.ButtonBase(c).Key("mdict-uk").Height(mobileTouchTarget).Padding(0, 14).
						Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Role(ui.RoleButton).Label("朗读英音")
					ukBtn.Children(func() {
						ui.Text(c, "英音").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).SingleLine()
					})
					if ukBtn.Clicked() {
						mygo.Haptics.Light()
						mobileSpeakWord(word, false)
					}

					usBtn := ui.ButtonBase(c).Key("mdict-us").Height(mobileTouchTarget).Padding(0, 14).
						Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Role(ui.RoleButton).Label("朗读美音")
					usBtn.Children(func() {
						ui.Text(c, "美音").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).SingleLine()
					})
					if usBtn.Clicked() {
						mygo.Haptics.Light()
						mobileSpeakWord(word, true)
					}

					copyBtn := ui.ButtonBase(c).Key("mdict-copy").Height(mobileTouchTarget).Padding(0, 14).
						Radius(RadiusSM).Background(at.SurfaceSubtle).Center().Role(ui.RoleButton).Label("复制单词")
					copyBtn.Children(func() {
						ui.Text(c, "复制").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.TextSec).SingleLine()
					})
					if copyBtn.Clicked() {
						mygo.Haptics.Light()
						a.copyToClipboard(word)
						a.setActionSavedMsg("已复制单词")
						a.settingsRefresh()
					}

					saveLbl := "+ 生词本"
					saveBg := at.Accent
					saveFg := at.AccentText
					if saved {
						saveLbl = "✓ 已收藏"
						saveBg = at.AccentSoft
						saveFg = at.Accent
					}
					saveBtn := ui.ButtonBase(c).Key("mdict-save").Height(mobileTouchTarget).Padding(0, 16).
						Radius(RadiusSM).Background(saveBg).Center().Role(ui.RoleButton).Label(saveLbl)
					saveBtn.Children(func() {
						ui.Text(c, saveLbl).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(saveFg).SingleLine()
					})
					if saveBtn.Clicked() {
						mygo.Haptics.Light()
						if saved {
							if store.DeleteByTerm(word) {
								a.setActionSavedMsg("已移出生词本")
							} else {
								a.setActionSavedMsg("移出失败，请重试")
							}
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

				if hasOffline {
					if tag := entry.TagLabel(); tag != "" {
						ui.Box(c).Padding(2, 8).Radius(RadiusXS).Background(at.SurfaceSubtle).Children(func() {
							ui.Text(c, tag).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.TextSec).SingleLine()
						})
					}
				}
			})

			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

			if hasOffline {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					ui.Text(c, "离线释义").Font(fontUI).FontSize(FontSection).FontWeight(600).TextColor(at.Text)
					for _, line := range entry.Explains() {
						renderMobileExplainLine(c, at, line)
					}
					if ex := entry.ExchangeLabel(); ex != "" {
						ui.Text(c, "词形变化："+ex).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).Wrap()
					}
				})

				if onlineDict == nil && !(matchHome && h.busy) {
					if SecondaryButton(c, t, "联网查例句与详释").Height(mobileTouchTarget).Radius(RadiusSM).Clicked() {
						mygo.Haptics.Light()
						a.homeTranslate(word, false)
						a.settingsRefresh()
					}
				}
			}

			if matchHome && h.busy {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(4, 0).Children(func() {
					ui.Spinner(c).Size(16, 16).TextColor(at.Accent)
					ui.Text(c, "正在联网查询详释与例句…").Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.TextSec)
				})
			} else if matchHome && strings.TrimSpace(h.errText) != "" && !hasOffline {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					ui.Text(c, h.errText).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Danger).Wrap()
					if SecondaryButton(c, t, "重试联网查词").Height(mobileTouchTarget).Radius(RadiusSM).Clicked() {
						mygo.Haptics.Light()
						a.homeTranslate(word, true)
						a.settingsRefresh()
					}
				})
			} else if onlineDict != nil {
				if !hasOffline && len(onlineDict.Explains) > 0 {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						ui.Text(c, "在线释义").Font(fontUI).FontSize(FontSection).FontWeight(600).TextColor(at.Text)
						for _, line := range onlineDict.Explains {
							renderMobileExplainLine(c, at, line)
						}
					})
				}
				if len(onlineDict.Phrases) > 0 {
					ui.Column(c).FillWidth().Gap(6).Children(func() {
						ui.Text(c, "常见搭配").Font(fontUI).FontSize(FontSection).FontWeight(600).TextColor(at.Text)
						limit := len(onlineDict.Phrases)
						if limit > 5 {
							limit = 5
						}
						for _, p := range onlineDict.Phrases[:limit] {
							ui.Text(c, p.Phrase+"  "+p.Meaning).Font(fontUI).FontSize(FontBody).FontWeight(400).LineHeight(1.5).TextColor(at.TextSec).Wrap()
						}
					})
				}
				if len(onlineDict.Examples) > 0 {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						ui.Text(c, "双语例句").Font(fontUI).FontSize(FontSection).FontWeight(600).TextColor(at.Text)
						limit := len(onlineDict.Examples)
						if limit > 3 {
							limit = 3
						}
						for _, ex := range onlineDict.Examples[:limit] {
							ui.Row(c).FillWidth().AlignItems(ui.Stretch).Background(at.SurfaceSubtle).Padding(8, 12).Gap(10).Children(func() {
								ui.Box(c).Width(3).Background(at.Accent)
								ui.Column(c).Grow(1).Gap(2).Children(func() {
									ui.Text(c, ex.En).Font(fontUI).FontSize(FontBody).FontWeight(400).LineHeight(1.5).TextColor(at.Text).Wrap()
									if ex.Zh != "" {
										ui.Text(c, ex.Zh).Font(fontUI).FontSize(FontControl).FontWeight(400).LineHeight(1.5).TextColor(at.TextSec).Wrap()
									}
								})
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
					ui.Text(c, meta).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted)
					ui.Text(c, h.target).Font(fontUI).FontSize(FontBody).FontWeight(400).LineHeight(1.6).TextColor(at.Text).Wrap()
				})
			} else if !hasOffline {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					msg := "离线词典未收录该词条"
					if !dictReady || offline.Count() == 0 {
						msg = "本地离线词库暂不可用，可直接联网查词"
					}
					ui.Text(c, msg).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.TextSec).Wrap()
					if PrimaryButton(c, t, "联网查词").FillWidth().Height(mobileTouchTarget).Radius(RadiusSM).Clicked() {
						mygo.Haptics.Light()
						a.selectDictWord(word)
						a.settingsRefresh()
					}
					if SecondaryButton(c, t, "转到翻译页").FillWidth().Height(mobileTouchTarget).Radius(RadiusSM).Clicked() {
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

func renderMobileExplainLine(c *ui.Context, at AppTheme, raw string) {
	pos, rest := mobileFormatPosAndDef(raw)
	if pos == "" {
		ui.Text(c, raw).Font(fontUI).FontSize(FontBody).FontWeight(400).LineHeight(1.55).TextColor(at.Text).Wrap()
		return
	}
	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
		ui.Box(c).Padding(1, 6).Radius(RadiusXS).Background(at.SurfaceSubtle).Shrink(0).Children(func() {
			ui.Text(c, pos).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.TextSec).SingleLine()
		})
		ui.Text(c, rest).Font(fontUI).FontSize(FontBody).FontWeight(400).LineHeight(1.55).TextColor(at.Text).Grow(1).Wrap()
	})
}
