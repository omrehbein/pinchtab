//go:build !windows

package bridge

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

func isChromePIDRunning(pid int) (bool, error) {
	if pid <= 0 {
		return false, nil
	}
	err := syscall.Kill(pid, syscall.Signal(0))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, syscall.ESRCH) {
		return false, nil
	}
	if errors.Is(err, syscall.EPERM) {
		return true, nil
	}
	return false, err
}

func isPinchTabProcess(pid int) bool {
	if pid <= 0 {
		return false
	}
	cmd := exec.Command("ps", "-p", fmt.Sprintf("%d", pid), "-o", "args=") // #nosec G204 -- pid is an int, not user-controlled string
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	line := strings.ToLower(string(out))
	return strings.Contains(line, "pinchtab")
}
