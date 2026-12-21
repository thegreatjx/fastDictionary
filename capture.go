//go:build windows

package main

import (
	"errors"
	"log"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"golang.org/x/sys/windows"
)

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	shcore                 = windows.NewLazySystemDLL("shcore.dll")
	kernel32               = windows.NewLazySystemDLL("kernel32.dll")
	dwmapi                 = windows.NewLazySystemDLL("dwmapi.dll")
	procKeybdEvent         = user32.NewProc("keybd_event")
	procSendInput          = user32.NewProc("SendInput")
	procGetForegroundWnd   = user32.NewProc("GetForegroundWindow")
	procSetForegroundWnd   = user32.NewProc("SetForegroundWindow")
	procGetCursorPos       = user32.NewProc("GetCursorPos")
	procGetWindowThread    = user32.NewProc("GetWindowThreadProcessId")
	procGetClassNameW      = user32.NewProc("GetClassNameW")
	procOpenProcess        = kernel32.NewProc("OpenProcess")
	procQueryFullProcess   = kernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle        = kernel32.NewProc("CloseHandle")
	procGetAsyncKeyState   = user32.NewProc("GetAsyncKeyState")
	procGetWindowRect      = user32.NewProc("GetWindowRect")
	procIsWindowVisible    = user32.NewProc("IsWindowVisible")
	procIsIconic           = user32.NewProc("IsIconic")
	procGetWindowLongPtr   = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtr   = user32.NewProc("SetWindowLongPtrW")
	procSetWindowPos       = user32.NewProc("SetWindowPos")
	procGetWindow          = user32.NewProc("GetWindow")
	procMoveWindow         = user32.NewProc("MoveWindow")
	procMonitorFromPoint   = user32.NewProc("MonitorFromPoint")
	procClientToScreen     = user32.NewProc("ClientToScreen")
	procGetDpiForMonitor   = shcore.NewProc("GetDpiForMonitor")
	procDwmSetWindowAttr   = dwmapi.NewProc("DwmSetWindowAttribute")
	procGetCurrentPID      = kernel32.NewProc("GetCurrentProcessId")
	procGetModuleHandle    = kernel32.NewProc("GetModuleHandleW")
	procGetWindowTextW     = user32.NewProc("GetWindowTextW")
	procEnumWindows        = user32.NewProc("EnumWindows")
	procGetParent          = user32.NewProc("GetParent")
	procGetClipboardSeqNum = user32.NewProc("GetClipboardSequenceNumber")
)

const (
	vkShift        = 0x10
	vkControl      = 0x11
	vkMenu         = 0x12 // Alt
	vkLWin         = 0x5B
	vkRWin         = 0x5C
	vkLShift       = 0xA0
	vkRShift       = 0xA1
	vkLControl     = 0xA2
	vkRControl     = 0xA3
	vkLMenu        = 0xA4
	vkRMenu        = 0xA5
	vkC            = 0x43
	vkV            = 0x56
	keyeventfKeyUp = 0x0002
)

type winPoint struct{ X, Y int32 }

type winRect struct{ Left, Top, Right, Bottom int32 }

const (
	// GetWindowLongPtr 的 GWL_EXSTYLE / GWL_STYLE 是负偏移。
	gwlExStyle     = ^uintptr(19)
	gwlStyle       = ^uintptr(15)
	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExAppWindow  = 0x00040000
	wsExLayered    = 0x00080000
	wsExNoActivate = 0x08000000
	swpNoSize      = 0x0001
	swpNoMove      = 0x0002
)

func currentProcessID() uint32 {
	r, _, _ := procGetCurrentPID.Call()
	return uint32(r)
}

func cursorPoint() winPoint {
	var p winPoint
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}

func foregroundWindow() uintptr {
	h, _, _ := procGetForegroundWnd.Call()
	return h
}

func keybd(vk uintptr, up bool) {
	flags := uintptr(0)
	if up {
		flags = keyeventfKeyUp
	}
	procKeybdEvent.Call(vk, 0, flags, 0)
}

var modifierKeys = []uintptr{
	vkShift, vkControl, vkMenu, vkLWin, vkRWin,
	vkLShift, vkRShift, vkLControl, vkRControl, vkLMenu, vkRMenu,
}

func keyDown(vk uintptr) bool {
	s, _, _ := procGetAsyncKeyState.Call(vk)
	return int16(uint16(s)) < 0
}

func waitForModifiersReleased(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		busy := false
		for _, vk := range modifierKeys {
			if keyDown(vk) {
				busy = true
				break
			}
		}
		if !busy {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(4 * time.Millisecond)
	}
}

const (
	inputKeyboard          = 1
	maxClipboardBackupSize = 4 << 20
	maxClipboardFormatSize = 2 << 20
)

type winKeyboardInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type winInput struct {
	typ uint32
	_   uint32
	ki  winKeyboardInput
	_   [8]byte
}

func sendCtrlChord(vk uint16) {
	inputs := [4]winInput{
		{typ: inputKeyboard, ki: winKeyboardInput{wVk: vkControl}},
		{typ: inputKeyboard, ki: winKeyboardInput{wVk: vk}},
		{typ: inputKeyboard, ki: winKeyboardInput{wVk: vk, dwFlags: keyeventfKeyUp}},
		{typ: inputKeyboard, ki: winKeyboardInput{wVk: vkControl, dwFlags: keyeventfKeyUp}},
	}
	sent, _, _ := procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
	if sent != uintptr(len(inputs)) {
		keybd(vkControl, false)
		keybd(uintptr(vk), false)
		keybd(uintptr(vk), true)
		keybd(vkControl, true)
	}
}

func sendCtrlC() {
	sendCtrlChord(vkC)
}

func sendCtrlV() {
	sendCtrlChord(vkV)
}

func externalForegroundWindow() uintptr {
	h := foregroundWindow()
	if h == 0 || isOwnProcess(h) {
		return 0
	}
	return h
}

var replaceSelectionFunc = replaceSelectionInWindow

func replaceSelectionInWindow(hwnd uintptr, text string) bool {
	text = strings.TrimSpace(text)
	if hwnd == 0 || text == "" || isOwnProcess(hwnd) {
		return false
	}
	captureCopyMu.Lock()
	defer captureCopyMu.Unlock()

	tx := beginClipboardTransaction()
	defer tx.restore()

	r, _, _ := procSetForegroundWnd.Call(hwnd)
	if r == 0 {
		tx.cancel()
		return false
	}
	time.Sleep(45 * time.Millisecond)
	if foregroundWindow() != hwnd {
		tx.cancel()
		return false
	}
	if !copyWaitModifiers(250 * time.Millisecond) {
		tx.cancel()
		return false
	}
	mygo.Clipboard.WriteText(text)
	seqAfterWrite := clipboardSequenceNumber()
	sendCtrlV()
	time.Sleep(160 * time.Millisecond)
	if clipboardSequenceNumber() != seqAfterWrite {
		tx.cancel()
	}
	return true
}

func privateClipboardFormat(f transfer.Format) bool {
	s := string(f)
	return s == "DataObject" || s == "Ole Private Data" || strings.HasPrefix(s, "MyGo.Transfer.Length:")
}

func safeClipboardFormat(f transfer.Format) bool {
	if privateClipboardFormat(f) {
		return false
	}
	switch f {
	case transfer.Text, transfer.HTML, transfer.URIList, transfer.FileList, transfer.PNG, transfer.Markdown:
		return true
	}
	s := strings.ToLower(strings.TrimSpace(string(f)))
	return s == "text/rtf" || s == "rich text format" || s == "image/jpeg" || s == "image/bmp"
}

func snapshotClipboard() transfer.Data {
	available := mygo.Clipboard.Formats()
	if len(available) == 0 {
		return transfer.Data{}
	}
	selected := make([]transfer.Format, 0, len(available))
	for _, f := range available {
		if safeClipboardFormat(f) {
			selected = append(selected, f)
		}
	}
	if len(selected) == 0 {
		return transfer.Data{}
	}
	data, err := mygo.Clipboard.Read(selected...)
	if err != nil {
		return transfer.Data{}
	}
	return data
}

func restoreClipboard(snap transfer.Data, text string) {
	var items []transfer.Item
	totalBytes := 0
	for _, item := range snap.Items() {
		var reps []transfer.Representation
		for _, f := range item.Formats() {
			if privateClipboardFormat(f) {
				continue
			}
			if totalBytes >= maxClipboardBackupSize {
				break
			}
			b, err := item.Read(f)
			if err != nil || len(b) > maxClipboardFormatSize || totalBytes+len(b) > maxClipboardBackupSize {
				continue
			}
			totalBytes += len(b)
			reps = append(reps, transfer.Bytes(f, b))
		}
		if len(reps) > 0 {
			items = append(items, transfer.NewItem(reps...))
		}
	}
	if len(items) > 0 {
		if err := mygo.Clipboard.Write(transfer.New(items...)); err == nil {
			return
		}
	}
	if text != "" {
		mygo.Clipboard.WriteText(text)
	}
}

var (
	captureCopyMu     sync.Mutex
	copyWaitModifiers = waitForModifiersReleased
	copyForegroundApp = foregroundAppName
)

func clipboardSequenceNumber() uint32 {
	r, _, _ := procGetClipboardSeqNum.Call()
	return uint32(r)
}

func captureByCopy() string {
	captureCopyMu.Lock()
	defer captureCopyMu.Unlock()

	if fg := copyForegroundApp(); neverSimulateCopy(fg) {
		log.Printf("fastDictionary: copy capture refused for foreground=%q", fg)
		return ""
	}
	if isOwnProcess(foregroundWindow()) {
		return ""
	}
	// 快捷键触发时修饰键仍按住，必须等释放后再取选区。
	if !copyWaitModifiers(modifierReleaseTimeout) {
		log.Printf("fastDictionary: copy capture aborted: modifier key still held")
		return ""
	}

	tx := beginClipboardTransaction()
	defer tx.restore()

	seqBefore := clipboardSequenceNumber()
	sendCtrlC()

	deadline := time.Now().Add(clipboardPollTimeout)
	var got string
	var seqAfter uint32
	changed := false
	interval := 3 * time.Millisecond
	for time.Now().Before(deadline) {
		time.Sleep(interval)
		if curSeq := clipboardSequenceNumber(); curSeq != seqBefore {
			changed = true
			seqAfter = curSeq
			if t := mygo.Clipboard.ReadText(); t != "" {
				got = t
				seqAfter = clipboardSequenceNumber()
				break
			}
		}
		if interval < clipboardPollInterval {
			interval += 4 * time.Millisecond
			if interval > clipboardPollInterval {
				interval = clipboardPollInterval
			}
		}
	}
	if !changed || (seqAfter != 0 && clipboardSequenceNumber() != seqAfter) {
		tx.cancel()
		if !changed {
			return ""
		}
	}

	return strings.TrimSpace(got)
}

func (a *app) CaptureSelection() selection {
	tryUIA, allowCopy := parseCaptureStrategy(a.store.Get().SelectionCapture).capturePlan()
	fg := copyForegroundApp()
	copyTried := false
	if allowCopy && preferCopyCapture(fg) && !neverSimulateCopy(fg) {
		copyTried = true
		if txt := captureByCopy(); txt != "" {
			return selection{Text: txt}
		}
	}
	if tryUIA {
		s, passwordProtected := captureUIA()
		if passwordProtected {
			log.Printf("fastDictionary: capture path=uia foreground=%q refused=password", fg)
			return selection{}
		}
		if s.Text != "" {
			return s
		}
	}
	if !allowCopy || copyTried {
		return selection{}
	}
	if neverSimulateCopy(fg) {
		log.Printf("fastDictionary: capture path=uia-empty foreground=%q fallback=refused", fg)
		return selection{}
	}
	return selection{Text: captureByCopy()}
}

const (
	modifierReleaseTimeout = 600 * time.Millisecond
	clipboardPollTimeout   = 500 * time.Millisecond
	clipboardPollInterval  = 15 * time.Millisecond
)

const uiaTimeout = 300 * time.Millisecond

func captureUIA() (selection, bool) {
	s, err := SelectionUIA()
	if err != nil {
		return selection{}, errors.Is(err, ErrPasswordProtected)
	}
	s.Text = cleanCapturedSelectionText(s.Text)
	return s, false
}

func captureUIAWithHint(pt winPoint, usePt bool) (selection, bool, bool) {
	s, surfaceText, err := SelectionUIAWithHint(pt, usePt)
	if err != nil {
		return selection{}, surfaceText, errors.Is(err, ErrPasswordProtected)
	}
	s.Text = cleanCapturedSelectionText(s.Text)
	return s, surfaceText, false
}

var appsWhereDragIsNotSelection = map[string]bool{
	// 资源管理器里拖拽是选中文件，不是划词。
	"explorer.exe": true,
	"desktop.exe":  true,

	"pwsh.exe":                   true,
	"powershell.exe":             true,
	"windowsterminal.exe":        true,
	"wt.exe":                     true,
	"cmd.exe":                    true,
	"conhost.exe":                true,
	"openconsole.exe":            true,
	"bash.exe":                   true,
	"wsl.exe":                    true,
	"wslhost.exe":                true,
	"alacritty.exe":              true,
	"wezterm-gui.exe":            true,
	"wezterm.exe":                true,
	"mintty.exe":                 true,
	"conemu.exe":                 true,
	"conemu64.exe":               true,
	"tabby.exe":                  true,
	"hyper.exe":                  true,
	"kitty.exe":                  true,
	"fluentterminal.exe":         true,
	"windowsterminalpreview.exe": true,
}

func neverSimulateCopy(owner string) bool {
	name := strings.ToLower(strings.TrimSpace(owner))
	if name == "" {
		return false
	}
	return appsWhereDragIsNotSelection[name]
}

var appsPreferCopyOverUIA = map[string]bool{
	"chrome.exe":      true,
	"msedge.exe":      true,
	"brave.exe":       true,
	"vivaldi.exe":     true,
	"opera.exe":       true,
	"arc.exe":         true,
	"firefox.exe":     true,
	"zen.exe":         true,
	"waterfox.exe":    true,
	"librewolf.exe":   true,
	"360chrome.exe":   true,
	"360chromex.exe":  true,
	"qqbrowser.exe":   true,
	"quark.exe":       true,
	"centbrowser.exe": true,
}

func preferCopyCapture(owner string) bool {
	name := strings.ToLower(strings.TrimSpace(owner))
	if name == "" {
		return false
	}
	return appsPreferCopyOverUIA[name]
}

func (a *app) captureForGesture(owner string) selection {
	return a.captureForSelectionGesture(selectionGesture{Owner: owner, Kind: gestureDrag, SawIBeam: true})
}

func (a *app) captureForSelectionGesture(g selectionGesture) selection {
	if a.captureSelection != nil {
		return a.captureSelection()
	}
	owner := g.Owner
	strategy := parseCaptureStrategy(a.store.Get().SelectionCapture)
	tryUIA, allowCopy := strategy.capturePlan()
	copyTried := false
	if allowCopy && preferCopyCapture(owner) && !neverSimulateCopy(owner) {
		copyTried = true
		if txt := captureByCopy(); txt != "" {
			log.Printf("fastDictionary: capture path=copy-browser owner=%q got=%d chars", owner, len(txt))
			return selection{Text: txt}
		}
	}
	uiaTextSurface := false
	if tryUIA {
		var s selection
		var passwordProtected bool
		s, uiaTextSurface, passwordProtected = captureUIAWithHint(winPoint{X: g.X, Y: g.Y}, g.X != 0 || g.Y != 0)
		if passwordProtected {
			log.Printf("fastDictionary: capture path=uia owner=%q refused=password", owner)
			return selection{}
		}
		if s.Text != "" {
			log.Printf("fastDictionary: capture path=uia owner=%q bounds=%v", owner, s.Bounds)
			return s
		}
	}
	if !allowCopy || copyTried {
		log.Printf("fastDictionary: capture path=uia-empty owner=%q mode=%s", owner, strategy)
		return selection{}
	}
	if neverSimulateCopy(owner) {
		log.Printf("fastDictionary: capture path=uia-empty owner=%q fallback=refused", owner)
		return selection{}
	}
	if !shouldAllowCopyFallback(strategy, g, owner, uiaTextSurface) {
		log.Printf("fastDictionary: capture path=uia-empty owner=%q copy=refused(non-text ibeam=%v uiaText=%v)",
			owner, g.SawIBeam, uiaTextSurface)
		return selection{}
	}
	txt := captureByCopy()
	log.Printf("fastDictionary: capture path=copy owner=%q got=%d chars", owner, len(txt))
	return selection{Text: txt}
}

func foregroundAppName() string {
	return processNameOf(foregroundWindow())
}

func processNameOf(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	var pid uint32
	procGetWindowThread.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return ""
	}
	const processQueryLimitedInformation = 0x1000
	h, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer procCloseHandle.Call(h)
	buf := make([]uint16, 512)
	size := uint32(len(buf))
	if ok, _, _ := procQueryFullProcess.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); ok == 0 {
		return ""
	}
	full := syscall.UTF16ToString(buf)
	if i := strings.LastIndexAny(full, "\\/"); i >= 0 {
		full = full[i+1:]
	}
	return strings.ToLower(full)
}

var (
	procGetCurrentThread = kernel32.NewProc("GetCurrentThreadId")
)

func windowTitleOf(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	buf := make([]uint16, 512)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func windowClassName(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	buf := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

var (
	procWindowFromPoint = user32.NewProc("WindowFromPoint")
	procGetAncestor     = user32.NewProc("GetAncestor")
)

const gaRoot = 2

func windowAt(x, y int32) uintptr {
	pt := uintptr(uint32(x)) | uintptr(uint32(y))<<32
	h, _, _ := procWindowFromPoint.Call(pt)
	if h == 0 {
		return 0
	}
	if root, _, _ := procGetAncestor.Call(h, gaRoot); root != 0 {
		return root
	}
	return h
}

func isOwnProcess(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	var pid uint32
	procGetWindowThread.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid == currentProcessID()
}
