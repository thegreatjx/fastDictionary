package androidlookup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMyGoPluginManifestContract(t *testing.T) {
	raw, err := os.ReadFile("mygo-plugin.json")
	if err != nil {
		t.Fatalf("read mygo-plugin.json: %v", err)
	}
	var doc struct {
		Mobile struct {
			ID      string `json:"id"`
			Android struct {
				Sources     []string `json:"sources"`
				Class       string   `json:"class"`
				Permissions []string `json:"permissions"`
				Application []string `json:"application"`
			} `json:"android"`
		} `json:"mobile"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("invalid mygo-plugin.json: %v", err)
	}
	if doc.Mobile.ID != "androidlookup" || doc.Mobile.Android.Class != "ProcessTextPlugin" {
		t.Fatalf("unexpected plugin identity: %+v", doc.Mobile)
	}

	perms := strings.Join(doc.Mobile.Android.Permissions, ",")
	for _, want := range []string{"SYSTEM_ALERT_WINDOW", "FOREGROUND_SERVICE", "FOREGROUND_SERVICE_SPECIAL_USE"} {
		if !strings.Contains(perms, want) {
			t.Errorf("mygo-plugin.json missing required permission %q", want)
		}
	}

	appXML := strings.Join(doc.Mobile.Android.Application, "\n")
	for _, snippet := range []string{
		"dev.mygo.ProcessTextActivity",
		`android:launchMode="singleTop"`,
		"android.intent.action.PROCESS_TEXT",
		"android.intent.action.SEND",
		"dev.mygo.FloatingOverlayService",
		`android:foregroundServiceType="specialUse"`,
		"PROPERTY_SPECIAL_USE_FGS_SUBTYPE",
		"dev.mygo.FloatingTileService",
		"android.service.quicksettings.action.QS_TILE",
	} {
		if !strings.Contains(appXML, snippet) {
			t.Errorf("mygo-plugin.json application entries missing %q", snippet)
		}
	}
}

// Contract updated per docs/DESIGN.md: user requested removing persistent floating ball mode.
func TestAndroidOverlayRemovesPersistentBallAndUsesPhosphor(t *testing.T) {
	readAndroid := func(name string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("android", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(raw)
	}

	themeSrc := readAndroid("OverlayTheme.kt")
	if strings.Contains(themeSrc, "ENTRY_MODE_BALL") {
		t.Error("OverlayTheme.kt must not retain ENTRY_MODE_BALL constant or branch")
	}
	// Contract updated after emulator crash fix: VectorDrawable.inflate rejects plain-text XmlPullParser, so phosphorDrawable renders via Canvas + Path (PhosphorPathDrawable).
	if !strings.Contains(themeSrc, "fun phosphorDrawable(") || !strings.Contains(themeSrc, "PhosphorPathDrawable") {
		t.Error("OverlayTheme.kt must provide zero-dependency Canvas/Path phosphorDrawable helper")
	}
	for _, name := range []string{"CLOSE", "SPEAK", "COPY", "BOOKMARK", "BOOKMARK_FILL"} {
		if !strings.Contains(themeSrc, "const val "+name+" = \"M") {
			t.Errorf("PhosphorPaths missing %s path data", name)
		}
	}

	cardSrc := readAndroid("OverlayCardView.kt")
	if strings.Contains(cardSrc, `text = "×"`) || strings.Contains(cardSrc, `text = "✓`) {
		t.Error("OverlayCardView.kt must not use plain-text close or checkmark glyphs")
	}
	if !strings.Contains(cardSrc, "PhosphorPaths.CLOSE") || !strings.Contains(cardSrc, "PhosphorPaths.BOOKMARK_FILL") {
		t.Error("OverlayCardView.kt must render Phosphor close and filled bookmark icons")
	}

	svcSrc := readAndroid("FloatingOverlayService.kt")
	for _, forbidden := range []string{"FloatingBallDrawable", "ensureBallAttached", "START_STICKY\n"} {
		if strings.Contains(svcSrc, forbidden) {
			t.Errorf("FloatingOverlayService.kt must not retain persistent ball behavior (%q)", forbidden)
		}
	}
	if !strings.Contains(svcSrc, "stopSelf()") || !strings.Contains(svcSrc, "START_NOT_STICKY") {
		t.Error("FloatingOverlayService.kt must always stop itself (START_NOT_STICKY)")
	}

	tileSrc := readAndroid("FloatingTileService.kt")
	if strings.Contains(tileSrc, "ENTRY_MODE_BALL") || strings.Contains(tileSrc, "startFloatingService") {
		t.Error("FloatingTileService.kt must not start a persistent ball")
	}
	if !strings.Contains(tileSrc, "OverlayBridge.openTileCard(this)") {
		t.Error("FloatingTileService.kt must open a single-shot card")
	}
	for in, want := range map[string]string{
		"ball": "tile", " BALL ": "tile", "": "tile", "tile": "tile", "off": "off", "unknown": "tile",
	} {
		if got := normalizeEntryModeString(in); got != want {
			t.Errorf("normalizeEntryModeString(%q) = %q, want %q", in, got, want)
		}
	}
}
