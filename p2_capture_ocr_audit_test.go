package main

import (
	"context"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"
)

func TestCOMInitActionHandlesSFalseAndErrors(t *testing.T) {
	cases := []struct {
		hr         uint32
		wantOK     bool
		wantUninit bool
	}{
		{sOK, true, true},
		{sFalse, true, true},
		{rpcEChangedMode, true, false},
		{0x8007000E, false, false}, // E_OUTOFMEMORY
		{0x80004005, false, false}, // E_FAIL
	}
	for _, tc := range cases {
		ok, uninit := comInitAction(tc.hr)
		if ok != tc.wantOK || uninit != tc.wantUninit {
			t.Errorf("comInitAction(0x%08x) = (%v, %v), want (%v, %v)", tc.hr, ok, uninit, tc.wantOK, tc.wantUninit)
		}
	}
}

func TestIndraGetDoesNotBlockCloseDuringColdLoad(t *testing.T) {
	resetIndraForTest(t)

	entered := make(chan struct{})
	release := make(chan struct{})
	indraLoadEngine = func() (*indraEngine, error) {
		close(entered)
		<-release
		return &indraEngine{}, nil
	}

	getDone := make(chan error, 1)
	go func() {
		_, err := indraGet()
		getDone <- err
	}()

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("indraGet did not enter loader")
	}

	closeDone := make(chan struct{})
	go func() {
		closeIndraOCR()
		close(closeDone)
	}()

	select {
	case <-closeDone:
	case <-time.After(300 * time.Millisecond):
		close(release)
		t.Fatal("closeIndraOCR blocked while indraGet was cold-loading models")
	}

	close(release)

	select {
	case err := <-getDone:
		if err != context.Canceled {
			t.Fatalf("stale cold-load after closeIndraOCR returned err=%v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("indraGet did not return after loader unblocked")
	}
}

func TestIndraIntraOpThreadsBounded(t *testing.T) {
	n := indraIntraOpThreads()
	if n < 1 || n > 4 {
		t.Fatalf("indraIntraOpThreads() = %d, want in [1, 4]", n)
	}
}

func TestIndraDetectRespectsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	e := &indraEngine{}
	page := grayImage{W: 32, H: 16, Pix: make([]uint8, 32*16)}
	if _, err := e.detect(ctx, page); err != context.Canceled {
		t.Fatalf("detect with canceled ctx returned %v, want context.Canceled", err)
	}
}

func TestToGrayCompositesPremultipliedRGBAOverWhite(t *testing.T) {
	rgba := image.NewRGBA(image.Rect(0, 0, 3, 1))
	// 50% opaque black ink (premultiplied: 0,0,0,128) over white -> ~127 gray.
	rgba.SetRGBA(0, 0, color.RGBA{R: 0, G: 0, B: 0, A: 128})
	// 50% opaque white (premultiplied: 128,128,128,128) over white -> 255 white.
	rgba.SetRGBA(1, 0, color.RGBA{R: 128, G: 128, B: 128, A: 128})
	// Fully transparent -> 255 white.
	rgba.SetRGBA(2, 0, color.RGBA{R: 0, G: 0, B: 0, A: 0})

	gRGBA := toGray(rgba)
	if gRGBA.Pix[0] < 120 || gRGBA.Pix[0] > 135 {
		t.Errorf("50%% black premul RGBA = %d, want ~127", gRGBA.Pix[0])
	}
	if gRGBA.Pix[1] != 255 {
		t.Errorf("50%% white premul RGBA = %d, want 255", gRGBA.Pix[1])
	}
	if gRGBA.Pix[2] != 255 {
		t.Errorf("transparent RGBA = %d, want 255", gRGBA.Pix[2])
	}

	nrgba := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	nrgba.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 128})
	nrgba.SetNRGBA(1, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 128})
	nrgba.SetNRGBA(2, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
	gNRGBA := toGray(nrgba)
	for i := 0; i < 3; i++ {
		if absInt(int(gRGBA.Pix[i])-int(gNRGBA.Pix[i])) > 1 {
			t.Errorf("pixel %d mismatch between premul RGBA (%d) and NRGBA (%d)", i, gRGBA.Pix[i], gNRGBA.Pix[i])
		}
	}
}

func TestFlattenRGBAReusesOpaqueInput(t *testing.T) {
	opaque := fillRGBA(16, 12, color.RGBA{R: 20, G: 40, B: 60, A: 255})
	if got := flattenRGBA(opaque); got != opaque {
		t.Fatal("flattenRGBA allocated a copy for an already-opaque (0,0)-origin *image.RGBA")
	}
	semi := fillRGBA(16, 12, color.RGBA{R: 0, G: 0, B: 0, A: 128})
	gotSemi := flattenRGBA(semi)
	if gotSemi == semi {
		t.Fatal("flattenRGBA reused semi-transparent RGBA without compositing onto white")
	}
	if gotSemi.RGBAAt(0, 0).A != 255 {
		t.Fatalf("flattened alpha = %d, want 255", gotSemi.RGBAAt(0, 0).A)
	}
}

func TestCaptureByCopyUsesClipboardSequenceNumberAndCancelsRestoreWhenUnchanged(t *testing.T) {
	src := readSourceFile(t, "capture.go")
	body := sourceFuncBody(t, src, "func captureByCopy() string")
	for _, want := range []string{"clipboardSequenceNumber()", "tx.cancel()"} {
		if !strings.Contains(body, want) {
			t.Errorf("captureByCopy missing %q", want)
		}
	}
}
