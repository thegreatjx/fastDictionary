package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Cross-platform UI contract guards per docs/DESIGN.md (2026-12-25) §10.1.

func TestCrossPlatform_DaylightOnlyAndThemeNormalization(t *testing.T) {
	for _, legacy := range []string{"dark", "classic", "", "unknown-theme", "slate"} {
		if got := normalizeAccentTheme(legacy); got != "sky" {
			t.Errorf("normalizeAccentTheme(%q) = %q, want sky", legacy, got)
		}
		if got := normalizeOverlayTheme(legacy); got != "sky" {
			t.Errorf("normalizeOverlayTheme(%q) = %q, want sky (no classic/dark fork allowed)", legacy, got)
		}
	}
	for _, valid := range []string{"sky", "mint", "violet", "coral", "paper"} {
		if got := normalizeAccentTheme(valid); got != valid {
			t.Errorf("normalizeAccentTheme(%q) = %q, want preserved", valid, got)
		}
		if got := normalizeOverlayTheme(valid); got != valid {
			t.Errorf("normalizeOverlayTheme(%q) = %q, want preserved", valid, got)
		}
	}
}

func TestCrossPlatform_OverlayColorsSingleSourceAndPaperNoPureWhite(t *testing.T) {
	pureWhite := ui.Hex("#FFFFFF")
	for _, choice := range accentChoices {
		cfg := DefaultConfig()
		cfg.AccentTheme = choice.Value
		ov := buildOverlayConfig(cfg, false)
		at := newAppTheme(accentForTheme(choice.Value))

		if ov.Colors.Surface != overlayHex(at.Surface) || ov.Colors.Accent != overlayHex(at.Accent) ||
			ov.Colors.Text != overlayHex(at.Text) || ov.Colors.SurfaceSubtle != overlayHex(at.SurfaceSubtle) {
			t.Errorf("theme %s overlay colors diverge from AppTheme: %+v", choice.Value, ov.Colors)
		}
		for _, key := range []string{ov.Colors.Surface, ov.Colors.SurfaceElev, ov.Colors.SurfaceSubtle, ov.Colors.AccentSoft} {
			if key == "" || !strings.HasPrefix(key, "#") {
				t.Errorf("theme %s has invalid overlay color hex %q", choice.Value, key)
			}
		}
		if choice.Value == "paper" {
			for name, c := range map[string]ui.Color{
				"Surface": at.Surface, "SurfaceElev": at.SurfaceElev, "ListPane": at.ListPane,
				"Canvas": at.Canvas, "AccentSoft": at.AccentSoft,
			} {
				if c == pureWhite {
					t.Errorf("paper AppTheme.%s must not be pure #FFFFFF", name)
				}
			}
			for _, hex := range []string{ov.Colors.Surface, ov.Colors.SurfaceElev} {
				if strings.EqualFold(hex, "#FFFFFF") {
					t.Errorf("paper overlay colors contain forbidden pure #FFFFFF: %s", hex)
				}
			}
		}
		requireContrast(t, choice.Value+" Text/Surface", at.Text, at.Surface, 4.5)
		requireContrast(t, choice.Value+" Text/ListPane", at.Text, at.ListPane, 4.5)
		requireContrast(t, choice.Value+" TextSec/Surface", at.TextSec, at.Surface, 4.5)
		requireContrast(t, choice.Value+" AccentText/Accent", at.AccentText, at.Accent, 4.5)
	}
}

func TestCrossPlatform_GrammarDefaultLayerAndInkContrast(t *testing.T) {
	for _, raw := range []int{grammarLayerDefault, -1, 99} {
		if got := effectiveGrammarLayer(raw); got != grammarLayerBackbone {
			t.Errorf("effectiveGrammarLayer(%d) = %d, want backbone (%d)", raw, got, grammarLayerBackbone)
		}
	}
	for _, choice := range accentChoices {
		th := themeForContract(t, choice.Value)
		at := appTheme(th)
		ink := grammarInkFor(th)
		for bgName, bg := range map[string]ui.Color{"ListPane": at.ListPane, "Surface": at.Surface} {
			for name, fg := range map[string]ui.Color{
				"body": ink.body, "predicate": ink.predicate, "subjectLine": ink.subjectLine,
				"objectLine": ink.objectLine, "connectorText": ink.connectorText, "clauseText": ink.clauseText,
				// Clauses previously multiplied text by 0.85; even if callers apply it, ensure readable or guard raw floor.
			} {
				requireContrast(t, choice.Value+" "+bgName+" ink."+name, fg, bg, 4.5)
			}
			for name, line := range map[string]ui.Color{
				"predicateLine": ink.predicateLine, "subjectLine": ink.subjectLine,
				"objectLine": ink.objectLine, "adverbialLine": ink.adverbialLine, "complementLine": ink.complementLine,
			} {
				requireContrast(t, choice.Value+" "+bgName+" line."+name, line, bg, 3.0)
			}
		}
	}
}

func TestCrossPlatform_NoDarkBranchesInSources(t *testing.T) {
	rootFiles, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range rootFiles {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		for _, bad := range []string{"newDarkAppTheme", "resolveMobileDarkTheme"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s still references removed dark symbol %s", name, bad)
			}
		}
	}
	ktFiles, err := filepath.Glob(filepath.Join("internal", "androidlookup", "android", "*.kt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range ktFiles {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		for _, bad := range []string{`id = "dark"`, `id = "classic"`, "#0D1117", "#161B22"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s still contains dark/classic palette marker %s", filepath.Base(path), bad)
			}
		}
	}
}

func TestCrossPlatform_KotlinNoLocalColorsOrTinyTextOutsidePalette(t *testing.T) {
	ktFiles, err := filepath.Glob(filepath.Join("internal", "androidlookup", "android", "*.kt"))
	if err != nil {
		t.Fatal(err)
	}
	reParseColor := regexp.MustCompile(`Color\.parseColor\("#[0-9A-Fa-f]{3,8}"\)`)
	reTextSize := regexp.MustCompile(`setTextSize\(\s*TypedValue\.COMPLEX_UNIT_SP\s*,\s*([0-9]+(?:\.[0-9]+)?)f?\s*\)`)
	reTextSizeAssign := regexp.MustCompile(`\btextSize\s*=\s*([0-9]+(?:\.[0-9]+)?)f\b`)

	for _, path := range ktFiles {
		base := filepath.Base(path)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		if base != "OverlayTheme.kt" {
			if m := reParseColor.FindAllString(s, -1); len(m) > 0 {
				t.Errorf("%s has hardcoded Color.parseColor literals outside OverlayTheme.kt: %v", base, m)
			}
		}
		for _, m := range reTextSize.FindAllStringSubmatch(s, -1) {
			v, _ := strconv.ParseFloat(m[1], 64)
			if v < 12 || v != math.Trunc(v) {
				t.Errorf("%s setTextSize(%s) violates integer >=12sp contract", base, m[1])
			}
		}
		for _, m := range reTextSizeAssign.FindAllStringSubmatch(s, -1) {
			v, _ := strconv.ParseFloat(m[1], 64)
			if v < 12 || v != math.Trunc(v) {
				t.Errorf("%s textSize = %s violates integer >=12sp contract", base, m[1])
			}
		}
	}
}

func TestCrossPlatform_GoFontSizeLiteralsAreIntegerAtLeast12(t *testing.T) {
	fset := token.NewFileSet()
	constants := map[string]float64{}

	// Collect Font* constants from theme.go so FontSize(FontHelper) style references are verified too.
	themeSrc, err := parser.ParseFile(fset, "theme.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(themeSrc, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || len(vs.Names) != len(vs.Values) {
			return true
		}
		for i, nm := range vs.Names {
			if strings.HasPrefix(nm.Name, "Font") {
				if bl, ok := vs.Values[i].(*ast.BasicLit); ok {
					if v, err := strconv.ParseFloat(bl.Value, 64); err == nil {
						constants[nm.Name] = v
					}
				}
			}
		}
		return true
	})

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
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
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "FontSize" {
				return true
			}
			var val float64
			var known bool
			var isKeycap bool
			switch arg := call.Args[0].(type) {
			case *ast.BasicLit:
				v, err := strconv.ParseFloat(arg.Value, 64)
				if err == nil {
					val, known = v, true
				}
			case *ast.Ident:
				if v, ok := constants[arg.Name]; ok {
					val, known = v, true
					isKeycap = arg.Name == "FontKeycap"
				}
			}
			// Contract updated per docs/DESIGN.md §4: FontKeycap (11px integer) is allowed exclusively for pure-ASCII mono keycaps/shortcuts.
			minSize := 12.0
			if isKeycap {
				minSize = 11.0
			}
			if known && (val < minSize || val != math.Trunc(val)) {
				pos := fset.Position(call.Pos())
				t.Errorf("%s:%d: FontSize(%v) violates integer >=%vpx rule", pos.Filename, pos.Line, val, minSize)
			}
			return true
		})
	}
}
