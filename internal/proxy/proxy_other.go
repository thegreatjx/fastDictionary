//go:build !windows

package proxy

func readSystemProxy() SystemState {
	return SystemState{}
}
