package main

import (
	"strings"
	"testing"
)

func sourceFuncBody(t *testing.T, src, signature string) string {
	t.Helper()
	start := strings.Index(src, signature)
	if start < 0 {
		t.Fatalf("找不到函数 %s", signature)
	}
	rel := strings.Index(src[start:], "\n}\n")
	if rel < 0 {
		t.Fatalf("函数 %s 没有结束", signature)
	}
	return src[start : start+rel]
}

func TestPauseAndModeChangeResetGestureGate(t *testing.T) {
	guard := readSourceFile(t, "selection_guard.go")
	pause := sourceFuncBody(t, guard, "func (a *app) pauseSelection(")
	if !containsText(pause, "a.gestureGate.reset()") {
		t.Fatal("pauseSelection 没有清掉手势冷却：暂停后第一个手势会被吞掉")
	}
	if strings.Index(pause, "a.gestureGate.reset()") > strings.Index(pause, "go a.rebuildTray()") {
		t.Fatal("pauseSelection 应先清手势冷却，再刷新托盘")
	}

	selicon := readSourceFile(t, "selicon.go")
	apply := sourceFuncBody(t, selicon, "func (a *app) applySelectionMode()")
	if !containsText(apply, "a.gestureGate.reset()") {
		t.Fatal("applySelectionMode 没有清掉手势冷却：切换触发模式后第一个手势会被吞掉")
	}
}
