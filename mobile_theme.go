package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

func newDarkAppTheme() AppTheme {
	accent := ui.Hex("#58A6FF")
	accentHover := ui.Hex("#79B8FF")
	accentPress := ui.Hex("#388BFD")
	accentSoft := ui.Hex("#1A2B45")
	accentRing := ui.Hex("#2F4F7F")
	text := ui.Hex("#E6EDF3")
	danger := ui.Hex("#F85149")
	return AppTheme{
		Canvas:         ui.Hex("#0D1117"),
		ListPane:       ui.Hex("#131820"),
		Surface:        ui.Hex("#161B22"),
		SurfaceSubtle:  ui.Hex("#21262D"),
		SurfaceElev:    ui.Hex("#1C2128"),
		SurfaceHover:   ui.Hex("#282E36"),
		SurfacePress:   ui.Hex("#30363D"),
		InputRecessed:  ui.Hex("#1E242C"),
		Text:           text,
		TextSec:        ui.Hex("#9BA7B4"),
		TextMuted:      ui.Hex("#8B949E"),
		TextDisabled:   text.Alpha(0.34),
		BorderHairline: ui.Hex("#262C36"),
		BorderSubtle:   ui.Hex("#30363D"),
		BorderCtrl:     ui.Hex("#3D444D"),
		BorderHover:    ui.Hex("#586069"),
		BorderWindow:   ui.Hex("#30363D"),
		SheetBorder:    ui.Hex("#30363D"),
		Accent:         accent,
		AccentHover:    accentHover,
		AccentPress:    accentPress,
		AccentSoft:     accentSoft,
		AccentRing:     accentRing,
		AccentText:     ui.Hex("#0D1117"),
		Danger:         danger,
		DangerHoverBg:  danger.Alpha(0.16),
		Success:        ui.Hex("#3FB950"),
		SuccessSoft:    ui.Hex("#3FB950").Alpha(0.16),
		Warning:        ui.Hex("#D29922"),
		ShadowColor:    ui.RGBA(0, 0, 0, 0.45),
		SheetShadow:    ui.RGBA(0, 0, 0, 0.30),
		BtnShadow:      ui.RGBA(0, 0, 0, 0.35),
		InsetColor:     ui.Transparent,
		TintSurface:    accentSoft,
		TintBorder:     accentRing,
	}
}

func resolveMobileDarkTheme(t *ui.Theme) (AppTheme, bool) {
	if t != nil && t.Dark {
		return newDarkAppTheme(), true
	}
	return AppTheme{}, false
}

func applyMobileTheme(c *ui.Context, accentTheme string) {
	dark := strings.EqualFold(strings.TrimSpace(accentTheme), "dark")
	th := cachedUIThemeWithMode(accentForTheme(accentTheme), dark)
	if c.Theme() != th {
		c.SetTheme(th)
	}
}
