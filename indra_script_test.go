package main

import (
	"testing"
)

func TestScriptKindString(t *testing.T) {
	cases := []struct {
		kind scriptKind
		want string
	}{
		{scriptBase, "base"},
		{scriptCJK, "cjk"},
		{scriptRTL, "rtl"},
		{scriptWorld, "world"},
		{scriptKind(99), "unknown"},
	}
	for _, c := range cases {
		if got := c.kind.String(); got != c.want {
			t.Fatalf("scriptKind(%d).String() = %q, want %q", int(c.kind), got, c.want)
		}
	}
}

func TestPreferCJKRecognizer(t *testing.T) {
	cases := []struct {
		name       string
		kind       scriptKind
		lineHeight float64
		want       bool
	}{
		{"base small takes latin", scriptBase, 10, false},
		{"cjk small stays cjk", scriptCJK, 10, true},
		{"rtl small takes latin", scriptRTL, 10, false},
		{"world small takes latin", scriptWorld, 10, false},
		{"unknown small takes latin", scriptKind(99), 10, false},
		{"base large takes cjk", scriptBase, float64(indraLatinMinHeight), true},
		{"rtl large takes cjk", scriptRTL, float64(indraLatinMinHeight), true},
		{"world large takes cjk", scriptWorld, float64(indraLatinMinHeight), true},
	}
	for _, c := range cases {
		if got := preferCJKRecognizer(c.kind, c.lineHeight); got != c.want {
			t.Fatalf("%s: preferCJKRecognizer(%v, %v) = %v, want %v", c.name, c.kind, c.lineHeight, got, c.want)
		}
	}
}

func TestIndraScriptSelectionIsTyped(t *testing.T) {
	src := readSourceFile(t, "internal/ocr/indra.go")
	if !containsText(src, "func (e *IndraEngine) classifyScript(page GrayImage, box LineBox) ScriptKind {") {
		t.Fatalf("classifyScript should return ScriptKind, keeping the script group a named type")
	}
	if !containsText(src, "PreferCJKRecognizer(e.classifyScript(page, box), box.Y1-box.Y0)") {
		t.Fatalf("readLine should ask PreferCJKRecognizer which recognizer to use")
	}
	if n := countOccurrences(src, "lineLooksCJK"); n != 0 {
		t.Fatalf("the unused ink-ratio heuristic should be gone, found %d references", n)
	}
	script := readSourceFile(t, "internal/ocr/script.go")
	if !containsText(script, "type ScriptKind int") {
		t.Fatalf("ScriptKind should be declared as its own type")
	}
}

func TestIndraStatusReportsLatinPrerequisites(t *testing.T) {
	src := readSourceFile(t, "internal/ocr/indra.go")
	body := sourceFuncBody(t, src, "func (e *IndraEngine) Status() string {")
	if !containsText(body, "e.recLatin == nil || e.script == nil || len(e.vocabLatin) == 0") {
		t.Fatalf("Status must require recLatin, script and vocabLatin together, otherwise it promises a Latin mode readLine never uses")
	}
}
