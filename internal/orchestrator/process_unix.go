//go:build !windows

package orchestrator

import (
	"os/exec"
	"syscall"
)

type ownedProcessCohort struct{}

func prepareOwnedProcessCohort(_ *exec.Cmd, _ []string) (*ownedProcessCohort, error) {
	return &ownedProcessCohort{}, nil
}

func (*ownedProcessCohort) release(_ *exec.Cmd) error { return nil }
func (*ownedProcessCohort) close()                    {}
func (*ownedProcessCohort) reap() error               { return nil }
func (*ownedProcessCohort) terminate()                {}

func setProcGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func processAlive(pid int) bool {
	return syscall.Kill(pid, syscall.Signal(0)) == nil
}
