//go:build windows

package main

import (
	"testing"
	"unsafe"
)

func TestWindowsEnvStructSizes(t *testing.T) {
	if got := unsafe.Sizeof(cursorInfo{}); got != 24 {
		t.Fatalf("sizeof(cursorInfo) = %d, want 24", got)
	}
	if got := unsafe.Sizeof(guiThreadInfo{}); got != 72 {
		t.Fatalf("sizeof(guiThreadInfo) = %d, want 72", got)
	}
	if got := unsafe.Sizeof(monitorInfo{}); got != 40 {
		t.Fatalf("sizeof(monitorInfo) = %d, want 40", got)
	}
}

func TestWindowsProbesAndUIAComIntegration(t *testing.T) {
	if h := ibeamCursorHandle(); h == 0 {
		t.Fatal("ibeamCursorHandle() returned 0")
	}
	_ = queryNotificationState()
	_, _ = currentCursorState()
	_ = cursorIsClipped()

	env := probeSelectionEnv(selectionGesture{Kind: gestureDrag})
	if env.NotificationState < 0 {
		t.Fatalf("unexpected negative NotificationState: %d", env.NotificationState)
	}

	_, _, err := SelectionUIAWithHint(winPoint{X: 100, Y: 100}, true)
	if err != nil && err != ErrNoUIA {
		t.Fatalf("SelectionUIAWithHint unexpected error: %v", err)
	}
	closeUIA()
}
