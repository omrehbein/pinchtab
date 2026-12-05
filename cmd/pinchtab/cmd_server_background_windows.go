//go:build windows

package main

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/shirou/gopsutil/v4/process"
)

var (
	modkernel32            = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess        = modkernel32.NewProc("OpenProcess")
	procGetExitCodeProcess = modkernel32.NewProc("GetExitCodeProcess")
)

const (
	processQueryLimitedInfo = 0x1000
	stillActive             = 259 // STILL_ACTIVE / STATUS_PENDING — process has not exited
)

// processAlive confirms a process is still running. os.FindProcess/Signal(0) is
// useless on Windows (FindProcess always succeeds and Go has no Unix signals), so
// open a query handle (lookup) and check the exit code (confirm running): alive
// iff the exit code is STILL_ACTIVE. Mirrors
// internal/orchestrator/process_windows.go.
func processAlive(pid int) bool {
	handle, _, err := procOpenProcess.Call(uintptr(processQueryLimitedInfo), 0, uintptr(pid))
	if handle == 0 {
		// Only a missing PID proves exit; access failures remain inconclusive.
		return !errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer func() { _ = syscall.CloseHandle(syscall.Handle(handle)) }()

	var exitCode uint32
	ret, _, _ := procGetExitCodeProcess.Call(handle, uintptr(unsafe.Pointer(&exitCode)))
	if ret == 0 {
		return true // Inconclusive observation must not authorize replacement.
	}
	return exitCode == stillActive
}

func readNativeProcessCommand(pid int) (string, error) {
	proc, err := process.NewProcess(int32(pid))
	if err != nil {
		return "", err
	}
	args, err := proc.CmdlineSlice()
	if err != nil {
		return "", err
	}
	return strings.Join(args, " "), nil
}

func forceKillProcess(pid int) error {
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	info, ok := readServerPID(stateDirForConfig(loadConfig()))
	if !ok || info.PID != pid {
		return fmt.Errorf("background server identity changed; refusing force stop")
	}
	if err := verifyServerPIDInfo(info); err != nil {
		return err
	}
	state, err := windows.WaitForSingleObject(handle, 0)
	if err != nil {
		return err
	}
	if state == windows.WAIT_OBJECT_0 {
		return nil
	}
	if state != uint32(windows.WAIT_TIMEOUT) {
		return fmt.Errorf("background process state is inconclusive: %d", state)
	}
	return windows.TerminateProcess(handle, 1)
}
