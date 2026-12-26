package main

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"reflect"
	"strings"
	"sync"
	"time"
)

var workbenchCopyFeedback struct {
	mu    sync.Mutex
	text  string
	until time.Time
}

func markWorkbenchCopied(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	workbenchCopyFeedback.mu.Lock()
	workbenchCopyFeedback.text = text
	workbenchCopyFeedback.until = time.Now().Add(2 * time.Second)
	workbenchCopyFeedback.mu.Unlock()
}

func workbenchCopyStatus(c *ui.Context, text string) (bool, time.Duration) {
	if strings.TrimSpace(text) == "" {
		return false, 0
	}
	workbenchCopyFeedback.mu.Lock()
	defer workbenchCopyFeedback.mu.Unlock()
	rem := time.Until(workbenchCopyFeedback.until)
	if workbenchCopyFeedback.text != text || rem <= 0 {
		return false, 0
	}
	c.After(rem + 20*time.Millisecond)
	return true, rem
}

func workbenchCopyIconButton(c *ui.Context, t *ui.Theme, text, tip string) {
	at := appTheme(t)
	copied, _ := workbenchCopyStatus(c, text)
	icon, name := iconCopy, tip
	if copied {
		icon, name = iconCheck, "已复制"
	}
	b := ui.ButtonBase(c).Size(HeightIconMd, HeightIconMd).Radius(RadiusSM).
		Center().Background(ui.Transparent).BorderWidth(0).Label(name).Tooltip(name)
	if b.Hovered() {
		b.Background(at.SurfaceHover)
	}
	iconCol := at.TextSec
	if copied {
		iconCol = at.Success
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(IconSize, IconSize).TextColor(iconCol)
	})
	AppTooltip(c, b, name)
	if b.Clicked() {
		mygo.Clipboard.WriteText(text)
		markWorkbenchCopied(text)
		c.Invalidate()
	}
}

func workbenchCopyTextButton(c *ui.Context, t *ui.Theme, text, label string, onCopy func(string)) {
	at := appTheme(t)
	copied, _ := workbenchCopyStatus(c, text)
	shown := label
	col, bg := at.TextSec, ui.Transparent
	if copied {
		shown, col = "已复制", at.Success
	}
	b := ui.ButtonBase(c).Height(HeightCompact).Padding(0, Space2).Radius(RadiusSM).
		Center().Background(bg).Label(shown).Tooltip(shown)
	if b.Hovered() {
		b.Background(at.SurfaceHover)
	}
	b.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(Space1).Children(func() {
			if copied {
				ui.Icon(c, iconCheck).Size(IconSize, IconSize).TextColor(at.Success)
			}
			ui.Text(c, shown).Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(col).SingleLine()
		})
	})
	if b.Clicked() {
		if onCopy != nil {
			onCopy(text)
		} else {
			mygo.Clipboard.WriteText(text)
		}
		markWorkbenchCopied(text)
		c.Invalidate()
	}
}

type DictionaryResult struct {
	Term               string `json:"term"`
	Phonetic           string `json:"phonetic"`
	PartOfSpeech       string `json:"partOfSpeech"`
	Definition         string `json:"definition"`
	Context            string `json:"context"`
	ContextTerm        string `json:"contextTerm"`
	ContextTranslation string `json:"contextTranslation"`
	MemoryTips         string `json:"memoryTips"`
	Difficulty         string `json:"difficulty"`
	Raw                string `json:"-"`
}

func CleanJSONText(raw string) string {
	cleaned := strings.TrimSpace(raw)
	if strings.HasPrefix(cleaned, "```json") {
		cleaned = strings.TrimPrefix(cleaned, "```json")
	} else if strings.HasPrefix(cleaned, "```") {
		cleaned = strings.TrimPrefix(cleaned, "```")
	}
	if idx := strings.LastIndex(cleaned, "```"); idx >= 0 {
		cleaned = cleaned[:idx]
	}
	return strings.TrimSpace(cleaned)
}

func ParseDictionaryResult(raw string) *DictionaryResult {
	cleaned := CleanJSONText(raw)
	if cleaned == "" {
		return nil
	}

	type rawDict struct {
		Term               string `json:"term"`
		Phonetic           string `json:"phonetic"`
		PartOfSpeech       string `json:"partOfSpeech"`
		PartOfSpeechAlt    string `json:"part_of_speech"`
		Definition         string `json:"definition"`
		Context            string `json:"context"`
		Sentence           string `json:"sentence"`
		ContextTerm        any    `json:"contextTerm"`
		ContextTermAlt     any    `json:"context_term"`
		ContextTranslation string `json:"contextTranslation"`
		ContextTransAlt    string `json:"context_translation"`
		MemoryTips         any    `json:"memoryTips"`
		MemoryTipsAlt      any    `json:"memory_tips"`
		Difficulty         string `json:"difficulty"`

		TermZH         string `json:"词条"`
		PhoneticZH     string `json:"音标"`
		PosZH          string `json:"词性"`
		DefZH          string `json:"释义"`
		ContextZH      string `json:"句子"`
		ContextTermZH  any    `json:"句中词形"`
		ContextTransZH string `json:"句子翻译"`
		MemTipsZH      any    `json:"记忆技巧"`
		DiffZH         string `json:"难度"`
	}

	var d rawDict
	if err := json.Unmarshal([]byte(cleaned), &d); err != nil {
		start := strings.Index(cleaned, "{")
		end := strings.LastIndex(cleaned, "}")
		if start >= 0 && end > start {
			sub := cleaned[start : end+1]
			if err2 := json.Unmarshal([]byte(sub), &d); err2 != nil {
				return nil
			}
		} else {
			return nil
		}
	}

	res := &DictionaryResult{
		Term:               firstNonEmpty(d.Term, d.TermZH),
		Phonetic:           firstNonEmpty(d.Phonetic, d.PhoneticZH),
		PartOfSpeech:       firstNonEmpty(d.PartOfSpeech, d.PartOfSpeechAlt, d.PosZH),
		Definition:         firstNonEmpty(d.Definition, d.DefZH),
		Context:            firstNonEmpty(d.Context, d.Sentence, d.ContextZH),
		ContextTranslation: firstNonEmpty(d.ContextTranslation, d.ContextTransAlt, d.ContextTransZH),
		Difficulty:         firstNonEmpty(d.Difficulty, d.DiffZH),
		Raw:                raw,
	}

	ctVal := firstNonNil(d.ContextTerm, d.ContextTermAlt, d.ContextTermZH)
	res.ContextTerm = parseContextTerm(ctVal)

	mtVal := firstNonNil(d.MemoryTips, d.MemoryTipsAlt, d.MemTipsZH)
	res.MemoryTips = parseMemoryTips(mtVal)

	if res.Term == "" && res.Definition == "" {
		return nil
	}
	return res
}

func parseContextTerm(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, "[") {
			var list []map[string]any
			if err := json.Unmarshal([]byte(s), &list); err == nil && len(list) > 0 {
				var words []string
				for _, item := range list {
					if t, ok := item["text"].(string); ok && t != "" {
						words = append(words, t)
					}
				}
				if len(words) > 0 {
					return strings.Join(words, ", ")
				}
			}
		}
		return s
	}
	if list, ok := v.([]any); ok {
		var words []string
		for _, item := range list {
			if m, ok := item.(map[string]any); ok {
				if t, ok := m["text"].(string); ok && t != "" {
					words = append(words, t)
				}
			} else if str, ok := item.(string); ok && str != "" {
				words = append(words, str)
			}
		}
		if len(words) > 0 {
			return strings.Join(words, ", ")
		}
	}
	return fmt.Sprint(v)
}

func parseMemoryTips(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	if list, ok := v.([]any); ok {
		var lines []string
		for _, item := range list {
			if str, ok := item.(string); ok && strings.TrimSpace(str) != "" {
				lines = append(lines, strings.TrimSpace(str))
			}
		}
		return strings.Join(lines, "\n")
	}
	return fmt.Sprint(v)
}

type WritingAnnotation struct {
	Text       string `json:"text"`
	Fix        string `json:"fix"`
	Type       string `json:"type"`
	Tag        string `json:"tag,omitempty"`
	Note       string `json:"note,omitempty"`
	Occurrence int    `json:"occurrence,omitempty"`
}

type ImproveWritingResult struct {
	Setting     string              `json:"setting"`
	Annotations []WritingAnnotation `json:"annotations"`
	Improved    string              `json:"improved"`
	Summary     string              `json:"summary"`
	Raw         string              `json:"-"`
}

func ParseImproveWritingResult(raw string) *ImproveWritingResult {
	cleaned := CleanJSONText(raw)
	if cleaned == "" {
		return nil
	}

	type rawWriting struct {
		Setting        string `json:"setting"`
		SettingZH      string `json:"场合"`
		SettingDollar  string `json:"$1"`
		Annotations    any    `json:"annotations"`
		AnnotationsZH  any    `json:"标注"`
		AnnotationsDol any    `json:"$2"`
		Improved       string `json:"improved"`
		ImprovedZH     string `json:"改后"`
		ImprovedDollar string `json:"$3"`
		Summary        string `json:"summary"`
		SummaryZH      string `json:"总评"`
		SummaryDollar  string `json:"$4"`
	}

	var w rawWriting
	if err := json.Unmarshal([]byte(cleaned), &w); err != nil {
		start := strings.Index(cleaned, "{")
		end := strings.LastIndex(cleaned, "}")
		if start >= 0 && end > start {
			sub := cleaned[start : end+1]
			if err2 := json.Unmarshal([]byte(sub), &w); err2 != nil {
				return nil
			}
		} else {
			return nil
		}
	}

	res := &ImproveWritingResult{
		Setting:  firstNonEmpty(w.Setting, w.SettingZH, w.SettingDollar),
		Improved: firstNonEmpty(w.Improved, w.ImprovedZH, w.ImprovedDollar),
		Summary:  firstNonEmpty(w.Summary, w.SummaryZH, w.SummaryDollar),
		Raw:      raw,
	}

	annVal := firstNonNil(w.Annotations, w.AnnotationsZH, w.AnnotationsDol)
	if annVal != nil {
		res.Annotations = parseWritingAnnotations(annVal)
	}

	if res.Improved == "" && len(res.Annotations) == 0 && res.Summary == "" {
		return nil
	}
	return res
}

func parseWritingAnnotations(v any) []WritingAnnotation {
	if v == nil {
		return nil
	}
	if s, ok := v.(string); ok {
		s = strings.TrimSpace(s)
		var list []WritingAnnotation
		if err := json.Unmarshal([]byte(s), &list); err == nil {
			return normalizeWritingAnnotations(list)
		}
		return nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var list []WritingAnnotation
	if err := json.Unmarshal(data, &list); err == nil {
		return normalizeWritingAnnotations(list)
	}
	return nil
}

var writingTypes = []string{
	"spelling", "grammar", "punctuation", "word-choice", "logic",
	"unnatural", "register", "clarity", "good",
}

func normalizeWritingAnnotations(list []WritingAnnotation) []WritingAnnotation {
	out := list[:0]
	for _, an := range list {
		an.Type = normalizeWritingType(an.Type)
		out = append(out, an)
	}
	return out
}

func normalizeWritingType(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	for _, known := range writingTypes {
		if s == known {
			return known
		}
	}
	switch {
	case strings.Contains(s, "good") || strings.Contains(s, "worth keeping"):
		return "good"
	case strings.Contains(s, "literal translation") || strings.Contains(s, "stiff") ||
		strings.Contains(s, "wordy") || strings.Contains(s, "unnatural"):
		return "unnatural"
	case strings.Contains(s, "too casual") || strings.Contains(s, "too formal") ||
		strings.Contains(s, "impolite") || strings.Contains(s, "honorific") ||
		strings.Contains(s, "register"):
		return "register"
	case strings.Contains(s, "ambiguous") || strings.Contains(s, "confusing") ||
		strings.Contains(s, "clarity"):
		return "clarity"
	case strings.Contains(s, "spelling") || strings.Contains(s, "typo"):
		return "spelling"
	case strings.Contains(s, "grammar"):
		return "grammar"
	case strings.Contains(s, "punctuation"):
		return "punctuation"
	case strings.Contains(s, "word-choice") || strings.Contains(s, "word choice"):
		return "word-choice"
	case strings.Contains(s, "logic"):
		return "logic"
	}
	return ""
}

func FormatActionPrompt(template, selection, paragraphs, targetLang string) string {
	res := template
	res = strings.ReplaceAll(res, "{{selection}}", selection)
	res = strings.ReplaceAll(res, "{{paragraphs}}", paragraphs)
	res = strings.ReplaceAll(res, "{{targetLanguage}}", targetLang)
	return res
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func firstNonNil(vals ...any) any {
	for _, v := range vals {
		if v == nil {
			continue
		}
		rv := reflect.ValueOf(v)
		switch rv.Kind() {
		case reflect.Ptr, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.Interface:
			if rv.IsNil() {
				continue
			}
		}
		return v
	}
	return nil
}

func renderDictionaryCard(c *ui.Context, t *ui.Theme, origText string, res *DictionaryResult, savedTerm string, onSave func()) {
	termText := res.Term
	if termText == "" {
		termText = origText
	}
	saved := savedTerm != "" && savedTerm == termText
	at := appTheme(t)
	ui.Column(c).FillWidth().Padding(Space2, 0).Children(func() {
		ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
				ui.Text(c, termText).Font(fontHeadword).FontSize(FontPopupHead).FontWeight(400).TextColor(at.Text)
				if res.Phonetic != "" {
					ph := res.Phonetic
					if !strings.HasPrefix(ph, "/") {
						ph = "/" + ph + "/"
					}
					ui.Text(c, ph).Font(fontIPA).FontSize(FontIPASize).FontWeight(400).TextColor(at.TextMuted)
				}
				if IconButton(c, t, iconSpeak, "朗读发音").Clicked() {
					PlaySpeechLang(termText, "", false)
				}
				ui.Spacer(c).Grow(1)
				if res.Difficulty != "" {
					d := strings.ToUpper(strings.TrimSpace(res.Difficulty))
					bg, fg := cefrColors(t, d)
					ui.Box(c).Padding(2, 8).Radius(RadiusXS).Background(bg).Children(func() {
						ui.Text(c, d).Font(fontUI).FontSize(FontMicro).FontWeight(400).
							LetterSpacing(headwordTracking(d, TrackBadge)).TextColor(fg)
					})
				}
			})
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(Space3).Children(func() {
				if res.PartOfSpeech != "" {
					ui.Text(c, res.PartOfSpeech).Font(fontHeadword).FontSize(FontHelper).FontWeight(400).Italic().
						TextColor(at.Accent).Shrink(0).MaxWidth(96)
				}
				if res.Definition != "" {
					ui.Text(c, res.Definition).Font(fontUI).FontSize(FontBody).FontWeight(400).TextColor(at.Text).Wrap().Grow(1)
				}
			})
			if res.Context != "" {
				ui.Row(c).FillWidth().AlignItems(ui.Stretch).Background(at.SurfaceSubtle).Children(func() {
					ui.Box(c).Width(inkRuleWidth).Background(at.Accent)
					ui.Column(c).Grow(1).Padding(Space2, Space3).Gap(Space1).Children(func() {
						ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Start).Children(func() {
							if IconButton(c, t, iconSpeak, "朗读例句").Height(HeightCompact).Width(HeightCompact).Clicked() {
								PlaySpeechLang(res.Context, "", false)
							}
							ui.Box(c).Grow(1).Children(func() {
								renderHighlightedContext(c, t, res.Context, res.ContextTerm)
							})
						})
						if res.ContextTranslation != "" {
							ui.Text(c, res.ContextTranslation).Font(fontUI).FontSize(FontHelper).FontWeight(400).
								TextColor(at.TextSec).Wrap()
						}
					})
				})
			}
			if res.MemoryTips != "" {
				_, _, tipTitle, tipBody := memoryTipColors(t)
				ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
					ui.Box(c).Width(inkRuleWidth).Background(at.Accent)
					ui.Column(c).Grow(1).Padding(Space2, Space3).Gap(Space1).Children(func() {
						ui.Row(c).Gap(Space1).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconInfo).Size(12, 12).TextColor(tipTitle)
							ui.Text(c, "记忆技巧").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(tipTitle)
						})
						for _, line := range strings.Split(res.MemoryTips, "\n") {
							trimmed := strings.TrimSpace(line)
							if trimmed != "" {
								ui.Text(c, "· "+trimmed).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(tipBody).Wrap()
							}
						}
					})
				})
			}
			ui.Divider(c).FillWidth()
			ui.Row(c).FillWidth().Justify(ui.End).AlignItems(ui.Center).Children(func() {
				if saved || onSave == nil {
					ui.Row(c).Height(HeightCompact).Gap(Space1).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconCheck).Size(12, 12).TextColor(at.TextMuted)
						ui.Text(c, "已存入生词本").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted)
					})
					return
				}
				if SecondaryButton(c, t, "存入生词本", iconBookmark).Height(HeightCompact).
					Tooltip("把这个词条存入本地生词本").Clicked() {
					onSave()
				}
			})
		})
	})
}

type writingTone struct {
	background ui.Color
	border     ui.Color
	text       ui.Color
}

type writingTheme struct {
	setting       writingTone
	tag           writingTone
	success       writingTone
	improved      writingTone
	copy          writingTone
	save          writingTone
	settingLabel  ui.Color
	removed       ui.Color
	added         ui.Color
	deleted       ui.Color
	note          ui.Color
	improvedTitle ui.Color
}

func isWarmAccent(c ui.Color) bool {
	return c.R > c.B && int(c.R)-int(c.G) > 50
}

func writingThemeFor(t *ui.Theme) writingTheme {
	at := newAppTheme(defaultAccent())
	if t != nil {
		at = appTheme(t)
	}
	saveBackground := saveButtonColor(t)
	saveText := saveButtonTextColor(t)
	removed := at.Danger.Mix(at.TextSec, 0.28)
	added := at.AccentPress
	if isWarmAccent(at.Accent) {
		removed = at.TextSec
	}
	return writingTheme{
		setting:       writingTone{background: at.SurfaceHover, border: at.BorderSubtle, text: at.Text},
		tag:           writingTone{background: at.SurfaceHover, border: at.BorderSubtle, text: at.TextSec},
		success:       writingTone{background: at.TintSurface, border: at.TintBorder, text: at.TextSec},
		improved:      writingTone{background: at.AccentSoft, border: at.AccentRing, text: at.Text},
		copy:          writingTone{background: at.Surface, border: at.BorderCtrl, text: at.TextSec},
		save:          writingTone{background: saveBackground, border: saveBackground, text: saveText},
		settingLabel:  at.TextSec,
		removed:       removed,
		added:         added,
		deleted:       at.TextSec,
		note:          at.TextSec,
		improvedTitle: at.TextSec,
	}
}

func renderImproveWritingCard(c *ui.Context, t *ui.Theme, origText string, res *ImproveWritingResult, saved bool, onCopy func(string), onSave func()) {
	renderImproveWritingCardWithReplace(c, t, origText, res, saved, onCopy, onSave, nil)
}

func renderImproveWritingCardWithReplace(c *ui.Context, t *ui.Theme, origText string, res *ImproveWritingResult, saved bool, onCopy func(string), onSave func(), onReplace func(string)) {
	at := appTheme(t)
	w := writingThemeFor(t)
	ui.Column(c).FillWidth().Gap(Space4).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
			settingText := res.Setting
			if settingText == "" {
				settingText = "通用场合"
			}
			ui.Box(c).Padding(Space1, Space2).Background(w.setting.background).Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "场合：").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(w.settingLabel)
					ui.Text(c, settingText).Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(w.setting.text)
				})
			})
			ui.Spacer(c).Grow(1)
			statusLabel := "表达自然"
			if n := len(res.Annotations); n > 0 {
				statusLabel = fmt.Sprintf("%d 处建议", n)
			}
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconPolish).Size(13, 13).TextColor(at.TextMuted)
				ui.Text(c, statusLabel).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.TextMuted)
			})
		})

		if res.Improved != "" {
			ui.Row(c).FillWidth().AlignItems(ui.Stretch).Background(w.improved.background).Children(func() {
				ui.Box(c).Width(inkRuleWidth).Background(at.Accent).Shrink(0)
				ui.Column(c).Grow(1).Padding(Space3, Space4).Gap(Space2).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
						ui.Text(c, "改后版本").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(w.improvedTitle)
						ui.Spacer(c).Grow(1)
						if onReplace != nil {
							if SecondaryButton(c, t, "原地替换").Height(HeightCompact).Tooltip("用改后版本替换原文").Clicked() {
								onReplace(res.Improved)
							}
						}
						workbenchCopyTextButton(c, t, res.Improved, "复制", onCopy)
					})
					ui.Text(c, res.Improved).Font(fontUI).FontSize(FontBody).FontWeight(400).
						LineHeight(1.65).TextColor(w.improved.text).Wrap()
				})
			})
		}

		if len(res.Annotations) > 0 {
			ui.Column(c).FillWidth().Children(func() {
				ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
				for idx, ann := range res.Annotations {
					ui.Row(c).FillWidth().Padding(Space3, 0).AlignItems(ui.Start).Gap(Space3).Children(func() {
						ui.Textf(c, "%02d", idx+1).Font(fontUI).FontFeatures("tnum").
							FontSize(FontMicro).FontWeight(400).Width(22).TextColor(at.TextMuted).SingleLine().Shrink(0)
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(Space2).Children(func() {
								spans := []ui.Span{
									{Text: ann.Text, Weight: 500, Color: w.removed, Strikethrough: true, DecorationColor: w.removed},
									{Text: "  →  ", Color: at.TextMuted},
								}
								if ann.Fix != "" {
									spans = append(spans, ui.Span{Text: ann.Fix, Weight: 600, Color: w.added})
								} else {
									spans = append(spans, ui.Span{Text: "（删除）", Size: FontHelper, Weight: 400, Color: w.deleted})
								}
								ui.RichText(c, spans...).Font(fontUI).FontSize(FontControl).LineHeight(1.55).Wrap().Grow(1)
								tagLabel := ann.Tag
								if tagLabel == "" {
									tagLabel = ann.Type
								}
								if tagLabel != "" {
									ui.Box(c).Padding(2, Space2).Shrink(0).Background(w.tag.background).Children(func() {
										ui.Text(c, tagLabel).Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(w.tag.text).SingleLine()
									})
								}
							})
							if ann.Note != "" {
								ui.Text(c, ann.Note).Font(fontUI).FontSize(FontHelper).FontWeight(400).
									LineHeight(1.5).TextColor(w.note).Wrap()
							}
						})
					})
					ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
				}
			})
		} else {
			ui.Row(c).FillWidth().Gap(Space2).Padding(Space2, 0).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconCheck).Size(14, 14).TextColor(w.success.text)
				ui.Text(c, "原文表达地道得体，无需修改。").Font(fontUI).FontSize(FontControl).FontWeight(400).TextColor(w.success.text)
			})
		}

		if res.Summary != "" {
			ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(Space3).Children(func() {
				ui.Box(c).Width(inkRuleWidth).Background(at.Accent).Shrink(0)
				ui.Column(c).Grow(1).Gap(3).Padding(2, 0).Children(func() {
					ui.Text(c, "导师总评").Font(fontUI).FontSize(FontMicro).FontWeight(400).TextColor(at.TextSec)
					ui.Text(c, res.Summary).Font(fontUI).FontSize(FontControl).FontWeight(400).
						LineHeight(1.6).TextColor(at.Text).Wrap()
				})
			})
		}

		if saved || onSave != nil {
			ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
			ui.Row(c).FillWidth().Justify(ui.End).AlignItems(ui.Center).Children(func() {
				if saved {
					ui.Row(c).Height(HeightCompact).Gap(Space1).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconCheck).Size(12, 12).TextColor(at.TextMuted)
						ui.Text(c, "已存入写作笔记").Font(fontUI).FontSize(FontHelper).FontWeight(400).TextColor(at.TextMuted)
					})
					return
				}
				if PrimaryButton(c, t, "存入写作笔记").Height(HeightControl).Padding(0, Space4).
					Tooltip("保存改后版本与批注到写作笔记").Clicked() {
					onSave()
				}
			})
		}
	})
}

func contextWordMatched(word string, targets []string) bool {
	clean := strings.ToLower(strings.Trim(word, ",.?!;:()\"'“”‘’[]"))
	if clean == "" {
		return false
	}
	baseClean := strings.TrimSuffix(clean, "'s")
	for _, tw := range targets {
		if tw == "" {
			continue
		}
		if clean == tw || baseClean == tw {
			return true
		}
		if len(tw) >= 4 && strings.HasPrefix(clean, tw) {
			suffix := clean[len(tw):]
			switch suffix {
			case "s", "es", "ed", "d", "ing", "er", "est", "ly":
				return true
			}
		}
	}
	return false
}

func buildHighlightedContextSpans(sentence, targetWord string, normalCol, accentCol ui.Color) []ui.Span {
	if strings.TrimSpace(targetWord) == "" {
		return []ui.Span{{Text: sentence, Color: normalCol}}
	}
	if !strings.Contains(sentence, " ") {
		needle := strings.TrimSpace(targetWord)
		lowerSent := strings.ToLower(sentence)
		lowerNeedle := strings.ToLower(needle)
		if needle != "" && len(lowerSent) == len(sentence) && len(lowerNeedle) == len(needle) {
			var spans []ui.Span
			pos := 0
			for pos < len(sentence) {
				idx := strings.Index(lowerSent[pos:], lowerNeedle)
				if idx < 0 {
					spans = append(spans, ui.Span{Text: sentence[pos:], Color: normalCol})
					break
				}
				if idx > 0 {
					spans = append(spans, ui.Span{Text: sentence[pos : pos+idx], Color: normalCol})
				}
				spans = append(spans, ui.Span{
					Text:            sentence[pos+idx : pos+idx+len(needle)],
					Weight:          700,
					Color:           accentCol,
					Underline:       true,
					DecorationColor: accentCol,
				})
				pos += idx + len(needle)
			}
			if len(spans) > 0 {
				return spans
			}
		}
		return []ui.Span{{Text: sentence, Color: normalCol}}
	}

	rawTargets := strings.Fields(strings.ToLower(targetWord))
	targets := make([]string, 0, len(rawTargets))
	for _, tw := range rawTargets {
		if twClean := strings.Trim(tw, ",.?!;:()\"'“”‘’[]"); twClean != "" {
			targets = append(targets, twClean)
		}
	}
	if len(targets) == 0 {
		return []ui.Span{{Text: sentence, Color: normalCol}}
	}

	words := strings.Fields(sentence)
	spans := make([]ui.Span, 0, len(words)*2)
	for i, w := range words {
		if i > 0 {
			spans = append(spans, ui.Span{Text: " ", Color: normalCol})
		}
		if contextWordMatched(w, targets) {
			spans = append(spans, ui.Span{
				Text:            w,
				Weight:          700,
				Color:           accentCol,
				Underline:       true,
				DecorationColor: accentCol,
			})
		} else {
			spans = append(spans, ui.Span{Text: w, Color: normalCol})
		}
	}
	return spans
}

func renderHighlightedContext(c *ui.Context, t *ui.Theme, sentence, targetWord string) {
	spans := buildHighlightedContextSpans(sentence, targetWord, t.Text, t.Accent)
	ui.RichText(c, spans...).Font(fontUI).FontSize(FontControl).LineHeight(1.5).Wrap().Grow(1)
}
