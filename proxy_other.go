//go:build !windows

package main

func readWindowsSystemProxy() systemProxyState {
	return systemProxyState{}
}
