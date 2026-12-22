package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func renderTranslateSplit(t *testing.T, a *app) []string {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) {
		applyTheme(c, "")
		a.renderTranslateSplitView(c, c.Theme(), a.store.Get())
	}, 920, 660)
	tt.Frame()
	return tt.Texts()
}

func renderStudioView(t *testing.T, a *app, kind string) []string {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) {
		applyTheme(c, "")
		a.renderStudioVerticalView(c, c.Theme(), a.store.Get(), kind)
	}, 920, 660)
	tt.Frame()
	return tt.Texts()
}

func TestHomeReadyStateKeepsTheInputAndAIHint(t *testing.T) {
	a := newTestApp()
	texts := strings.Join(renderTranslateSplit(t, a), "")
	for _, want := range []string{
		"自动检测",
		"复制译文",
	} {
		if !strings.Contains(texts, want) {
			t.Errorf("翻译页空态缺少 %q，实际渲染 %q", want, texts)
		}
	}
}

func TestHomeAndPopupRespectDisabledWritingAction(t *testing.T) {
	a := newTestApp()
	a.store.Update(func(c *Config) {
		for i := range c.CustomActions {
			if c.CustomActions[i].ID == "default-improve-writing" {
				c.CustomActions[i].Enabled = false
			}
		}
	})

	if isHomeTabEnabled(a.store.Get(), "writing") {
		t.Error("关闭写作指令后工作台仍启用了写作页签")
	}
	if !isHomeTabEnabled(a.store.Get(), "grammar") {
		t.Error("未关闭长难句时工作台缺少长难句页签")
	}

	a.source = "hello"
	a.target = "你好"
	a.popupW = 500
	tt := ui.NewTester(a.popupView, 500, 340)
	tt.Frame()
	if tt.HasText("写作") {
		t.Errorf("关闭写作指令后弹窗仍显示写作页签：%v", tt.Texts())
	}
	if !tt.HasText("长难句") {
		t.Errorf("未关闭长难句时弹窗缺少长难句页签：%v", tt.Texts())
	}
}

func TestHomeGrammarTabExplainsMissingAI(t *testing.T) {
	a := newTestApp()
	a.store.Update(func(c *Config) { c.AIEnabled = false })
	a.home.input = "Only then did she realize the truth."
	a.home.source = "Only then did she realize the truth."
	a.home.tab = "grammar"

	texts := strings.Join(renderStudioView(t, a, "grammar"), "")
	if !strings.Contains(texts, "长难句拆解需要配置 AI 服务") {
		t.Errorf("未配置 AI 时页签没有说明：%q", texts)
	}
}

func TestHomeGrammarTabIsNeverBlank(t *testing.T) {
	a := newTestApp()
	a.home.input = "Only then did she realize the truth."
	a.home.source = "Only then did she realize the truth."
	a.home.tab = "grammar"

	texts := strings.Join(renderStudioView(t, a, "grammar"), "")
	if !strings.Contains(texts, "还没有拆解结果") {
		t.Errorf("空结果时页签是空白的：%q", texts)
	}
}

func TestHomeTranslateTabIsNeverBlank(t *testing.T) {
	a := newTestApp()
	a.home.input = "hello"
	a.home.source = "hello"
	a.home.tab = "translate"

	texts := strings.Join(renderTranslateSplit(t, a), "")
	if !strings.Contains(texts, "这次没有取到译文") {
		t.Errorf("空译文时页签是空白的：%q", texts)
	}
}

func TestHomeShowsSaveAndCopyFeedback(t *testing.T) {
	a := newTestApp()
	a.setActionSavedMsg("已保存到生词本 ✓")
	a.mu.Lock()
	a.noteFeedbackLocked()
	visible := a.feedbackVisibleLocked()
	msg := a.actionSavedMsg
	a.mu.Unlock()
	if !visible || !strings.Contains(msg, "已保存到生词本") {
		t.Errorf("主窗口保存反馈状态异常：visible=%v msg=%q", visible, msg)
	}
}

func TestHomeSwitchTabWithoutSourceStaysLocal(t *testing.T) {
	a := newTestApp()
	a.homeSwitchTab("writing")
	if a.home.tab != "writing" {
		t.Fatalf("tab = %q, want writing", a.home.tab)
	}
	if a.home.gen != 0 || a.home.busy {
		t.Error("切换页签在没有查询内容时启动了请求")
	}

	a.home.input = "hello"
	a.home.source = "hello"
	a.home.target = "你好"
	a.home.recent = []string{"hello"}
	a.homeClear()
	if a.home.input != "" || a.home.source != "" || a.home.target != "" {
		t.Errorf("清空后仍有残留：%+v", a.home)
	}
	if a.home.tab != "writing" {
		t.Errorf("清空把页签重置成了 %q", a.home.tab)
	}
	if len(a.home.recent) != 1 || a.home.recent[0] != "hello" {
		t.Errorf("清空把快捷复查列表弄丢了：%q", a.home.recent)
	}
}

func TestMainWindowIsTheDefaultEntry(t *testing.T) {
	src := readSourceFile(t, "main.go")
	for _, want := range []string{
		"a.showMainWindow(startPage)",
		`startPage = "split_translate"`,
		`case "--minimized", "-minimized", "--autostart":`,
		"t.OnClick(a.toggleMainWindow)",
		"打开主窗口（查词与翻译）",
	} {
		if !containsText(src, want) {
			t.Errorf("main.go 缺少 %q", want)
		}
	}
	if containsText(src, "t.OnClick(a.toggleTrayFlyout)") {
		t.Error("托盘左键仍是快捷面板，没有直达主窗口")
	}
	if !containsText(src, "else if !headless && !minimizedFlag") {
		t.Error("启动弹窗没有排除无头模式与最小化启动")
	}
}

func TestHomeTranslateResultIsSelectableAndCopyable(t *testing.T) {
	a := newTestApp()
	a.store.Update(func(c *Config) {
		c.TargetLang = "zh-Hans"
		c.SecondLang = "en"
	})
	a.home.input = "记账软件"
	a.home.source = "记账软件"
	a.home.target = "Accounting software"
	a.home.detected = "zh-Hans"
	a.home.engine = "腾讯"
	a.home.tab = "translate"

	texts := strings.Join(renderTranslateSplit(t, a), " | ")
	for _, want := range []string{"Accounting software", "目标：英语", "复制"} {
		if !strings.Contains(texts, want) {
			t.Errorf("右栏译文缺少 %q，实际渲染：%q", want, texts)
		}
	}

	homeSrc := readSourceFile(t, "home.go")
	if !containsText(homeSrc, "ui.Column(c).FillWidth().Gap(Space2).Selectable()") {
		t.Error("home.go 译文段落容器缺少 Selectable()，无法划词复制")
	}
	popupSrc := readSourceFile(t, "popup_translation.go")
	if countOccurrences(popupSrc, "ui.Column(c).FillWidth().Gap(Space2).Selectable()") < 2 {
		t.Error("popup_translation.go 译文段落容器缺少 Selectable()，无法划词复制")
	}
}
