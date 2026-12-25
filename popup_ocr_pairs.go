package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func splitOcrParagraphs(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	blocks := strings.Split(s, "\n\n")
	out := make([]string, 0, len(blocks))
	for _, block := range blocks {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		if len(lines) <= 1 {
			if text := strings.TrimSpace(block); text != "" {
				out = append(out, text)
			}
			continue
		}
		for _, line := range lines {
			if text := strings.TrimSpace(line); text != "" {
				out = append(out, text)
			}
		}
	}
	return out
}

func (a *app) renderOcrParagraphPairs(c *ui.Context, t *ui.Theme, s snapshot) {
	src := splitOcrParagraphs(s.source)
	dst := splitOcrParagraphs(s.target)
	at := appTheme(t)
	winW, _ := c.Size()
	sideBySide := useSideBySideInPopup(popupContentWidth(winW))

	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Icon(c, iconTranslate).Size(12, 12).TextColor(at.TextSec)
		ui.Text(c, "段落对照").FontSize(FontMicro).FontWeight(400).TextColor(at.TextSec)
		ui.Spacer(c).Grow(1)
		toCopyAll := s.target
		if toCopyAll == "" {
			toCopyAll = s.source
		}
		if renderIconButton(c, iconCopy, "复制全文", HeightIconMd, 14, false).Clicked() {
			a.copyToClipboard(toCopyAll)
		}
		if GhostButton(c, t, "合并显示").Height(HeightCompact).Clicked() {
			a.mu.Lock()
			a.ocrCompare = false
			a.mu.Unlock()
			a.fitHeight()
		}
	})

	if len(src) == 0 && len(dst) == 0 {
		ui.Text(c, "暂无段落内容").FontSize(FontControl).FontWeight(400).TextColor(at.TextSec)
		return
	}

	maxPairs := len(src)
	if len(dst) > maxPairs {
		maxPairs = len(dst)
	}

	if len(src) != len(dst) && len(src) > 0 && len(dst) > 0 {
		ui.Text(c, fmt.Sprintf("识别到 %d 段原文、%d 段译文（部分段落已自适应对齐对照）", len(src), len(dst))).
			FontSize(FontMicro).FontWeight(400).TextColor(at.TextSec).Wrap()
	}

	limit := maxPairs
	if !s.ocrExpanded && limit > 8 {
		limit = 8
	}
	ui.Column(c).FillWidth().Children(func() {
		for i := 0; i < limit; i++ {
			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			srcText := ""
			if i < len(src) {
				srcText = src[i]
			}
			dstText := ""
			if i < len(dst) {
				dstText = dst[i]
			}
			idx := i
			toCopy := dstText
			if toCopy == "" {
				toCopy = srcText
			}
			if sideBySide {
				ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
					ui.Box(c).Grow(1).Padding(Space2, Space3).Children(func() {
						ui.Column(c).FillWidth().Gap(Space1).Children(func() {
							ui.Text(c, fmt.Sprintf("第 %d 段", idx+1)).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.Accent)
							if srcText != "" {
								ui.Text(c, srcText).FontSize(FontMicro).FontWeight(400).TextColor(at.TextSec).Wrap().LineHeight(1.5)
							}
						})
					})
					ui.Box(c).Width(1).Background(at.BorderHairline)
					ui.Box(c).Grow(1).Padding(Space2, Space3).Children(func() {
						ui.Column(c).FillWidth().Gap(Space1).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
								ui.Spacer(c).Grow(1)
								if renderIconButton(c, iconCopy, "复制本段译文", HeightIconMd, 14, false).Clicked() {
									a.copyToClipboard(toCopy)
								}
							})
							if dstText != "" {
								ui.Text(c, dstText).FontSize(FontBody).FontWeight(400).TextColor(at.Text).Wrap().LineHeight(1.6)
							}
						})
					})
				})
			} else {
				ui.Column(c).FillWidth().Gap(Space2).Padding(Space3, 0).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Stretch).Background(at.SurfaceSubtle).Children(func() {
						ui.Box(c).Width(inkRuleWidth).Background(at.BorderCtrl)
						ui.Column(c).Grow(1).Padding(Space2, Space3).Gap(Space1).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
								ui.Text(c, fmt.Sprintf("第 %d 段", idx+1)).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.Accent).Grow(1)
								if renderIconButton(c, iconCopy, "复制本段译文", HeightIconMd, 14, false).Clicked() {
									a.copyToClipboard(toCopy)
								}
							})
							if srcText != "" {
								ui.Text(c, srcText).FontSize(FontMicro).FontWeight(400).TextColor(at.TextSec).Wrap().LineHeight(1.5)
							}
						})
					})
					if dstText != "" {
						ui.Text(c, dstText).FontSize(FontBody).FontWeight(400).TextColor(at.Text).Wrap().LineHeight(1.6).Selectable()
					}
				})
			}
		}
	})
	if maxPairs > 8 {
		label := fmt.Sprintf("展开全文（共 %d 段）", maxPairs)
		if s.ocrExpanded {
			label = "收起段落"
		}
		if SecondaryButton(c, t, label).Height(HeightControl).Clicked() {
			a.mu.Lock()
			a.ocrExpanded = !a.ocrExpanded
			a.mu.Unlock()
			a.fitHeight()
		}
	}
}

func (a *app) renderScreenshotPairActions(c *ui.Context, t *ui.Theme, cfg Config, s snapshot) {
	a.renderTranslationActionBar(c, t, cfg, s, true)
}
