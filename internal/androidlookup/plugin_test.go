package androidlookup

import (
	"encoding/json"
	"os"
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
