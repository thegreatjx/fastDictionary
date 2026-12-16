//go:build windows

package main

import (
	"sync/atomic"
	"unsafe"
)

var (
	procGetCursorInfo                = user32.NewProc("GetCursorInfo")
	procGetClipCursor                = user32.NewProc("GetClipCursor")
	procGetGUIThreadInfo             = user32.NewProc("GetGUIThreadInfo")
	procGetMonitorInfoW              = user32.NewProc("GetMonitorInfoW")
	procMonitorFromWindow            = user32.NewProc("MonitorFromWindow")
	procGetClientRect                = user32.NewProc("GetClientRect")
	procSHQueryUserNotificationState = shell32.NewProc("SHQueryUserNotificationState")
)

const (
	idcIBeam      = 32513
	cursorShowing = 0x00000001

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	wsCaption = 0x00C00000

	guiInMoveSize     = 0x0002
	guiInMenuMode     = 0x0004
	guiSystemMenuMode = 0x0008
	guiPopupMenuMode  = 0x0010

	monitorDefaultToNearest = 2
)

type cursorInfo struct {
	CbSize      uint32
	Flags       uint32
	HCursor     uintptr
	PtScreenPos winPoint
}

type guiThreadInfo struct {
	CbSize        uint32
	Flags         uint32
	HwndActive    uintptr
	HwndFocus     uintptr
	HwndCapture   uintptr
	HwndMenuOwner uintptr
	HwndMoveSize  uintptr
	HwndCaret     uintptr
	RcCaret       winRect
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
}

var cachedIBeamCursor atomic.Uintptr

func ibeamCursorHandle() uintptr {
	h, _, _ := procLoadCursorW.Call(0, idcIBeam)
	if h != 0 {
		cachedIBeamCursor.Store(h)
		return h
	}
	return cachedIBeamCursor.Load()
}

func currentCursorState() (visible bool, isIBeam bool) {
	var ci cursorInfo
	ci.CbSize = uint32(unsafe.Sizeof(ci))
	r, _, _ := procGetCursorInfo.Call(uintptr(unsafe.Pointer(&ci)))
	if r == 0 {
		return true, false
	}
	if ci.Flags&cursorShowing == 0 {
		return false, false
	}
	ibeam := ibeamCursorHandle()
	return true, ibeam != 0 && ci.HCursor == ibeam
}

func cursorIsIBeam() bool {
	visible, isIBeam := currentCursorState()
	return visible && isIBeam
}

func queryNotificationState() int32 {
	var state int32
	hr, _, _ := procSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&state)))
	if hr != 0 {
		return 0
	}
	return state
}

func cursorIsClipped() bool {
	var clip winRect
	r, _, _ := procGetClipCursor.Call(uintptr(unsafe.Pointer(&clip)))
	if r == 0 || clip.Right <= clip.Left || clip.Bottom <= clip.Top {
		return false
	}
	vx := getSystemMetricInt(smXVirtualScreen)
	vy := getSystemMetricInt(smYVirtualScreen)
	vw := getSystemMetricInt(smCXVirtualScreen)
	vh := getSystemMetricInt(smCYVirtualScreen)
	if vw <= 0 || vh <= 0 {
		return false
	}
	const slack = 2
	return clip.Left > vx+slack || clip.Top > vy+slack ||
		clip.Right < vx+vw-slack || clip.Bottom < vy+vh-slack
}

func getSystemMetricInt(index int) int32 {
	r, _, _ := procGetSystemMetrics.Call(uintptr(index))
	return int32(int(r))
}

func pointInRect(x, y int32, r winRect) bool {
	return x >= r.Left && x < r.Right && y >= r.Top && y < r.Bottom
}

func windowClientScreenRect(hwnd uintptr) (winRect, bool) {
	if hwnd == 0 {
		return winRect{}, false
	}
	var cr winRect
	if r, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr))); r == 0 {
		return winRect{}, false
	}
	if cr.Right <= cr.Left || cr.Bottom <= cr.Top {
		return winRect{}, false
	}
	var tl winPoint
	if r, _, _ := procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&tl))); r == 0 {
		return winRect{}, false
	}
	return winRect{
		Left:   tl.X,
		Top:    tl.Y,
		Right:  tl.X + (cr.Right - cr.Left),
		Bottom: tl.Y + (cr.Bottom - cr.Top),
	}, true
}

func probeSelectionEnv(g selectionGesture) selectionEnv {
	visible, _ := currentCursorState()
	env := selectionEnv{
		NotificationState: queryNotificationState(),
		CursorVisible:     visible,
		CursorClipped:     cursorIsClipped(),
		ClientContains:    true,
	}

	hwnd := g.HWND
	if hwnd == 0 {
		hwnd = foregroundWindow()
	}
	if hwnd == 0 {
		return env
	}

	style, _, _ := procGetWindowLongPtr.Call(hwnd, gwlStyle)
	env.WindowCaption = style&wsCaption == wsCaption

	var wr winRect
	if r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr))); r != 0 {
		mon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
		if mon != 0 {
			var mi monitorInfo
			mi.CbSize = uint32(unsafe.Sizeof(mi))
			if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
				mr := mi.RcMonitor
				if wr.Left <= mr.Left && wr.Top <= mr.Top && wr.Right >= mr.Right && wr.Bottom >= mr.Bottom {
					env.WindowFullscreen = true
				}
			}
		}
	}

	var pid uint32
	tid, _, _ := procGetWindowThread.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if tid != 0 {
		var gti guiThreadInfo
		gti.CbSize = uint32(unsafe.Sizeof(gti))
		if ok, _, _ := procGetGUIThreadInfo.Call(tid, uintptr(unsafe.Pointer(&gti))); ok != 0 {
			if gti.Flags&(guiInMoveSize|guiInMenuMode|guiSystemMenuMode|guiPopupMenuMode) != 0 {
				env.WindowMoveOrMenu = true
			}
		}
	}

	if g.Kind == gestureDrag {
		if clientRect, ok := windowClientScreenRect(hwnd); ok {
			env.HasClientRect = true
			env.ClientContains = pointInRect(g.X, g.Y, clientRect) ||
				((g.StartX != 0 || g.StartY != 0) && pointInRect(g.StartX, g.StartY, clientRect))
		}
	}

	return env
}
