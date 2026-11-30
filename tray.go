package main

import (
	_ "embed"
)

//go:embed resources/tray.png
var embeddedTrayIcon []byte

func trayIcon() []byte {
	return embeddedTrayIcon
}
