package main

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

//go:embed resources/icons/*.svg
var iconFS embed.FS

func mustIcon(name string) *ui.SVG {
	b, err := iconFS.ReadFile("resources/icons/" + name + ".svg")
	if err != nil {
		panic("missing icon: " + name)
	}
	return ui.MustParseSVG(b)
}

// Phosphor Icons (MIT, @phosphor-icons/core 2.1.1):
// Regular for standard actions, Bold for small controls (close/check/caret/more/grip), Fill for active navigation tabs.
var (
	iconTranslate     = mustIcon("translate")
	iconTranslateFill = mustIcon("translate_fill")
	iconSpeak         = mustIcon("speak")
	iconDict          = mustIcon("dict")
	iconDictFill      = mustIcon("dict_fill")
	iconSearch        = mustIcon("search")
	iconSearchFill    = mustIcon("search_fill")
	iconSparkles      = mustIcon("sparkles")
	iconCopy          = mustIcon("copy")
	iconClose         = mustIcon("close")
	iconMore          = mustIcon("more")
	iconSwap          = mustIcon("swap")
	iconPin           = mustIcon("pin")
	iconPinned        = mustIcon("pinned")
	iconGrammar       = mustIcon("grammar")
	iconGrammarFill   = mustIcon("grammar_fill")
	iconPolish        = mustIcon("polish")
	iconPolishFill    = mustIcon("polish_fill")
	iconGripDots      = mustIcon("gripdots")
	iconBookmark      = mustIcon("bookmark")
	iconBookmarkFill  = mustIcon("bookmark_fill")
	iconCheck         = mustIcon("check")
	iconMicrosoft     = mustIcon("microsoft")
	iconRefresh       = mustIcon("refresh")
	iconExpand        = mustIcon("expand")
	iconLayout        = mustIcon("layout")
	iconNotebook      = mustIcon("notebook")
	iconNotebookFill  = mustIcon("notebook_fill")
	iconScreenshot    = mustIcon("screenshot")
	iconChevronDown   = mustIcon("chevrondown")
	iconChevronUp     = mustIcon("chevronup")
	iconInfo          = mustIcon("info")
	iconGear          = mustIcon("gear")
	iconGearFill      = mustIcon("gear_fill")
	iconKeyboard      = mustIcon("keyboard")
)
