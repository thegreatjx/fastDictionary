//go:build windows

package main

import (
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

const snipOCRScale = 2

const maxOCRSide = 10000

// 遮罩透明度对齐 PowerToys 文字提取的 40%（Color.FromArgb(102, Color.Black)）。
const snipMaskAlpha = 102

var (
	procGetDC                  = user32.NewProc("GetDC")
	procReleaseDC              = user32.NewProc("ReleaseDC")
	procGetDesktopWindow       = user32.NewProc("GetDesktopWindow")
	procOpenInputDesktop       = user32.NewProc("OpenInputDesktop")
	procGetThreadDesktop       = user32.NewProc("GetThreadDesktop")
	procSetThreadDesktop       = user32.NewProc("SetThreadDesktop")
	procCloseDesktop           = user32.NewProc("CloseDesktop")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procGetSystemMetrics       = user32.NewProc("GetSystemMetrics")
	procCreateCompatibleDC     = gdi32Dll.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32Dll.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32Dll.NewProc("SelectObject")
	procBitBlt                 = gdi32Dll.NewProc("BitBlt")
	procGetDIBits              = gdi32Dll.NewProc("GetDIBits")
	procDeleteDC               = gdi32Dll.NewProc("DeleteDC")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procLoadCursorW            = user32.NewProc("LoadCursorW")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procShowWindow             = user32.NewProc("ShowWindow")
	procUpdateWindow           = user32.NewProc("UpdateWindow")
	procSetCapture             = user32.NewProc("SetCapture")
	procReleaseCapture         = user32.NewProc("ReleaseCapture")
	procBeginPaint             = user32.NewProc("BeginPaint")
	procEndPaint               = user32.NewProc("EndPaint")
	procInvalidateRect         = user32.NewProc("InvalidateRect")
	procFillRect               = user32.NewProc("FillRect")
	procFrameRect              = user32.NewProc("FrameRect")
	procDrawTextW              = user32.NewProc("DrawTextW")
	procCreateSolidBrush       = gdi32Dll.NewProc("CreateSolidBrush")
	procCreateFontW            = gdi32Dll.NewProc("CreateFontW")
	procSetTextColor           = gdi32Dll.NewProc("SetTextColor")
	procSetBkMode              = gdi32Dll.NewProc("SetBkMode")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")

	msimg32Dll     = windows.NewLazySystemDLL("msimg32.dll")
	procAlphaBlend = msimg32Dll.NewProc("AlphaBlend")
)

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     winRect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type msgW struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       winPoint
	LPrivate uint32
}

func captureScreenArea(x, y, w, h int32) (*image.RGBA, error) {
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("invalid capture size %dx%d", w, h)
	}
	runtime.LockOSThread()
	restored := true
	defer func() {
		if restored {
			runtime.UnlockOSThread()
		}
	}()

	origDesk, _, _ := procGetThreadDesktop.Call(currentThreadID())
	hInputDesk, _, _ := procOpenInputDesktop.Call(0, 0, 0x01FF)
	if hInputDesk != 0 {
		if r, _, _ := procSetThreadDesktop.Call(hInputDesk); r != 0 {
			restored = false
			defer func() {
				if origDesk != 0 {
					if ok, _, _ := procSetThreadDesktop.Call(origDesk); ok != 0 {
						restored = true
					}
				}
				procCloseDesktop.Call(hInputDesk)
			}()
		} else {
			procCloseDesktop.Call(hInputDesk)
		}
	}

	hwndDesk, _, _ := procGetDesktopWindow.Call()
	hdcScreen, _, _ := procGetDC.Call(hwndDesk)
	if hdcScreen == 0 {
		hwndDesk = 0
		hdcScreen, _, _ = procGetDC.Call(0)
	}
	if hdcScreen == 0 {
		return nil, fmt.Errorf("GetDC failed")
	}
	defer procReleaseDC.Call(hwndDesk, hdcScreen)

	hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(hdcMem)

	hbm, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, uintptr(w), uintptr(h))
	if hbm == 0 {
		return nil, fmt.Errorf("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(hbm)

	oldBmp, _, _ := procSelectObject.Call(hdcMem, hbm)

	const srccopy = 0x00CC0020
	rBlt, _, errBlt := procBitBlt.Call(hdcMem, 0, 0, uintptr(w), uintptr(h), hdcScreen, uintptr(x), uintptr(y), srccopy)
	if rBlt == 0 {
		procSelectObject.Call(hdcMem, oldBmp)
		return nil, fmt.Errorf("BitBlt failed: %v", errBlt)
	}

	procSelectObject.Call(hdcMem, oldBmp)

	bih := bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       w,
		BiHeight:      -h,
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: 0,
	}

	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	scanlines, _, errDIB := procGetDIBits.Call(
		hdcMem, hbm, 0, uintptr(h),
		uintptr(unsafe.Pointer(&img.Pix[0])),
		uintptr(unsafe.Pointer(&bih)),
		0,
	)
	if scanlines == 0 {
		return nil, fmt.Errorf("GetDIBits failed: %v", errDIB)
	}

	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+2] = img.Pix[i+2], img.Pix[i]
		img.Pix[i+3] = 255
	}

	return img, nil
}

type snipSession struct {
	hwnd           uintptr
	vx, vy, vw, vh int32
	hdcMem         uintptr
	hbm            uintptr
	oldBmp         uintptr
	hdcDark        uintptr
	hbmDark        uintptr
	oldDarkBmp     uintptr
	hdcBuf         uintptr
	hbmBuf         uintptr
	oldBufBmp      uintptr
	selecting      bool
	startX, startY int32
	curX, curY     int32
	cropDone       bool
	cropRect       winRect
	accentCOLORREF uintptr
	pillBgCOLORREF uintptr
	pillFgCOLORREF uintptr
	onSuccess      func(cropRect winRect, imgPath string)
	onError        func(err error)
}

func uiColorToCOLORREF(c ui.Color) uintptr {
	return uintptr(uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16)
}

func currentSnipThemeColors() (accent, pillBg, pillFg uintptr) {
	ac := defaultAccent()
	if st := getActiveStore(); st != nil {
		ac = accentForTheme(st.Get().AccentTheme)
	}
	at := newAppTheme(ac)
	return uiColorToCOLORREF(at.Accent), uiColorToCOLORREF(at.Text), uiColorToCOLORREF(at.Surface)
}

func drawSnipLabelPill(hdc uintptr, x, y int32, text string, bgColor, fgColor uintptr) {
	u16, err := syscall.UTF16FromString(text)
	if err != nil || len(u16) <= 1 {
		return
	}
	face, _ := syscall.UTF16PtrFromString("Microsoft YaHei UI")
	font, _, _ := procCreateFontW.Call(
		uintptr(^uint32(14)+1), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(face)),
	)
	var oldFont uintptr
	if font != 0 {
		oldFont, _, _ = procSelectObject.Call(hdc, font)
		defer func() {
			procSelectObject.Call(hdc, oldFont)
			procDeleteObject.Call(font)
		}()
	}
	const (
		dtCalcRect   = 0x0400
		dtSingleLine = 0x0020
		dtCenter     = 0x0001
		dtVCenter    = 0x0004
	)
	rc := winRect{}
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&rc)), dtCalcRect|dtSingleLine)
	padX, padY := int32(10), int32(5)
	pillW := rc.Right - rc.Left + padX*2
	pillH := rc.Bottom - rc.Top + padY*2
	pill := winRect{Left: x, Top: y, Right: x + pillW, Bottom: y + pillH}
	bgBrush, _, _ := procCreateSolidBrush.Call(bgColor)
	if bgBrush != 0 {
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&pill)), bgBrush)
		procDeleteObject.Call(bgBrush)
	}
	procSetBkMode.Call(hdc, 1)
	procSetTextColor.Call(hdc, fgColor)
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&pill)), dtSingleLine|dtCenter|dtVCenter)
}

var (
	// 同时只能有一个截图 overlay。
	currentSnip   *snipSession
	snipMu        sync.Mutex
	snipClassOnce sync.Once
	snipAtom      uintptr
)

func beginSnipSessionLocked(s *snipSession) bool {
	if currentSnip != nil {
		return false
	}
	currentSnip = s
	return true
}

func endSnipSessionLocked(s *snipSession) {
	if currentSnip == s {
		currentSnip = nil
	}
}

func registerSnipClass() {
	snipClassOnce.Do(func() {
		className, _ := syscall.UTF16PtrFromString("FastDictSnipOverlay")
		cursor, _, _ := procLoadCursorW.Call(0, uintptr(32515))
		wndProc := syscall.NewCallback(snipWndProc)

		wc := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			Style:         3,
			LpfnWndProc:   wndProc,
			HCursor:       cursor,
			LpszClassName: className,
		}
		atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		snipAtom = atom
	})
}

func minI32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

func maxI32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func clampI32(v, lo, hi int32) int32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampSnipPoint(x, y, vw, vh int32) (int32, int32) {
	if vw < 0 {
		vw = 0
	}
	if vh < 0 {
		vh = 0
	}
	return clampI32(x, 0, vw), clampI32(y, 0, vh)
}

func normalizeSnipRect(vx, vy, vw, vh, startX, startY, curX, curY int32) (winRect, bool) {
	sx, sy := clampSnipPoint(startX, startY, vw, vh)
	cx, cy := clampSnipPoint(curX, curY, vw, vh)
	x1, x2 := minI32(sx, cx), maxI32(sx, cx)
	y1, y2 := minI32(sy, cy), maxI32(sy, cy)
	if x2-x1 < 10 || y2-y1 < 10 {
		return winRect{}, false
	}
	return winRect{
		Left:   vx + x1,
		Top:    vy + y1,
		Right:  vx + x2,
		Bottom: vy + y2,
	}, true
}

var snipFileSeq atomic.Uint64

func writeSnipPNGNamed(cacheDir, outName string, img image.Image) (string, error) {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", err
	}
	outPath := filepath.Join(cacheDir, outName)
	f, err := os.CreateTemp(cacheDir, "snip-*.png.tmp")
	if err != nil {
		return "", err
	}
	tmpPath := f.Name()
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(f, img); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return outPath, nil
}

func writeSnipPNGAtomically(cacheDir string, img image.Image) (string, error) {
	return writeSnipPNGNamed(cacheDir, "snip.png", img)
}

func writeUniqueSnipPNG(cacheDir string, img image.Image) (string, error) {
	outName := fmt.Sprintf("snip-%d-%d.png", time.Now().UnixNano(), snipFileSeq.Add(1))
	outPath, err := writeSnipPNGNamed(cacheDir, outName, img)
	if err != nil {
		return "", err
	}
	pruneOldSnipFiles(cacheDir, outName)
	return outPath, nil
}

func pruneOldSnipFiles(cacheDir, keepName string) {
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-10 * time.Minute)
	for _, e := range entries {
		name := e.Name()
		if name == keepName || !strings.HasPrefix(name, "snip-") || !strings.HasSuffix(name, ".png") {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(cacheDir, name))
		}
	}
}

func closeActiveSnipOverlay() {
	snipMu.Lock()
	var hwnd uintptr
	if currentSnip != nil {
		hwnd = currentSnip.hwnd
	}
	snipMu.Unlock()
	if hwnd != 0 {
		const wmClose = 0x0010
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
}

func snipWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	snipMu.Lock()
	s := currentSnip
	snipMu.Unlock()

	switch msg {
	case 0x0201:
		if s != nil {
			s.selecting = true
			s.startX, s.startY = clampSnipPoint(int32(int16(lParam&0xFFFF)), int32(int16((lParam>>16)&0xFFFF)), s.vw, s.vh)
			s.curX = s.startX
			s.curY = s.startY
			procSetCapture.Call(hwnd)
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}

	case 0x0200:
		if s != nil && s.selecting {
			s.curX, s.curY = clampSnipPoint(int32(int16(lParam&0xFFFF)), int32(int16((lParam>>16)&0xFFFF)), s.vw, s.vh)
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}

	case 0x0202:
		if s != nil && s.selecting {
			s.selecting = false
			procReleaseCapture.Call()
			if rect, ok := normalizeSnipRect(s.vx, s.vy, s.vw, s.vh, s.startX, s.startY, s.curX, s.curY); ok {
				s.cropDone = true
				s.cropRect = rect
			}
			procDestroyWindow.Call(hwnd)
			return 0
		}

	case 0x0215:
		if s != nil && s.selecting {
			s.selecting = false
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0

	case 0x0204, 0x0205:
		if s != nil && s.selecting {
			s.selecting = false
			procReleaseCapture.Call()
		}
		procDestroyWindow.Call(hwnd)
		return 0

	case 0x0100:
		if wParam == 0x1B {
			if s != nil && s.selecting {
				s.selecting = false
				procReleaseCapture.Call()
			}
			procDestroyWindow.Call(hwnd)
			return 0
		}
		if wParam == 0x0D && s != nil && s.selecting {
			s.selecting = false
			procReleaseCapture.Call()
			if rect, ok := normalizeSnipRect(s.vx, s.vy, s.vw, s.vh, s.startX, s.startY, s.curX, s.curY); ok {
				s.cropDone = true
				s.cropRect = rect
			}
			procDestroyWindow.Call(hwnd)
			return 0
		}

	case 0x0014:
		return 1

	case 0x000F:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			if s != nil {
				const srccopy = 0x00CC0020
				target := hdc
				if s.hdcBuf != 0 {
					target = s.hdcBuf
				}
				procBitBlt.Call(target, 0, 0, uintptr(s.vw), uintptr(s.vh), s.hdcMem, 0, 0, srccopy)

				blendDim := func(x, y, w, h int32, alpha byte) {
					if s.hdcDark == 0 || w <= 0 || h <= 0 {
						return
					}
					blendVal := uint32(0) | (uint32(alpha) << 16)
					procAlphaBlend.Call(
						target, uintptr(x), uintptr(y), uintptr(w), uintptr(h),
						s.hdcDark, 0, 0, 1, 1,
						uintptr(blendVal),
					)
				}

				if s.selecting {
					x1 := minI32(s.startX, s.curX)
					x2 := maxI32(s.startX, s.curX)
					y1 := minI32(s.startY, s.curY)
					y2 := maxI32(s.startY, s.curY)

					blendDim(0, 0, s.vw, y1, snipMaskAlpha)
					blendDim(0, y2, s.vw, s.vh-y2, snipMaskAlpha)
					blendDim(0, y1, x1, y2-y1, snipMaskAlpha)
					blendDim(x2, y1, s.vw-x2, y2-y1, snipMaskAlpha)

					accentColor, pillBg, pillFg := s.accentCOLORREF, s.pillBgCOLORREF, s.pillFgCOLORREF
					if accentColor == 0 || pillBg == 0 || pillFg == 0 {
						defAccent, defBg, defFg := currentSnipThemeColors()
						if accentColor == 0 {
							accentColor = defAccent
						}
						if pillBg == 0 {
							pillBg = defBg
						}
						if pillFg == 0 {
							pillFg = defFg
						}
					}
					accentBrush, _, _ := procCreateSolidBrush.Call(accentColor)
					rSel := winRect{x1, y1, x2, y2}
					procFrameRect.Call(target, uintptr(unsafe.Pointer(&rSel)), accentBrush)
					rSelInner := winRect{x1 + 1, y1 + 1, x2 - 1, y2 - 1}
					procFrameRect.Call(target, uintptr(unsafe.Pointer(&rSelInner)), accentBrush)
					procDeleteObject.Call(accentBrush)

					hint := fmt.Sprintf("%d × %d · Esc 取消 · Enter 确认", x2-x1, y2-y1)
					hintY := y1 - 30
					if hintY < 8 {
						hintY = y2 + 8
					}
					hintX := x1
					if hintX < 8 {
						hintX = 8
					}
					drawSnipLabelPill(target, hintX, hintY, hint, pillBg, pillFg)
				} else {
					blendDim(0, 0, s.vw, s.vh, snipMaskAlpha)
					pillBg, pillFg := s.pillBgCOLORREF, s.pillFgCOLORREF
					if pillBg == 0 || pillFg == 0 {
						_, pillBg, pillFg = currentSnipThemeColors()
					}
					hintX := s.vw/2 - 140
					if hintX < 16 {
						hintX = 16
					}
					drawSnipLabelPill(target, hintX, 24, "拖拽框选文字 · 右键或 Esc 取消", pillBg, pillFg)
				}

				if target != hdc {
					procBitBlt.Call(hdc, 0, 0, uintptr(s.vw), uintptr(s.vh), target, 0, 0, srccopy)
				}
			}
			return 0
		}

	case 0x0002:
		procPostQuitMessage.Call(0)
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func snipCacheDir() (string, error) {
	if dir, err := mygo.App.Path(mygo.PathCache); err == nil && dir != "" {
		return dir, nil
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, appName, "cache"), nil
	}
	return "", fmt.Errorf("no cache directory available")
}

func StartNativeSnip(onSuccess func(cropRect winRect, imgPath string), onError func(err error)) {
	accentCol, pillBg, pillFg := currentSnipThemeColors()
	session := &snipSession{
		accentCOLORREF: accentCol,
		pillBgCOLORREF: pillBg,
		pillFgCOLORREF: pillFg,
		onSuccess:      onSuccess,
		onError:        onError,
	}
	snipMu.Lock()
	if !beginSnipSessionLocked(session) {
		snipMu.Unlock()
		log.Println("fastDictionary: a screen snip is already in progress")
		if onError != nil {
			onError(fmt.Errorf("截图正在进行中，请先完成或按 Esc 取消当前截图"))
		}
		return
	}
	snipMu.Unlock()

	go func() {
		defer recoverLog("snip.go:StartNativeSnip")
		defer func() {
			snipMu.Lock()
			endSnipSessionLocked(session)
			snipMu.Unlock()
		}()

		runtime.LockOSThread()
		restored := true
		defer func() {
			if restored {
				runtime.UnlockOSThread()
			}
		}()

		origDesk, _, _ := procGetThreadDesktop.Call(currentThreadID())
		hInputDesk, _, _ := procOpenInputDesktop.Call(0, 0, 0x01FF)
		if hInputDesk != 0 {
			if r, _, _ := procSetThreadDesktop.Call(hInputDesk); r != 0 {
				restored = false
				defer func() {
					if origDesk != 0 {
						if ok, _, _ := procSetThreadDesktop.Call(origDesk); ok != 0 {
							restored = true
						}
					}
					procCloseDesktop.Call(hInputDesk)
				}()
			} else {
				procCloseDesktop.Call(hInputDesk)
			}
		}

		registerSnipClass()

		vx, _, _ := procGetSystemMetrics.Call(76)
		vy, _, _ := procGetSystemMetrics.Call(77)
		vw, _, _ := procGetSystemMetrics.Call(78)
		vh, _, _ := procGetSystemMetrics.Call(79)
		if vw == 0 || vh == 0 {
			vw, _, _ = procGetSystemMetrics.Call(0)
			vh, _, _ = procGetSystemMetrics.Call(1)
		}

		reportErr := func(err error) {
			if onError != nil {
				onError(err)
			}
		}

		hwndDesk, _, _ := procGetDesktopWindow.Call()
		hdcScreen, _, _ := procGetDC.Call(hwndDesk)
		if hdcScreen == 0 {
			hwndDesk = 0
			hdcScreen, _, _ = procGetDC.Call(0)
		}
		if hdcScreen == 0 {
			log.Println("fastDictionary: failed to get screen DC")
			reportErr(fmt.Errorf("failed to get screen DC"))
			return
		}
		defer procReleaseDC.Call(hwndDesk, hdcScreen)

		hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
		if hdcMem == 0 {
			log.Println("fastDictionary: failed to create compatible DC")
			reportErr(fmt.Errorf("failed to create compatible DC"))
			return
		}
		defer procDeleteDC.Call(hdcMem)

		hbm, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, vw, vh)
		if hbm == 0 {
			log.Println("fastDictionary: failed to create compatible bitmap")
			reportErr(fmt.Errorf("failed to create compatible bitmap"))
			return
		}
		defer procDeleteObject.Call(hbm)

		oldBmp, _, _ := procSelectObject.Call(hdcMem, hbm)
		defer procSelectObject.Call(hdcMem, oldBmp)

		const srccopy = 0x00CC0020
		rBlt, _, errBlt := procBitBlt.Call(hdcMem, 0, 0, vw, vh, hdcScreen, vx, vy, srccopy)
		if rBlt == 0 {
			log.Printf("fastDictionary: BitBlt screen capture failed: %v", errBlt)
			reportErr(fmt.Errorf("BitBlt screen capture failed: %v", errBlt))
			return
		}

		hdcDark, _, _ := procCreateCompatibleDC.Call(hdcScreen)
		hbmDark, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, 1, 1)
		var oldDarkBmp uintptr
		if hdcDark != 0 && hbmDark != 0 {
			oldDarkBmp, _, _ = procSelectObject.Call(hdcDark, hbmDark)
			blackBrush, _, _ := procCreateSolidBrush.Call(0)
			if blackBrush != 0 {
				pixelRect := winRect{Left: 0, Top: 0, Right: 1, Bottom: 1}
				procFillRect.Call(hdcDark, uintptr(unsafe.Pointer(&pixelRect)), blackBrush)
				procDeleteObject.Call(blackBrush)
			}
			defer procDeleteDC.Call(hdcDark)
			defer procDeleteObject.Call(hbmDark)
			defer procSelectObject.Call(hdcDark, oldDarkBmp)
		} else {
			if hbmDark != 0 {
				procDeleteObject.Call(hbmDark)
			}
			if hdcDark != 0 {
				procDeleteDC.Call(hdcDark)
			}
			hdcDark, hbmDark = 0, 0
		}

		hdcBuf, _, _ := procCreateCompatibleDC.Call(hdcScreen)
		hbmBuf, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, uintptr(vw), uintptr(vh))
		var oldBufBmp uintptr
		if hdcBuf != 0 && hbmBuf != 0 {
			oldBufBmp, _, _ = procSelectObject.Call(hdcBuf, hbmBuf)
			defer procDeleteDC.Call(hdcBuf)
			defer procDeleteObject.Call(hbmBuf)
			defer procSelectObject.Call(hdcBuf, oldBufBmp)
		} else {
			if hbmBuf != 0 {
				procDeleteObject.Call(hbmBuf)
			}
			if hdcBuf != 0 {
				procDeleteDC.Call(hdcBuf)
			}
			hdcBuf, hbmBuf = 0, 0
		}

		snipMu.Lock()
		session.vx = int32(vx)
		session.vy = int32(vy)
		session.vw = int32(vw)
		session.vh = int32(vh)
		session.hdcMem = hdcMem
		session.hbm = hbm
		session.oldBmp = oldBmp
		session.hdcDark = hdcDark
		session.hbmDark = hbmDark
		session.hdcBuf = hdcBuf
		session.hbmBuf = hbmBuf
		session.oldBufBmp = oldBufBmp
		session.oldDarkBmp = oldDarkBmp
		snipMu.Unlock()

		className, _ := syscall.UTF16PtrFromString("FastDictSnipOverlay")
		const (
			wsPopup        = 0x80000000
			wsVisible      = 0x10000000
			wsExTopmost    = 0x00000008
			wsExToolWindow = 0x00000080
		)

		hwnd, _, _ := procCreateWindowExW.Call(
			wsExTopmost|wsExToolWindow,
			uintptr(unsafe.Pointer(className)),
			0,
			wsPopup|wsVisible,
			vx, vy, vw, vh,
			0, 0, 0, 0,
		)

		if hwnd == 0 {
			log.Println("fastDictionary: cannot create snip overlay window")
			reportErr(fmt.Errorf("cannot create snip overlay window"))
			return
		}

		snipMu.Lock()
		session.hwnd = hwnd
		snipMu.Unlock()

		procShowWindow.Call(hwnd, 5)
		procUpdateWindow.Call(hwnd)

		var msg msgW
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}

		snipMu.Lock()
		session.hwnd = 0
		s := session
		snipMu.Unlock()

		if s != nil && s.cropDone {
			cropW := s.cropRect.Right - s.cropRect.Left
			cropH := s.cropRect.Bottom - s.cropRect.Top
			srcX := s.cropRect.Left - s.vx
			srcY := s.cropRect.Top - s.vy

			cropHdc, _, _ := procCreateCompatibleDC.Call(hdcScreen)
			if cropHdc == 0 {
				err := fmt.Errorf("failed to create crop DC")
				log.Printf("fastDictionary: %v", err)
				reportErr(err)
				return
			}
			cropHbm, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, uintptr(cropW), uintptr(cropH))
			if cropHbm == 0 {
				procDeleteDC.Call(cropHdc)
				err := fmt.Errorf("failed to create crop bitmap")
				log.Printf("fastDictionary: %v", err)
				reportErr(err)
				return
			}
			oldCropBmp, _, _ := procSelectObject.Call(cropHdc, cropHbm)

			rCropBlt, _, errCropBlt := procBitBlt.Call(cropHdc, 0, 0, uintptr(cropW), uintptr(cropH), s.hdcMem, uintptr(srcX), uintptr(srcY), srccopy)
			procSelectObject.Call(cropHdc, oldCropBmp)
			if rCropBlt == 0 {
				procDeleteDC.Call(cropHdc)
				procDeleteObject.Call(cropHbm)
				err := fmt.Errorf("crop BitBlt failed: %v", errCropBlt)
				log.Printf("fastDictionary: %v", err)
				reportErr(err)
				return
			}

			bih := bitmapInfoHeader{
				BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
				BiWidth:       cropW,
				BiHeight:      -cropH,
				BiPlanes:      1,
				BiBitCount:    32,
				BiCompression: 0,
			}
			cropImg := image.NewRGBA(image.Rect(0, 0, int(cropW), int(cropH)))
			scanlines, _, errDIB := procGetDIBits.Call(
				cropHdc, cropHbm, 0, uintptr(cropH),
				uintptr(unsafe.Pointer(&cropImg.Pix[0])),
				uintptr(unsafe.Pointer(&bih)),
				0,
			)

			procDeleteDC.Call(cropHdc)
			procDeleteObject.Call(cropHbm)
			if scanlines == 0 {
				err := fmt.Errorf("crop GetDIBits failed: %v", errDIB)
				log.Printf("fastDictionary: %v", err)
				reportErr(err)
				return
			}

			for i := 0; i < len(cropImg.Pix); i += 4 {
				cropImg.Pix[i], cropImg.Pix[i+2] = cropImg.Pix[i+2], cropImg.Pix[i]
				cropImg.Pix[i+3] = 255
			}

			cacheDir, dirErr := snipCacheDir()
			if dirErr != nil {
				log.Printf("fastDictionary: snip cache dir: %v", dirErr)
				reportErr(dirErr)
				return
			}
			outPath, saveErr := writeUniqueSnipPNG(cacheDir, cropImg)
			if saveErr != nil {
				log.Printf("fastDictionary: snip save: %v", saveErr)
				reportErr(saveErr)
				return
			}
			if s.onSuccess != nil {
				s.onSuccess(s.cropRect, outPath)
			}
		}
	}()
}
