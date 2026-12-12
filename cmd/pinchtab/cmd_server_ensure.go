package main

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/daemon"
	"github.com/pinchtab/pinchtab/internal/readiness"
	"github.com/pinchtab/pinchtab/internal/server"
)

const ensureServerTimeout = 30 * time.Second

func ensureServerForCLI(cfg *config.RuntimeConfig, baseURL, command string) error {
	initial := probeLocalServer(baseURL)
	if initial.State == server.LocalListenerReady {
		return nil
	}
	if err := listenerStartError(baseURL, initial); err != nil {
		return err
	}
	if !canAutoStartServerForCLI(cfg, baseURL) {
		return fmt.Errorf("no listener at %s; auto-start requires the installation loopback endpoint", baseURL)
	}

	installed, err := detachedDaemonOwnership()
	if err != nil {
		return fmt.Errorf("cannot determine background-service ownership; refusing automatic start: %w", err)
	}
	if installed {
		message, err := startInstalledDaemon(baseURL)
		if err != nil {
			return fmt.Errorf("installed PinchTab daemon owns lifecycle, but could not start it: %w; refusing detached auto-start", err)
		}
		if !waitForServerWith(baseURL, ensureServerTimeout, func(url string) bool {
			return probeLocalServer(url).State == server.LocalListenerReady
		}) {
			return fmt.Errorf("installed PinchTab daemon was asked to start (%s), but no compatible listener became ready at %s within %s; refusing detached auto-start", message, baseURL, ensureServerTimeout)
		}
		return nil
	}

	slog.Debug("no listener, starting server automatically", "url", baseURL, "command", command)
	if err := autoStartServer(baseURL); err != nil {
		return fmt.Errorf("automatic start at %s: %w", baseURL, err)
	}
	return nil
}

// startInstalledDaemon asks the installed service manager to recover the
// daemon. It is intentionally separate from autoStartServer: only the service
// manager may create a server when it owns the lifecycle.
func startInstalledDaemon(baseURL string) (string, error) {
	port, err := cliAutoStartPort(baseURL)
	if err != nil {
		return "", err
	}
	manager, err := daemonCurrentManager()
	if err != nil {
		return "", fmt.Errorf("access background service manager: %w", err)
	}
	return manager.Start(port)
}

// probeLocalServer accepts only a literal loopback HTTP endpoint; the server
// probe owns address validation and the no-proxy, no-redirect health exchange.
func probeLocalServer(baseURL string) server.LocalListenerProbe {
	address, ok := strings.CutPrefix(baseURL, "http://")
	if !ok {
		return server.LocalListenerProbe{State: server.LocalListenerUnknown, Err: fmt.Errorf("expected a literal loopback HTTP endpoint")}
	}
	return server.ProbeLocalPinchTabListener(context.Background(), address, 3*time.Second)
}

func listenerStartError(baseURL string, probe server.LocalListenerProbe) error {
	switch probe.State {
	case server.LocalListenerAbsent:
		return nil
	case server.LocalListenerReady:
		return fmt.Errorf("PinchTab server already running at %s", baseURL)
	case server.LocalListenerIncompatible:
		if probe.Err != nil {
			return fmt.Errorf("listener at %s is incompatible: %w; refusing to start", baseURL, probe.Err)
		}
		return fmt.Errorf("listener at %s is not a ready compatible PinchTab server (HTTP %d); refusing to start", baseURL, probe.Health.StatusCode)
	default:
		if probe.Err != nil {
			return fmt.Errorf("cannot confirm listener state at %s: %w; refusing to start", baseURL, probe.Err)
		}
		return fmt.Errorf("cannot confirm listener state at %s; refusing to start", baseURL)
	}
}

func cliAutoStartPort(baseURL string) (int, error) {
	port, err := daemon.InstallationPort()
	if err != nil {
		return 0, err
	}
	if baseURL != "http://127.0.0.1:"+strconv.Itoa(port) {
		return 0, fmt.Errorf("automatic start requires the configured loopback endpoint on port %d", port)
	}
	if err := listenerStartError(baseURL, probeLocalServer(baseURL)); err != nil {
		return 0, err
	}
	return port, nil
}

func autoStartServer(baseURL string) error {
	port, err := cliAutoStartPort(baseURL)
	if err != nil {
		return err
	}
	if err := requireDetachedServerOwnership("automatic start"); err != nil {
		return err
	}

	stateDir := stateDirForConfig(loadLocalConfig())
	if err := ensureNoLiveBackgroundPID(stateDir); err != nil {
		return err
	}
	binary, marker, err := prepareServerSpawn()
	if err != nil {
		return err
	}

	args := autoStartServerArgs(port, marker)
	pid, err := spawnDetachedServer(stateDir, binary, args)
	if err != nil {
		return err
	}

	// Track the auto-started server's PID so `pinchtab server stop` can reap
	// it. Best-effort: failing to write the PID file is logged but not fatal.
	if err := recordServerPID(stateDir, pid, binary, args, baseURL, marker); err != nil {
		slog.Warn("failed to write server pid file", "err", err)
	}

	if !waitForServerWith(baseURL, ensureServerTimeout, func(url string) bool {
		return processAlive(pid) && isBackgroundServerReady(url, marker)
	}) {
		return fmt.Errorf("spawned PinchTab server did not become ready within %s; check logs at %s", ensureServerTimeout, serverLogFilePath(stateDir))
	}
	return nil
}

func autoStartServerArgs(port int, marker string) []string {
	args := []string{"server", "--port", strconv.Itoa(port)}
	if strings.TrimSpace(marker) != "" {
		args = append(args, backgroundChildFlag, marker)
	}
	return args
}

func waitForServerWith(baseURL string, timeout time.Duration, ready func(string) bool) bool {
	_, err := readiness.WaitUntil(context.Background(), timeout, 500*time.Millisecond,
		func() (struct{}, bool, error) { return struct{}{}, ready(baseURL), nil })
	return err == nil
}
