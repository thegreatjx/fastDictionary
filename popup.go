package main

import (
	"context"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type NoteItem struct {
	Word       string `json:"word"`
	Phonetic   string `json:"phonetic"`
	Pos        string `json:"pos"`
	Meaning    string `json:"meaning"`
	Difficulty string `json:"difficulty"`
	MemoryTips string `json:"memory_tips"`
	Checked    bool   `json:"checked"`
}

type popupMode int

const (
	modeTranslate popupMode = iota
	modeDictionary
	modeGrammar
	modeWriting
	modeInput
	modeSelectionPreview
)

const modeSelection = modeTranslate

func modeName(m popupMode) string {
	switch m {
	case modeTranslate:
		return "translate"
	case modeDictionary:
		return "dictionary"
	case modeGrammar:
		return "grammar"
	case modeWriting:
		return "writing"
	case modeInput:
		return "input"
	case modeSelectionPreview:
		return "selection-preview"
	}
	return "unknown"
}

type popupGeometryState struct {
	popupX int
	popupY int
	popupW int
	popupH int
	// 卡片从底边向上生长时，resize 必须保持底边不动。
	popupAnchoredAbove bool
	popupAnchorBottom  int
	userResized        bool
	lastAutofitWinH    int
	autofit            autofitLoop
}

type selectionUIState struct {
	sel             selState
	chipTip         chipTipState
	gestureGate     gestureGate
	moreFlyout      *mygo.Window
	moreFlyoutRect  ui.Rect
	moreFlyoutShown bool
	moreBtnRect     ui.Rect
	pausedUntil     time.Time
}

type settingsUIState struct {
	page                    string
	settingsScroll          ui.ScrollState
	navScroll               ui.ScrollState
	settingsPageSeen        string
	editingActionID         string
	customizingAction       CustomActionConfig
	actionSaveFeedback      string
	aiProbe                 aiProbeState
	aiModels                aiModelsState
	aiModelsBySource        map[string]aiModelsState
	aiShowKey               bool
	aiHelpOpen              bool
	hotkeyMsg               string
	hotkeyMsgKind           hotkeyMsgKind
	pendingHotkeySelection  string
	pendingHotkeyInput      string
	pendingHotkeyScreenshot string
	hotkeyDraftsInit        bool
	newBlockedApp           string
	updateChecking          bool
	updateMsg               string
	updateURL               string
	updateNewer             bool
	engineProbe             engineProbeState
}

type vocabUIState struct {
	vocabCategoryIdx     int
	vocabSearchQuery     string
	vocabList            ui.ListState
	vocabExpandedID      string
	vocabReviewing       bool
	vocabReviewIDs       []string
	vocabReviewIdx       int
	vocabReviewRevealed  bool
	vocabReviewDone      int
	vocabReviewUndo      *reviewSnapshot
	confirmClearVocab    bool
	vocabConfirmDeleteID string
	lastDeletedVocab     *VocabularyEntry
}

type notebookUIState struct {
	notebookCategoryIdx     int
	notebookSearchQuery     string
	notebookList            ui.ListState
	notebookExpandedID      string
	notebookGrammarLayer    int
	notebookOnlyTrunk       bool
	notebookShowSlashes     bool
	notebookShowTree        bool
	notebookConfirmDeleteID string
	confirmClearNotebook    bool
	lastDeletedNotebook     *NotebookEntry
}

type app struct {
	store *store
	cache *queryCache

	mu sync.Mutex

	// 窗口与进程生命周期
	win            *mygo.Window
	cfgWin         *mygo.Window
	mainWinVisible bool
	sourceHWND     uintptr
	tray           *mygo.Tray
	isQuitting     atomic.Bool

	// 悬浮窗内容与异步请求状态
	mode      popupMode
	source    string
	target    string
	rawSource string
	engine    string
	detected  string
	errText   string
	echoNote  string
	notice    string
	busy      bool
	elapsed   time.Duration
	dict      *YoudaoDict
	gdict     *DictResult
	aiText    string
	aiBusy    bool
	aiCancel  context.CancelFunc
	// 代次用于丢弃旧 AI 请求的回包。
	aiGen                requestToken
	aiRefineGen          requestToken
	aiRefineCancel       context.CancelFunc
	aiRefining           bool
	aiRefineErr          string
	lastSentenceContext  string
	contextSense         string
	contextSenseBusy     bool
	contextSenseErr      string
	contextSenseSentence string
	contextSenseGen      requestToken
	contextSenseCancel   context.CancelFunc
	translateGen         requestToken
	inputText            string
	inputTextDraft       string
	inputTextSynced      string
	inputTargetMode      popupMode
	pinned               bool
	screenshotPinned     bool
	sourceExpanded       bool
	snipExpanded         bool
	notesExpanded        bool
	grammarLayer         int
	onlyTrunk            bool
	showSlashes          bool
	showTree             bool
	skipTransCache       bool
	skipNotesCache       bool
	skipAIResultCache    bool
	activeActionID       string
	dictResult           *DictionaryResult
	grammarResult        *SentenceAnalysisResult
	grammarResultPrefill bool
	writingResult        *ImproveWritingResult
	notes                []NoteItem
	notesBusy            bool
	notesGen             requestToken
	notesCancel          context.CancelFunc
	notesSaved           bool
	grammarSaved         bool
	writingSaved         bool
	savedDictTerm        string
	actionSavedMsg       string
	saveErr              string
	copiedMsg            string
	feedbackText         string
	feedbackAt           time.Time
	feedbackTimer        *time.Timer
	replaceUndoText      string
	replaceUndoHWND      uintptr
	replaceUndoExpiry    time.Time
	replaceUndoTimer     *time.Timer
	replaceErr           string
	replaceFailedText    string
	popupScroll          ui.ScrollState
	tabStates            map[popupMode]*tabViewState

	// 截图与 OCR 状态
	isScreenshotMode bool
	ocrText          string
	ocrTextDraft     string
	ocrTextSynced    string
	ocrPath          string
	ocrCrop          winRect
	ocrBusy          bool
	ocrError         string
	ocrGeneration    requestToken
	ocrCancel        context.CancelFunc
	ocrCompare       bool
	ocrExpanded      bool
	snipBitmap       *ui.Bitmap

	// 分域嵌入式状态（保持字段提升兼容）
	popupGeometryState
	selectionUIState
	settingsUIState
	vocabUIState
	notebookUIState

	// 测试与注入回调
	captureSelection func() selection
	foregroundApp    func() string
	selectionEnv     func(selectionGesture) selectionEnv
	showChip         func(x, y int, text string)
	showPopup        func(m popupMode, text string)

	// 主窗口工作台状态
	home homeState
}

type snapshot struct {
	mode                 popupMode
	source               string
	target               string
	engine               string
	detected             string
	errText              string
	echoNote             string
	notice               string
	busy                 bool
	elapsed              time.Duration
	dict                 *YoudaoDict
	gdict                *DictResult
	aiText               string
	aiBusy               bool
	inputText            string
	inputTargetMode      popupMode
	isWord               bool
	pinned               bool
	notes                []NoteItem
	notesBusy            bool
	onlyTrunk            bool
	grammarResult        *SentenceAnalysisResult
	grammarResultPrefill bool
	aiRefining           bool
	aiRefineErr          string
	contextSense         string
	contextSenseBusy     bool
	contextSenseErr      string
	contextSenseSentence string
	activeActionID       string
	dictResult           *DictionaryResult
	writingResult        *ImproveWritingResult
	actionSavedMsg       string
	saveErr              string
	savedDictTerm        string
	copiedMsg            string
	replaceUndoAvailable bool
	replaceErr           string
	replaceFailedText    string
	showSlashes          bool
	showTree             bool
	notesSaved           bool
	grammarSaved         bool
	writingSaved         bool
	canReplaceInPlace    bool
	isScreenshotMode     bool
	snipBitmap           *ui.Bitmap
	sourceExpanded       bool
	snipExpanded         bool
	notesExpanded        bool
	ocrBusy              bool
	ocrError             string
	ocrText              string
	ocrCompare           bool
	ocrExpanded          bool
	popupW               int
}

const feedbackTTL = 2 * time.Second

func (a *app) noteFeedbackLocked() {
	text := ""
	if a.copiedMsg != "" || a.actionSavedMsg != "" {
		text = a.copiedMsg + "\x00" + a.actionSavedMsg
	}
	if text == a.feedbackText {
		return
	}
	if a.feedbackTimer != nil {
		a.feedbackTimer.Stop()
		a.feedbackTimer = nil
	}
	a.feedbackText = text
	a.feedbackAt = time.Now()
	if text == "" {
		return
	}
	popupWin, mainWin := a.win, a.cfgWin
	a.feedbackTimer = time.AfterFunc(feedbackTTL, func() {
		a.mu.Lock()
		a.feedbackTimer = nil
		a.mu.Unlock()
		for _, w := range []*mygo.Window{popupWin, mainWin} {
			if w != nil && !w.IsDestroyed() {
				w.Update(func() {})
			}
		}
	})
}

func (a *app) feedbackVisibleLocked() bool {
	return a.feedbackText != "" && time.Since(a.feedbackAt) < feedbackTTL
}

func (a *app) snap() snapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.noteFeedbackLocked()
	copiedMsg, actionSavedMsg := a.copiedMsg, a.actionSavedMsg
	if !a.feedbackVisibleLocked() {
		copiedMsg, actionSavedMsg = "", ""
	}
	replaceUndoAvailable := a.replaceUndoText != "" && a.replaceUndoHWND != 0 && time.Now().Before(a.replaceUndoExpiry)
	var notes []NoteItem
	if len(a.notes) > 0 {
		notes = append([]NoteItem(nil), a.notes...)
	}
	return snapshot{
		mode: a.mode, source: a.source, target: a.target, engine: a.engine,
		detected: a.detected, errText: a.errText, echoNote: a.echoNote, notice: a.notice, busy: a.busy, elapsed: a.elapsed,
		dict: a.dict, gdict: a.gdict, aiText: a.aiText, aiBusy: a.aiBusy,
		inputText: a.inputText, inputTargetMode: a.inputTargetMode, isWord: isWord(a.source), pinned: a.pinned, notes: notes, notesBusy: a.notesBusy, onlyTrunk: a.onlyTrunk, grammarResult: a.grammarResult, grammarResultPrefill: a.grammarResultPrefill, aiRefining: a.aiRefining, aiRefineErr: a.aiRefineErr,
		contextSense: a.contextSense, contextSenseBusy: a.contextSenseBusy, contextSenseErr: a.contextSenseErr, contextSenseSentence: a.contextSenseSentence,
		activeActionID: a.activeActionID, dictResult: a.dictResult, writingResult: a.writingResult, actionSavedMsg: actionSavedMsg, saveErr: a.saveErr, savedDictTerm: a.savedDictTerm, copiedMsg: copiedMsg, replaceUndoAvailable: replaceUndoAvailable, replaceErr: a.replaceErr, replaceFailedText: a.replaceFailedText, showSlashes: a.showSlashes, showTree: a.showTree, notesSaved: a.notesSaved, grammarSaved: a.grammarSaved, writingSaved: a.writingSaved, canReplaceInPlace: a.sourceHWND != 0,
		isScreenshotMode: a.isScreenshotMode, snipBitmap: a.snipBitmap, sourceExpanded: a.sourceExpanded,
		snipExpanded: a.snipExpanded, notesExpanded: a.notesExpanded, ocrBusy: a.ocrBusy, ocrError: a.ocrError, ocrText: a.ocrText,
		ocrCompare: a.ocrCompare, ocrExpanded: a.ocrExpanded, popupW: a.popupW,
	}
}

func (a *app) setActionSavedMsg(msg string) {
	a.mu.Lock()
	a.actionSavedMsg = msg
	a.mu.Unlock()
}

func (a *app) setActionSaveFeedback(msg string) {
	a.mu.Lock()
	a.actionSaveFeedback = msg
	a.mu.Unlock()
}

func (a *app) play(word string, us bool) {
	PlaySpeechLang(word, a.speechLang(), us)
}

func (a *app) speechLang() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.detected != "" {
		return a.detected
	}
	return detectLocal(a.source)
}

func (a *app) openPopup(m popupMode) {
	a.hideSelIcon()

	if m == modeSelection {
		app := foregroundAppName()
		sel := a.CaptureSelection()
		if sel.Text == "" {
			selfElevated := currentProcessElevated()
			blocked := !selfElevated && foregroundProcessElevated()
			log.Printf("fastDictionary: no selection from %q; opening input mode (elevated window=%v, self=%v)",
				app, blocked, selfElevated)
			notice := elevationNotice(app, blocked, selfElevated)
			if notice == "" {
				notice = "没取到选中的文字（" + app + "）。可以直接在下面输入，或在设置里把「取词方式」改成「模拟复制」。"
			}
			a.openPopupWithText(modeInput, "")
			a.mu.Lock()
			a.notice = notice
			win := a.win
			a.mu.Unlock()
			if win != nil {
				win.Update(func() {})
			}
			return
		}
		log.Printf("fastDictionary: selection %s from %q", a.logText(sel.Text, 40), app)
		mode := modeSelection
		if preferred, ok := a.store.Get().InitialAIMode(); ok && isPopupModeEnabled(a.store.Get(), preferred) {
			mode = preferred
			log.Printf("fastDictionary: selection opens in %s (ai_mode)", modeName(mode))
		}
		a.openPopupWithText(mode, sel.Text)
		return
	}
	a.openPopupWithText(m, "")
}

func (a *app) rerunCurrentMode(text string) {
	cfg := a.store.Get()
	a.mu.Lock()
	if !isPopupModeEnabled(cfg, a.mode) {
		a.mode = modeTranslate
	}
	mode := a.mode
	a.mu.Unlock()
	switch mode {
	case modeDictionary:
		a.runAction("default-dictionary", text)
	case modeGrammar:
		a.runAction("default-sentence-analysis", text)
	case modeWriting:
		a.runAction("default-improve-writing", text)
	default:
		a.translate(text)
	}
}

func (a *app) ensureCacheLocked() *queryCache {
	if a.cache == nil {
		a.cache = newQueryCache("")
	}
	return a.cache
}

func (a *app) ensureCache() *queryCache {
	a.mu.Lock()
	qc := a.ensureCacheLocked()
	a.mu.Unlock()
	return qc
}

func (a *app) rerunCurrentModeFresh(text string) {
	cfg := a.store.Get()
	a.mu.Lock()
	if !isPopupModeEnabled(cfg, a.mode) {
		a.mode = modeTranslate
	}
	switch a.mode {
	case modeDictionary, modeGrammar, modeWriting:
		a.skipAIResultCache = true
	default:
		a.skipTransCache = true
		a.skipNotesCache = true
	}
	a.mu.Unlock()
	a.rerunCurrentMode(text)
}

func (a *app) switchMode(m popupMode) {
	cfg := a.store.Get()
	notice := ""
	if (m == modeGrammar || m == modeWriting) && !isPopupModeEnabled(cfg, m) {
		m = modeTranslate
	} else if problem := cfg.AISetupProblem(); (m == modeGrammar || m == modeWriting || m == modeDictionary) && problem != "" {
		m = modeTranslate
		notice = "AI 服务暂不可用（" + problem + "），已使用机器翻译。可在 设置 → AI 服务 中检查。"
	}
	a.stopScreenshotOCR()
	a.mu.Lock()
	if a.mode == m {
		if notice != "" {
			a.notice = notice
		}
		a.mu.Unlock()
		if a.win != nil {
			a.win.Update(func() {})
		}
		return
	}
	a.saveTabLocked()
	a.stopAIPassLocked()
	a.stopNotesLocked()
	text := a.source
	a.mode = m
	a.busy = false
	a.translateGen++
	a.notice = notice
	a.errText = ""
	a.echoNote = ""
	if strings.TrimSpace(text) == "" {
		a.clearTabLocked()
		a.mu.Unlock()
		if a.win != nil {
			a.win.Update(func() {})
		}
		return
	}
	if st := a.tabStates[m]; st != nil && st.source == text && st.hasContent() {
		a.restoreTabLocked(st)
		a.mu.Unlock()
		if a.win != nil {
			a.win.Update(func() {})
			a.fitHeight()
		}
		return
	}
	a.clearTabLocked()
	a.mu.Unlock()
	a.rerunCurrentMode(text)
}

func (a *app) clearReplaceUndoLocked() {
	if a.replaceUndoTimer != nil {
		a.replaceUndoTimer.Stop()
		a.replaceUndoTimer = nil
	}
	a.replaceUndoText = ""
	a.replaceUndoHWND = 0
	a.replaceUndoExpiry = time.Time{}
}

func (a *app) resetPopupTransientLocked() {
	a.grammarLayer = grammarLayerBackbone
	a.onlyTrunk = false
	a.showSlashes = false
	a.showTree = false
	a.activeActionID = ""
	a.replaceErr = ""
	a.replaceFailedText = ""
	a.clearReplaceUndoLocked()
}

func (a *app) resetScreenshotPinLocked() {
	if a.screenshotPinned {
		a.pinned = false
		a.screenshotPinned = false
	}
}

const replaceUndoTTL = 10 * time.Second

var writeClipboardTextFunc = func(text string) {
	mygo.Clipboard.WriteText(text)
}

func (a *app) replaceSelectionWithText(text string) {
	a.mu.Lock()
	hwnd := a.sourceHWND
	orig := a.source
	win := a.win
	a.replaceErr = ""
	a.replaceFailedText = ""
	a.clearReplaceUndoLocked()
	a.mu.Unlock()
	if hwnd == 0 || strings.TrimSpace(text) == "" {
		a.copyToClipboard(text)
		a.mu.Lock()
		a.replaceErr = "未检测到可写回的目标窗口，已为你复制到剪贴板"
		a.replaceFailedText = text
		a.mu.Unlock()
		if win != nil && !win.IsDestroyed() {
			win.Update(func() {})
		}
		return
	}
	if win != nil && !win.IsDestroyed() {
		win.Hide()
	}
	go func() {
		defer recoverLog("popup.go:replaceSelectionWithText")
		ok := replaceSelectionFunc(hwnd, text)
		a.mu.Lock()
		if !ok {
			a.replaceErr = "目标窗口不支持原地替换，已为你复制到剪贴板"
			a.replaceFailedText = text
			a.clearReplaceUndoLocked()
		} else {
			a.replaceErr = ""
			a.replaceFailedText = ""
			a.replaceUndoText = orig
			a.replaceUndoHWND = hwnd
			a.replaceUndoExpiry = time.Now().Add(replaceUndoTTL)
			if a.replaceUndoTimer != nil {
				a.replaceUndoTimer.Stop()
			}
			undoWin := a.win
			a.replaceUndoTimer = time.AfterFunc(replaceUndoTTL, func() {
				a.mu.Lock()
				a.clearReplaceUndoLocked()
				a.mu.Unlock()
				if undoWin != nil && !undoWin.IsDestroyed() {
					undoWin.Update(func() {})
				}
			})
		}
		curWin := a.win
		a.mu.Unlock()
		if !ok {
			writeClipboardTextFunc(text)
		}
		if curWin != nil && !curWin.IsDestroyed() {
			curWin.ShowInactive()
			curWin.Update(func() {})
		}
	}()
}

func (a *app) undoLastReplace() {
	a.mu.Lock()
	hwnd := a.replaceUndoHWND
	orig := a.replaceUndoText
	expired := time.Now().After(a.replaceUndoExpiry)
	a.clearReplaceUndoLocked()
	win := a.win
	a.mu.Unlock()
	if hwnd == 0 || orig == "" || expired {
		if win != nil && !win.IsDestroyed() {
			win.Update(func() {})
		}
		return
	}
	if win != nil && !win.IsDestroyed() {
		win.Hide()
	}
	go func() {
		defer recoverLog("popup.go:undoLastReplace")
		ok := replaceSelectionFunc(hwnd, orig)
		a.mu.Lock()
		if !ok {
			a.replaceErr = "未能自动撤销写回，已把原文复制到剪贴板"
			a.replaceFailedText = orig
		} else {
			a.replaceErr = ""
			a.replaceFailedText = ""
		}
		curWin := a.win
		a.mu.Unlock()
		if !ok {
			writeClipboardTextFunc(orig)
		}
		if curWin != nil && !curWin.IsDestroyed() {
			curWin.ShowInactive()
			curWin.Update(func() {})
		}
	}()
}

func (a *app) openPopupAction(m popupMode, text string) {
	text, ok := a.showPopupForAction(m, text)
	if !ok {
		return
	}
	a.mu.Lock()
	a.resetPopupTransientLocked()
	a.resetScreenshotPinLocked()
	a.mu.Unlock()
	if text != "" {
		a.rerunCurrentMode(text)
	}
}

func (a *app) openPopupWithText(m popupMode, text string) {
	text, ok := a.showPopupWithText(m, text, true)
	if !ok {
		return
	}
	a.mu.Lock()
	a.resetPopupTransientLocked()
	a.resetScreenshotPinLocked()
	a.mu.Unlock()
	if text != "" {
		a.rerunCurrentMode(text)
	}
}

func (a *app) openPopupActionForID(m popupMode, text, actionID string) {
	text, ok := a.showPopupForAction(m, text)
	if !ok {
		return
	}
	a.mu.Lock()
	a.resetPopupTransientLocked()
	a.resetScreenshotPinLocked()
	a.mu.Unlock()
	if text != "" {
		if actionID != "" {
			a.runAction(actionID, text)
		} else {
			a.rerunCurrentMode(text)
		}
	}
}

func (a *app) openPopupWithTextPassive(m popupMode, text string) {
	text, ok := a.showPopupWithText(m, text, false)
	if !ok {
		return
	}
	a.mu.Lock()
	a.resetPopupTransientLocked()
	a.resetScreenshotPinLocked()
	a.mu.Unlock()
	if text != "" {
		a.rerunCurrentMode(text)
	}
}

func (a *app) showPopupForAction(m popupMode, text string) (string, bool) {
	extHWND := externalForegroundWindow()
	a.stopScreenshotOCR()
	cfg := a.store.Get()
	raw := text
	text = cleanSourceForLayout(raw, cfg.LayoutMode, false)
	win := a.win
	if win == nil {
		return "", false
	}

	a.hideSelIcon()

	pt := mygo.Screen.CursorScreenPoint()
	w := popupWidth(cfg.PopupWidth)
	initH := 380
	if m == modeDictionary {
		initH = 460
	} else if m == modeGrammar || m == modeWriting {
		initH = 440
	}

	x, y, anchoredAbove := a.calcPopupPlacement(pt, int(w), initH)

	nb := GetNotebookStore()
	a.mu.Lock()
	a.popupX = x
	a.popupY = y
	a.popupW = int(w)
	a.popupH = initH
	a.popupAnchoredAbove = anchoredAbove
	a.popupAnchorBottom = y + initH
	if extHWND != 0 {
		a.sourceHWND = extHWND
	}
	a.userResized = false
	a.autofit.reset()
	a.stopAIPassLocked()
	a.stopNotesLocked()
	a.tabStates = nil
	a.mode = m
	a.inputTargetMode = m
	a.inputText = ""
	a.notice = ""
	a.source = text
	a.rawSource = raw
	a.sourceExpanded = false
	a.target = ""
	a.errText = ""
	a.echoNote = ""
	a.aiText = ""
	a.dict = nil
	a.gdict = nil
	a.busy = false
	a.translateGen++
	a.aiBusy = false
	a.dictResult = nil
	a.grammarResult = nil
	a.grammarResultPrefill = false
	a.writingResult = nil
	a.actionSavedMsg = ""
	a.saveErr = ""
	a.copiedMsg = ""
	a.feedbackText = ""
	a.notesSaved = false
	a.grammarSaved = text != "" && nb.Contains("grammar", grammarAnalysisText(text))
	a.writingSaved = text != "" && nb.Contains("writing", text)
	a.notes = nil
	a.notesBusy = false
	a.isScreenshotMode = false
	a.snipBitmap = nil
	a.snipExpanded = false
	a.notesExpanded = false
	a.ocrText, a.ocrPath, a.ocrError = "", "", ""
	a.ocrCompare, a.ocrExpanded = false, false
	a.mu.Unlock()

	win.SetBounds(mygo.Rectangle{X: x, Y: y, Width: int(w), Height: initH})
	win.SetAlwaysOnTop(cfg.AlwaysOnTop)
	win.Show()
	win.Focus()
	win.Update(func() {})
	return text, true
}

func (a *app) showPopupWithText(m popupMode, text string, focus bool) (string, bool) {
	extHWND := externalForegroundWindow()
	a.stopScreenshotOCR()
	cfg := a.store.Get()
	raw := text
	text = cleanSourceForLayout(raw, cfg.LayoutMode, false)
	win := a.win
	if win == nil {
		return "", false
	}

	pt := mygo.Screen.CursorScreenPoint()
	w := popupWidth(cfg.PopupWidth)
	initH := 340
	if m == modeInput {
		initH = 260
	}

	x, y, anchoredAbove := a.calcPopupPlacement(pt, int(w), initH)

	nb := GetNotebookStore()
	a.mu.Lock()
	a.popupX = x
	a.popupY = y
	a.popupW = int(w)
	a.popupH = initH
	a.popupAnchoredAbove = anchoredAbove
	a.popupAnchorBottom = y + initH
	if extHWND != 0 {
		a.sourceHWND = extHWND
	}
	a.userResized = false
	a.autofit.reset()
	a.stopAIPassLocked()
	a.stopNotesLocked()
	a.tabStates = nil
	a.mode = m
	if m != modeInput {
		a.inputTargetMode = m
	} else if a.inputTargetMode == 0 {
		a.inputTargetMode = modeTranslate
	}
	a.inputText = ""
	a.notice = ""
	a.source, a.target, a.errText, a.aiText = "", "", "", ""
	a.rawSource = raw
	a.sourceExpanded = false
	a.dict, a.gdict, a.busy, a.aiBusy = nil, nil, false, false
	a.translateGen++
	a.activeActionID = ""
	a.dictResult = nil
	a.writingResult = nil
	a.grammarResult = nil
	a.grammarResultPrefill = false
	a.actionSavedMsg = ""
	a.saveErr = ""
	a.copiedMsg = ""
	a.feedbackText = ""
	a.notes, a.notesBusy, a.notesSaved, a.notesExpanded = nil, false, false, false
	a.grammarSaved = text != "" && nb.Contains("grammar", grammarAnalysisText(text))
	a.writingSaved = text != "" && nb.Contains("writing", text)
	a.isScreenshotMode, a.snipExpanded = false, false
	a.snipBitmap = nil
	a.ocrText, a.ocrPath, a.ocrError = "", "", ""
	a.ocrCompare, a.ocrExpanded = false, false
	a.mu.Unlock()

	win.SetBounds(mygo.Rectangle{X: x, Y: y, Width: int(w), Height: initH})
	win.SetAlwaysOnTop(cfg.AlwaysOnTop)
	if focus {
		win.Show()
		win.Focus()
	} else {
		win.ShowInactive()
	}
	win.Update(func() {})
	return text, true
}
