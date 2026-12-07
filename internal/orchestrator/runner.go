package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)

type PortInspection struct {
	Available bool
	PID       int
	Command   string
}

type HostRunner interface {
	Run(ctx context.Context, binary string, args []string, env []string, stdout, stderr io.Writer) (Cmd, error)
	InspectPort(port string) PortInspection
}

type Cmd interface {
	Wait() error
	PID() int
	Cancel()
}

// ErrOwnedCohortUnreaped means the managed browser cohort could not be
// confirmed gone; no replacement may reuse its profile.
var ErrOwnedCohortUnreaped = errors.New("owned browser cohort not reaped")

const jobReapGrace = 5 * time.Second

type LocalRunner struct{}

type localCmd struct {
	execCmd *exec.Cmd
	cancel  context.CancelFunc
	cohort  *ownedProcessCohort
	done    chan struct{}
	mu      sync.Mutex
	waitErr error
}

func (r *LocalRunner) Run(ctx context.Context, binary string, args []string, env []string, stdout, stderr io.Writer) (Cmd, error) {
	runCtx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(runCtx, binary, args...) // #nosec G204 -- binary is the pinchtab executable path, args are internal subcommands
	cmd.Env = env
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	setProcGroup(cmd)
	cohort, err := prepareOwnedProcessCohort(cmd, args)
	if err != nil {
		cancel()
		return nil, err
	}

	if err := cmd.Start(); err != nil {
		cohort.close()
		cancel()
		return nil, err
	}
	if err := cohort.release(cmd); err != nil {
		cancel()
		_ = cmd.Wait()
		cleanupErr := cohort.reap()
		if cleanupErr != nil {
			// The child was already Wait-ed. Retain its job handle so the caller
			// can reserve the profile until a later reap confirms cohort exit.
			done := make(chan struct{})
			close(done)
			ownedErr := errors.Join(err, fmt.Errorf("%w: %v", ErrOwnedCohortUnreaped, cleanupErr))
			return &localCmd{execCmd: cmd, cancel: cancel, cohort: cohort, done: done, waitErr: ownedErr}, ownedErr
		}
		return nil, err
	}

	return &localCmd{execCmd: cmd, cancel: cancel, cohort: cohort, done: make(chan struct{})}, nil
}

func (r *LocalRunner) InspectPort(port string) PortInspection {
	return inspectPort(port)
}

func (c *localCmd) Wait() error {
	err := c.execCmd.Wait()
	if cleanupErr := c.cohort.reap(); cleanupErr != nil {
		err = errors.Join(err, fmt.Errorf("%w: %v", ErrOwnedCohortUnreaped, cleanupErr))
	}
	c.mu.Lock()
	c.waitErr = err
	close(c.done)
	c.mu.Unlock()
	return err
}

func (c *localCmd) PID() int {
	if c.execCmd.Process != nil {
		return c.execCmd.Process.Pid
	}
	return 0
}

func (c *localCmd) Cancel() {
	c.cancel()
	c.cohort.terminate()
}

// WaitOwnedExit never opens a PID; the monitor owns Wait and closes done
// only after the managed job reports zero active processes.
func (c *localCmd) WaitOwnedExit(ctx context.Context) error {
	select {
	case <-c.done:
		c.mu.Lock()
		defer c.mu.Unlock()
		if errors.Is(c.waitErr, ErrOwnedCohortUnreaped) {
			if err := c.cohort.reap(); err != nil {
				return errors.Join(c.waitErr, err)
			}
			c.waitErr = nil
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
