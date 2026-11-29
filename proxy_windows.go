//go:build windows

package main

import (
	"golang.org/x/sys/windows/registry"
)

func readWindowsSystemProxy() systemProxyState {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return systemProxyState{}
	}
	defer k.Close()

	enabled, _, err := k.GetIntegerValue("ProxyEnable")
	if err != nil || enabled == 0 {
		return systemProxyState{}
	}
	server, _, _ := k.GetStringValue("ProxyServer")
	override, _, _ := k.GetStringValue("ProxyOverride")
	return systemProxyState{
		enabled:  true,
		server:   server,
		override: override,
	}
}
