package main

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
)

func unwrapOCRText(raw string) string {
	const start, end = "EXTRACTED_TEXT_START", "EXTRACTED_TEXT_END"
	_, body, found := strings.Cut(raw, start)
	if !found {
		return raw
	}
	body, _, _ = strings.Cut(body, end)
	return strings.Trim(body, "\r\n")
}

type ocrPreprocessResult struct {
	Path     string
	Cleanup  func()
	Degraded bool
	Reason   string
}

func prepareOCRImage(path string) (string, func(), error) {
	res, err := prepareOCRImageDetailed(path)
	if err != nil {
		return "", func() {}, err
	}
	return res.Path, res.Cleanup, nil
}

func prepareOCRImageDetailed(path string) (ocrPreprocessResult, error) {
	if _, err := os.Stat(path); err != nil {
		return ocrPreprocessResult{Cleanup: func() {}}, fmt.Errorf("读取截图失败：%w", err)
	}
	f, err := os.Open(path)
	if err != nil {
		return ocrPreprocessResult{Cleanup: func() {}}, fmt.Errorf("读取截图失败：%w", err)
	}
	src, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		return ocrPreprocessResult{Cleanup: func() {}}, fmt.Errorf("解码截图失败：%w", err)
	}

	b := src.Bounds()
	if b.Dx()*snipOCRScale > maxOCRSide || b.Dy()*snipOCRScale > maxOCRSide {
		return ocrPreprocessResult{Path: path, Cleanup: func() {}, Degraded: true, Reason: "图片较大，已按原尺寸识别"}, nil
	}

	dst := image.NewRGBA(image.Rect(0, 0, b.Dx()*snipOCRScale, b.Dy()*snipOCRScale))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
	var prepared image.Image = dst
	if isDarkBackgroundImage(src) {
		prepared = colorDistanceForOCR(dst)
	}

	out, err := os.CreateTemp(filepath.Dir(path), "ocr-*.png")
	if err != nil {
		return ocrPreprocessResult{Path: path, Cleanup: func() {}, Degraded: true, Reason: "放大图无法写入临时目录"}, nil
	}
	name := out.Name()
	if err := png.Encode(out, prepared); err != nil {
		out.Close()
		os.Remove(name)
		return ocrPreprocessResult{Path: path, Cleanup: func() {}, Degraded: true, Reason: "放大图编码失败"}, nil
	}
	if err := out.Close(); err != nil {
		os.Remove(name)
		return ocrPreprocessResult{Path: path, Cleanup: func() {}, Degraded: true, Reason: "放大图写入失败"}, nil
	}
	return ocrPreprocessResult{Path: name, Cleanup: func() { os.Remove(name) }}, nil
}

func ocrEmptyTextMessage(degraded bool) string {
	if degraded {
		return "没有识别到文字：图片较大，已按原尺寸识别；可以缩小截图范围后重试"
	}
	return "没有识别到文字，请重新框选清晰文本"
}

func RecognizeImageFile(ctx context.Context, path string) (string, error) {
	return RecognizeImageFileIn(ctx, path, "auto")
}

var recognizeImageFileIn = RecognizeImageFileIn

func RecognizeImageFileIn(ctx context.Context, path, language string) (string, error) {
	var best string
	if indraAvailable() {
		img, err := decodeOCRImage(path)
		if err != nil {
			log.Printf("fastDictionary: decode screenshot failed (%v), falling back to platform OCR", err)
		} else if text, err := recognizeIndraWithRetries(ctx, img); err == nil {
			best = text
			if best != "" && !isSuspiciousOCRText(best) {
				return best, nil
			}
			log.Printf("fastDictionary: indra result suspicious, checking platform OCR")
		} else {
			log.Printf("fastDictionary: indra failed (%v), falling back to platform OCR", err)
		}
	}
	fallbackText, fallbackErr := platformFallbackOCR(ctx, path, language)
	if fallbackErr == nil && (best == "" || scoreOCRText(fallbackText) > scoreOCRText(best)) {
		return fallbackText, nil
	}
	if best != "" {
		return best, nil
	}
	if fallbackErr != nil {
		return "", fallbackErr
	}
	return "", fmt.Errorf("没有识别到文字")
}

func decodeOCRImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("读取截图失败：%w", err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("解码截图失败：%w", err)
	}
	return img, nil
}

func indraRecognizePrepared(ctx context.Context, img image.Image) (string, error) {
	text, err := indraRecognize(ctx, adaptivePadForOCR(img))
	if err != nil {
		return "", err
	}
	return CleanOcrText(fixDoubledLettersAll(text)), nil
}

func recognizeIndraWithRetries(ctx context.Context, img image.Image) (string, error) {
	best, err := indraRecognizePrepared(ctx, img)
	if err != nil {
		return "", err
	}
	if !isSuspiciousOCRText(best) || !needsColorRetry(img) {
		return best, nil
	}
	variants := []func(image.Image) image.Image{colorDistanceForOCR, backgroundSubtractForOCR}
	for _, makeVariant := range variants {
		if ctx.Err() != nil {
			return best, ctx.Err()
		}
		candidate, err := indraRecognizePrepared(ctx, makeVariant(img))
		if err != nil {
			continue
		}
		if scoreOCRText(candidate) > scoreOCRText(best) {
			best = candidate
		}
		if !isSuspiciousOCRText(best) {
			break
		}
	}
	return best, nil
}

func formatOCRErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.TrimSpace(err.Error())
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "model") || strings.Contains(msg, "模型") || !indraAvailable() {
		if !strings.Contains(msg, "设置") {
			return msg + "（可在「设置 → 翻译」检查离线 OCR 模型或切换到 AI 看图识别）"
		}
	}
	return msg
}

func (a *app) TriggerScreenshotOCR() {
	a.hideSelIcon()
	StartNativeSnip(func(rect winRect, imgPath string) {
		a.beginScreenshotOCR(rect, imgPath)
	}, func(err error) {
		log.Printf("fastDictionary: screenshot failed: %v", err)
		a.mu.Lock()
		a.mode = modeTranslate
		a.isScreenshotMode = true
		a.ocrBusy = false
		a.ocrError = "截图失败：" + err.Error()
		win := a.win
		a.mu.Unlock()
		if win != nil && !win.IsDestroyed() {
			win.ShowInactive()
			win.Update(func() {})
		}
	})
}

func (a *app) beginScreenshotOCR(rect winRect, imgPath string) {
	data, err := os.ReadFile(imgPath)
	var bmp *ui.Bitmap
	if err == nil {
		bmp, err = ui.DecodeBitmap(data)
	}
	if err != nil {
		log.Printf("fastDictionary: screenshot preview: %v", err)
	}
	a.stopScreenshotOCR()
	a.openPinnedScreenshot(rect, imgPath, bmp)
	a.recognizeScreenshot(imgPath)
}

func calcScreenshotPopupBounds(rect winRect, displays []geomDisplay, primary geomDisplay, w, h int) (int, int) {
	dipLeft, dipTop := physicalToDIPIn(displays, primary, rect.Left, rect.Top)
	dipRight, dipBottom := physicalToDIPIn(displays, primary, rect.Right, rect.Bottom)
	cx := (dipLeft + dipRight) / 2
	cy := (dipTop + dipBottom) / 2
	wa := workAreaAt(displays, primary, cx, cy)
	x, y := calcPopupPositionIn(mygo.Point{X: cx, Y: cy}, w, h, wa)
	const margin = 14
	if dipRight+8+w <= wa.X+wa.Width-margin {
		x = dipRight + 8
		y, _ = liftPopupY(dipTop, h, wa.Y+margin, wa.Y+wa.Height-margin)
	}
	return x, y
}

func (a *app) openPinnedScreenshot(rect winRect, imgPath string, bmp *ui.Bitmap) {
	win := a.win
	if win == nil {
		return
	}
	cfg := a.store.Get()
	w := int(popupWidth(cfg.PopupWidth))
	const initialH = 420
	displays := displayGeom()
	x, y := calcScreenshotPopupBounds(rect, displays, primaryGeom(displays), w, initialH)
	a.mu.Lock()
	a.stopAIPassLocked()
	a.stopNotesLocked()
	a.mode = modeTranslate
	a.source, a.target, a.engine, a.detected, a.errText, a.echoNote, a.notice = "", "", "", "", "", "", ""
	a.dict, a.gdict, a.busy, a.aiBusy = nil, nil, false, false
	a.aiText, a.activeActionID, a.actionSavedMsg, a.saveErr, a.copiedMsg, a.savedDictTerm = "", "", "", "", "", ""
	a.dictResult, a.grammarResult, a.writingResult = nil, nil, nil
	a.notes, a.notesBusy, a.notesSaved = nil, false, false
	a.grammarSaved, a.writingSaved = false, false
	a.tabStates = nil
	oldOCRPath := a.ocrPath
	a.inputText, a.ocrText, a.ocrPath, a.ocrCrop = "", "", imgPath, rect
	a.ocrBusy, a.ocrError = true, ""
	a.ocrCompare, a.ocrExpanded = false, false
	a.snipExpanded, a.sourceExpanded, a.notesExpanded = false, false, false
	a.isScreenshotMode, a.screenshotPinned, a.pinned = true, true, true
	a.snipBitmap = bmp
	a.popupX, a.popupY, a.popupW = x, y, w
	a.mu.Unlock()
	if oldOCRPath != "" && oldOCRPath != imgPath {
		removeTempOCRFile(oldOCRPath)
	}

	win.SetSize(w, 420)
	win.SetPosition(x, y)
	win.SetAlwaysOnTop(true)
	win.Show()
	win.Focus()
	win.Update(func() {})
}

func (a *app) stopScreenshotOCR() {
	a.mu.Lock()
	cancel := a.ocrCancel
	a.ocrCancel = nil
	a.ocrGeneration++
	a.ocrBusy = false
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *app) recognizeScreenshot(imgPath string) {
	cfg := a.store.Get()
	mode := normalizeOCRMode(cfg.OCRMode)
	a.stopScreenshotOCR()
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.ocrGeneration++
	generation := a.ocrGeneration
	a.ocrCancel = cancel
	a.ocrBusy, a.ocrError = true, ""
	a.busy = false
	a.translateGen++
	a.source, a.target = "", ""
	a.rawSource = ""
	a.ocrText = ""
	win := a.win
	a.mu.Unlock()
	if win != nil {
		win.Update(func() {})
	}
	if mode == ocrModeVision {
		go a.recognizeScreenshotVision(ctx, cancel, generation, imgPath, "")
		return
	}
	go func() {
		defer recoverLog("ocr.go:recognizeScreenshot")
		defer cancel()
		text, err := recognizeImageFileIn(ctx, imgPath, cfg.OCRLang)
		if mode == ocrModeLocalFirst && (err != nil || isSuspiciousOCRText(text)) {
			a.recognizeScreenshotVision(ctx, cancel, generation, imgPath, CleanOcrText(text))
			return
		}
		a.mu.Lock()
		if generation != a.ocrGeneration || !a.isScreenshotMode {
			a.mu.Unlock()
			return
		}
		a.ocrBusy = false
		a.ocrCancel = nil
		if err != nil {
			a.ocrError = formatOCRErrorMessage(err)
			a.ocrText = ""
			a.mu.Unlock()
			log.Printf("fastDictionary: OCR failed: %v", err)
		} else {
			a.ocrText = text
			a.source = text
			a.ocrError = ""
			a.mu.Unlock()
			log.Printf("fastDictionary: screenshot OCR: %s", a.logText(text, 80))
			a.translateKeepingLines(text)
		}
		if win != nil {
			win.Update(func() {})
		}
		a.fitHeight()
	}()
}

func (a *app) retryScreenshotOCR() {
	a.mu.Lock()
	path := a.ocrPath
	busy := a.ocrBusy
	a.mu.Unlock()
	if path != "" && !busy {
		a.recognizeScreenshot(path)
	}
}

func (a *app) translateEditedScreenshot() {
	a.mu.Lock()
	if a.ocrBusy {
		a.mu.Unlock()
		return
	}
	text := CleanOcrText(a.ocrText)
	a.ocrText = text
	a.ocrError = ""
	a.mu.Unlock()
	if text == "" {
		a.mu.Lock()
		a.ocrError = "请输入识别后的文字，或重新框选。"
		a.mu.Unlock()
		if a.win != nil {
			a.win.Update(func() {})
		}
		return
	}
	a.translateKeepingLines(text)
}

func (a *app) renderScreenshotSource(c *ui.Context, t *ui.Theme, s snapshot) {
	at := appTheme(t)
	if s.snipBitmap != nil {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, iconScreenshot).Size(12, 12).TextColor(at.TextMuted)
			ui.Text(c, "截图原文").Font(fontUI).FontSize(FontMicro).TextColor(at.TextMuted)
			ui.Spacer(c).Grow(1)
			if s.source != "" {
				if renderIconButton(c, iconCopy, "复制原文", HeightIconMd, 14, false).Clicked() {
					a.copyToClipboard(s.source)
				}
				if renderIconButton(c, iconSpeak, "朗读原文", HeightIconMd, 14, false).Clicked() {
					PlaySpeechLang(s.source, a.speechLang(), false)
				}
			}
			label := "查看截图"
			if s.snipExpanded {
				label = "收起截图"
			}
			if SecondaryButton(c, t, label).Height(HeightCompact).Padding(0, Space2).Clicked() {
				a.mu.Lock()
				a.snipExpanded = !a.snipExpanded
				a.mu.Unlock()
				a.fitHeight()
			}
		})
		if s.snipExpanded {
			ui.Image(c, s.snipBitmap).FillWidth().MaxHeight(112).Fit(ui.Contain).Radius(RadiusXS)
		}
	}
	if classifyOCRView(s) == ocrViewRecognizing {
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Padding(Space3, 2).Children(func() {
			ui.Spinner(c).Size(14, 14).TextColor(at.Accent)
			ui.Text(c, "正在识别文字…").Font(fontUI).FontSize(FontControl).TextColor(at.TextSec).Grow(1)
			if SecondaryButton(c, t, "取消").Height(HeightCompact).Clicked() {
				a.stopScreenshotOCR()
				a.mu.Lock()
				a.ocrError = "已取消识别。可以重试或重新截图。"
				win := a.win
				a.mu.Unlock()
				if win != nil && !win.IsDestroyed() {
					win.Update(func() {})
				}
			}
		})
		return
	}
	hasErr := ocrShowErrorBox(s)
	if hasErr {
		ui.Row(c).FillWidth().AlignItems(ui.Stretch).Background(dangerSoft(t)).Children(func() {
			ui.Box(c).Width(inkRuleWidth).Background(at.Danger)
			ui.Column(c).Grow(1).Padding(Space2, Space3).Gap(Space2).Children(func() {
				ui.Text(c, s.ocrError).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.Danger).Wrap()
				ui.Row(c).Gap(Space2).AlignItems(ui.Center).Wrap().Children(func() {
					if PrimaryButton(c, t, "重新识别").Height(HeightControl).Clicked() {
						a.retryScreenshotOCR()
					}
					if SecondaryButton(c, t, "重新截图").Height(HeightControl).Clicked() {
						a.TriggerScreenshotOCR()
					}
					if LoadingSecondaryButton(c, t, "AI 精翻", "AI 精翻处理中…", s.aiRefining, iconSparkles).
						Height(HeightControl).Tooltip("把截图发给 AI 核对原文并翻译，避免 OCR 错字").Clicked() {
						a.visionRefine()
					}
				})
			})
		})
	}
	if ocrShowEditor(s) {
		if a.ocrTextSynced != s.ocrText {
			a.ocrTextDraft = s.ocrText
			a.ocrTextSynced = s.ocrText
		}
		ui.Text(c, "识别原文 · 可直接修正（回车翻译 · Shift+回车换行）").Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.TextSec)
		ta := ui.TextArea(c, &a.ocrTextDraft).Height(72).FillWidth().
			Placeholder("识别结果会出现在这里，也可直接输入文字 · 回车快速翻译 · Shift+回车换行").
			OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEnter && k.Mods&ui.Shift == 0 {
					a.ocrTextSynced = a.ocrTextDraft
					a.mu.Lock()
					a.ocrText = a.ocrTextDraft
					a.mu.Unlock()
					a.translateEditedScreenshot()
					return true
				}
				return false
			})
		if ta.Changed() {
			a.ocrTextSynced = a.ocrTextDraft
			a.mu.Lock()
			a.ocrText = a.ocrTextDraft
			a.mu.Unlock()
		}
		if !hasErr {
			ui.Row(c).Gap(Space2).AlignItems(ui.Center).Wrap().Children(func() {
				if PrimaryButton(c, t, "翻译修正后的原文").Height(HeightControl).Clicked() {
					a.translateEditedScreenshot()
				}
				if SecondaryButton(c, t, "重试").Height(HeightControl).Tooltip("重新识别当前截图").Clicked() {
					a.retryScreenshotOCR()
				}
				if SecondaryButton(c, t, "重新截图").Height(HeightControl).Clicked() {
					a.TriggerScreenshotOCR()
				}
				if LoadingSecondaryButton(c, t, "AI 精翻", "AI 精翻处理中…", s.aiRefining, iconSparkles).
					Height(HeightControl).Tooltip("把截图发给 AI 核对原文并翻译，避免 OCR 错字").Clicked() {
					a.visionRefine()
				}
			})
		} else if strings.TrimSpace(s.ocrText) != "" {
			ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(func() {
				if SecondaryButton(c, t, "翻译修正后的原文").Height(HeightControl).Clicked() {
					a.translateEditedScreenshot()
				}
			})
		}
	}
}

func isRemovableOCRPath(path string) bool {
	if path == "" {
		return false
	}
	clean := filepath.Clean(path)
	lower := strings.ToLower(clean)
	if !strings.HasSuffix(lower, ".png") {
		return false
	}
	base := strings.ToLower(filepath.Base(clean))
	if cacheDir, err := snipCacheDir(); err == nil && cacheDir != "" {
		cachePrefix := strings.ToLower(filepath.Clean(cacheDir) + string(filepath.Separator))
		if strings.HasPrefix(lower, cachePrefix) && strings.HasPrefix(base, "snip-") {
			return true
		}
	}
	tmpPrefix := strings.ToLower(filepath.Clean(os.TempDir()) + string(filepath.Separator))
	return strings.HasPrefix(lower, tmpPrefix)
}

func removeTempOCRFile(path string) {
	if isRemovableOCRPath(path) {
		_ = os.Remove(filepath.Clean(path))
	}
}
