package main

import (
	"image"
	"strings"
	"testing"
	"time"
)

func TestUIACOMPropGetPassesOutPointer(t *testing.T) {
	src := readSourceFile(t, "uia.go")
	if strings.Contains(src, "comCall(ranges, slotRangeArrayLength)") {
		t.Fatal("slotRangeArrayLength called without out-pointer &length (violates Win64 COM propget ABI)")
	}
	if !strings.Contains(src, "comCall(ranges, slotRangeArrayLength, uintptr(unsafe.Pointer(&length)))") {
		t.Fatal("slotRangeArrayLength must pass &length out-pointer and inspect HRESULT")
	}
	if strings.Contains(src, "comCall(el, slotElementCurrentProcessID)") ||
		strings.Contains(src, "comCall(under, slotElementCurrentProcessID)") {
		t.Fatal("slotElementCurrentProcessID called without out-pointer &pid (violates Win64 COM propget ABI)")
	}
	if !strings.Contains(src, "comCall(el, slotElementCurrentProcessID, uintptr(unsafe.Pointer(&pid)))") {
		t.Fatal("elementProcessID must pass &pid out-pointer and inspect HRESULT")
	}
}

func TestCaptureByCopyAbortsOnHeldModifierOrBlockedForeground(t *testing.T) {
	oldWait := copyWaitModifiers
	oldFG := copyForegroundApp
	t.Cleanup(func() {
		copyWaitModifiers = oldWait
		copyForegroundApp = oldFG
	})

	waitCalled := false
	copyForegroundApp = func() string { return "windowsterminal.exe" }
	copyWaitModifiers = func(time.Duration) bool {
		waitCalled = true
		return true
	}
	if got := captureByCopy(); got != "" {
		t.Fatalf("captureByCopy in terminal returned %q, want empty", got)
	}
	if waitCalled {
		t.Fatal("captureByCopy waited for modifiers even though foreground app forbids simulated Ctrl+C")
	}

	copyForegroundApp = func() string { return "chrome.exe" }
	copyWaitModifiers = func(time.Duration) bool {
		waitCalled = true
		return false
	}
	if got := captureByCopy(); got != "" {
		t.Fatalf("captureByCopy with held modifier returned %q, want empty", got)
	}
	if !waitCalled {
		t.Fatal("expected captureByCopy to check modifier release")
	}
}

func TestCaptureByCopySerializesWithMutex(t *testing.T) {
	src := readSourceFile(t, "capture.go")
	body := sourceFuncBody(t, src, "func captureByCopy() string")
	if !strings.Contains(body, "captureCopyMu.Lock()") || !strings.Contains(body, "defer captureCopyMu.Unlock()") {
		t.Fatal("captureByCopy must serialize concurrent calls with captureCopyMu to prevent clipboard clobbering")
	}
}

func TestOCRPreprocessEmptyImageDoesNotPanic(t *testing.T) {
	empty := image.NewRGBA(image.Rect(0, 0, 0, 0))
	if bg := borderMedianRGB(empty); bg != [3]int{255, 255, 255} {
		t.Fatalf("borderMedianRGB(empty) = %v, want [255 255 255]", bg)
	}
	if got := colorDistanceForOCR(empty); got.Bounds().Dx() != 0 || got.Bounds().Dy() != 0 {
		t.Fatalf("colorDistanceForOCR(empty) bounds = %v", got.Bounds())
	}
	if got := backgroundSubtractForOCR(empty); got.Bounds().Dx() != 0 || got.Bounds().Dy() != 0 {
		t.Fatalf("backgroundSubtractForOCR(empty) bounds = %v", got.Bounds())
	}
}

func TestIndraDecodeLengthRespectsZeroLength(t *testing.T) {
	if got := indraDecodeLength(12, []int64{0}); got != 0 {
		t.Fatalf("indraDecodeLength(12, [0]) = %d, want 0", got)
	}
	if got := indraDecodeLength(12, []int64{5}); got != 5 {
		t.Fatalf("indraDecodeLength(12, [5]) = %d, want 5", got)
	}
	if got := indraDecodeLength(12, []int64{99}); got != 12 {
		t.Fatalf("indraDecodeLength(12, [99]) = %d, want fallback 12", got)
	}
	if got := indraDecodeLength(12, nil); got != 12 {
		t.Fatalf("indraDecodeLength(12, nil) = %d, want fallback 12", got)
	}
}

func TestDropNestedBoxesDoesNotAliasOrMissNonTransitiveNesting(t *testing.T) {
	// C covers B (>60% of B), B covers F (>60% of F), but C does NOT cover >60% of F.
	// With in-place aliasing (`keep := boxes[:0]`), dropping B then keeping D could overwrite B
	// before F is checked against B, leaking F.
	boxC := lineBox{X0: 0, Y0: 0, X1: 100, Y1: 20}   // area 2000
	boxB := lineBox{X0: 40, Y0: 0, X1: 110, Y1: 20}  // area 1400; overlap with C = 60*20 = 1200 (85.7%) -> dropped
	boxD := lineBox{X0: 200, Y0: 0, X1: 300, Y1: 20} // independent kept box
	boxF := lineBox{X0: 95, Y0: 0, X1: 110, Y1: 20}  // area 300; overlap with B = 300 (100%), with C = 100 (33%)

	input := []lineBox{boxC, boxB, boxD, boxF}
	orig := append([]lineBox(nil), input...)
	got := dropNestedBoxes(input)
	if len(got) != 2 {
		t.Fatalf("dropNestedBoxes returned %d boxes (%+v), want 2 (C and D only)", len(got), got)
	}
	for i := range orig {
		if input[i] != orig[i] {
			t.Fatalf("dropNestedBoxes mutated caller slice at index %d: got %+v want %+v", i, input[i], orig[i])
		}
	}
}
