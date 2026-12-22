package androidlookup

// OverlayConfig holds runtime visual and translation preferences synced to the
// Android native overlay bubble and popup card.
type OverlayConfig struct {
	Theme           string `json:"theme"`
	TargetLang      string `json:"targetLang"`
	TargetLangLabel string `json:"targetLangLabel"`
	EngineMode      string `json:"engineMode"`
	PreferUS        bool   `json:"preferUS"`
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
}
