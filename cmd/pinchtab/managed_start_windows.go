//go:build windows

package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
)

// awaitManagedBridgeStart is the managed child's startup barrier: no browser
// can be spawned until this process joins its parent's private job.
func awaitManagedBridgeStart() error {
	raw, managed := os.LookupEnv("PINCHTAB_MANAGED_BRIDGE_JOB")
	if !managed {
		return nil // Standalone bridges have no parent-owned cohort.
	}
	_ = os.Unsetenv("PINCHTAB_MANAGED_BRIDGE_JOB")
	value, err := strconv.ParseUint(raw, 10, strconv.IntSize)
	if err != nil || value == 0 {
		return fmt.Errorf("invalid managed bridge job handle")
	}
	job := windows.Handle(value)
	defer func() { _ = windows.CloseHandle(job) }()
	var ready [1]byte
	if _, err := io.ReadFull(os.Stdin, ready[:]); err != nil {
		return fmt.Errorf("managed bridge startup barrier not released: %w", err)
	}
	if ready[0] != 1 {
		return fmt.Errorf("managed bridge startup barrier sent invalid release byte")
	}
	current, err := windows.GetCurrentProcess()
	if err != nil {
		return fmt.Errorf("get managed bridge process handle: %w", err)
	}
	if err := windows.AssignProcessToJobObject(job, current); err != nil {
		return fmt.Errorf("join managed bridge job: %w", err)
	}
	// Refuse to launch Chrome when a host job permits descendants to escape.
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	if err := windows.QueryInformationJobObject(job, 9, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)), nil); err != nil {
		return fmt.Errorf("verify managed bridge job limits: %w", err)
	}
	if limits.BasicLimitInformation.LimitFlags&(0x2000|0x1000|0x800) != 0x2000 {
		return fmt.Errorf("managed bridge job lacks kill-on-close or permits breakaway")
	}
	return nil
}
