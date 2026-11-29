package ocr

const LatinMinHeight = 40

type ScriptKind int

const (
	ScriptBase ScriptKind = iota
	ScriptCJK
	ScriptRTL
	ScriptWorld
)

func (s ScriptKind) String() string {
	switch s {
	case ScriptBase:
		return "base"
	case ScriptCJK:
		return "cjk"
	case ScriptRTL:
		return "rtl"
	case ScriptWorld:
		return "world"
	default:
		return "unknown"
	}
}

func PreferCJKRecognizer(s ScriptKind, lineHeight float64) bool {
	if lineHeight >= LatinMinHeight {
		return true
	}
	return s == ScriptCJK
}
