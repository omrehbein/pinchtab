//go:build linux

package main

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func forceKillProcess(pid int) error {
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return fmt.Errorf("acquire stable server process reference: %w", err)
	}
	defer func() { _ = unix.Close(fd) }()
	info, ok := readServerPID(stateDirForConfig(loadConfig()))
	if !ok || info.PID != pid {
		return fmt.Errorf("background server identity changed; refusing force stop")
	}
	if err := verifyServerPIDInfo(info); err != nil {
		return err
	}
	if err := unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0); err != nil && err != unix.ESRCH {
		return err
	}
	return nil
}
