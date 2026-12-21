package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func parseProdGoFiles(t *testing.T) (*token.FileSet, map[string]*ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	files := make(map[string]*ast.File)
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read repo root: %v", err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		files[name] = f
	}
	return fset, files
}

func importsPkg(f *ast.File, pkgPath string) bool {
	want := strconv.Quote(pkgPath)
	for _, imp := range f.Imports {
		if imp.Path != nil && imp.Path.Value == want {
			return true
		}
	}
	return false
}

func TestShiftLeft_AllUIFilesNoHardcodedColors(t *testing.T) {
	fset, files := parseProdGoFiles(t)
	for name, f := range files {
		if name == "theme.go" || name == "mobile_theme.go" {
			continue
		}
		if !importsPkg(f, "github.com/egoist/mygo/ui") {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if ok && id.Name == "ui" && (sel.Sel.Name == "Hex" || sel.Sel.Name == "RGBA") {
				pos := fset.Position(call.Pos())
				t.Errorf("%s:%d: hardcoded ui.%s(...) outside theme.go; add a semantic token in theme.go",
					pos.Filename, pos.Line, sel.Sel.Name)
			}
			return true
		})
	}
}

func TestShiftLeft_SelectionTriggerSingleWritePath(t *testing.T) {
	fset, files := parseProdGoFiles(t)
	allowedFuncs := map[string]bool{
		"setSelectionTrigger": true,
		"defaultConfig":       true,
		"load":                true,
	}
	for name, f := range files {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || allowedFuncs[fn.Name.Name] {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				assign, ok := n.(*ast.AssignStmt)
				if !ok {
					return true
				}
				for _, lhs := range assign.Lhs {
					sel, ok := lhs.(*ast.SelectorExpr)
					if ok && sel.Sel.Name == "SelectionTrigger" {
						pos := fset.Position(sel.Pos())
						t.Errorf("%s:%d (%s): direct assignment to SelectionTrigger bypasses applySelectionMode/rebuildTray; call a.setSelectionTrigger(...) instead",
							name, pos.Line, fn.Name.Name)
					}
				}
				return true
			})
		}
	}
}

func TestShiftLeft_UIUsesKeyMutators(t *testing.T) {
	fset, files := parseProdGoFiles(t)
	for name, f := range files {
		if !strings.HasPrefix(name, "settings") && !strings.HasPrefix(name, "home") && !strings.HasPrefix(name, "popup") && name != "actions.go" {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for _, lhs := range assign.Lhs {
				sel, ok := lhs.(*ast.SelectorExpr)
				if !ok {
					continue
				}
				switch sel.Sel.Name {
				case "AIKey", "AIKeyEnc", "TTSKey", "TTSKeyEnc":
					pos := fset.Position(sel.Pos())
					t.Errorf("%s:%d: direct assignment to %s in UI code; use Config.SetAIKey / ClearAIKey / SetTTSKey",
						name, pos.Line, sel.Sel.Name)
				}
			}
			return true
		})
	}
}

func TestShiftLeft_NoUnfilteredClipboardRead(t *testing.T) {
	fset, files := parseProdGoFiles(t)
	for name, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Read" {
				return true
			}
			inner, ok := sel.X.(*ast.SelectorExpr)
			if ok && inner.Sel.Name == "Clipboard" {
				pos := fset.Position(call.Pos())
				t.Errorf("%s:%d: Clipboard.Read() without format filter pulls all OLE payloads; pass explicit formats via safeClipboardFormat",
					name, pos.Line)
			}
			return true
		})
	}
}

func TestShiftLeft_SensitiveFilesUse0600(t *testing.T) {
	fset, files := parseProdGoFiles(t)
	targets := []string{
		"atomic_save.go", "naming.go", "logging.go",
		"config.go", "cache.go", "translate_history.go",
		"vocabulary.go", "vocab_plan.go", "notebook_store.go",
	}
	for _, name := range targets {
		f, ok := files[name]
		if !ok {
			t.Fatalf("missing %s", name)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			var modeArg ast.Expr
			switch sel.Sel.Name {
			case "Chmod":
				if len(call.Args) == 1 {
					modeArg = call.Args[0]
				}
			case "WriteFile", "OpenFile":
				if len(call.Args) == 3 {
					modeArg = call.Args[2]
				}
			}
			lit, ok := modeArg.(*ast.BasicLit)
			if !ok || lit.Kind != token.INT {
				return true
			}
			val, err := strconv.ParseUint(lit.Value, 0, 32)
			if err == nil && val&0o077 != 0 {
				pos := fset.Position(lit.Pos())
				t.Errorf("%s:%d: %s uses overly broad file mode %s (group/other bits set); use 0o600",
					name, pos.Line, sel.Sel.Name, lit.Value)
			}
			return true
		})
	}
}

func TestShiftLeft_MainLockBeforeUserData(t *testing.T) {
	fset, files := parseProdGoFiles(t)
	f := files["main.go"]
	if f == nil {
		t.Fatal("main.go not found")
	}
	var mainFn *ast.FuncDecl
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "main" {
			mainFn = fn
			break
		}
	}
	if mainFn == nil || mainFn.Body == nil {
		t.Fatal("func main() not found")
	}
	var lockLine, migrateLine, storeLine, cacheLine int
	ast.Inspect(mainFn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		id, ok := call.Fun.(*ast.Ident)
		if !ok {
			return true
		}
		line := fset.Position(call.Pos()).Line
		switch id.Name {
		case "acquireSingleInstanceLock":
			if lockLine == 0 {
				lockLine = line
			}
		case "migrateUserData":
			if migrateLine == 0 {
				migrateLine = line
			}
		case "newStore":
			if storeLine == 0 {
				storeLine = line
			}
		case "newQueryCache":
			if cacheLine == 0 {
				cacheLine = line
			}
		}
		return true
	})
	if lockLine == 0 {
		t.Fatal("main() does not call acquireSingleInstanceLock")
	}
	for label, line := range map[string]int{
		"migrateUserData": migrateLine,
		"newStore":        storeLine,
		"newQueryCache":   cacheLine,
	} {
		if line > 0 && lockLine >= line {
			t.Errorf("main(): acquireSingleInstanceLock (line %d) must run before %s (line %d)",
				lockLine, label, line)
		}
	}
}

func TestShiftLeft_AllGrammarCardEntrypointsSupportLayers(t *testing.T) {
	fset, files := parseProdGoFiles(t)
	count := 0
	for name, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			comp, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			id, ok := comp.Type.(*ast.Ident)
			if !ok || id.Name != "grammarCardState" {
				return true
			}
			count++
			hasLayer := false
			hasOnSetLayer := false
			for _, elt := range comp.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				if k, ok := kv.Key.(*ast.Ident); ok {
					if k.Name == "Layer" {
						hasLayer = true
					}
					if k.Name == "OnSetLayer" {
						hasOnSetLayer = true
					}
				}
			}
			if !hasLayer || !hasOnSetLayer {
				pos := fset.Position(comp.Pos())
				t.Errorf("%s:%d: grammarCardState must wire both Layer and OnSetLayer so every grammar view supports layered disclosure",
					name, pos.Line)
			}
			return true
		})
	}
	if count < 3 {
		t.Fatalf("expected at least 3 grammarCardState entrypoints (workbench/popup/notebook), found %d", count)
	}
}

func TestShiftLeft_AllThemesRenderedAndReadmeVersionSynced(t *testing.T) {
	a := newTestApp()
	a.page = "general"
	tt := ui.NewTester(a.settingsView, 980, 720)
	tt.Frame()
	for _, choice := range accentChoices {
		if !tt.HasText(choice.Label) {
			t.Errorf("settings general page does not render theme %q (%s)", choice.Label, choice.Value)
		}
	}

	readmeBytes, err := os.ReadFile(filepath.Join(".", "README.md"))
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	readme := string(readmeBytes)
	wantVer := "`v" + strings.TrimPrefix(appVersion, "v") + "`"
	if !strings.Contains(readme, wantVer) {
		t.Errorf("README.md is out of sync with update.go appVersion=%q (expected %s)", appVersion, wantVer)
	}
	mygoBytes, err := os.ReadFile(filepath.Join(".", "mygo.json"))
	if err != nil {
		t.Fatalf("read mygo.json: %v", err)
	}
	wantMyGoVer := `"version": "` + strings.TrimPrefix(appVersion, "v") + `"`
	if !strings.Contains(string(mygoBytes), wantMyGoVer) {
		t.Errorf("mygo.json is out of sync with update.go appVersion=%q (expected %s)", appVersion, wantMyGoVer)
	}
}

func TestShiftLeft_PropertyHomeTranslateLangsNeverSame(t *testing.T) {
	langs := []string{"", "auto", "zh-Hans", "zh-Hant", "en", "ja", "ko", "fr", "de"}
	samples := []string{"hello world", "你好世界", "こんにちは", "bonjour"}
	for _, target := range langs {
		if target == "auto" {
			continue
		}
		for _, second := range langs {
			if second == "auto" {
				continue
			}
			cfg := Config{TargetLang: target, SecondLang: second}
			for _, manual := range langs {
				for _, txt := range samples {
					from, to := homeTranslateLangs(cfg, txt, manual)
					if to == "" {
						t.Fatalf("empty target for cfg=(%q,%q) manual=%q txt=%q", target, second, manual, txt)
					}
					if from != "" && sameLang(from, to) {
						t.Fatalf("from==to (%q -> %q) for cfg=(%q,%q) manual=%q txt=%q", from, to, target, second, manual, txt)
					}
				}
			}
		}
	}
}
