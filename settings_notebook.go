package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	lobefield "github.com/lobehub/lobe-mygo/pkg/field"
)

func (a *app) resetNotebookConfirmations() {
	a.notebookConfirmDeleteID = ""
	a.confirmClearNotebook = false
}

func (a *app) resetNotebookViewState() {
	a.resetNotebookConfirmations()
	a.notebookExpandedID = ""
}

func (a *app) pageNotebook(c *ui.Context, t *ui.Theme, cfg Config) {
	at := appTheme(t)
	notebookStore := GetNotebookStore()
	PageTitle(c, t, "句法笔记", "集中归档长难句句法拆解与写作润色记录，随时展开复盘结构树与批注。")

	if notebookStore.Count() == 0 && strings.TrimSpace(a.notebookSearchQuery) == "" {
		a.renderNotebookUndoButton(c, t, notebookStore)
		ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
		ui.Column(c).FillWidth().Padding(Space8, Space4).AlignItems(ui.Center).Gap(Space4).Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(Space2).Children(func() {
				ui.Text(c, "句法笔记还是空的").Font(fontUI).FontSize(FontPageTitle).FontWeight(600).TextColor(at.Text)
				ui.Text(c, "在「句法」或「写作」中保存结果，即可在这里随时回看结构树与润色批注。").
					Font(fontUI).FontSize(FontControl).FontWeight(400).LineHeight(1.6).TextColor(at.TextSec).Wrap()
			})
			ui.Row(c).AlignItems(ui.Center).Gap(Space2).Children(func() {
				if PrimaryButton(c, t, "去句法拆解 →").Clicked() {
					a.page = "split_grammar"
					a.settingsRefresh()
				}
				if SecondaryButton(c, t, "去写作润色 →").Clicked() {
					a.page = "split_writing"
					a.settingsRefresh()
				}
			})
		})
		renderNotebookPathFooter(c, t, notebookStore.Path())
		return
	}

	cAll, cGrammar, cWriting := notebookStore.KindCounts()
	ui.Column(c).FillWidth().Gap(Space3).Children(func() {
		SegmentedControlCompact(c, &a.notebookCategoryIdx,
			fmt.Sprintf("全部（%d）", cAll),
			fmt.Sprintf("长难句（%d）", cGrammar),
			fmt.Sprintf("写作（%d）", cWriting),
		).OnChange(func() { a.resetNotebookViewState() })

		lobefield.SearchBar(c, &a.notebookSearchQuery, lobefield.SearchBarProps{
			Placeholder: "搜索长难句、译文或写作笔记…",
			ShortKey:    "mod+f",
		}).Label("搜索句法笔记").FillWidth().
			OnChange(func() { a.resetNotebookViewState() })

		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(Space2).Children(func() {
			a.renderNotebookUndoButton(c, t, notebookStore)

			ui.Spacer(c).Grow(1)

			if notebookStore.Count() > 0 {
				if a.confirmClearNotebook {
					btnYes := DangerConfirmButton(c, t, "确认清空").Tooltip("删除全部句法与写作笔记，无法恢复")
					if btnYes.Clicked() {
						if err := notebookStore.Clear(); err != nil {
							showSettingsNotice("清空句法笔记失败："+err.Error(), true, 6*time.Second)
						} else {
							a.notebookExpandedID = ""
							a.lastDeletedNotebook = nil
							showSettingsNotice("句法笔记已清空", false, 2*time.Second)
						}
						a.confirmClearNotebook = false
						a.settingsRefresh()
					}
					btnNo := SecondaryButton(c, t, "取消").Height(HeightCompact)
					if btnNo.Clicked() {
						a.confirmClearNotebook = false
						a.settingsRefresh()
					}
				} else {
					btnClear := DangerGhostButton(c, t, "清空").Tooltip("清空当前所有句法与写作笔记（会先确认）")
					if btnClear.Clicked() {
						a.confirmClearNotebook = true
						a.settingsRefresh()
					}
				}
			}
		})
	})
	ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

	kindKey := "all"
	switch a.notebookCategoryIdx {
	case 1:
		kindKey = "grammar"
	case 2:
		kindKey = "writing"
	}

	entries := notebookStore.Filter(kindKey, a.notebookSearchQuery)
	if len(entries) == 0 {
		a.renderNotebookUndoButton(c, t, notebookStore)
		ui.Column(c).FillWidth().Padding(Space6, Space4).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				if a.notebookSearchQuery != "" {
					ui.Icon(c, iconSearch).Size(24, 24).TextColor(at.TextMuted)
					ui.Text(c, fmt.Sprintf("未找到与「%s」相关的句法或写作笔记", a.notebookSearchQuery)).
						Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Text)
					ui.Text(c, "尝试缩短搜索词，或切换上方分类查看。").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted)
					if SecondaryButton(c, t, "清除搜索关键词").Height(HeightCompact).Clicked() {
						a.notebookSearchQuery = ""
						a.settingsRefresh()
					}
				} else {
					ui.Icon(c, iconGrammar).Size(24, 24).TextColor(at.TextMuted)
					title := "句法笔记还是空的"
					desc := "在划词弹窗或工作台的「长难句」点击【存入句法笔记】，或在「写作」点击【存入写作笔记】，即可在此复盘完整结构树与批注。"
					if a.notebookCategoryIdx == 1 {
						title = "暂无长难句拆解"
						desc = "选中长句并切换到「长难句」，点击【存入句法笔记】即可保存主干、括号法短语标注与结构树。"
					} else if a.notebookCategoryIdx == 2 {
						title = "暂无写作润色笔记"
						desc = "在「写作」生成批改与润色后，点击【存入写作笔记】即可归档原文、修改建议与导师总评。"
					}
					ui.Text(c, title).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Text)
					ui.Text(c, desc).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).Wrap()
					hints := formatShortcutHints(
						shortcutHint{"划词翻译", cfg.HotkeySelection},
						shortcutHint{"输入翻译", cfg.HotkeyInput},
						shortcutHint{"截图翻译", cfg.HotkeyScreenshot},
					)
					if hints != "" {
						HelperText(c, t, "常用快捷键："+hints)
					}
				}
			})
		})
		renderNotebookPathFooter(c, t, notebookStore.Path())
		return
	}

	a.notebookList.Key = func(i int) any { return entries[i].ID }
	a.notebookList.MoveAnimation = &ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}
	list := ui.List(c, &a.notebookList, len(entries), func(i int) {
		entry := entries[i]
		expanded := a.notebookExpandedID == entry.ID
		kindLabel := "长难句"
		expandLabel := "展开拆解"
		if normalizeNotebookKind(entry.Kind) == "writing" {
			kindLabel = "写作"
			expandLabel = "展开批注"
		}
		if expanded {
			expandLabel = "收起"
		}

		ui.Column(c).FillWidth().Padding(Space3, 2, Space4, 2).Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(Space3).Children(func() {
				ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, kindLabel).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.Accent).SingleLine()
					if entry.Grammar != nil && len(entry.Grammar.Phrases) > 0 && !expanded {
						ui.Text(c, fmt.Sprintf("%d 处短语", len(entry.Grammar.Phrases))).
							Font(fontUI).FontFeatures("tnum").FontSize(FontMicro).TextColor(at.TextMuted)
					}
					if entry.Grammar != nil && len(entry.Grammar.Clauses) > 0 && !expanded {
						ui.Text(c, fmt.Sprintf("%d 处从句", len(entry.Grammar.Clauses))).
							Font(fontUI).FontFeatures("tnum").FontSize(FontMicro).TextColor(at.TextMuted)
					}
					if entry.Writing != nil && entry.Writing.Setting != "" && !expanded {
						ui.Text(c, entry.Writing.Setting).Font(fontUI).FontSize(FontHelper).TextColor(at.TextMuted)
					}
				})

				ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(func() {
					if !entry.CreatedAt.IsZero() {
						ui.Text(c, entry.CreatedAt.Format("2006-01-02")).
							Font(fontUI).FontFeatures("tnum").FontSize(FontMicro).TextColor(at.TextMuted)
					}

					if GhostButton(c, t, expandLabel).Height(24).Padding(0, 6).Tooltip("展开或收起完整句法与批注").Clicked() {
						if expanded {
							a.notebookExpandedID = ""
						} else {
							a.notebookExpandedID = entry.ID
							a.notebookOnlyTrunk = false
							a.notebookShowSlashes = false
							a.notebookShowTree = false
						}
						a.notebookConfirmDeleteID = ""
						a.settingsRefresh()
					}

					if a.notebookConfirmDeleteID == entry.ID {
						btnConfirm := DangerConfirmButton(c, t, "确认删除").Height(24).Padding(0, 8).Radius(4).
							Tooltip("确认删除此笔记")
						if btnConfirm.Clicked() {
							entryCopy := entry
							if notebookStore.Delete(entry.ID) {
								if err := notebookStore.LastSaveError(); err != nil {
									notebookStore.Add(entryCopy)
									a.lastDeletedNotebook = nil
									a.setActionSavedMsg("删除未写入磁盘: " + err.Error())
								} else {
									a.lastDeletedNotebook = &entryCopy
									a.setActionSavedMsg("已删除笔记")
								}
							}
							if a.notebookExpandedID == entry.ID {
								a.notebookExpandedID = ""
							}
							a.notebookConfirmDeleteID = ""
							a.settingsRefresh()
						}
						if GhostButton(c, t, "取消").Height(24).Padding(0, 6).Tooltip("取消删除").Clicked() {
							a.notebookConfirmDeleteID = ""
							a.settingsRefresh()
						}
					} else {
						if DangerGhostButton(c, t, "删除").Height(24).Padding(0, 6).
							Tooltip("从句法笔记删除（点击后需二次确认）").Clicked() {
							a.notebookConfirmDeleteID = entry.ID
							a.settingsRefresh()
						}
					}
				})
			})

			ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Start).Children(func() {
				ui.Text(c, entry.Source).Font(fontUI).FontSize(FontBody).FontWeight(400).
					MaxWidth(MeasureProse).TextColor(at.Text).Wrap().Pretty().LineHeight(1.5).Grow(1)
				if IconButton(c, t, iconSpeak, "朗读").Height(HeightCompact).Width(HeightCompact).Clicked() {
					PlaySpeechLang(entry.Source, "", false)
				}
				workbenchCopyIconButton(c, t, entry.Source, "复制原文")
			})

			if !expanded {
				if summary := notebookEntrySummary(entry); summary != "" {
					ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(Space3).Padding(2, 0, 0, 0).Children(func() {
						ui.Box(c).Width(2).Radius(1).Background(at.BorderCtrl).Shrink(0)
						ui.Text(c, summary).Font(fontUI).FontSize(FontControl).TextColor(at.TextSec).Wrap().LineHeight(1.55).Grow(1)
					})
				}
			} else {
				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
				if normalizeNotebookKind(entry.Kind) == "writing" {
					if entry.Writing != nil {
						renderImproveWritingCard(c, t, entry.Source, entry.Writing, true, nil, nil)
					} else if entry.Translation != "" {
						ui.Text(c, entry.Translation).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).Wrap().LineHeight(1.55)
					}
				} else {
					if entry.Grammar != nil {
						layer := a.notebookGrammarLayer
						if layer == grammarLayerDefault {
							layer = grammarLayerBackbone
						}
						st := grammarCardState{
							Layer:       layer,
							OnlyTrunk:   a.notebookOnlyTrunk,
							ShowSlashes: a.notebookShowSlashes,
							ShowTree:    a.notebookShowTree,
							OnSetLayer: func(next int) {
								a.notebookGrammarLayer = next
								a.notebookShowTree = false
								a.settingsRefresh()
							},
							OnToggleTrunk: func() {
								a.notebookOnlyTrunk = !a.notebookOnlyTrunk
								if a.notebookOnlyTrunk {
									a.notebookShowTree = false
								}
								a.settingsRefresh()
							},
							OnToggleSlash: func() {
								a.notebookShowSlashes = !a.notebookShowSlashes
								a.settingsRefresh()
							},
							OnToggleTree: func() {
								a.notebookShowTree = !a.notebookShowTree
								if a.notebookShowTree {
									a.notebookOnlyTrunk = false
								}
								a.settingsRefresh()
							},
							OnSpeak: func() { PlaySpeechLang(entry.Source, "", false) },
						}
						renderGrammarVisualCardEx(c, t, entry.Source, entry.Grammar, true, st)
					} else {
						ui.Column(c).FillWidth().Gap(8).Children(func() {
							if entry.Translation != "" {
								ui.Text(c, entry.Translation).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text).Wrap().LineHeight(1.55)
							}
							ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
								ui.Text(c, "旧版迁移记录仅保留了原文与译文，可在工作台重新拆解并保存完整结构树。").
									Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).Wrap().Grow(1)
								if SecondaryButton(c, t, "在工作台拆解").Height(HeightCompact).Clicked() {
									a.page = "split_grammar"
									a.mu.Lock()
									a.home.tab = "grammar"
									a.home.input = entry.Source
									a.mu.Unlock()
									a.homeSubmit(entry.Source)
									a.settingsRefresh()
								}
							})
						})
					}
				}
			}
			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
		})
	})
	_, winH := c.Size()
	listHeight := winH - 320
	if listHeight < 180 {
		listHeight = 180
	}
	list.FillWidth()
	if winH >= 500 {
		list.Grow(1).MinHeight(listHeight)
	} else {
		list.Height(listHeight)
	}
	renderNotebookPathFooter(c, t, notebookStore.Path())
}

func notebookEntrySummary(e NotebookEntry) string {
	if normalizeNotebookKind(e.Kind) == "writing" {
		if e.Writing != nil && strings.TrimSpace(e.Writing.Improved) != "" {
			return "改写：" + e.Writing.Improved
		}
		return strings.TrimSpace(e.Translation)
	}
	if e.Grammar != nil && strings.TrimSpace(e.Grammar.BackboneSummary) != "" {
		return "主干：" + e.Grammar.BackboneSummary
	}
	return strings.TrimSpace(e.Translation)
}

func (a *app) renderNotebookUndoButton(c *ui.Context, t *ui.Theme, notebookStore *NotebookStore) {
	if a.lastDeletedNotebook == nil {
		return
	}
	src := a.lastDeletedNotebook.Source
	label := "撤销删除「" + truncateFor(src, 12) + "」"
	btnUndo := SecondaryButton(c, t, label).
		Height(HeightCompact).Label(label).Tooltip("恢复刚刚删除的笔记条目")
	if btnUndo.Clicked() {
		notebookStore.Add(*a.lastDeletedNotebook)
		if err := notebookStore.LastSaveError(); err != nil {
			a.setActionSavedMsg("恢复失败: " + err.Error())
		} else {
			showSettingsNotice("已恢复笔记", false, 2*time.Second)
			a.lastDeletedNotebook = nil
		}
		a.settingsRefresh()
	}
}

func renderNotebookPathFooter(c *ui.Context, t *ui.Theme, nbPath string) {
	at := appTheme(t)
	ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Padding(Space3, 0, 0, 0).Children(func() {
		if nbPath == "" {
			ui.Text(c, "句法笔记仅保存在内存中").Font(fontUI).FontSize(FontMicro).TextColor(at.TextMuted).SingleLine()
			return
		}
		ui.MenuButton(c, "管理数据文件", func(m *ui.Menu) {
			if m.Item("复制文件路径").Chosen() {
				mygo.Clipboard.WriteText(nbPath)
			}
			if m.Item("打开所在文件夹").Chosen() {
				go mygo.Shell.OpenExternal(filepath.Dir(nbPath))
			}
		}).Height(26).FontSize(FontMicro).TextColor(at.TextMuted)
		ui.Text(c, "数据保存在本机").Font(fontUI).FontSize(FontMicro).TextColor(at.TextMuted).SingleLine()
	})
}
