package autorestart

import (
	"context"
	"log/slog"
	"time"

	"github.com/pinchtab/pinchtab/internal/bridge"
	"github.com/pinchtab/pinchtab/internal/orchestrator"
)

// launchInitial launches the first instance (or after strategy start).
func (s *Strategy) launchInitial() {
	s.mu.Lock()
	ctx := s.ctx
	s.mu.Unlock()

	if ctx == nil || ctx.Err() != nil {
		return
	}

	inst, err := s.orch.Launch(s.config.ProfileName, "", s.config.Headless, nil)
	if err != nil {
		slog.Error(s.logPrefix("initial launch failed"), "profile", s.config.ProfileName, "err", err)
		return
	}

	slog.Info(s.logPrefix("instance launched"), "id", inst.ID, "profile", s.config.ProfileName)
}

// handleLaunchAccepted rearms only on a new launch, not a delayed readiness event.
func (s *Strategy) handleLaunchAccepted(inst *bridge.Instance) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deliberate || inst.ID == s.instanceID || inst.ProfileName != s.config.ProfileName {
		return
	}
	if s.stopped {
		s.restartCount = 0
	}
	s.instanceID = inst.ID
	s.headless = inst.Headless
	s.lastStart = time.Now()
	s.restarting = false
	s.stopped = false
}

// handleEvent processes orchestrator lifecycle events.
func (s *Strategy) handleEvent(evt orchestrator.InstanceEvent) {
	if evt.Instance == nil {
		return
	}
	s.mu.Lock()
	managedID := s.instanceID
	deliberate := s.deliberate || s.stopped
	restarting := s.restarting
	ctx := s.ctx
	s.mu.Unlock()

	// Only handle events for the managed instance.
	if evt.Instance == nil || evt.Instance.ID != managedID {
		return
	}

	// Skip if a restart is already in progress (prevents duplicate handling
	// when both instance.error and instance.stopped fire for the same crash).
	if restarting {
		return
	}

	switch evt.Type {
	case "instance.stopped":
		if deliberate {
			slog.Info(s.logPrefix("instance stopped deliberately"), "id", managedID)
			return
		}
		// Instance exited unexpectedly — check if we should restart.
		s.handleCrash(ctx, managedID)

	case "instance.error":
		if deliberate {
			return
		}
		s.handleCrash(ctx, managedID)
	}
}

// handleStopRequest orders explicit stop after any recovery launch already in flight.
func (s *Strategy) handleStopRequest(inst *bridge.Instance) (bool, error) {
	s.recoveryMu.Lock()
	defer s.recoveryMu.Unlock()
	s.mu.Lock()
	if inst.ProfileName != s.config.ProfileName && (inst.ProfileName != "" || inst.ID == "" || inst.ID != s.instanceID) {
		s.mu.Unlock()
		return false, nil
	}
	s.stopped = true
	managedID := s.instanceID
	s.mu.Unlock()
	if managedID != "" && managedID != inst.ID {
		for _, current := range s.orch.List() {
			if current.ID == managedID {
				return true, s.orch.StopForRestart(managedID)
			}
		}
	}
	return true, nil
}

// handleCrash decides whether to restart the crashed instance.
func (s *Strategy) handleCrash(ctx context.Context, crashedID string) {
	if ctx == nil || ctx.Err() != nil {
		return
	}

	s.mu.Lock()
	if s.stopped || s.deliberate || s.restarting || s.instanceID != crashedID {
		s.mu.Unlock()
		return
	}
	s.restarting = true
	s.restartCount++
	s.lastCrash = time.Now()
	count := s.restartCount
	maxRestarts := s.config.MaxRestarts
	backoff := s.config.InitBackoff * time.Duration(1<<uint(count-1))
	if backoff > s.config.MaxBackoff {
		backoff = s.config.MaxBackoff
	}
	s.mu.Unlock()

	if s.hasRestartLimit() && count > maxRestarts {
		slog.Error(s.logPrefix("max restarts exceeded, giving up"),
			"id", crashedID,
			"restartCount", count-1,
			"maxRestarts", maxRestarts,
		)
		s.mu.Lock()
		s.restarting = false
		s.mu.Unlock()
		if s.orch != nil {
			s.orch.EmitEvent("instance.crashed", &bridge.Instance{
				ID:     crashedID,
				Status: "crashed",
			})
		}
		return
	}

	args := []any{
		"id", crashedID,
		"attempt", count,
		"backoff", backoff,
	}
	if s.hasRestartLimit() {
		args = append(args, "maxRestarts", maxRestarts)
	}
	slog.Warn(s.logPrefix("instance crashed, scheduling restart"), args...)

	if s.orch != nil {
		s.orch.EmitEvent("instance.restarting", &bridge.Instance{
			ID:     crashedID,
			Status: "restarting",
		})
	}

	select {
	case <-time.After(backoff):
	case <-ctx.Done():
		return
	}

	s.restartInstanceFor(crashedID)
}

// restartInstance launches a new instance to replace the crashed one.
func (s *Strategy) restartInstance() {
	s.mu.Lock()
	crashedID := s.instanceID
	s.mu.Unlock()
	s.restartInstanceFor(crashedID)
}

func (s *Strategy) restartInstanceFor(crashedID string) {
	s.recoveryMu.Lock()
	defer s.recoveryMu.Unlock()
	s.mu.Lock()
	if s.instanceID != crashedID {
		s.mu.Unlock()
		return
	}
	if s.stopped || s.deliberate {
		s.restarting = false
		s.mu.Unlock()
		return
	}
	ctx := s.ctx
	oldID := s.instanceID
	headless := s.headless
	s.mu.Unlock()

	if ctx == nil || ctx.Err() != nil {
		s.mu.Lock()
		s.restarting = false
		s.mu.Unlock()
		return
	}

	// Clean up the old crashed instance so the orchestrator releases the
	// profile slot and allocated port before we attempt a new launch.
	if oldID != "" {
		if err := s.orch.StopForRestart(oldID); err != nil {
			slog.Error(s.logPrefix("restart blocked: predecessor not confirmed stopped"), "id", oldID, "err", err)
			s.mu.Lock()
			s.restarting = false
			s.mu.Unlock()
			return
		}
	}

	inst, err := s.orch.Launch(s.config.ProfileName, "", headless, nil)
	if err != nil {
		slog.Error(s.logPrefix("restart failed"),
			"oldId", oldID,
			"err", err,
		)
		s.mu.Lock()
		s.restarting = false
		s.mu.Unlock()
		return
	}

	s.mu.Lock()
	count := s.restartCount
	s.mu.Unlock()

	slog.Info(s.logPrefix("instance restarted"),
		"oldId", oldID,
		"newId", inst.ID,
		"attempt", count,
	)

	// Emit restarted event for dashboard/SSE consumers.
	s.orch.EmitEvent("instance.restarted", inst)
}

// stabilityLoop resets the restart counter after the instance runs stably.
func (s *Strategy) stabilityLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		s.mu.Lock()
		ctx := s.ctx
		s.mu.Unlock()

		if ctx == nil {
			return
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			id, started := s.instanceID, s.lastStart
			candidate := s.restartCount > 0 && id != "" && !s.restarting && !s.stopped && !s.deliberate &&
				!started.IsZero() && s.lastCrash.Before(started) && time.Since(started) > s.config.StableAfter
			s.mu.Unlock()
			if !candidate || s.orch == nil {
				continue
			}

			s.orch.WithRunningInstance(id, func() {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.instanceID == id && s.lastStart.Equal(started) && s.restartCount > 0 &&
					!s.restarting && !s.stopped && !s.deliberate && s.lastCrash.Before(started) &&
					time.Since(started) > s.config.StableAfter {
					slog.Info(s.logPrefix("instance stable, resetting restart counter"),
						"id", id,
						"stableFor", time.Since(started).Round(time.Second),
					)
					s.restartCount = 0
				}
			})
		}
	}
}
