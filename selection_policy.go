package main

import (
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	minSelectionDrag = 16

	minSelectionDragDuration = 75 * time.Millisecond

	shortSelectionRunes = 1

	shortSelectionNeedsWordRunes = 3

	gestureCooldown = 300 * time.Millisecond

	sameSpotCooldown = time.Second
	sameSpotRadius   = 8

	typingGrace = 350 * time.Millisecond
)

type selectionGesture struct {
	X, Y      int32
	StartX    int32
	StartY    int32
	DPI       int
	HWND      uintptr
	Owner     string
	Kind      gestureKind
	SawIBeam  bool
	PressedAt time.Time
	LastKey   time.Time
	Epoch     uint64
}

type selectionEnv struct {
	NotificationState int32
	CursorVisible     bool
	CursorClipped     bool
	WindowFullscreen  bool
	WindowCaption     bool
	WindowMoveOrMenu  bool
	HasClientRect     bool
	ClientContains    bool
}

const (
	qunsNotPresent           int32 = 1
	qunsBusy                 int32 = 2
	qunsRunningD3DFullScreen int32 = 3
	qunsPresentationMode     int32 = 4
)

func selectionEnvProblem(g selectionGesture, env selectionEnv) string {
	switch env.NotificationState {
	case qunsRunningD3DFullScreen:
		return "env:d3d-fullscreen"
	case qunsBusy:
		if env.WindowFullscreen || !g.SawIBeam {
			return "env:fullscreen-busy"
		}
	case qunsPresentationMode:
		return "env:presentation-mode"
	case qunsNotPresent:
		return "env:screen-locked"
	}
	if !env.CursorVisible {
		return "env:cursor-hidden"
	}
	if env.CursorClipped {
		return "env:cursor-clipped"
	}
	if env.WindowMoveOrMenu {
		return "env:move-or-menu"
	}
	if env.WindowFullscreen && !env.WindowCaption && !preferCopyCapture(g.Owner) && !g.SawIBeam {
		return "env:borderless-fullscreen"
	}
	if g.Kind == gestureDrag && env.HasClientRect && !env.ClientContains {
		return "env:non-client-drag"
	}
	return ""
}

func shouldAllowCopyFallback(strategy captureStrategy, g selectionGesture, owner string, uiaTextSurface bool) bool {
	if neverSimulateCopy(owner) {
		return false
	}
	if strategy == captureUIAOnly {
		return false
	}
	if strategy == captureCopyOnly {
		return true
	}
	if g.Kind == gestureKeyboard || g.SawIBeam || uiaTextSurface || preferCopyCapture(owner) {
		return true
	}
	return false
}

func typingSuppresses(g selectionGesture) bool {
	if g.Kind != gestureDrag {
		return false
	}
	if g.LastKey.IsZero() {
		return false
	}
	if g.PressedAt.IsZero() {
		return false
	}
	since := g.PressedAt.Sub(g.LastKey)
	if since < 0 {
		return false
	}
	return since < typingGrace
}

type gestureKind int

const (
	gestureDrag gestureKind = iota
	gestureDoubleClick
	gestureKeyboard
	gestureTripleClick
)

func (k gestureKind) String() string {
	switch k {
	case gestureDoubleClick:
		return "double-click"
	case gestureTripleClick:
		return "triple-click"
	case gestureKeyboard:
		return "keyboard"
	default:
		return "drag"
	}
}

func minDragPixelsForDPI(dpi int) int {
	if dpi <= 96 {
		return minSelectionDrag
	}
	return (minSelectionDrag*dpi + 48) / 96
}

func dragIsSelection(start, end winPoint, held time.Duration) (bool, string) {
	return dragIsSelectionAt(start, end, held, 96)
}

func dragIsSelectionAt(start, end winPoint, held time.Duration, dpi int) (bool, string) {
	floor := minDragPixelsForDPI(dpi)
	dx := int(end.X - start.X)
	dy := int(end.Y - start.Y)
	if dx*dx+dy*dy < floor*floor {
		return false, "drag too short"
	}
	if held > 0 && held < minSelectionDragDuration {
		return false, "drag too fast"
	}
	return true, ""
}

func selectionTextProblem(text string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "empty"
	}
	runes := []rune(trimmed)
	switch {
	case len(runes) <= shortSelectionRunes:
		if len(runes) == 1 && isCJK(runes[0]) {
			return ""
		}
		return "one character"
	case len(runes) <= shortSelectionNeedsWordRunes && !isShortSelectionValid(runes):
		return "fragment"
	}
	return ""
}

func isShortSelectionValid(runes []rune) bool {
	if isWordLike(runes) {
		return true
	}
	core := trimEdgePunct(runes)
	if len(core) == 0 {
		return false
	}
	if isWordLike(core) {
		return true
	}
	hasLetter := false
	for i, r := range core {
		switch {
		case unicode.IsLetter(r) || isCJK(r):
			hasLetter = true
		case unicode.IsDigit(r):
			continue
		case r == '\'' || r == '’':
			if i == 0 || i == len(core)-1 {
				return false
			}
		case r == '#' || r == '+':
			if i == 0 || !hasLetter {
				return false
			}
		default:
			return false
		}
	}
	return hasLetter
}

func trimEdgePunct(runes []rune) []rune {
	isEdge := func(r rune) bool {
		switch r {
		case '.', ',', '!', '?', ';', ':', '"', '\'', '(', ')', '[', ']', '“', '”', '‘', '’', '（', '）', '。', '，', '！', '？', '；', '：', '、':
			return true
		}
		return false
	}
	start, end := 0, len(runes)
	for start < end && isEdge(runes[start]) {
		start++
	}
	for end > start && isEdge(runes[end-1]) {
		end--
	}
	return runes[start:end]
}

func isWordLike(runes []rune) bool {
	for _, r := range runes {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || isCJK(r) {
			continue
		}
		return false
	}
	return true
}

type gestureGate struct {
	mu    sync.Mutex
	fired bool
	at    time.Time
	x, y  int32
}

func (g *gestureGate) allow(now time.Time, x, y int32) (bool, string) {
	ok, why := g.canAllow(now, x, y)
	if !ok {
		return false, why
	}
	g.record(now, x, y)
	return true, ""
}

func (g *gestureGate) canAllow(now time.Time, x, y int32) (bool, string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.fired {
		if since := now.Sub(g.at); since >= 0 && since < gestureCooldown {
			return false, "cooldown"
		}
		dx := int(x - g.x)
		dy := int(y - g.y)
		if dx*dx+dy*dy <= sameSpotRadius*sameSpotRadius && now.Sub(g.at) < sameSpotCooldown {
			return false, "same spot"
		}
	}
	return true, ""
}

func (g *gestureGate) record(now time.Time, x, y int32) {
	g.mu.Lock()
	g.fired = true
	g.at = now
	g.x, g.y = x, y
	g.mu.Unlock()
}

func (g *gestureGate) reset() {
	g.mu.Lock()
	g.fired = false
	g.mu.Unlock()
}
