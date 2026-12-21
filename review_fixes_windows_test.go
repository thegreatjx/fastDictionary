//go:build windows

package main

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/transfer"
)

func TestWinInputSizeMatchesWindowsABI(t *testing.T) {
	if runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64" {
		if got := unsafe.Sizeof(winInput{}); got != 40 {
			t.Fatalf("unsafe.Sizeof(winInput{}) = %d, want 40 on 64-bit Windows", got)
		}
	}
}

func TestSafeClipboardFormatFiltersProprietaryOLE(t *testing.T) {
	for _, f := range []transfer.Format{transfer.Text, transfer.HTML, transfer.PNG, transfer.FileList, "Rich Text Format"} {
		if !safeClipboardFormat(f) {
			t.Errorf("expected safe format %q to be allowed", f)
		}
	}
	for _, f := range []transfer.Format{"DataObject", "Ole Private Data", "Biff12", "XML Spreadsheet", "Adobe Photoshop Image"} {
		if safeClipboardFormat(f) {
			t.Errorf("expected proprietary/heavy format %q to be filtered out", f)
		}
	}
}
