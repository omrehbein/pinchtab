//go:build !windows && !linux

package main

import "fmt"

func forceKillProcess(pid int) error {
	return fmt.Errorf("cannot retain a stable reference to background server pid %d on this platform; refusing force stop", pid)
}
