//go:build !windows

package main

import (
	"context"
	"errors"
	"image"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

type winPoint struct{ X, Y int32 }

type winRect struct{ Left, Top, Right, Bottom int32 }

type uiaRect struct{ Left, Top, Right, Bottom float64 }

type selection struct {
	Text   string
	Rect   uiaRect
	Bounds bool
}

type selState struct {
	win   *mygo.Window
	text  string
	x, y  int
	shown bool
	gen   uint64
}

type chipTipState struct {
	mu       sync.Mutex
	win      *mygo.Window
	shown    bool
	hiddenAt time.Time
}

type geomDisplay struct {
	Bounds      mygo.Rectangle
	WorkArea    mygo.Rectangle
	ScaleFactor float64
	Primary     bool
}

const (
	snipOCRScale   = 2
	maxOCRSide     = 10000
	chipButtonSize = 28
	chipPadV       = 3
	chipPadH       = 4
	chipRowGap     = 2
	chipTipDelay   = 160 * time.Millisecond
	chipTipWarm    = 400 * time.Millisecond
)

var (
	replaceSelectionFunc = func(hwnd uintptr, text string) bool { return false }
	OnSelectionGesture   func(g selectionGesture)
	OnMouseDown          func(x, y int32)
	OnMouseWheel         func(x, y int32)
	OnMouseMove          func(x, y int32)
	OnKeyDown            func(vk uint32)
)

func externalForegroundWindow() uintptr                { return 0 }
func snapshotClipboard() transfer.Data                 { return transfer.Data{} }
func restoreClipboard(snap transfer.Data, text string) {}
func foregroundAppName() string                        { return "" }
func currentProcessElevated() bool                     { return false }
func foregroundProcessElevated() bool                  { return false }
func elevationNotice(app string, blocked, selfElevated bool) string {
	return ""
}
func relaunchElevated() error                            { return errors.New("unsupported on this platform") }
func elevatedTakeoverRequested() bool                    { return false }
func removeHooks()                                       {}
func stopHookThread()                                    {}
func closeActiveSnipOverlay()                            {}
func closeUIA()                                          {}
func hookStats() (events, downs, ups, drags, own uint64) { return 0, 0, 0, 0, 0 }
func hookPolicyRejects() (uint64, string)                { return 0, "" }
func hookOwnRejects() (title, class string)              { return "", "" }
func postHookCommand(fn func()) error                    { return nil }
func runOnMainThread()                                   {}
func physicalToDIPIn(displays []geomDisplay, primary geomDisplay, px, py int32) (int, int) {
	return int(px), int(py)
}
func workAreaAt(displays []geomDisplay, primary geomDisplay, x, y int) mygo.Rectangle {
	return primary.WorkArea
}
func displayGeom() []geomDisplay                     { return nil }
func primaryGeom(displays []geomDisplay) geomDisplay { return geomDisplay{} }
func snipCacheDir() (string, error) {
	return "", errors.New("native snip is not supported on this platform")
}
func neverSimulateCopy(owner string) bool { return false }
func preferCopyCapture(owner string) bool { return false }
func StartNativeSnip(onSuccess func(cropRect winRect, imgPath string), onError func(err error)) {
	if onError != nil {
		onError(errors.New("native snip is not supported on this platform"))
	}
}
func closeIndraOCR()      {}
func closeIndraOCRAsync() {}
func indraRecognize(ctx context.Context, img image.Image) (string, error) {
	return "", errors.New("local OCR is not available on this platform")
}
func indraAvailable() bool { return false }

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (a *app) CaptureSelection() selection { return selection{} }
func (a *app) captureForSelectionGesture(g selectionGesture) selection {
	return selection{}
}
func probeSelectionEnv(g selectionGesture) selectionEnv {
	return selectionEnv{CursorVisible: true, ClientContains: true}
}
func (a *app) hideSelIcon()                              {}
func (a *app) closeChipTip()                             {}
func (a *app) applySelectionMode()                       {}
func (a *app) onSelectionGesture(g selectionGesture)     {}
func (a *app) onGlobalMouseDown(px, py int32)            {}
func (a *app) onGlobalMouseWheel(px, py int32)           {}
func (a *app) onChipPointer(px, py int32)                {}
func (a *app) onGlobalKeyDown(vk uint32)                 {}
func (a *app) showSelIcon(px, py int32, text string)     {}
func (a *app) logChipState()                             {}
func (a *app) raiseChipTip(label string, anchor ui.Rect) {}
func (a *app) logChipTipState()                          {}
func (a *app) toggleMoreFlyout()                         {}
