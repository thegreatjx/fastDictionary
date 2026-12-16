package main

import (
	"testing"
	"time"
)

func TestDragIsSelectionAtDPI(t *testing.T) {
	if got := minDragPixelsForDPI(96); got != minSelectionDrag {
		t.Fatalf("96 DPI min drag = %d, want %d", got, minSelectionDrag)
	}
	if got := minDragPixelsForDPI(168); got != 28 {
		t.Fatalf("168 DPI (175%%) min drag = %d, want 28", got)
	}
	if got := minDragPixelsForDPI(192); got != 32 {
		t.Fatalf("192 DPI (200%%) min drag = %d, want 32", got)
	}

	start := winPoint{100, 100}
	if ok, why := dragIsSelectionAt(start, winPoint{120, 100}, 200*time.Millisecond, 168); ok || why != "drag too short" {
		t.Fatalf("20px jitter at 175%% DPI should be rejected as short drag, got ok=%v why=%q", ok, why)
	}
	if ok, why := dragIsSelectionAt(start, winPoint{128, 100}, 200*time.Millisecond, 168); !ok {
		t.Fatalf("28px drag at 175%% DPI rejected: %q", why)
	}
	if ok, why := dragIsSelectionAt(start, winPoint{160, 100}, 60*time.Millisecond, 96); ok || why != "drag too fast" {
		t.Fatalf("60ms click-sweep should be rejected as fast drag, got ok=%v why=%q", ok, why)
	}
}

func TestSelectionEnvProblemGuardsGamesAndChrome(t *testing.T) {
	baseEnv := selectionEnv{
		NotificationState: 5,
		CursorVisible:     true,
		ClientContains:    true,
	}

	cases := []struct {
		name string
		g    selectionGesture
		env  selectionEnv
		want string
	}{
		{
			name: "normal desktop client drag passes",
			g:    selectionGesture{Kind: gestureDrag, Owner: "antigravity.exe", SawIBeam: true},
			env:  baseEnv,
			want: "",
		},
		{
			name: "d3d exclusive fullscreen blocks",
			g:    selectionGesture{Kind: gestureDrag, Owner: "dota2.exe"},
			env: func() selectionEnv {
				e := baseEnv
				e.NotificationState = qunsRunningD3DFullScreen
				return e
			}(),
			want: "env:d3d-fullscreen",
		},
		{
			name: "fullscreen busy blocks non-ibeam",
			g:    selectionGesture{Kind: gestureDoubleClick, Owner: "game.exe"},
			env: func() selectionEnv {
				e := baseEnv
				e.NotificationState = qunsBusy
				return e
			}(),
			want: "env:fullscreen-busy",
		},
		{
			name: "multi-monitor QUNS_BUSY still allows non-fullscreen ibeam selection",
			g:    selectionGesture{Kind: gestureDrag, Owner: "antigravity.exe", SawIBeam: true},
			env: func() selectionEnv {
				e := baseEnv
				e.NotificationState = qunsBusy
				e.WindowFullscreen = false
				return e
			}(),
			want: "",
		},
		{
			name: "hidden cursor blocks",
			g:    selectionGesture{Kind: gestureDrag, Owner: "fpsgame.exe"},
			env: func() selectionEnv {
				e := baseEnv
				e.CursorVisible = false
				return e
			}(),
			want: "env:cursor-hidden",
		},
		{
			name: "clipped cursor blocks",
			g:    selectionGesture{Kind: gestureDrag, Owner: "rtsgame.exe"},
			env: func() selectionEnv {
				e := baseEnv
				e.CursorClipped = true
				return e
			}(),
			want: "env:cursor-clipped",
		},
		{
			name: "borderless fullscreen game without caption or ibeam blocks",
			g:    selectionGesture{Kind: gestureDrag, Owner: "pathofexilesteam.exe"},
			env: func() selectionEnv {
				e := baseEnv
				e.WindowFullscreen = true
				e.WindowCaption = false
				return e
			}(),
			want: "env:borderless-fullscreen",
		},
		{
			name: "F11 fullscreen browser still allowed",
			g:    selectionGesture{Kind: gestureDrag, Owner: "chrome.exe"},
			env: func() selectionEnv {
				e := baseEnv
				e.WindowFullscreen = true
				e.WindowCaption = false
				return e
			}(),
			want: "",
		},
		{
			name: "window move or menu loop blocks",
			g:    selectionGesture{Kind: gestureDrag, Owner: "notepad.exe"},
			env: func() selectionEnv {
				e := baseEnv
				e.WindowMoveOrMenu = true
				return e
			}(),
			want: "env:move-or-menu",
		},
		{
			name: "titlebar drag outside client rect blocks",
			g:    selectionGesture{Kind: gestureDrag, Owner: "notepad.exe"},
			env: func() selectionEnv {
				e := baseEnv
				e.HasClientRect = true
				e.ClientContains = false
				return e
			}(),
			want: "env:non-client-drag",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := selectionEnvProblem(tc.g, tc.env); got != tc.want {
				t.Fatalf("selectionEnvProblem() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestShouldAllowCopyFallbackRequiresPositiveTextSignal(t *testing.T) {
	cases := []struct {
		name     string
		strategy captureStrategy
		g        selectionGesture
		owner    string
		uiaText  bool
		want     bool
	}{
		{
			name:     "windowed game drag without ibeam or UIA text refuses Ctrl+C",
			strategy: captureAuto,
			g:        selectionGesture{Kind: gestureDrag, Owner: "pathofexilesteam.exe"},
			owner:    "pathofexilesteam.exe",
			uiaText:  false,
			want:     false,
		},
		{
			name:     "windowed game double-click without ibeam refuses Ctrl+C",
			strategy: captureAuto,
			g:        selectionGesture{Kind: gestureDoubleClick, Owner: "dota2.exe"},
			owner:    "dota2.exe",
			uiaText:  false,
			want:     false,
		},
		{
			name:     "video player canvas without ibeam refuses Ctrl+C",
			strategy: captureAuto,
			g:        selectionGesture{Kind: gestureDrag, Owner: "potplayermini64.exe"},
			owner:    "potplayermini64.exe",
			uiaText:  false,
			want:     false,
		},
		{
			name:     "excel grid drag without ibeam or text element refuses Ctrl+C",
			strategy: captureAuto,
			g:        selectionGesture{Kind: gestureDrag, Owner: "excel.exe"},
			owner:    "excel.exe",
			uiaText:  false,
			want:     false,
		},
		{
			name:     "editor or chat drag with I-beam allows fallback",
			strategy: captureAuto,
			g:        selectionGesture{Kind: gestureDrag, Owner: "antigravity.exe", SawIBeam: true},
			owner:    "antigravity.exe",
			uiaText:  false,
			want:     true,
		},
		{
			name:     "custom cursor text surface detected via UIA allows fallback",
			strategy: captureAuto,
			g:        selectionGesture{Kind: gestureDrag, Owner: "acrobat.exe", SawIBeam: false},
			owner:    "acrobat.exe",
			uiaText:  true,
			want:     true,
		},
		{
			name:     "browser allows copy fallback for default-cursor web text",
			strategy: captureAuto,
			g:        selectionGesture{Kind: gestureDrag, Owner: "chrome.exe"},
			owner:    "chrome.exe",
			uiaText:  false,
			want:     true,
		},
		{
			name:     "terminals never simulate copy even with I-beam",
			strategy: captureAuto,
			g:        selectionGesture{Kind: gestureDrag, Owner: "windowsterminal.exe", SawIBeam: true},
			owner:    "windowsterminal.exe",
			uiaText:  true,
			want:     false,
		},
		{
			name:     "UIA-only mode never simulates copy",
			strategy: captureUIAOnly,
			g:        selectionGesture{Kind: gestureDrag, Owner: "chrome.exe", SawIBeam: true},
			owner:    "chrome.exe",
			uiaText:  true,
			want:     false,
		},
		{
			name:     "keyboard Shift+Arrow selection still allowed",
			strategy: captureAuto,
			g:        selectionGesture{Kind: gestureKeyboard, Owner: "notepad++.exe"},
			owner:    "notepad++.exe",
			uiaText:  false,
			want:     true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldAllowCopyFallback(tc.strategy, tc.g, tc.owner, tc.uiaText); got != tc.want {
				t.Fatalf("shouldAllowCopyFallback() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestOnSelectionGestureSkipsGameEnvironmentBeforeCapture(t *testing.T) {
	a := newTestApp()
	a.store.Update(func(c *Config) { c.SelectionTrigger = "icon" })

	captures := 0
	chips := 0
	a.captureSelection = func() selection {
		captures++
		return selection{Text: "Item Class: Rings"}
	}
	a.showChip = func(x, y int, text string) { chips++ }
	a.selectionEnv = func(g selectionGesture) selectionEnv {
		return selectionEnv{
			NotificationState: 5,
			CursorVisible:     true,
			WindowFullscreen:  true,
			WindowCaption:     false,
			ClientContains:    true,
		}
	}

	a.onSelectionGesture(selectionGesture{
		X: 1800, Y: 900, Owner: "pathofexilesteam.exe", Kind: gestureDrag,
	})
	if captures != 0 || chips != 0 {
		t.Fatalf("borderless fullscreen game woke selection: captures=%d chips=%d", captures, chips)
	}

	// Keyboard Shift+Arrow bypasses mouse environment checks.
	a.onSelectionGesture(selectionGesture{
		X: 1800, Y: 900, Owner: "notepad.exe", Kind: gestureKeyboard,
	})
	if captures != 1 || chips != 1 {
		t.Fatalf("keyboard selection should proceed: captures=%d chips=%d", captures, chips)
	}
}
