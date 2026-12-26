package main

import (
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"
)

const (
	Space1 float32 = 4
	Space2 float32 = 8
	Space3 float32 = 12
	Space4 float32 = 16
	Space6 float32 = 24
	Space8 float32 = 32

	RadiusXS     float32 = 4
	RadiusSM     float32 = 6
	RadiusTrack  float32 = 8
	RadiusWindow float32 = 10
	RadiusSheet  float32 = 12

	HeightCompact float32 = 28
	HeightControl float32 = 32
	HeightSearch  float32 = 34
	HeightIconSm  float32 = 24
	HeightIconMd  float32 = 28
)

const (
	FontPageTitle     float32 = 20
	FontWordHead      float32 = 26
	FontPopupHead     float32 = 24
	FontSection       float32 = 15
	FontBody          float32 = 14
	FontControl       float32 = 13
	FontHelper        float32 = 12
	FontMicro         float32 = 12
	FontIPASize       float32 = 12
	FontKeycap        float32 = 11
	SplitPaneMinWidth float32 = 720
	IconSize          float32 = 16

	LabelColumn     float32 = 112
	ControlColumn   float32 = 520
	InputWidth      float32 = 240
	ContentMaxWidth float32 = 760
	MeasureProse    float32 = 660
	TrackWordHead   float32 = -0.5
	TrackPopupHead  float32 = -0.48
	TrackBadge      float32 = 0.7
	NavWidth                = 72
	ListPaneWidth           = 272

	fieldGap      float32 = 16
	fieldRowGap   float32 = 24
	controlGap    float32 = 8
	buttonPadding float32 = 12
)

const (
	fontUI       = "Segoe UI Variable Text, Segoe UI, Microsoft YaHei UI, Roboto, Noto Sans CJK SC, sans-serif"
	fontHeadword = "Georgia, Sitka Text, Segoe UI Variable Display, Segoe UI, Noto Serif, serif"
	fontIPA      = "Segoe UI, Lucida Sans Unicode, Arial Unicode MS, Noto Sans, sans-serif"
	fontMono     = "Cascadia Mono, Consolas, Roboto Mono, monospace"
)

type AppTheme struct {
	Canvas        ui.Color
	ListPane      ui.Color
	Surface       ui.Color
	SurfaceSubtle ui.Color
	SurfaceElev   ui.Color
	SurfaceHover  ui.Color
	SurfacePress  ui.Color
	InputRecessed ui.Color

	Text         ui.Color
	TextSec      ui.Color
	TextMuted    ui.Color
	TextDisabled ui.Color

	BorderHairline ui.Color
	BorderSubtle   ui.Color
	BorderCtrl     ui.Color
	BorderHover    ui.Color
	BorderWindow   ui.Color
	SheetBorder    ui.Color

	Accent        ui.Color
	AccentHover   ui.Color
	AccentPress   ui.Color
	AccentSoft    ui.Color
	AccentRing    ui.Color
	AccentText    ui.Color
	Danger        ui.Color
	DangerHoverBg ui.Color
	Success       ui.Color
	SuccessSoft   ui.Color
	Warning       ui.Color

	ShadowColor ui.Color
	SheetShadow ui.Color
	BtnShadow   ui.Color
	InsetColor  ui.Color
	TintSurface ui.Color
	TintBorder  ui.Color
}

func defaultAccent() ui.Color {
	return ui.Hex("#2463EB")
}

type accentChoice struct {
	Value           string
	Label           string
	Light           ui.Color
	LightHover      ui.Color
	LightPress      ui.Color
	LightSoft       ui.Color
	LightSoftBorder ui.Color
	Swatch          ui.Color
}

var accentChoices = []accentChoice{
	{
		Value: "sky", Label: "霁蓝",
		Light: ui.Hex("#1E4ED8"), LightHover: ui.Hex("#163DB0"), LightPress: ui.Hex("#112F8A"),
		LightSoft: ui.Hex("#EBF0FD"), LightSoftBorder: ui.Hex("#C7D6FA"),
		Swatch: ui.Hex("#DCE4F2"),
	},
	{
		Value: "mint", Label: "松青",
		Light: ui.Hex("#1D5E51"), LightHover: ui.Hex("#154A3F"), LightPress: ui.Hex("#0E362E"),
		LightSoft: ui.Hex("#E7F1EF"), LightSoftBorder: ui.Hex("#BDD8D2"),
		Swatch: ui.Hex("#D6E2DF"),
	},
	{
		Value: "violet", Label: "墨堇",
		Light: ui.Hex("#5B4BA6"), LightHover: ui.Hex("#4B3C8F"), LightPress: ui.Hex("#3B2E75"),
		LightSoft: ui.Hex("#F3F1FB"), LightSoftBorder: ui.Hex("#D6CFF2"),
		Swatch: ui.Hex("#E5DEF7"),
	},
	{
		Value: "coral", Label: "暖陶",
		Light: ui.Hex("#B1432C"), LightHover: ui.Hex("#8D2E1A"), LightPress: ui.Hex("#6A1A0B"),
		LightSoft: ui.Hex("#FFE4DE"), LightSoftBorder: ui.Hex("#FEC9BD"),
		Swatch: ui.Hex("#FEC9BD"),
	},
	{
		Value: "paper", Label: "暖纸",
		Light: ui.Hex("#256155"), LightHover: ui.Hex("#1D4E44"), LightPress: ui.Hex("#163B33"),
		LightSoft: ui.Hex("#E6F0ED"), LightSoftBorder: ui.Hex("#B7D4CC"),
		Swatch: ui.Hex("#E8DFCC"),
	},
}

func normalizeAccentTheme(value string) string {
	switch value {
	case "mint":
		return "mint"
	case "violet", "plum":
		return "violet"
	case "coral":
		return "coral"
	case "paper":
		return "paper"
	case "sky", "slate", "indigo", "graphite", "classic", "dark", "":
		return "sky"
	}
	return "sky"
}

func accentThemeChoice(value string) accentChoice {
	switch normalizeAccentTheme(value) {
	case "mint":
		return accentChoices[1]
	case "violet", "plum":
		return accentChoices[2]
	case "coral":
		return accentChoices[3]
	case "paper":
		return accentChoices[4]
	case "sky", "slate", "indigo", "graphite", "":
		return accentChoices[0]
	}
	return accentChoices[0]
}

func accentForTheme(value string) ui.Color {
	return accentThemeChoice(value).Light
}

func accentHoverFor(accent ui.Color) ui.Color {
	for _, choice := range accentChoices {
		if choice.Light == accent {
			return choice.LightHover
		}
	}
	return accent.Mix(ui.Hex("#000000"), 0.14)
}

func accentPressFor(accent ui.Color) ui.Color {
	for _, choice := range accentChoices {
		if choice.Light == accent {
			return choice.LightPress
		}
	}
	return accent.Mix(ui.Hex("#000000"), 0.26)
}

func accentSoftColors(accent ui.Color) (soft, border ui.Color) {
	for _, choice := range accentChoices {
		if choice.Light == accent {
			return choice.LightSoft, choice.LightSoftBorder
		}
	}
	return accent.Alpha(0.12), accent.Alpha(0.45)
}

func newAppTheme(accent ui.Color) AppTheme {
	accentText := ui.Hex("#FFFFFF")
	soft, ring := accentSoftColors(accent)
	danger := ui.Hex("#C23B3B")
	canvas := ui.Hex("#F3F6FA")
	listPane := ui.Hex("#F6F8FB")
	surface := ui.Hex("#FFFFFF")
	surfaceElev := ui.Hex("#FFFFFF")
	surfaceHover := ui.Hex("#EDF1F6")
	surfacePress := ui.Hex("#E2E8F0")
	inputRecessed := ui.Hex("#F1F4F9")
	text := ui.Hex("#0F1419")
	textSec := ui.Hex("#3E4C5E")
	textMuted := ui.Hex("#56657A")
	borderHairline := ui.Hex("#E6EAF0")
	borderSubtle := ui.Hex("#DCE3EC")
	borderCtrl := ui.Hex("#CBD5E1")
	borderHover := ui.Hex("#94A3B8")
	borderWindow := ui.Hex("#CBD5E1")
	sheetBorder := ui.Hex("#DCE3EC")
	switch {
	case len(accentChoices) > 1 && accent == accentChoices[1].Light:
		canvas = ui.Hex("#E8EEEC")
		listPane = ui.Hex("#F4F7F6")
		surface = ui.Hex("#FFFFFF")
		surfaceHover = ui.Hex("#E7EEEC")
		surfacePress = ui.Hex("#D6E2DF")
		inputRecessed = ui.Hex("#EDF2F1")
		text = ui.Hex("#142220")
		textSec = ui.Hex("#3E524E")
		textMuted = ui.Hex("#4B615C")
		borderHairline = ui.Hex("#DCE5E3")
		borderSubtle = ui.Hex("#D0DDD9")
		borderCtrl = ui.Hex("#C4D4D0")
		borderHover = ui.Hex("#9FB8B2")
		borderWindow = ui.Hex("#C4D4D0")
		sheetBorder = ui.Hex("#D0DDD9")
	case len(accentChoices) > 2 && accent == accentChoices[2].Light:
		canvas = ui.Hex("#F2F1F8")
		listPane = ui.Hex("#F8F7FC")
		surface = ui.Hex("#FFFFFF")
		surfaceHover = ui.Hex("#ECEAF6")
		surfacePress = ui.Hex("#E1DEF2")
		inputRecessed = ui.Hex("#F3F2FA")
		text = ui.Hex("#111827")
		textSec = ui.Hex("#4B5563")
		textMuted = ui.Hex("#525B69")
		borderHairline = ui.Hex("#E5E7EB")
		borderSubtle = ui.Hex("#DCDEE3")
		borderCtrl = ui.Hex("#D1D5DB")
		borderHover = ui.Hex("#9CA3AF")
		borderWindow = ui.Hex("#D1D5DB")
		sheetBorder = ui.Hex("#DCDEE3")
	case len(accentChoices) > 3 && accent == accentChoices[3].Light:
		canvas = ui.Hex("#F5ECE9")
		listPane = ui.Hex("#FCF8F6")
		surface = ui.Hex("#FFFFFF")
		surfaceHover = ui.Hex("#F5E9E6")
		surfacePress = ui.Hex("#FFE4DE")
		inputRecessed = ui.Hex("#F8EEEB")
		text = ui.Hex("#271917")
		textSec = ui.Hex("#5C433D")
		textMuted = ui.Hex("#6E534C")
		borderHairline = ui.Hex("#EFE2DF")
		borderSubtle = ui.Hex("#E6D5D1")
		borderCtrl = ui.Hex("#E3CCC7")
		borderHover = ui.Hex("#CEAFA8")
		borderWindow = ui.Hex("#E3CCC7")
		sheetBorder = ui.Hex("#E6D5D1")
	case len(accentChoices) > 4 && accent == accentChoices[4].Light:
		accentText = ui.Hex("#FDFCF9")
		canvas = ui.Hex("#F4F3EE")
		listPane = ui.Hex("#F8F7F2")
		surface = ui.Hex("#FDFCF9")
		surfaceElev = ui.Hex("#FDFBF6")
		surfaceHover = ui.Hex("#F0EFE9")
		surfacePress = ui.Hex("#E6E3DA")
		inputRecessed = ui.Hex("#F3F2ED")
		text = ui.Hex("#1F1D1A")
		textSec = ui.Hex("#4B4741")
		textMuted = ui.Hex("#5F5B53")
		borderHairline = ui.Hex("#ECEAE3")
		borderSubtle = ui.Hex("#E3E0D7")
		borderCtrl = ui.Hex("#DCD8CE")
		borderHover = ui.Hex("#BFB9AD")
		borderWindow = ui.Hex("#DCD8CE")
		sheetBorder = ui.Hex("#E3E0D7")
	}
	return AppTheme{
		Canvas:         canvas,
		ListPane:       listPane,
		Surface:        surface,
		SurfaceSubtle:  inputRecessed,
		SurfaceElev:    surfaceElev,
		SurfaceHover:   surfaceHover,
		SurfacePress:   surfacePress,
		InputRecessed:  inputRecessed,
		Text:           text,
		TextSec:        textSec,
		TextMuted:      textMuted,
		TextDisabled:   text.Alpha(0.32),
		BorderHairline: borderHairline,
		BorderSubtle:   borderSubtle,
		BorderCtrl:     borderCtrl,
		BorderHover:    borderHover,
		BorderWindow:   borderWindow,
		SheetBorder:    sheetBorder,
		Accent:         accent,
		AccentHover:    accentHoverFor(accent),
		AccentPress:    accentPressFor(accent),
		AccentSoft:     soft,
		AccentRing:     ring,
		AccentText:     accentText,
		Danger:         danger,
		DangerHoverBg:  danger.Alpha(0.10),
		Success:        ui.Hex("#1E7A4C"),
		SuccessSoft:    ui.Hex("#445941").Alpha(0.12),
		Warning:        ui.Hex("#6F4A03"),
		ShadowColor:    text.Alpha(0.08),
		SheetShadow:    text.Alpha(0.045),
		BtnShadow:      text.Alpha(0.12),
		InsetColor:     ui.Transparent,
		TintSurface:    soft,
		TintBorder:     ring,
	}
}

func appTheme(t *ui.Theme) AppTheme {
	if t == nil {
		return newAppTheme(defaultAccent())
	}
	return newAppTheme(t.Accent)
}

func lobeThemeConfig(at AppTheme, _ bool) *lobetheme.Config {
	lt := *lobetheme.Light()
	lt.BgBase = at.Surface
	lt.BgContainer = at.Surface
	lt.BgContainerSecondary = at.SurfaceHover
	lt.BgElevated = at.SurfaceElev
	lt.BgLayout = at.Canvas
	lt.Border = at.BorderCtrl
	lt.BorderSecondary = at.BorderSubtle
	lt.Split = at.BorderSubtle
	lt.Primary = at.Accent
	lt.PrimaryHover = at.AccentHover
	lt.PrimaryActive = at.AccentPress
	lt.PrimaryForeground = at.AccentText
	lt.PrimaryBg = at.AccentSoft
	lt.PrimaryBorder = at.AccentRing
	lt.PrimaryText = at.Accent
	lt.Text = at.Text
	lt.TextHeading = at.Text
	lt.TextSecondary = at.TextSec
	lt.TextTertiary = at.TextMuted
	lt.TextDescription = at.TextSec
	lt.TextPlaceholder = at.TextMuted
	lt.TextDisabled = at.TextDisabled
	lt.Error = at.Danger
	lt.Success = at.Success
	lt.Warning = at.Warning
	lt.BorderRadius = RadiusTrack
	lt.BorderRadiusSM = RadiusSM
	lt.BorderRadiusXS = RadiusXS
	lt.ControlHeight = HeightControl
	lt.ControlHeightSM = HeightCompact
	lt.FontSize = FontControl
	return lobetheme.NewConfig(lt, lt)
}

type themeCacheKey struct {
	accent ui.Color
	dark   bool
}

var (
	themeCacheMu sync.Mutex
	themeCache   = map[themeCacheKey]*ui.Theme{}
)

func cachedUITheme(accent ui.Color) *ui.Theme {
	return cachedUIThemeWithMode(accent, false)
}

func cachedUIThemeWithMode(accent ui.Color, _ bool) *ui.Theme {
	key := themeCacheKey{accent: accent}
	themeCacheMu.Lock()
	defer themeCacheMu.Unlock()
	if th, ok := themeCache[key]; ok {
		return th
	}
	at := newAppTheme(accent)
	cfg := lobeThemeConfig(at, false)
	th := cfg.Theme(false)
	th.Dark = false
	th.Background = at.Canvas
	th.Surface = at.Surface
	th.SurfaceHover = at.SurfaceHover
	th.SurfacePressed = at.SurfacePress
	th.Border = at.BorderCtrl
	th.Text = at.Text
	th.TextMuted = at.TextMuted
	th.Accent = at.Accent
	th.AccentHover = at.AccentHover
	th.AccentPressed = at.AccentPress
	th.AccentText = at.AccentText
	th.Selection = at.AccentSoft
	th.Focus = at.Accent
	th.Danger = at.Danger
	th.Warning = at.Warning
	th.Success = at.Success
	th.Scrollbar = at.BorderCtrl.Alpha(0.6)
	th.Radius = RadiusSM
	th.Spacing = Space1
	th.Font = fontUI
	th.FontSize = FontControl
	themeCache[key] = th
	return th
}

func applyTheme(c *ui.Context, accentTheme string) {
	th := cachedUIThemeWithMode(accentForTheme(accentTheme), false)
	if c.Theme() != th {
		c.SetTheme(th)
	}
}

func HelperText(c *ui.Context, t *ui.Theme, text string) ui.Element {
	at := appTheme(t)
	return ui.Text(c, text).Font(fontUI).FontSize(FontHelper).FontWeight(400).
		LineHeight(1.5).TextColor(at.TextSec).Wrap().MaxWidth(ControlColumn)
}

func headwordTracking(text string, track float32) float32 {
	if containsCJK(text) {
		return 0
	}
	return track
}

func PageTitle(c *ui.Context, t *ui.Theme, title, sub string) {
	at := appTheme(t)
	ui.Column(c).FillWidth().Gap(Space1).Children(func() {
		ui.Text(c, title).Font(fontUI).FontSize(FontPageTitle).FontWeight(600).
			LineHeight(1.25).TextColor(at.Text).Balance()
		if sub != "" {
			HelperText(c, t, sub).MaxWidth(ContentMaxWidth)
		}
	})
}

func SectionTitle(c *ui.Context, t *ui.Theme, text string) ui.Element {
	at := appTheme(t)
	return ui.Text(c, text).Font(fontUI).FontSize(FontSection).FontWeight(600).
		LineHeight(1.35).TextColor(at.Text)
}

func buttonLabel(c *ui.Context, at AppTheme, label string, color ui.Color) {
	ui.Text(c, label).Font(fontUI).FontSize(FontControl).FontWeight(400).
		TextColor(color).SingleLine()
}

func PrimaryButton(c *ui.Context, t *ui.Theme, label string, disabled ...bool) ui.Element {
	at := appTheme(t)
	if len(disabled) > 0 && disabled[0] {
		b := ui.ButtonBase(c).Height(HeightControl).Radius(RadiusSM).
			Padding(0, Space3).Gap(Space2).Center().
			Background(at.SurfaceHover).Border(1, at.BorderSubtle).
			TextColor(at.TextDisabled).Disabled(true).DimDisabled(false)
		b.Children(func() { buttonLabel(c, at, label, at.TextDisabled) })
		return b
	}
	b := ui.ButtonBase(c).Height(HeightControl).Radius(RadiusSM).
		Padding(0, Space3).Gap(Space2).Center().
		Background(at.Accent).Border(1, at.AccentHover).
		TextColor(at.AccentText)
	if b.Pressed() {
		b.Background(at.AccentPress).Border(1, at.AccentPress)
	} else if b.Hovered() {
		b.Background(at.AccentHover).Border(1, at.AccentPress)
	}
	b.Children(func() { buttonLabel(c, at, label, at.AccentText) })
	return b
}

func SecondaryButton(c *ui.Context, t *ui.Theme, label string, icon ...*ui.SVG) ui.Element {
	at := appTheme(t)
	b := ui.ButtonBase(c).Height(HeightControl).Radius(RadiusSM).
		Padding(0, Space3).Gap(Space2).Center().
		Background(at.Surface).Border(1, at.BorderCtrl).TextColor(at.Text)
	withIcon := len(icon) > 0 && icon[0] != nil
	if withIcon {
		b.PaddingStart(Space3 - 2).PaddingEnd(Space3)
	}
	if b.Pressed() {
		b.Background(at.SurfacePress)
	} else if b.Hovered() {
		b.Background(at.SurfaceHover).Border(1, at.BorderHover)
	}
	b.Children(func() {
		if withIcon {
			ui.Icon(c, icon[0]).Size(IconSize, IconSize).TextColor(at.Text)
		}
		buttonLabel(c, at, label, at.Text)
	})
	return b
}

func LoadingSecondaryButton(c *ui.Context, t *ui.Theme, idleLabel, busyLabel string, busy bool, icon ...*ui.SVG) ui.Element {
	if !busy {
		return SecondaryButton(c, t, idleLabel, icon...)
	}
	at := appTheme(t)
	b := ui.ButtonBase(c).Height(HeightControl).Radius(RadiusSM).
		Padding(0, Space3).Gap(Space2).Center().
		Background(at.SurfaceHover).Border(1, at.BorderSubtle).
		TextColor(at.TextSec).Disabled(true).DimDisabled(false)
	b.Children(func() {
		ui.Spinner(c).Size(13, 13).TextColor(at.Accent)
		buttonLabel(c, at, busyLabel, at.TextSec)
	})
	return b
}

func GhostButton(c *ui.Context, t *ui.Theme, label string) ui.Element {
	at := appTheme(t)
	b := ui.ButtonBase(c).Height(HeightControl).Radius(RadiusSM).
		Padding(0, Space2).Gap(Space2).Center().
		Background(ui.Transparent).BorderWidth(0).TextColor(at.TextSec)
	if b.Hovered() {
		b.Background(at.SurfaceHover)
	}
	if label != "" {
		b.Children(func() { buttonLabel(c, at, label, at.TextSec) })
	}
	return b
}

func AccentSoftButton(c *ui.Context, t *ui.Theme, label string) ui.Element {
	at := appTheme(t)
	b := ui.ButtonBase(c).Height(HeightControl).Radius(RadiusSM).
		Padding(0, Space3).Gap(Space2).Center().
		Background(at.AccentSoft).Border(1, at.AccentRing).TextColor(at.AccentPress)
	if b.Pressed() {
		b.Background(at.AccentRing)
	} else if b.Hovered() {
		b.Background(at.Accent.Alpha(0.18)).Border(1, at.Accent)
	}
	b.Children(func() { buttonLabel(c, at, label, at.AccentPress) })
	return b
}

func DangerGhostButton(c *ui.Context, t *ui.Theme, label string) ui.Element {
	at := appTheme(t)
	fg := at.TextMuted
	bg := ui.Transparent
	b := ui.ButtonBase(c).Height(HeightCompact).Radius(RadiusSM).
		Padding(0, Space3).Gap(Space2).Center().BorderWidth(0)
	hovered := b.Hovered()
	if hovered {
		fg, bg = at.Danger, at.DangerHoverBg
	}
	b.Background(bg).TextColor(fg)
	b.Children(func() { buttonLabel(c, at, label, fg) })
	return b
}

func DangerConfirmButton(c *ui.Context, t *ui.Theme, label string) ui.Element {
	at := appTheme(t)
	bg := dangerSoft(t)
	border := dangerLine(t)
	b := ui.ButtonBase(c).Height(HeightCompact).Radius(RadiusSM).
		Padding(0, Space3).Gap(Space2).Center().TextColor(at.Danger)
	if b.Pressed() {
		bg = at.Danger.Alpha(0.20)
		border = at.Danger
	} else if b.Hovered() {
		bg = at.Danger.Alpha(0.15)
		border = at.Danger
	}
	b.Background(bg).Border(1, border)
	b.Children(func() { buttonLabel(c, at, label, at.Danger) })
	return b
}

func IconButton(c *ui.Context, t *ui.Theme, icon *ui.SVG, tip string) ui.Element {
	at := appTheme(t)
	b := ui.ButtonBase(c).Height(HeightIconMd).Width(HeightIconMd).
		Radius(RadiusSM).Center().Background(ui.Transparent).BorderWidth(0).
		Label(tip).Tooltip(tip)
	fg := at.TextSec
	if b.Hovered() {
		b.Background(at.SurfaceHover)
		fg = at.Text
	}
	if b.Pressed() {
		b.Background(at.SurfacePress)
		fg = at.Text
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(IconSize, IconSize).TextColor(fg)
	})
	AppTooltip(c, b, tip)
	return b
}

func SurfaceCard(c *ui.Context, t *ui.Theme) ui.Element {
	at := appTheme(t)
	return ui.Box(c).FillWidth().Padding(Space3, Space4).Radius(RadiusTrack).
		Background(at.Surface).Border(1, at.BorderSubtle)
}

func PaperPane(c *ui.Context, t *ui.Theme) ui.Element {
	at := appTheme(t)
	return ui.Box(c).Radius(RadiusWindow).Background(at.Surface).
		Border(1, at.BorderSubtle).Clip()
}

func Keycap(c *ui.Context, at AppTheme, label string) ui.Element {
	el := ui.Box(c).Height(24).Padding(0, 6).Radius(RadiusXS).
		Background(at.SurfaceHover).Border(1, at.BorderCtrl).Center().Shrink(0)
	el.Children(func() {
		ui.Text(c, label).Font(fontMono).FontSize(FontKeycap).FontWeight(400).
			TextColor(at.TextSec).SingleLine()
	})
	return el
}

type settingCard struct {
	c    *ui.Context
	t    *ui.Theme
	rows int
}

func (sc *settingCard) divider() {
	if sc.rows > 0 {
		at := appTheme(sc.t)
		ui.Box(sc.c).FillWidth().Height(1).Background(at.BorderSubtle)
	}
	sc.rows++
}

func (sc *settingCard) Row(label, desc string, control func()) {
	sc.divider()
	SettingRow(sc.c, sc.t, label, desc, control)
}

func (sc *settingCard) Slider(label, desc, valueText string, buildSlider func()) {
	sc.divider()
	SettingSliderRow(sc.c, sc.t, label, desc, valueText, buildSlider)
}

func (sc *settingCard) Long(label, desc string, control func() ui.Element) {
	sc.divider()
	LongField(sc.c, sc.t, label, desc, control)
}

func (sc *settingCard) Custom(fn func()) {
	sc.divider()
	fn()
}

func SettingCard(c *ui.Context, t *ui.Theme, title string, fn func(*settingCard)) {
	at := appTheme(t)
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		if title != "" {
			SectionTitle(c, t, title)
		}
		ui.Box(c).FillWidth().Height(1).Background(at.BorderHairline)
		sc := &settingCard{c: c, t: t}
		ui.Column(c).FillWidth().Children(func() {
			fn(sc)
		})
	})
}

func SettingRow(c *ui.Context, t *ui.Theme, label, desc string, control func()) {
	at := appTheme(t)
	ui.Box(c).FillWidth().Padding(Space3, Space4).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space4).Wrap().Children(func() {
			var labelEl ui.Element
			ui.Column(c).Width(212).Gap(Space1).Shrink(0).Children(func() {
				labelEl = ui.Text(c, label).Font(fontUI).FontSize(FontControl).FontWeight(400).
					TextColor(at.Text).Wrap()
				if desc != "" {
					HelperText(c, t, desc).Wrap()
				}
			})
			ctrl := ui.Column(c).Grow(1).MinWidth(0).Children(control)
			if labelEl.Valid() {
				ctrl.LabelledBy(labelEl)
			}
		})
	})
}

func SettingSliderRow(c *ui.Context, t *ui.Theme, label, desc, valueText string, buildSlider func()) {
	at := appTheme(t)
	ui.Box(c).FillWidth().Padding(Space3, Space4).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space4).Wrap().Children(func() {
			var labelEl ui.Element
			ui.Column(c).Width(212).Gap(Space1).Shrink(0).Children(func() {
				labelEl = ui.Text(c, label).Font(fontUI).FontSize(FontControl).FontWeight(400).
					TextColor(at.Text).Wrap()
				if desc != "" {
					HelperText(c, t, desc).Wrap()
				}
			})
			ctrl := ui.Row(c).Grow(1).MinWidth(0).Wrap().AlignItems(ui.Center).Gap(Space3).Children(func() {
				buildSlider()
				ui.Text(c, valueText).Font(fontUI).FontFeatures("tnum").
					FontSize(FontHelper).FontWeight(400).TextColor(at.TextSec).SingleLine().Shrink(0)
			})
			if labelEl.Valid() {
				ctrl.LabelledBy(labelEl)
			}
		})
	})
}

func LongField(c *ui.Context, t *ui.Theme, label, desc string, control func() ui.Element) {
	at := appTheme(t)
	ui.Box(c).FillWidth().Padding(Space4).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(ContentMaxWidth).Gap(Space2).Children(func() {
			labelEl := ui.Text(c, label).Font(fontUI).FontSize(FontControl).
				FontWeight(400).TextColor(at.TextSec)
			ctrl := control()
			var captionEl ui.Element
			if desc != "" {
				captionEl = HelperText(c, t, desc)
			}
			ctrl.LabelledBy(labelEl)
			if captionEl.Valid() {
				ctrl.DescribedBy(captionEl)
			}
		})
	})
}

func SegmentedControl(c *ui.Context, selected *int, labels ...string) ui.Element {
	return segmentedControlWithHeight(c, selected, HeightControl, labels...)
}

func SegmentedControlCompact(c *ui.Context, selected *int, labels ...string) ui.Element {
	return segmentedControlWithHeight(c, selected, HeightCompact, labels...)
}

func segmentedControlWithHeight(c *ui.Context, selected *int, height float32, labels ...string) ui.Element {
	at := appTheme(c.Theme())
	n := len(labels)
	pad := float32(2)
	segH := height - pad*2
	hPad := Space3
	minSegW := float32(44)
	if height <= HeightCompact {
		hPad = Space2 + 2
		minSegW = 36
	}
	widths := make([]float32, n)
	offsets := make([]float32, n)
	var total float32
	for i, label := range labels {
		w, _ := c.MeasureText(0, ui.Span{Text: label, Font: fontUI, Size: FontControl, Weight: 400})
		segW := w + hPad*2
		if segW < minSegW {
			segW = minSegW
		}
		offsets[i] = total
		widths[i] = segW
		total += segW
	}
	sel := *selected
	if sel < 0 {
		sel = 0
	}
	if n > 0 && sel >= n {
		sel = n - 1
	}
	parts := ui.SegmentedBase(c, selected, n)
	trackBg := at.Text.Alpha(0.055)
	dividerCol := at.Text.Alpha(0.11)
	pressBg := at.Text.Alpha(0.08)
	pillCol := at.Surface
	pillRadius := RadiusSM
	var pillX, pillW float32
	if n > 0 {
		anim := ui.Animation{Spring: ui.SpringOptions{Duration: 170 * time.Millisecond, Bounce: 0.04}}
		pillX = parts.Track.AnimateTo("seg_x", offsets[sel], anim)
		pillW = parts.Track.AnimateTo("seg_w", widths[sel], anim)
	}
	track := parts.Track.Width(total + pad*2).Height(height).Radius(RadiusTrack).Padding(pad).
		AlignItems(ui.Center).Shrink(0).
		Background(trackBg).Draw(func(p *ui.Painter, r ui.Rect) {
		if n == 0 {
			return
		}
		for i := 1; i < n; i++ {
			x := offsets[i]
			if x >= pillX-2 && x <= pillX+pillW+2 {
				continue
			}
			p.Fill(ui.Rect{X: r.X + pad + x - 0.5, Y: r.Y + 6, W: 1, H: r.H - 12}, dividerCol, 0)
		}
		pill := ui.Rect{X: r.X + pad + pillX, Y: r.Y + pad, W: pillW, H: r.H - pad*2}
		p.Fill(pill, pillCol, pillRadius)
	})
	track.Children(func() {
		for i, label := range labels {
			seg := parts.Segment(i).Width(widths[i]).Height(segH).Radius(pillRadius).
				Center().Shrink(0)
			active := i == sel
			ink := at.TextSec
			weight := 400
			if active {
				ink = at.Text
				weight = 400
			} else if seg.Pressed() {
				seg.Background(pressBg)
				ink = at.Text
			} else if seg.Hovered() {
				ink = at.Text
			}
			seg.TextColor(ink)
			seg.Children(func() {
				ui.Text(c, label).Font(fontUI).FontSize(FontControl).
					FontWeight(weight).TextColor(ink).SingleLine()
			})
		}
	})
	return track
}

type SegmentedOption[T comparable] struct {
	Value T
	Label string
}

func SegmentedControlMapped[T comparable](c *ui.Context, compact bool, current T, onSelect func(T), opts ...SegmentedOption[T]) {
	idx := 0
	labels := make([]string, len(opts))
	for i, opt := range opts {
		labels[i] = opt.Label
		if opt.Value == current {
			idx = i
		}
	}
	var seg ui.Element
	if compact {
		seg = SegmentedControlCompact(c, &idx, labels...)
	} else {
		seg = SegmentedControl(c, &idx, labels...)
	}
	seg.OnChange(func() {
		if idx >= 0 && idx < len(opts) {
			onSelect(opts[idx].Value)
		}
	})
}

func field(c *ui.Context, t *ui.Theme, label, desc string, build func() ui.Element) {
	at := appTheme(t)
	ui.Row(c).FillWidth().Gap(fieldGap).AlignItems(ui.Start).Children(func() {
		labelEl := ui.Text(c, label).Font(fontUI).FontSize(FontSection).
			FontWeight(600).TextColor(at.Text).Width(LabelColumn).Wrap()
		var captionEl ui.Element
		ui.Column(c).FillWidth().MaxWidth(ControlColumn).Gap(Space2).Children(func() {
			ctrl := build()
			if desc != "" {
				captionEl = HelperText(c, t, desc)
			}
			ctrl.LabelledBy(labelEl)
			if captionEl.Valid() {
				ctrl.DescribedBy(captionEl)
			}
		})
	})
}

func dangerSoft(t *ui.Theme) ui.Color { return appTheme(t).DangerHoverBg }
func dangerLine(t *ui.Theme) ui.Color { return appTheme(t).Danger.Alpha(0.35) }

const inkRuleWidth float32 = 3

func noticeBg(t *ui.Theme) ui.Color {
	return appTheme(t).TintSurface
}

func noticeBorder(t *ui.Theme) ui.Color {
	return appTheme(t).TintBorder
}

func noticeText(t *ui.Theme) ui.Color {
	return appTheme(t).TextSec
}

func cefrColors(t *ui.Theme, level string) (bg, fg ui.Color) {
	at := appTheme(t)
	switch {
	case strings.HasPrefix(level, "C"):
		return at.SurfaceSubtle, at.Text
	case strings.HasPrefix(level, "B"):
		return at.SurfaceSubtle, at.TextSec
	}
	return at.SurfaceSubtle, at.TextMuted
}

func memoryTipColors(t *ui.Theme) (bg, border, title, body ui.Color) {
	at := appTheme(t)
	return at.TintSurface, at.TintBorder, at.TextSec, at.Text
}

func saveButtonColors(t *ui.Theme) (bg, fg, hover, press ui.Color) {
	at := appTheme(t)
	return at.Accent, at.AccentText, at.AccentHover, at.AccentPress
}

func saveButtonStyle(b ui.Element, t *ui.Theme) ui.Color {
	bg, fg, hover, press := saveButtonColors(t)
	switch {
	case b.Pressed():
		bg = press
	case b.Hovered():
		bg = hover
	}
	b.Background(bg).TextColor(fg)
	return fg
}

func saveButtonColor(t *ui.Theme) ui.Color {
	bg, _, _, _ := saveButtonColors(t)
	return bg
}

func saveButtonTextColor(t *ui.Theme) ui.Color {
	_, fg, _, _ := saveButtonColors(t)
	return fg
}

type chipTone int

const (
	chipTonePrimary chipTone = iota
	chipToneInk
)

type chipTipStyle struct {
	bg        ui.Color
	border    ui.Color
	fg        ui.Color
	kbdBg     ui.Color
	kbdBorder ui.Color
	kbdFg     ui.Color
}

func chipSurface(t *ui.Theme) ui.Color {
	return appTheme(t).Surface
}

func chipBorderColor(t *ui.Theme) ui.Color {
	return appTheme(t).BorderWindow
}

func chipToneColors(t *ui.Theme, tone chipTone) (fg, wash ui.Color) {
	at := appTheme(t)
	if tone == chipTonePrimary {
		return at.Accent, at.Accent.Alpha(0.10)
	}
	return at.TextSec, at.Text.Alpha(0.06)
}

func chipIconHover(t *ui.Theme) ui.Color {
	return appTheme(t).Text
}

func chipTipPalette(t *ui.Theme) chipTipStyle {
	at := appTheme(t)
	return chipTipStyle{
		bg:        at.SurfaceElev,
		border:    at.BorderWindow,
		fg:        at.Text,
		kbdBg:     at.SurfaceHover,
		kbdBorder: at.BorderCtrl,
		kbdFg:     at.TextSec,
	}
}

func chipTipColors(t *ui.Theme) (bg, fg ui.Color) {
	p := chipTipPalette(t)
	return p.bg, p.fg
}

func isTooltipShortcut(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 28 {
		return false
	}
	hasAlphaNum := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch < 0x20 || ch > 0x7E {
			return false
		}
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
			hasAlphaNum = true
		}
	}
	if !hasAlphaNum {
		return false
	}
	if strings.ContainsAny(s, "+/") {
		return true
	}
	switch strings.ToLower(s) {
	case "esc", "escape", "enter", "return", "space", "tab",
		"up", "down", "left", "right", "home", "end",
		"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12":
		return true
	}
	return false
}

func splitTooltipTitleShortcut(tip string) (title, shortcut string) {
	tip = strings.TrimSpace(tip)
	if tip == "" {
		return "", ""
	}
	type pair struct{ open, close string }
	for _, p := range []pair{{"（", "）"}, {"(", ")"}} {
		if !strings.HasSuffix(tip, p.close) {
			continue
		}
		idx := strings.LastIndex(tip, p.open)
		if idx <= 0 {
			continue
		}
		cand := strings.TrimSpace(tip[idx+len(p.open) : len(tip)-len(p.close)])
		head := strings.TrimSpace(tip[:idx])
		if head != "" && isTooltipShortcut(cand) {
			return head, cand
		}
	}
	return tip, ""
}

func renderTipLabelRow(c *ui.Context, title, shortcut string, p chipTipStyle) {
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, title).Font(fontUI).FontSize(FontHelper).FontWeight(400).
			TextColor(p.fg).SingleLine().MaxLines(1)
		if shortcut != "" {
			ui.Box(c).Radius(RadiusXS).Padding(1, 5).
				Background(p.kbdBg).Border(1, p.kbdBorder).
				Children(func() {
					ui.Text(c, shortcut).Font(fontMono).FontFeatures("tnum").
						FontSize(FontKeycap).FontWeight(400).LineHeight(1.25).
						TextColor(p.kbdFg).SingleLine().MaxLines(1)
				})
		}
	})
}

func AppTooltip(c *ui.Context, anchor ui.Element, tip string) {
	if tip == "" {
		return
	}
	anchor.Description(tip)
	title, shortcut := splitTooltipTitleShortcut(tip)
	t := c.Theme()
	p := chipTipPalette(t)
	at := appTheme(t)
	ui.TooltipBase(c, anchor, func(el ui.Element) {
		el.Padding(5, 9).Radius(RadiusSM).
			Background(p.bg).Border(1, p.border).
			Shadow(0, 4, 12, 0, at.ShadowColor).
			AttachTo(anchor, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, 6, 0).
			Children(func() {
				renderTipLabelRow(c, title, shortcut, p)
			})
	})
}

func grammarInkFor(t *ui.Theme) grammarInk {
	at := appTheme(t)
	connText := ui.Hex("#2F4A2B")
	return grammarInk{
		body:           at.Text,
		predicate:      at.Accent,
		predicateLine:  at.Accent,
		muted:          at.TextMuted,
		connector:      at.TextSec,
		clauseTint:     ui.Hex("#1D4E89").Alpha(0.10),
		clauseText:     at.TextSec,
		subjectLine:    ui.Hex("#2F4A2B"),
		objectLine:     ui.Hex("#1D4E89"),
		complementLine: ui.Hex("#3E4C5E"),
		adverbialLine:  ui.Hex("#3E4C5E"),
		connectorText:  connText,
		connectorRing:  connText.Alpha(0.82),
		obstacleStar:   ui.Hex("#9A2E1B"),
		highlightFill:  ui.Hex("#FFE7C7").Alpha(0.75),
		targetPillBg:   connText.Alpha(0.14),
		targetPillRing: connText.Alpha(0.50),
		arrowStroke:    connText,
	}
}

func withAlpha(c ui.Color, a float32) ui.Color {
	if a < 0 {
		a = 0
	}
	if a > 1 {
		a = 1
	}
	c.A = uint8(float32(c.A) * a)
	return c
}

type grammarClauseColors struct {
	wash      ui.Color
	badgeBg   ui.Color
	badgeText ui.Color
}

func grammarClausePalette(t *ui.Theme, tag string) grammarClauseColors {
	at := appTheme(t)
	wash := at.Accent.Alpha(0.14)
	switch {
	case strings.Contains(tag, "状"):
		wash = at.Accent.Alpha(0.11)
	case strings.Contains(tag, "定") || strings.Contains(tag, "同位"):
		wash = at.Accent.Alpha(0.14)
	case strings.Contains(tag, "宾") || strings.Contains(tag, "主") || strings.Contains(tag, "表"):
		wash = at.Accent.Alpha(0.17)
	}
	badgeText := at.AccentPress.Mix(at.Text, 0.40)
	return grammarClauseColors{
		wash:      wash,
		badgeBg:   at.Accent.Alpha(0.30),
		badgeText: badgeText,
	}
}

type grammarPhraseColors struct {
	wash      ui.Color
	badgeBg   ui.Color
	badgeText ui.Color
	border    ui.Color
	bracket   ui.Color
	text      ui.Color
	underline ui.Color
}

func activeAccentValue(t *ui.Theme) string {
	for _, choice := range accentChoices {
		if choice.Light == t.Accent {
			return choice.Value
		}
	}
	return "sky"
}

func grammarPhraseFamily(tag string) string {
	switch {
	case strings.Contains(tag, "分词") || strings.Contains(tag, "不定式") || strings.Contains(tag, "动名"):
		return "nonfinite"
	case strings.Contains(tag, "同位") || strings.Contains(tag, "插入"):
		return "appositive"
	default:
		return "prep"
	}
}

func grammarPhrasePalette(t *ui.Theme, tag string) grammarPhraseColors {
	at := appTheme(t)
	accentName := activeAccentValue(t)
	family := grammarPhraseFamily(tag)

	var base ui.Color
	switch family {
	case "nonfinite":
		base = ui.Hex("#A14A07")
		if accentName == "coral" {
			base = ui.Hex("#3F6212")
		}
	case "appositive":
		base = ui.Hex("#7E22CE")
		if accentName == "violet" {
			base = ui.Hex("#9F1239")
		}
	default:
		base = ui.Hex("#0F766E")
		if accentName == "mint" {
			base = ui.Hex("#3749B8")
		}
	}

	return grammarPhraseColors{
		wash:      base.Alpha(0.09),
		badgeBg:   base.Alpha(0.18),
		badgeText: base.Mix(at.Text, 0.40),
		border:    base.Alpha(0.32),
		bracket:   base.Alpha(0.72),
		text:      base.Mix(at.Text, 0.45),
		underline: base.Alpha(0.65),
	}
}

type grammarDifficultyColors struct {
	surface    ui.Color
	border     ui.Color
	heading    ui.Color
	icon       ui.Color
	count      ui.Color
	chipBg     ui.Color
	chipBorder ui.Color
	chipText   ui.Color
	dot        ui.Color
	span       ui.Color
	note       ui.Color
}

func grammarDifficultyPalette(at AppTheme) grammarDifficultyColors {
	return grammarDifficultyColors{
		surface:    at.SurfaceHover,
		border:     at.BorderSubtle,
		heading:    at.TextSec,
		icon:       at.TextMuted,
		count:      at.TextMuted,
		chipBg:     at.Surface,
		chipBorder: at.BorderSubtle,
		chipText:   at.TextSec,
		dot:        at.Accent,
		span:       at.Text,
		note:       at.TextSec,
	}
}

func grammarHeaderColors(t *ui.Theme) (bg, border, text ui.Color) {
	at := appTheme(t)
	return at.AccentSoft, at.AccentRing, at.AccentPress
}

func grammarToggleOnColors(t *ui.Theme) (bg, text, border ui.Color) {
	at := appTheme(t)
	return at.AccentSoft, at.AccentPress, at.AccentRing
}
