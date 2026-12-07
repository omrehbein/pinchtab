//go:build windows

package orchestrator

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	managedBridgeJobEnv                 = "PINCHTAB_MANAGED_BRIDGE_JOB"
	jobObjectExtendedLimitInformation   = 9
	jobObjectBasicAccountingInformation = 1
	jobObjectLimitKillOnJobClose        = 0x2000
	duplicateSameAccess                 = 0x2
)

type ownedProcessCohort struct {
	job        windows.Handle
	start      *os.File
	childStart *os.File
	childJob   windows.Handle
	mu         sync.Mutex
	closed     bool
}

// prepareOwnedProcessCohort creates a private job before the bridge exists.
// The child assigns itself before it can launch Chrome; no PID lookup is used.
func prepareOwnedProcessCohort(cmd *exec.Cmd, args []string) (*ownedProcessCohort, error) {
	if len(args) == 0 || args[0] != "bridge" {
		return &ownedProcessCohort{}, nil
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("create managed bridge job: %w", err)
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = jobObjectLimitKillOnJobClose
	if _, err := windows.SetInformationJobObject(job, jobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		_ = windows.CloseHandle(job)
		return nil, fmt.Errorf("set managed bridge job containment: %w", err)
	}
	current, err := windows.GetCurrentProcess()
	if err != nil {
		_ = windows.CloseHandle(job)
		return nil, fmt.Errorf("get parent handle for managed bridge job: %w", err)
	}
	var childJob windows.Handle
	if err := windows.DuplicateHandle(current, job, current, &childJob, 0, true, duplicateSameAccess); err != nil {
		_ = windows.CloseHandle(job)
		return nil, fmt.Errorf("inherit managed bridge job handle: %w", err)
	}
	childStart, start, err := os.Pipe()
	if err != nil {
		_ = windows.CloseHandle(childJob)
		_ = windows.CloseHandle(job)
		return nil, fmt.Errorf("prepare managed bridge startup barrier: %w", err)
	}
	cmd.Stdin = childStart
	cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(childJob)}}
	cmd.Env = append(cmd.Env, managedBridgeJobEnv+"="+strconv.FormatUint(uint64(childJob), 10))
	return &ownedProcessCohort{job: job, start: start, childStart: childStart, childJob: childJob}, nil
}

func (c *ownedProcessCohort) release(_ *exec.Cmd) error {
	if c.job == 0 {
		return nil
	}
	_ = c.childStart.Close()
	c.childStart = nil
	_ = windows.CloseHandle(c.childJob)
	c.childJob = 0
	_, err := c.start.Write([]byte{1})
	_ = c.start.Close()
	c.start = nil
	if err != nil {
		return fmt.Errorf("release managed bridge startup barrier: %w", err)
	}
	return nil
}

func (c *ownedProcessCohort) terminate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.job != 0 && !c.closed {
		_ = windows.TerminateJobObject(c.job, 1)
	}
}

func (c *ownedProcessCohort) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	if c.start != nil {
		_ = c.start.Close()
		c.start = nil
	}
	if c.childStart != nil {
		_ = c.childStart.Close()
		c.childStart = nil
	}
	if c.childJob != 0 {
		_ = windows.CloseHandle(c.childJob)
		c.childJob = 0
	}
	if c.job != 0 {
		_ = windows.CloseHandle(c.job)
		c.job = 0
	}
}

// The only handles in this job belong to the managed bridge and its descendants.
// A failed query never proves the browser exited: keep the job and fail closed.
func (c *ownedProcessCohort) reap() error {
	if c.job == 0 {
		return nil
	}
	c.terminate()
	deadline := time.Now().Add(jobReapGrace)
	for {
		var info struct {
			TotalUserTime, TotalKernelTime                                                 int64
			ThisPeriodTotalUserTime, ThisPeriodTotalKernelTime                             int64
			TotalPageFaultCount, TotalProcesses, ActiveProcesses, TotalTerminatedProcesses uint32
		}
		err := windows.QueryInformationJobObject(c.job, jobObjectBasicAccountingInformation,
			uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil)
		if err != nil {
			return fmt.Errorf("query owned bridge job processes: %w", err)
		}
		if info.ActiveProcesses == 0 {
			c.close()
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%d owned bridge job processes remain", info.ActiveProcesses)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func setProcGroup(cmd *exec.Cmd) {}

var (
	modkernel32            = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess        = modkernel32.NewProc("OpenProcess")
	procGetExitCodeProcess = modkernel32.NewProc("GetExitCodeProcess")
)

const (
	processQueryLimitedInfo = 0x1000
	stillActive             = 259 // STATUS_PENDING — process has not exited
)

func processAlive(pid int) bool {
	// On Windows, os.Process.Signal(0) always fails because Go does not
	// support signals on Windows (only os.Kill via TerminateProcess).
	// Instead, use OpenProcess + GetExitCodeProcess to check liveness.
	handle, _, err := procOpenProcess.Call(
		uintptr(processQueryLimitedInfo),
		0, // bInheritHandle = false
		uintptr(pid),
	)
	if handle == 0 {
		// Cannot open process — either it doesn't exist or access denied.
		// If access denied the process is alive, but we can't tell; assume dead
		// to match the previous (broken) behaviour conservatively.
		_ = err
		return false
	}
	defer func() { _ = syscall.CloseHandle(syscall.Handle(handle)) }()

	var exitCode uint32
	ret, _, _ := procGetExitCodeProcess.Call(handle, uintptr(unsafe.Pointer(&exitCode)))
	if ret == 0 {
		return false // API call failed
	}
	return exitCode == stillActive
}
