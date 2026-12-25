package main

import (
	"github.com/egoist/mygo/ui"
)

// applyMobileTheme is kept as a thin alias so legacy mobile call sites resolve to
// the shared daylight theme. Dark mode was removed across all platforms.
func applyMobileTheme(c *ui.Context, accentTheme string) {
	applyTheme(c, accentTheme)
}
