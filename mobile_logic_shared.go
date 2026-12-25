package main

import "strings"

const (
	mobileTouchTarget    float32 = 48
	mobileMinTouchTarget float32 = 44

	overlayEntryTile = "tile"
	overlayEntryOff  = "off"

	mobileBackNone                = "none"
	mobileBackCloseSheet          = "close_sheet"
	mobileBackCloseSession        = "close_session"
	mobileBackVocabHome           = "vocab_home"
	mobileBackDictList            = "dict_list"
	mobileBackClearDictInput      = "clear_dict_input"
	mobileBackClearTranslateInput = "clear_translate_input"
	mobileBackHomeTab             = "home_tab"
)

type mobileThemeChoice struct {
	ID    string
	Label string
}

func mobileThemeChoices() []mobileThemeChoice {
	out := make([]mobileThemeChoice, 0, len(accentChoices))
	for _, ch := range accentChoices {
		out = append(out, mobileThemeChoice{
			ID:    ch.Value,
			Label: ch.Label,
		})
	}
	return out
}

type mobileEngineChoice struct {
	ID   string
	Name string
}

func mobileEngineChoices() []mobileEngineChoice {
	return []mobileEngineChoice{
		{ID: "race", Name: "智能竞速"},
		{ID: "youdao", Name: "有道翻译"},
		{ID: "microsoft", Name: "微软翻译"},
		{ID: "google", Name: "谷歌翻译"},
	}
}

func mobileEngineLabel(mode string) string {
	switch normalizeMobileEngineMode(mode) {
	case "microsoft":
		return "微软"
	case "youdao":
		return "有道"
	case "google":
		return "谷歌"
	default:
		return "智能竞速"
	}
}

type mobileOverlayEntryChoice struct {
	ID    string
	Title string
	Desc  string
}

func normalizeOverlayEntryMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case overlayEntryOff:
		return overlayEntryOff
	default:
		return overlayEntryTile
	}
}

func mobileOverlayEntryChoices() []mobileOverlayEntryChoice {
	return []mobileOverlayEntryChoice{
		{
			ID:    overlayEntryTile,
			Title: "快捷磁贴单次卡片（推荐）",
			Desc:  "复制英文后下拉通知栏点「fast悬浮译」弹一次翻译卡片，关闭即收，不留后台服务。",
		},
		{
			ID:    overlayEntryOff,
			Title: "仅系统长按翻译",
			Desc:  "不运行任何后台悬浮服务。在浏览器等应用长按选中文字 → 菜单选「fast词典」即可翻译。",
		},
	}
}

func overlayClipCacheMatches(
	cachedSource, cachedTargetLang, cachedEngineMode string, cachedForceOnline bool,
	reqSource, curTargetLang, curEngineMode string, reqForceOnline bool,
) bool {
	cs := strings.TrimSpace(cachedSource)
	rs := strings.TrimSpace(reqSource)
	if cs == "" || rs == "" || cs != rs {
		return false
	}
	if strings.TrimSpace(cachedTargetLang) != strings.TrimSpace(curTargetLang) {
		return false
	}
	if normalizeMobileEngineMode(cachedEngineMode) != normalizeMobileEngineMode(curEngineMode) {
		return false
	}
	if cachedForceOnline != reqForceOnline {
		return false
	}
	return true
}

func mobileOfflineBannerState(ready bool, errMsg string, count int) (showBanner bool, isLoading bool, text string) {
	if ready && count > 0 {
		return false, false, ""
	}
	reason := strings.TrimSpace(errMsg)
	if ready && count <= 0 {
		return true, false, "离线词库未就绪（词条数为 0），当前使用在线翻译"
	}
	if reason == "" || reason == "离线词库尚未加载" {
		return true, true, "正在后台建立本地离线词典索引，当前暂用在线翻译…"
	}
	return true, false, "离线词库未就绪（" + mobileOfflineReasonDetail(reason) + "），当前使用在线翻译"
}

func mobileOfflineStatusText(ready bool, errMsg string, count int) string {
	if ready && count > 0 {
		return formatMobileOfflineCount(count)
	}
	reason := strings.TrimSpace(errMsg)
	if ready && count <= 0 {
		return "未就绪（词条数为 0）"
	}
	if reason == "" || reason == "离线词库尚未加载" {
		return "后台索引准备中…"
	}
	return "未就绪（" + mobileOfflineReasonDetail(reason) + "）"
}

func mobileOfflineReasonDetail(errMsg string) string {
	s := strings.TrimSpace(errMsg)
	for i := 0; i < 3; i++ {
		for _, suffix := range []string{"，当前使用在线翻译", "，当前暂用在线翻译"} {
			s = strings.TrimSpace(strings.TrimSuffix(s, suffix))
		}
		if strings.HasPrefix(s, "离线词库未就绪（") && strings.HasSuffix(s, "）") {
			s = strings.TrimSuffix(strings.TrimPrefix(s, "离线词库未就绪（"), "）")
		}
	}
	s = strings.TrimSpace(strings.TrimPrefix(s, "离线词库"))
	s = strings.Trim(s, "（） ")
	if s == "" {
		return "文件缺失或尚未就绪"
	}
	return s
}

func formatMobileOfflineCount(count int) string {
	if count <= 0 {
		return "未就绪（词条数为 0），当前使用在线翻译"
	}
	buf := []byte{}
	digits := itoaSimple(count)
	return "已就绪（共收录 " + string(append(buf, digits...)) + " 词条）"
}

func itoaSimple(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func mobileResolveBackAction(
	sheetOpen, sessionActive bool,
	page, vocabSubPage string,
	dictShowList bool,
	dictQuery, translateInput string,
) string {
	if sheetOpen {
		return mobileBackCloseSheet
	}
	if sessionActive {
		return mobileBackCloseSession
	}
	if page == "vocabulary" && vocabSubPage != "" && vocabSubPage != "home" {
		return mobileBackVocabHome
	}
	if page == "home" && !dictShowList {
		return mobileBackDictList
	}
	if page == "home" && strings.TrimSpace(dictQuery) != "" {
		return mobileBackClearDictInput
	}
	if page == "split_translate" && strings.TrimSpace(translateInput) != "" {
		return mobileBackClearTranslateInput
	}
	if page != "" && page != "home" {
		return mobileBackHomeTab
	}
	return mobileBackNone
}

var mobileKnownPOSPrefixes = []string{
	"prep.", "conj.", "pron.", "adj.", "adv.", "num.", "art.", "aux.", "int.",
	"vt.", "vi.", "n.", "v.", "a.", "s.", "r.", "u.",
}

func mobileFormatPosAndDef(line string) (pos, rest string) {
	s := strings.TrimSpace(line)
	if s == "" {
		return "", ""
	}
	lower := strings.ToLower(s)
	for _, p := range mobileKnownPOSPrefixes {
		if strings.HasPrefix(lower, p) {
			after := strings.TrimSpace(s[len(p):])
			if after != "" {
				return s[:len(p)], after
			}
			return s[:len(p)], ""
		}
	}
	return "", s
}
