package androidlookup

// OverlayConfig holds runtime visual and translation preferences synced to the
// Android native overlay bubble and popup card.
type OverlayConfig struct {
	Theme           string        `json:"theme"`
	TargetLang      string        `json:"targetLang"`
	TargetLangLabel string        `json:"targetLangLabel"`
	EngineMode      string        `json:"engineMode"`
	PreferUS        bool          `json:"preferUS"`
	Colors          OverlayColors `json:"colors"`
}

// OverlayColors carries the resolved daylight AppTheme palette to Kotlin so the
// native overlay card never maintains a second diverging color table.
// All values are "#RRGGBB" except Scrim which is Android "#AARRGGBB".
type OverlayColors struct {
	Surface        string `json:"surface"`
	SurfaceElev    string `json:"surfaceElev"`
	SurfaceSubtle  string `json:"surfaceSubtle"`
	SurfaceHover   string `json:"surfaceHover"`
	SurfacePress   string `json:"surfacePress"`
	Text           string `json:"text"`
	TextSec        string `json:"textSec"`
	TextMuted      string `json:"textMuted"`
	BorderHairline string `json:"borderHairline"`
	BorderSubtle   string `json:"borderSubtle"`
	BorderCtrl     string `json:"borderCtrl"`
	Accent         string `json:"accent"`
	AccentHover    string `json:"accentHover"`
	AccentPress    string `json:"accentPress"`
	AccentSoft     string `json:"accentSoft"`
	AccentRing     string `json:"accentRing"`
	AccentText     string `json:"accentText"`
	Danger         string `json:"danger"`
	DangerSoft     string `json:"dangerSoft"`
	Success        string `json:"success"`
	Warning        string `json:"warning"`
	Scrim          string `json:"scrim"`
}

// OverlayStatus reports the live Android overlay permission and service state.
type OverlayStatus struct {
	HasPermission bool `json:"hasPermission"`
	Running       bool `json:"running"`
}

// LookupRequest is emitted from Kotlin (floating ball or ProcessText popup) to Go.
type LookupRequest struct {
	ReqID       int64  `json:"reqId"`
	Text        string `json:"text"`
	ForceOnline bool   `json:"forceOnline,omitempty"`
}

// LookupResult is delivered from Go back to Kotlin to render in the native card.
type LookupResult struct {
	ReqID        int64    `json:"reqId"`
	Source       string   `json:"source"`
	Mode         string   `json:"mode"` // "word" or "translate"
	Translation  string   `json:"translation,omitempty"`
	Phonetic     string   `json:"phonetic,omitempty"`
	Explains     []string `json:"explains,omitempty"`
	Exchange     string   `json:"exchange,omitempty"`
	Tag          string   `json:"tag,omitempty"`
	Engine       string   `json:"engine,omitempty"`
	ElapsedMs    int64    `json:"elapsedMs,omitempty"`
	DetectedLang string   `json:"detectedLang,omitempty"`
	TargetLang   string   `json:"targetLang,omitempty"`
	Saved        bool     `json:"saved,omitempty"`
	Offline      bool     `json:"offline,omitempty"`
	Error        string   `json:"error,omitempty"`
}

// VocabToggleRequest is emitted from Kotlin when the user taps save/unsave in the overlay card.
type VocabToggleRequest struct {
	ReqID      int64  `json:"reqId"`
	Term       string `json:"term"`
	Phonetic   string `json:"phonetic,omitempty"`
	Definition string `json:"definition,omitempty"`
}

// VocabToggleResult is delivered back to Kotlin after toggling VocabularyStore.
type VocabToggleResult struct {
	ReqID   int64  `json:"reqId"`
	Term    string `json:"term"`
	Saved   bool   `json:"saved"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}
