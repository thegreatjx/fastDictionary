package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	lobechoice "github.com/lobehub/lobe-mygo/pkg/choice"
	lobefield "github.com/lobehub/lobe-mygo/pkg/field"
)

func (a *app) pageCustomActions(c *ui.Context, t *ui.Theme, cfg Config) {
	at := appTheme(t)
	if a.editingActionID == "" {
		PageTitle(c, t, "自定义指令", "管理划词弹窗中的自定义 AI 动作，支持独立开关、模型配置与提示词定制。")

		ui.Column(c).FillWidth().Gap(Space3).Children(func() {
			for _, action := range cfg.CustomActions {
				act := action
				ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(Space3).Padding(Space2, 0).Children(func() {
					ui.Box(c).Width(inkRuleWidth).Background(at.AccentRing).Shrink(0)
					ui.Column(c).Grow(1).Gap(Space2).Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
							var actIcon *ui.SVG
							switch act.ID {
							case "default-sentence-analysis":
								actIcon = iconGrammar
							case "default-improve-writing":
								actIcon = iconPolish
							default:
								actIcon = iconSparkles
							}
							ui.Icon(c, actIcon).Size(IconSize, IconSize).TextColor(t.Accent).Shrink(0)
							ui.Column(c).Grow(1).Gap(4).Children(func() {
								ui.Row(c).Gap(Space2).AlignItems(ui.Center).Wrap().Children(func() {
									ui.Text(c, act.Name).Font(fontUI).FontSize(FontSection).FontWeight(400).TextColor(t.Text)
									modelLabel := act.Model
									if modelLabel == "" {
										modelLabel = "默认模型"
									}
									ui.Box(c).Padding(2, Space2).Background(at.SurfaceSubtle).Children(func() {
										ui.Text(c, modelLabel).Font(fontUI).FontSize(FontHelper).FontWeight(400).
											TextColor(at.TextSec).SingleLine()
									})
								})
								desc := "自定义指令"
								switch act.ID {
								case "default-sentence-analysis":
									desc = "长难句语法树拆解：主干、从句微标、连词与谓语下划线标注"
								case "default-improve-writing":
									desc = "写作评改与润色：场景得体性、逐项修改建议与一键复制"
								}
								ui.Text(c, desc).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted).Wrap()
							})

							btnCustom := SecondaryButton(c, t, "编辑").Height(HeightCompact)
							if btnCustom.Clicked() {
								a.editingActionID = act.ID
								a.customizingAction = act
								a.setActionSaveFeedback("")
							}

							enabled := act.Enabled
							lobechoice.Switch(c, &enabled, lobechoice.SwitchProps{}).OnChange(func() {
								a.store.Update(func(c *Config) {
									for i := range c.CustomActions {
										if c.CustomActions[i].ID == act.ID {
											c.CustomActions[i].Enabled = enabled
										}
									}
								})
								if a.cfgWin != nil {
									a.cfgWin.Update(func() {})
								}
							})
						})
					})
				})
				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			}
		})
	} else {
		act := a.customizingAction
		PageTitle(c, t, "自定义指令："+act.Name, "配置此指令调用的独立模型、系统提示词与输入模板。")

		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			btnBack := SecondaryButton(c, t, "← 返回指令列表").Height(HeightCompact)
			if btnBack.Clicked() {
				a.editingActionID = ""
			}

			ui.Spacer(c).Grow(1)

			if strings.HasPrefix(a.editingActionID, "default-") {
				btnReset := SecondaryButton(c, t, "恢复默认提示词").Height(HeightCompact)
				if btnReset.Clicked() {
					updated := a.store.Update(func(c *Config) {
						c.ResetAction(a.editingActionID)
					})
					if def := updated.GetAction(a.editingActionID); def != nil {
						a.customizingAction = *def
					}
					a.setActionSaveFeedback("已恢复为默认提示词设置")
				}
			}
		})

		ui.Column(c).FillWidth().Gap(Space4).Children(func() {
			ui.Column(c).FillWidth().Gap(Space3).Padding(Space3, 0).Children(func() {
				ui.Column(c).FillWidth().Gap(Space1).Children(func() {
					ui.Text(c, "指令名称").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text)
					ui.TextInput(c, &a.customizingAction.Name).FillWidth().Height(HeightControl).Radius(RadiusSM)
				})

				ui.Column(c).FillWidth().Gap(Space1).Children(func() {
					ui.Text(c, "调用模型").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text)
					models := []string{"跟随全局（默认）"}
					for _, m := range a.getAIModels(a.store.Get()) {
						if m != "" && m != "跟随全局（默认）" {
							models = append(models, m)
						}
					}
					curModel := a.customizingAction.Model
					if curModel == "" {
						curModel = "跟随全局（默认）"
					} else {
						found := false
						for _, m := range models {
							if m == curModel {
								found = true
								break
							}
						}
						if !found {
							models = append(models, curModel)
						}
					}
					ui.Select(c, &curModel, models).FillWidth().Height(HeightControl).Radius(RadiusSM).OnChange(func() {
						if curModel == "跟随全局（默认）" {
							a.customizingAction.Model = ""
						} else {
							a.customizingAction.Model = curModel
						}
					})
					HelperText(c, t, "从当前模型服务的可用列表中选择；也可在下方手动输入任意模型 ID。")
				})

				ui.Column(c).FillWidth().Gap(Space1).Children(func() {
					ui.Text(c, "自定义模型 ID（可选）").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text)
					ui.TextInput(c, &a.customizingAction.Model).FillWidth().Height(HeightControl).Radius(RadiusSM).Placeholder("留空则跟随全局默认模型")
				})
				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			})

			ui.Column(c).FillWidth().Padding(Space2, 0).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "系统提示词（System Prompt）").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text)
					ui.Spacer(c).Grow(1)
					ui.Text(c, "指导 AI 的角色设定、专业规则与输出规范约定").Font(fontUI).FontSize(FontMicro).TextColor(at.TextMuted)
				})
				ui.TextArea(c, &a.customizingAction.SystemPrompt).Height(160).FillWidth()
				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			})

			ui.Column(c).FillWidth().Padding(Space2, 0).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "用户提示词（User Prompt）").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(at.Text)
					ui.Spacer(c).Grow(1)
					ui.Row(c).Gap(Space1).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "插入变量：").Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.TextMuted)
						for _, tok := range []string{"{{selection}}", "{{paragraphs}}", "{{targetLanguage}}"} {
							ph := tok
							if SecondaryButton(c, t, ph).Height(HeightIconSm).Padding(0, Space2).Radius(RadiusXS).Clicked() {
								a.customizingAction.Prompt += ph
							}
						}
					})
				})
				ui.TextArea(c, &a.customizingAction.Prompt).Height(90).FillWidth()
				HelperText(c, t, "用户请求模板，支持 {{selection}}（选中文本）、{{paragraphs}}（周围段落）、{{targetLanguage}}（目标语言）占位符。")
				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			})

			ui.Box(c).FillWidth().Padding(Space2, Space3).Background(at.SurfaceSubtle).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
					ui.Text(c, "输出字段约定（Schema）：").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.Text)
					ui.Text(c, strings.Join(a.customizingAction.OutputSchema, " · ")).Font(fontMono).FontSize(FontHelper).TextColor(at.Accent).Grow(1).Wrap()
				})
			})

			ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Padding(Space1, 0).Children(func() {
				if PrimaryButton(c, t, "保存修改").Width(140).Clicked() {
					a.store.Update(func(c *Config) {
						for i := range c.CustomActions {
							if c.CustomActions[i].ID == a.editingActionID {
								c.CustomActions[i] = a.customizingAction
							}
						}
					})
					a.setActionSaveFeedback("已成功保存指令「" + a.customizingAction.Name + "」的定制修改")
					a.editingActionID = ""
				}
				if SecondaryButton(c, t, "取消").Width(90).Clicked() {
					a.editingActionID = ""
				}
			})
		})
	}
}

func (a *app) resetVocabularyConfirmations() {
	a.vocabConfirmDeleteID = ""
	a.confirmClearVocab = false
}

func (a *app) resetVocabularyViewState() {
	a.resetVocabularyConfirmations()
	a.vocabExpandedID = ""
}

func (a *app) pageVocabulary(c *ui.Context, t *ui.Theme, cfg Config) {
	if a.vocabReviewing {
		a.pageVocabReview(c, t)
		return
	}
	at := appTheme(t)
	vocabStore := GetVocabularyStore()
	PageTitle(c, t, "生词本", "管理收藏的生词与例句，支持间隔复习与导出；长难句与写作请至「句法笔记」。")

	if due := vocabStore.DueCount(time.Now()); due > 0 {
		ui.Box(c).FillWidth().Padding(Space3, Space4).Radius(RadiusTrack).Background(at.AccentSoft).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Textf(c, "今日有 %d 条待复习", due).Font(fontUI).FontSize(FontSection).FontWeight(600).TextColor(at.Text)
					ui.Text(c, "按记忆曲线巩固收藏的生词与短语").Font(fontUI).FontSize(FontHelper).TextColor(at.TextSec)
				})
				if PrimaryButton(c, t, "开始复习").Height(HeightCompact).
					Tooltip("按间隔重复复习到期生词").Clicked() {
					a.startVocabReview()
				}
			})
		})
	}

	totalVocab := vocabStore.Count()
	if totalVocab == 0 && strings.TrimSpace(a.vocabSearchQuery) == "" {
		a.renderVocabUndoButton(c, t, vocabStore)
		ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
		ui.Column(c).FillWidth().Padding(Space8, Space4).AlignItems(ui.Center).Gap(Space4).Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(Space2).Children(func() {
				ui.Text(c, "生词本还是空的").Font(fontUI).FontSize(FontPageTitle).FontWeight(600).TextColor(at.Text)
				ui.Text(c, "查词或划词时点「收进生词本」，词条会自动归档到这里并按间隔复习。").
					Font(fontUI).FontSize(FontControl).FontWeight(400).LineHeight(1.6).TextColor(at.TextSec).Wrap()
			})
			ui.Row(c).AlignItems(ui.Center).Gap(Space2).Children(func() {
				if PrimaryButton(c, t, "去查词 →").Clicked() {
					a.page = "home"
					a.settingsRefresh()
				}
				if SecondaryButton(c, t, "导入词集").Clicked() {
					a.startVocabImport(vocabStore)
				}
			})
			ui.Row(c).Wrap().AlignItems(ui.Center).Gap(Space3).Padding(Space2, 0, 0, 0).Children(func() {
				renderShortcutPair(c, at, cfg.HotkeySelection, "划词翻译")
				renderShortcutPair(c, at, cfg.HotkeyInput, "输入翻译")
				renderShortcutPair(c, at, cfg.HotkeyScreenshot, "截图翻译")
			})
		})
		renderVocabPathFooter(c, t, vocabStore.Path())
		return
	}

	ui.Column(c).FillWidth().Gap(Space3).Children(func() {
		cAll, cWords, cSentences, _ := vocabStore.CategoryCounts()
		if a.vocabCategoryIdx < 0 || a.vocabCategoryIdx > 2 {
			a.vocabCategoryIdx = 0
		}
		catNames := []string{
			fmt.Sprintf("全部（%d）", cAll),
			fmt.Sprintf("生词（%d）", cWords),
			fmt.Sprintf("例句（%d）", cSentences),
		}
		SegmentedControlCompact(c, &a.vocabCategoryIdx, catNames...).
			OnChange(func() { a.resetVocabularyViewState() })

		lobefield.SearchBar(c, &a.vocabSearchQuery, lobefield.SearchBarProps{
			Placeholder: "搜索生词、例句或笔记…",
			ShortKey:    "mod+f",
		}).Label("搜索生词本").FillWidth().
			OnChange(func() { a.resetVocabularyViewState() })

		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(Space2).Children(func() {
			a.renderVocabUndoButton(c, t, vocabStore)

			btnImport := SecondaryButton(c, t, "导入").Height(HeightCompact).
				Tooltip("从外部 JSON/CSV/TXT 导入生词")
			if btnImport.Clicked() {
				a.startVocabImport(vocabStore)
			}

			btnExport := ui.MenuButton(c, "导出", func(m *ui.Menu) {
				if m.Item("导出 CSV 表格").Chosen() {
					go func() {
						defer recoverLog("settings_vocab.go:pageVocabulary")
						if !a.tryBeginVocabJob() {
							return
						}
						defer a.settingsRefresh()
						defer endVocabJob()
						path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
							Title:       "导出生词库 CSV",
							DefaultPath: "fast词典_生词库.csv",
							Filters:     []mygo.FileFilter{{Name: "CSV 表格", Extensions: []string{"csv"}}},
						})
						if err == nil && path != "" {
							setVocabJobLabel("正在导出 CSV…")
							a.settingsRefresh()
							if err := vocabStore.ExportCSV(path); err == nil {
								a.mu.Lock()
								a.actionSavedMsg = "已成功导出 CSV 表格 ✓"
								a.mu.Unlock()
							} else {
								a.mu.Lock()
								a.actionSavedMsg = "导出 CSV 失败: " + err.Error()
								a.mu.Unlock()
							}
							if a.cfgWin != nil {
								a.cfgWin.Update(func() {})
							}
						}
					}()
				}
				if m.Item("导出 Anki 卡片").Chosen() {
					go func() {
						defer recoverLog("settings_vocab.go:pageVocabulary")
						if !a.tryBeginVocabJob() {
							return
						}
						defer a.settingsRefresh()
						defer endVocabJob()
						path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
							Title:       "导出 Anki 记忆卡片",
							DefaultPath: "fast词典_生词库_Anki.txt",
							Filters:     []mygo.FileFilter{{Name: "Anki 卡片 (*.txt)", Extensions: []string{"txt"}}},
						})
						if err == nil && path != "" {
							setVocabJobLabel("正在导出 Anki…")
							a.settingsRefresh()
							if err := vocabStore.ExportAnki(path); err == nil {
								a.mu.Lock()
								a.actionSavedMsg = fmt.Sprintf("已成功导出 %d 张 Anki 记忆卡片 ✓", vocabStore.Count())
								a.mu.Unlock()
							} else {
								a.mu.Lock()
								a.actionSavedMsg = "导出 Anki 失败: " + err.Error()
								a.mu.Unlock()
							}
							if a.cfgWin != nil {
								a.cfgWin.Update(func() {})
							}
						}
					}()
				}
				if m.Item("浏览器网页版").Chosen() {
					if path, err := vocabStore.ExportHTML(); err == nil {
						go mygo.Shell.OpenExternal(path)
					}
				}
			}).Height(HeightCompact).Radius(RadiusSM).Padding(0, Space3).
				Font(fontUI).FontSize(FontControl).
				Background(at.Surface).Border(1, at.BorderCtrl).TextColor(at.Text).
				Disabled(vocabStore.Count() == 0).
				Tooltip("导出生词本为 CSV、Anki 卡片或在浏览器中查看")
			if vocabStore.Count() > 0 && btnExport.Hovered() {
				btnExport.Background(at.SurfaceHover).Border(1, at.BorderHover)
			}

			btnEnrich := SecondaryButton(c, t, "补全").Height(HeightCompact).
				Disabled(vocabStore.Count() == 0).
				Tooltip("为生词自动补全音标、CEFR 难度、例句与记忆技巧")
			if btnEnrich.Clicked() {
				go func() {
					defer recoverLog("settings_vocab.go:pageVocabulary")
					if !a.tryBeginVocabJob() {
						return
					}
					defer a.settingsRefresh()
					defer endVocabJob()
					setVocabJobLabel("正在补全生词数据…")
					a.settingsRefresh()
					n, err := vocabStore.EnrichAll()
					a.mu.Lock()
					if err != nil {
						a.actionSavedMsg = "补全失败: " + err.Error()
					} else {
						a.actionSavedMsg = fmt.Sprintf("已智能补全 %d 条生词数据 ✓", n)
					}
					a.mu.Unlock()
					if a.cfgWin != nil {
						a.cfgWin.Update(func() {})
					}
				}()
			}

			if vocabStore.Count() > 0 {
				if a.confirmClearVocab {
					btnYes := DangerConfirmButton(c, t, "确认清空").Tooltip("删除全部生词，无法恢复")
					if btnYes.Clicked() {
						if err := vocabStore.Clear(); err != nil {
							showSettingsNotice("清空生词本失败（数据已保留）："+err.Error(), true, 6*time.Second)
						} else {
							a.lastDeletedVocab = nil
							showSettingsNotice("生词本已清空", false, 2*time.Second)
						}
						a.confirmClearVocab = false
						a.settingsRefresh()
					}
					btnNo := SecondaryButton(c, t, "取消").Height(HeightCompact)
					if btnNo.Clicked() {
						a.confirmClearVocab = false
						a.settingsRefresh()
					}
				} else {
					btnClear := DangerGhostButton(c, t, "清空").Tooltip("清空当前所有笔记（会先确认）")
					if btnClear.Clicked() {
						a.confirmClearVocab = true
						a.settingsRefresh()
					}
				}
			}
		})

		if running, jobLabel := vocabJobStatus(); running {
			if jobLabel == "" {
				jobLabel = "正在处理词库任务…"
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Padding(Space1, 0, 0, 0).Children(func() {
				ui.Spinner(c).Size(13, 13).TextColor(at.Accent)
				ui.Text(c, jobLabel).Font(fontUI).FontSize(FontHelper).TextColor(at.TextSec)
			})
		}
	})
	ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)

	catKey := "all"
	switch a.vocabCategoryIdx {
	case 1:
		catKey = "words"
	case 2:
		catKey = "sentences"
	}

	entries := vocabStore.Filter(catKey, a.vocabSearchQuery)
	if len(entries) == 0 {
		a.renderVocabUndoButton(c, t, vocabStore)
		ui.Column(c).FillWidth().Padding(Space6, Space4).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				if a.vocabSearchQuery != "" {
					ui.Icon(c, iconSearch).Size(24, 24).TextColor(at.TextMuted)
					ui.Text(c, fmt.Sprintf("未找到与「%s」相关的笔记", a.vocabSearchQuery)).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Text)
					ui.Text(c, "尝试缩短搜索词，或切换上方分类查看。").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted)
					btnClearSearch := SecondaryButton(c, t, "清除搜索关键词").Height(HeightCompact)
					if btnClearSearch.Clicked() {
						a.vocabSearchQuery = ""
						a.settingsRefresh()
					}
				} else {
					ui.Icon(c, iconDict).Size(24, 24)
					title := "生词本还是空的"
					desc := "在划词弹窗点击【存入生词本】即可自动归档；存下来的词可以在这里展开完整词卡、间隔复习与导出 Anki。"
					switch a.vocabCategoryIdx {
					case 1:
						title = "暂无生词收录"
						desc = "在划词查词时点击【存入生词本】或【猜你想存】，即可自动收录并补全音标与 CEFR 难度。"
					case 2:
						title = "暂无例句收藏"
						desc = "划词翻译普通句子后点击【收藏】可保存在此；长难句拆解与写作润色已独立至左侧「句法笔记」。"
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
		renderVocabPathFooter(c, t, vocabStore.Path())
		return
	}

	a.vocabList.Key = func(i int) any { return entries[i].ID }
	a.vocabList.MoveAnimation = &ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}
	list := ui.List(c, &a.vocabList, len(entries), func(i int) {
		entry := entries[i]
		expanded := a.vocabExpandedID == entry.ID
		isWordEntry := entry.Source != "grammar" && entry.Source != "writing" && len(strings.Fields(entry.Term)) <= 2
		ui.Column(c).FillWidth().Padding(Space3, 2, Space4, 2).Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(Space3).Children(func() {
				ui.Row(c).Gap(Space2).AlignItems(ui.Center).Grow(1).Wrap().Children(func() {
					font := fontUI
					if isWordEntry {
						font = fontHeadword
					}
					ui.Text(c, entry.Term).Font(font).FontSize(FontSection).FontWeight(400).TextColor(at.Text).Wrap()
					if IconButton(c, t, iconSpeak, "朗读").Height(HeightCompact).Width(HeightCompact).Clicked() {
						PlaySpeechLang(entry.Term, "", false)
					}
					if !expanded {
						if entry.Phonetic != "" {
							ui.Text(c, entry.Phonetic).Font(fontIPA).FontSize(FontHelper).TextColor(at.TextMuted).SingleLine()
						}
						var meta []string
						switch classifyVocabEntry(entry) {
						case vocabCategorySentences:
							meta = append(meta, "长难句")
						case vocabCategoryWriting:
							meta = append(meta, "写作")
						}
						if entry.PartOfSpeech != "" {
							meta = append(meta, entry.PartOfSpeech)
						}
						if entry.Difficulty != "" {
							meta = append(meta, strings.ToUpper(strings.TrimSpace(entry.Difficulty)))
						}
						if len(meta) > 0 {
							ui.Text(c, strings.Join(meta, " · ")).Font(fontUI).FontSize(FontHelper).
								FontWeight(400).TextColor(at.Accent).SingleLine()
						}
					}
				})

				ui.Row(c).Gap(Space2).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Text(c, entry.CreatedAt.Format("2006-01-02")).Font(fontUI).FontFeatures("tnum").
						FontSize(FontMicro).TextColor(at.TextMuted).SingleLine()
					if isWordEntry {
						label := "词卡"
						if expanded {
							label = "收起"
						}
						if GhostButton(c, t, label).Height(24).Padding(0, 6).Tooltip("展开完整词卡").Clicked() {
							if expanded {
								a.vocabExpandedID = ""
							} else {
								a.vocabExpandedID = entry.ID
							}
							a.settingsRefresh()
						}
					}

					if a.vocabConfirmDeleteID == entry.ID {
						btnConfirm := DangerConfirmButton(c, t, "确认删除").Height(24).Padding(0, 8).Radius(4).
							Tooltip("确认从生词本删除此条目")
						if btnConfirm.Clicked() {
							entryCopy := entry
							if vocabStore.Delete(entry.ID) {
								if err := vocabStore.LastSaveError(); err != nil {
									vocabStore.Add(entryCopy)
									a.lastDeletedVocab = nil
									a.setActionSavedMsg("删除未写入磁盘: " + err.Error())
								} else {
									a.lastDeletedVocab = &entryCopy
									a.setActionSavedMsg("已删除「" + entry.Term + "」")
								}
							}
							if a.vocabExpandedID == entry.ID {
								a.vocabExpandedID = ""
							}
							a.vocabConfirmDeleteID = ""
							a.settingsRefresh()
						}
						if GhostButton(c, t, "取消").Height(24).Padding(0, 6).Tooltip("取消删除").Clicked() {
							a.vocabConfirmDeleteID = ""
							a.settingsRefresh()
						}
					} else {
						if DangerGhostButton(c, t, "删除").Height(24).Padding(0, 6).
							Tooltip("从生词本删除此条目（点击后需二次确认）").Clicked() {
							a.vocabConfirmDeleteID = entry.ID
							a.settingsRefresh()
						}
					}
				})
			})

			if expanded && isWordEntry {
				renderVocabWordCard(c, t, entry)
			} else {
				if entry.Definition != "" {
					ui.Text(c, entry.Definition).Font(fontUI).FontSize(FontBody).FontWeight(400).
						MaxWidth(MeasureProse).LineHeight(1.65).TextColor(at.Text).Wrap().Pretty()
				}

				if entry.Context != "" {
					ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(Space3).Padding(2, 0, 0, 0).Children(func() {
						ui.Box(c).Width(2).Radius(1).Background(at.BorderCtrl).Shrink(0)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, entry.Context).Font(fontUI).FontSize(FontControl).FontWeight(400).
								LineHeight(1.55).TextColor(at.TextSec).Wrap()
							if entry.ContextTranslation != "" {
								ui.Text(c, entry.ContextTranslation).Font(fontUI).FontSize(FontHelper).
									LineHeight(1.5).TextColor(at.TextMuted).Wrap()
							}
						})
					})
				}

				if entry.MemoryTips != "" {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Start).Padding(2, 0, 0, 0).Children(func() {
						ui.Icon(c, iconInfo).Size(12, 12).TextColor(at.Accent)
						ui.Text(c, entry.MemoryTips).Font(fontUI).FontSize(FontHelper).FontWeight(400).
							LineHeight(1.5).TextColor(at.TextSec).Wrap().Grow(1)
					})
				}
			}

			ui.Box(c).FillWidth().Height(1).Padding(Space2, 0, 0, 0).Background(at.BorderHairline)
		})
	})
	_, winH := c.Size()
	listHeight := winH - 340
	if listHeight < 180 {
		listHeight = 180
	}
	list.FillWidth()
	if winH >= 500 {
		list.Grow(1).MinHeight(listHeight)
	} else {
		list.Height(listHeight)
	}
	renderVocabPathFooter(c, t, vocabStore.Path())
}

func (a *app) renderVocabUndoButton(c *ui.Context, t *ui.Theme, vocabStore *VocabularyStore) {
	if a.lastDeletedVocab == nil {
		return
	}
	term := a.lastDeletedVocab.Term
	label := "撤销删除「" + truncateFor(term, 10) + "」"
	btnUndo := SecondaryButton(c, t, label).
		Height(HeightCompact).Label("撤销删除「" + truncateFor(term, 10) + "」").Tooltip("恢复刚刚删除的生词条目")
	if btnUndo.Clicked() {
		vocabStore.Add(*a.lastDeletedVocab)
		if err := vocabStore.LastSaveError(); err != nil {
			a.setActionSavedMsg("恢复失败: " + err.Error())
		} else {
			showSettingsNotice("已恢复「"+term+"」", false, 2*time.Second)
			a.lastDeletedVocab = nil
		}
		a.settingsRefresh()
	}
}

func (a *app) startVocabImport(vocabStore *VocabularyStore) {
	go func() {
		defer recoverLog("settings_vocab.go:startVocabImport")
		if !a.tryBeginVocabJob() {
			return
		}
		defer a.settingsRefresh()
		defer endVocabJob()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:   "导入生词文件",
			Filters: []mygo.FileFilter{{Name: "生词文件（*.json, *.csv, *.txt）", Extensions: []string{"json", "csv", "txt"}}},
		})
		if err == nil && len(paths) > 0 {
			setVocabJobLabel("正在导入生词…")
			a.settingsRefresh()
			n, err := vocabStore.ImportFile(paths[0])
			a.mu.Lock()
			if err == nil {
				a.actionSavedMsg = fmt.Sprintf("成功导入 %d 条生词 ✓", n)
			} else {
				a.actionSavedMsg = "导入失败: " + err.Error()
			}
			a.mu.Unlock()
			if a.cfgWin != nil {
				a.cfgWin.Update(func() {})
			}
		}
	}()
}

func renderVocabPathFooter(c *ui.Context, t *ui.Theme, vocabPath string) {
	at := appTheme(t)
	ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Padding(Space3, 0, 0, 0).Children(func() {
		if vocabPath == "" {
			ui.Text(c, "生词本仅保存在内存中").Font(fontUI).FontSize(FontMicro).TextColor(at.TextMuted).SingleLine()
			return
		}
		ui.MenuButton(c, "管理数据文件", func(m *ui.Menu) {
			if m.Item("复制文件路径").Chosen() {
				mygo.Clipboard.WriteText(vocabPath)
			}
			if m.Item("打开所在文件夹").Chosen() {
				go mygo.Shell.OpenExternal(filepath.Dir(vocabPath))
			}
		}).Height(26).FontSize(FontMicro).TextColor(at.TextMuted)
		ui.Text(c, "数据保存在本机").Font(fontUI).FontSize(FontMicro).TextColor(at.TextMuted).SingleLine()
	})
}

func renderVocabWordCard(c *ui.Context, t *ui.Theme, entry VocabularyEntry) {
	if entry.Term == "" || (entry.Definition == "" && entry.Context == "" && entry.MemoryTips == "") {
		return
	}
	res := &DictionaryResult{
		Term:               entry.Term,
		Phonetic:           entry.Phonetic,
		PartOfSpeech:       entry.PartOfSpeech,
		Definition:         entry.Definition,
		Context:            entry.Context,
		ContextTerm:        entry.ContextTerm,
		ContextTranslation: entry.ContextTranslation,
		MemoryTips:         entry.MemoryTips,
		Difficulty:         entry.Difficulty,
	}
	ui.Divider(c).FillWidth()
	renderDictionaryCard(c, t, entry.Term, res, entry.Term, nil)
}
