package bridge

import (
	"context"
	"sync"

	"github.com/chromedp/cdproto/cdp"
)

// captureSession coordinates commands that share the target's screencast state.
// The registry owns only live users, not tabs or browser lifetimes.
type captureSession struct {
	gate      chan struct{}
	users     int
	streaming bool
}

var captureSessions = struct {
	sync.Mutex
	entries map[cdp.Executor]*captureSession
}{entries: make(map[cdp.Executor]*captureSession)}

func retainCaptureSession(executor cdp.Executor) (*captureSession, func()) {
	captureSessions.Lock()
	s := captureSessions.entries[executor]
	if s == nil {
		s = &captureSession{gate: make(chan struct{}, 1)}
		s.gate <- struct{}{}
		captureSessions.entries[executor] = s
	}
	s.users++
	captureSessions.Unlock()
	return s, func() {
		captureSessions.Lock()
		defer captureSessions.Unlock()
		s.users--
		if s.users == 0 {
			delete(captureSessions.entries, executor)
		}
	}
}

func (s *captureSession) lock(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.gate:
		if err := ctx.Err(); err != nil {
			s.unlock()
			return err
		}
		return nil
	}
}

func (s *captureSession) unlock() { s.gate <- struct{}{} }
