package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
)

func TestParseCaptureStrategy(t *testing.T) {
	cases := []struct {
		raw  string
		want captureStrategy
		name string
	}{
		{"", captureAuto, "auto"},
		{"auto", captureAuto, "auto"},
		{"copy", captureCopyOnly, "copy"},
		{"uia", captureUIAOnly, "uia"},
		{"something-else", captureAuto, "auto"},
	}
	for _, c := range cases {
		got := parseCaptureStrategy(c.raw)
		if got != c.want {
			t.Errorf("parseCaptureStrategy(%q) = %v want %v", c.raw, got, c.want)
		}
		if got.String() != c.name {
			t.Errorf("parseCaptureStrategy(%q).String() = %q want %q", c.raw, got.String(), c.name)
		}
	}
	if got := captureStrategy(99).String(); got != "unknown" {
		t.Errorf("unknown strategy String() = %q", got)
	}
}

func TestCapturePlan(t *testing.T) {
	cases := []struct {
		strategy  captureStrategy
		tryUIA    bool
		allowCopy bool
	}{
		{captureAuto, true, true},
		{captureCopyOnly, false, true},
		{captureUIAOnly, true, false},
	}
	for _, c := range cases {
		tryUIA, allowCopy := c.strategy.capturePlan()
		if tryUIA != c.tryUIA || allowCopy != c.allowCopy {
			t.Errorf("%v: plan = (%v,%v) want (%v,%v)", c.strategy, tryUIA, allowCopy, c.tryUIA, c.allowCopy)
		}
	}
}

func TestClipboardTransactionRestoresOnce(t *testing.T) {
	calls := 0
	tx := &clipboardTransaction{
		snapshot: transfer.Data{},
		previous: "before",
		restoreFn: func(snap transfer.Data, text string) {
			calls++
			if text != "before" {
				t.Errorf("restore text = %q want before", text)
			}
		},
	}
	tx.restore()
	tx.restore()
	if calls != 1 {
		t.Fatalf("剪贴板应只还原一次，实际 %d 次", calls)
	}
}

func TestCaptureByCopyDefersRestore(t *testing.T) {
	src := readSourceFile(t, "capture.go")
	start := strings.Index(src, "func captureByCopy() string {")
	if start < 0 {
		t.Fatal("找不到 captureByCopy")
	}
	body := src[start:]
	if end := strings.Index(body, "\n}\n"); end >= 0 {
		body = body[:end]
	}
	if !strings.Contains(body, "defer tx.restore()") {
		t.Fatal("captureByCopy 必须用 defer 还原剪贴板")
	}
	if strings.Contains(body, "mygo.Clipboard.Clear()") {
		t.Fatal("captureByCopy 不应调用 Clear() 污染剪贴板历史，应使用 GetClipboardSequenceNumber 判断变化")
	}
	sendIdx := strings.Index(body, "sendCtrlC()")
	if sendIdx < 0 || strings.Index(body, "defer tx.restore()") > sendIdx {
		t.Fatal("defer 必须在发送 Ctrl+C 之前登记")
	}
}

func TestCaptureEntryPointsShareStrategy(t *testing.T) {
	src := readSourceFile(t, "capture.go")
	if got := strings.Count(src, "parseCaptureStrategy("); got < 2 {
		t.Fatalf("两个取词入口都应使用同一个策略解析，实际出现 %d 次", got)
	}
	for _, legacy := range []string{`SelectionCapture != "copy"`, `mode == "uia"`} {
		if strings.Contains(src, legacy) {
			t.Fatalf("仍有旧的字符串判定 %q", legacy)
		}
	}
}

func TestPreferCopyCaptureBrowsers(t *testing.T) {
	for _, browser := range []string{"chrome.exe", "MSEdge.exe", "firefox.exe", "brave.exe", "arc.exe"} {
		if !preferCopyCapture(browser) {
			t.Errorf("preferCopyCapture(%q) = false, want true", browser)
		}
	}
	for _, nonBrowser := range []string{"notepad.exe", "code.exe", "wt.exe", "Acrobat.exe", ""} {
		if preferCopyCapture(nonBrowser) {
			t.Errorf("preferCopyCapture(%q) = true, want false", nonBrowser)
		}
	}
}
