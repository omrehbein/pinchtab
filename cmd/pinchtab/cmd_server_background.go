package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pinchtab/pinchtab/internal/api/types"
	"github.com/pinchtab/pinchtab/internal/cli"
	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/daemon"
	"github.com/pinchtab/pinchtab/internal/server"
	"github.com/spf13/cobra"
)

const backgroundStartTimeout = 30 * time.Second
const backgroundMarkerBytes = 16
const backgroundHealthProbeHeader = "PinchTab-Background-Marker"

type serverPIDInfo struct {
	PID        int      `json:"pid"`
	Executable string   `json:"executable"`
	Args       []string `json:"args"`
	URL        string   `json:"url"`
	Marker     string   `json:"marker"`
	StartedAt  string   `json:"startedAt"`
}

type serverBackgroundOptions struct {
	Yolo       bool
	Headed     bool
	Verbose    bool
	LogLevel   string
	Extensions []string
	Browser    string
	Bind       string
	Port       string
}

var readProcessCommand = defaultReadProcessCommand
var daemonInstallationStatus = daemon.InstallationStatus

var serverStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the running server",
	Run: func(cmd *cobra.Command, args []string) {
		if err := runServerStop(); err != nil {
			fmt.Fprintln(os.Stderr, cli.StyleStderr(cli.ErrorStyle, err.Error()))
			os.Exit(1)
		}
	},
}

var serverRestartCmd = &cobra.Command{
	Use:   "restart",
	Short: "Restart the running server (stop + start in background)",
	PreRunE: func(cmd *cobra.Command, args []string) error {
		return validateExplicitServerPort(cmd.Flags())
	},
	Run: func(cmd *cobra.Command, args []string) {
		port, _ := cmd.Flags().GetString("port")
		opts := serverBackgroundOptions{Bind: "127.0.0.1", Port: canonicalServerPort(port)}
		cfg := loadLocalConfig()
		applyServerAddressFlags(cfg, opts.Bind, opts.Port)
		if err := runServerRestart(cfg, opts); err != nil {
			fmt.Fprintln(os.Stderr, cli.StyleStderr(cli.ErrorStyle, err.Error()))
			os.Exit(1)
		}
	},
}

func detachedDaemonOwnership() (bool, error) {
	installed, err := daemonInstallationStatus()
	if err != nil {
		if errors.Is(err, daemon.ErrUnsupportedOS) {
			return false, nil
		}
		return false, err
	}
	return installed, nil
}

func requireDetachedServerOwnership(action string) error {
	installed, err := detachedDaemonOwnership()
	if err != nil {
		return fmt.Errorf("cannot determine background-service ownership; refusing %s: %w", action, err)
	}
	if installed {
		return fmt.Errorf("background service is installed; use `PINCHTAB_PORT=<port> pinchtab daemon start` so one service manager owns the server")
	}
	return nil
}

func runServerRestart(cfg *config.RuntimeConfig, opts serverBackgroundOptions) error {
	installed, err := detachedDaemonOwnership()
	if err != nil {
		return fmt.Errorf("cannot determine background-service ownership; refusing restart: %w", err)
	}
	if installed {
		return fmt.Errorf("background service is installed; use `PINCHTAB_PORT=<port> pinchtab daemon restart` so one service manager owns the server")
	}
	baseURL := "http://127.0.0.1:" + opts.Port
	if info, ok := readServerPID(stateDirForConfig(cfg)); ok && processAlive(info.PID) {
		fmt.Println("Stopping server...")
		if err := stopTrackedServer(cfg, info); err != nil {
			return fmt.Errorf("cannot confirm background server exit; refusing restart: %w", err)
		}
	}
	if err := listenerStartError(baseURL, probeLocalServer(baseURL)); err != nil {
		return fmt.Errorf("cannot confirm the restart endpoint is free; refusing replacement: %w", err)
	}
	fmt.Println("Starting server...")
	return runServerBackground(cfg, opts)
}

func stateDirForConfig(cfg *config.RuntimeConfig) string {
	if cfg != nil && strings.TrimSpace(cfg.StateDir) != "" {
		return strings.TrimSpace(cfg.StateDir)
	}
	return filepath.Dir(config.DefaultConfigPath())
}

func serverPIDFilePath(stateDir string) string {
	return filepath.Join(stateDir, "server.pid")
}

func serverLogFilePath(stateDir string) string {
	return filepath.Join(stateDir, "server.log")
}

// backgroundChildFlag marks a server the CLI spawned detached. The spawn site and
// the "is this server a background child" question have to spell it the same way, so
// they share this rather than repeating the literal.
const (
	backgroundChildFlagName = "background-child"
	backgroundChildFlag     = "--" + backgroundChildFlagName
)

// serverLogWhere answers the question an operator asks after a 5xx: which file is
// this server writing to. The three launch paths land in three different places, and
// a state dir usually holds a server.log from whichever one ran last — so the answer
// has to name the LIVE destination and disown a file nothing is writing, rather than
// let a stale path pass for a log.
type serverLogWhere struct {
	// Destination is the live log sink: a path, or a description when the logs go
	// to a terminal rather than a file.
	Destination string
	// StalePath is a server.log that exists while something else is the live sink.
	StalePath string
}

// resolveServerLogWhere is pure so the branch table is testable without a daemon, a
// state dir or a running server; the caller does the I/O and hands in the facts.
func resolveServerLogWhere(stateDir, daemonLogPath string, daemonInstalled, backgroundChild, running, serverLogExists bool) serverLogWhere {
	backgroundLog := serverLogFilePath(stateDir)
	where := serverLogWhere{}

	switch {
	case daemonInstalled:
		where.Destination = daemonLogPath
	case running && backgroundChild:
		where.Destination = backgroundLog
	case running:
		where.Destination = "stdout/stderr of the terminal running `pinchtab server`"
	default:
		where.Destination = "no server running"
	}

	if serverLogExists && where.Destination != backgroundLog {
		where.StalePath = backgroundLog
	}
	return where
}

// serverLogWhereForConfig gathers the facts resolveServerLogWhere needs. A daemon
// environment that cannot be resolved is reported as "no daemon" rather than as an
// error: the banner is a hint surface, and a missing home directory must not stop it
// from naming the other sinks.
func serverLogWhereForConfig(cfg *config.RuntimeConfig, running bool) serverLogWhere {
	stateDir := stateDirForConfig(cfg)
	daemonInstalled, err := detachedDaemonOwnership()
	if err != nil {
		daemonInstalled = false
	}
	daemonLogPath := ""
	if daemonInstalled {
		if path, pathErr := daemon.StderrLogPath(); pathErr == nil {
			daemonLogPath = path
		} else {
			daemonLogPath = "pinchtab daemon logs"
		}
	}

	backgroundChild := false
	if info, ok := readServerPID(stateDir); ok && processAlive(info.PID) {
		backgroundChild = slices.Contains(info.Args, backgroundChildFlag)
	}
	_, statErr := os.Stat(serverLogFilePath(stateDir))

	return resolveServerLogWhere(stateDir, daemonLogPath, daemonInstalled, backgroundChild, running, statErr == nil)
}

func prepareServerSpawn() (binary, marker string, err error) {
	binary, err = os.Executable()
	if err != nil {
		return "", "", fmt.Errorf("resolve executable: %w", err)
	}
	marker, err = newBackgroundMarker()
	if err != nil {
		return "", "", fmt.Errorf("generate background marker: %w", err)
	}
	return binary, marker, nil
}

// spawnDetachedChild starts binary+args detached and returns the child PID; the
// handle is released so the child outlives this process. out wires stdout/stderr
// (nil → discard) — never assign a typed-nil *os.File to the exec.Cmd writer
// fields, as that connects them to a nil file rather than /dev/null.
func spawnDetachedChild(binary string, args []string, out *os.File) (int, error) {
	c := exec.Command(binary, args...) // #nosec G204 -- binary is our own executable
	c.Stdin = nil
	if out != nil {
		c.Stdout = out
		c.Stderr = out
	}
	detachProcess(c)
	if err := c.Start(); err != nil {
		return 0, fmt.Errorf("spawn server: %w", err)
	}
	pid := c.Process.Pid
	if err := c.Process.Release(); err != nil {
		slog.Warn("failed to release server process", "err", err)
	}
	return pid, nil
}

// spawnDetachedServer starts a detached server whose stdout/stderr land in the state
// dir's server.log. Every detached spawn path goes through here: the banner names that
// file as the live sink from the --background-child flag in the recorded argv alone, so
// a second spawn site that passed its own writer (or none) would make the banner vouch
// for a file nothing writes — which is the dead end this card exists to remove.
func spawnDetachedServer(stateDir, binary string, args []string) (int, error) {
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return 0, fmt.Errorf("create state dir: %w", err)
	}
	logF, err := os.OpenFile(serverLogFilePath(stateDir), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return 0, fmt.Errorf("open log file: %w", err)
	}
	defer func() { _ = logF.Close() }()
	return spawnDetachedChild(binary, args, logF)
}

func runServerBackground(cfg *config.RuntimeConfig, opts serverBackgroundOptions) error {
	if err := requireDetachedServerOwnership("background start"); err != nil {
		return err
	}

	baseURL := "http://127.0.0.1:" + opts.Port
	if err := listenerStartError(baseURL, probeLocalServer(baseURL)); err != nil {
		return err
	}
	stateDir := stateDirForConfig(cfg)
	if err := ensureNoLiveBackgroundPID(stateDir); err != nil {
		return err
	}

	binary, marker, err := prepareServerSpawn()
	if err != nil {
		return err
	}

	args := backgroundServerArgs(marker, opts)
	pid, err := spawnDetachedServer(stateDir, binary, args)
	if err != nil {
		return err
	}

	if err := recordServerPID(stateDir, pid, binary, args, baseURL, marker); err != nil {
		return fmt.Errorf("write pid file: %w", err)
	}

	if !waitForServerWith(baseURL, backgroundStartTimeout, func(url string) bool {
		return processAlive(pid) && isBackgroundServerReady(url, marker)
	}) {
		if !processAlive(pid) {
			_ = os.Remove(serverPIDFilePath(stateDir))
		}
		return fmt.Errorf("server did not become healthy within %s; check logs at %s", backgroundStartTimeout, serverLogFilePath(stateDir))
	}

	out := map[string]any{
		"pid":     pid,
		"url":     baseURL,
		"logFile": serverLogFilePath(stateDir),
		"pidFile": serverPIDFilePath(stateDir),
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func backgroundServerArgs(marker string, opts serverBackgroundOptions) []string {
	args := []string{"server", backgroundChildFlag, marker}
	if opts.Yolo {
		args = append(args, "-y")
	}
	if opts.Headed {
		args = append(args, "-H")
	}
	if opts.Verbose {
		args = append(args, "-v")
	}
	if opts.LogLevel != "" {
		args = append(args, "--log-level", opts.LogLevel)
	}
	for _, ext := range opts.Extensions {
		args = append(args, "-e", ext)
	}
	if opts.Browser != "" {
		args = append(args, "--browser", opts.Browser)
	}
	// The parent already applied these to cfg and waits on the resulting URL, so
	// the detached child must bind the same address, not the config default.
	if opts.Bind != "" {
		args = append(args, "--bind", opts.Bind)
	}
	return append(args, "--port", opts.Port)
}

func ensureNoLiveBackgroundPID(stateDir string) error {
	info, ok := readServerPID(stateDir)
	if !ok || !processAlive(info.PID) {
		return nil
	}
	if err := verifyServerPIDInfo(info); err != nil {
		return fmt.Errorf("background PID file at %s points to a live process that cannot be verified: %w", serverPIDFilePath(stateDir), err)
	}
	return fmt.Errorf("background server already running (pid %d)", info.PID)
}

func writeBackgroundReuse(baseURL string) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{"url": baseURL, "reused": true})
}

func isBackgroundServerReady(baseURL, marker string) bool {
	return backgroundMarkerMatches(baseURL, marker, probeLocalServer(baseURL))
}

func backgroundMarkerMatches(baseURL, marker string, probe server.LocalListenerProbe) bool {
	if strings.TrimSpace(marker) == "" || probe.State != server.LocalListenerReady {
		return false
	}
	client := &http.Client{
		Timeout:   3 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequest(http.MethodGet, baseURL+"/health/background", nil)
	if err != nil {
		return false
	}
	req.Header.Set(backgroundHealthProbeHeader, marker)
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	const maxMarkerReply = 4096
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMarkerReply+1))
	if err != nil || len(body) > maxMarkerReply {
		return false
	}
	var health struct {
		Status  string `json:"status"`
		Mode    string `json:"mode"`
		Version string `json:"version"`
		Marker  string `json:"marker"`
	}
	return json.Unmarshal(body, &health) == nil && types.HealthStatusServing(health.Status) &&
		health.Mode == types.ModeDashboard && strings.TrimSpace(health.Version) != "" && health.Marker == marker
}

func stopViaAPI() error {
	port, err := daemon.InstallationPort()
	if err != nil {
		return err
	}
	portFlag := strconv.Itoa(port)
	baseURL := "http://127.0.0.1:" + portFlag
	if probeLocalServer(baseURL).State != server.LocalListenerReady {
		return fmt.Errorf("no ready compatible PinchTab server at %s; refusing shutdown", baseURL)
	}
	if err := server.RequestLocalShutdown(portFlag); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	const timeout = 10 * time.Second
	if !waitForServerWith(baseURL, timeout, func(url string) bool {
		return probeLocalServer(url).State == server.LocalListenerAbsent
	}) {
		return fmt.Errorf("cannot confirm server exit at %s within %s", baseURL, timeout)
	}
	fmt.Printf("Stopped server on port %s\n", portFlag)
	return nil
}

func runServerStop() error {
	cfg := loadLocalConfig()
	stateDir := stateDirForConfig(cfg)
	info, ok := readServerPID(stateDir)
	if !ok {
		return stopViaAPI()
	}
	if !processAlive(info.PID) {
		_ = os.Remove(serverPIDFilePath(stateDir))
		return stopViaAPI()
	}
	port, ok := strings.CutPrefix(info.URL, "http://127.0.0.1:")
	if !ok {
		return fmt.Errorf("missing loopback endpoint for background pid %d; refusing shutdown", info.PID)
	}
	if _, err := resolvePort("", port); err != nil || canonicalServerPort(port) != port {
		return fmt.Errorf("invalid loopback endpoint for background pid %d; refusing shutdown", info.PID)
	}
	cfg.Port = port
	return stopTrackedServer(cfg, info)
}

func stopTrackedServer(cfg *config.RuntimeConfig, info serverPIDInfo) error {
	stateDir := stateDirForConfig(cfg)
	pid := info.PID
	if err := verifyServerPIDInfo(info); err != nil {
		return err
	}
	if err := stopProcess(cfg, pid); err != nil {
		return fmt.Errorf("stop pid %d: %w", pid, err)
	}

	grace := gracefulStopTimeout(cfg)
	if waitForExit(pid, grace) {
		_ = os.Remove(serverPIDFilePath(stateDir))
		fmt.Printf("Stopped background server (pid %d)\n", pid)
		return nil
	}

	probe := probeLocalServer(info.URL)
	if probe.State != server.LocalListenerAbsent && !backgroundMarkerMatches(info.URL, info.Marker, probe) {
		return fmt.Errorf("background endpoint identity changed; refusing to force stop pid %d", pid)
	}
	if err := verifyServerPIDInfo(info); err != nil {
		return err
	}
	if err := forceKillProcess(pid); err != nil {
		return fmt.Errorf("force stop pid %d: %w", pid, err)
	}
	if waitForExit(pid, 2*time.Second) {
		_ = os.Remove(serverPIDFilePath(stateDir))
		fmt.Printf("Force-stopped background server (pid %d) after %s grace\n", pid, grace)
		return nil
	}
	return fmt.Errorf("background server (pid %d) did not exit after SIGTERM+SIGKILL; pid file left at %s", pid, serverPIDFilePath(stateDir))
}

func stopProcess(cfg *config.RuntimeConfig, pid int) error {
	info, ok := readServerPID(stateDirForConfig(cfg))
	if !ok || info.PID != pid {
		return fmt.Errorf("background server identity changed; refusing to stop pid %d", pid)
	}
	if err := verifyServerPIDInfo(info); err != nil {
		return err
	}
	expectedURL := fmt.Sprintf("http://127.0.0.1:%s", cfg.Port)
	if info.URL != expectedURL || !isBackgroundServerReady(info.URL, info.Marker) {
		return fmt.Errorf("background server endpoint identity is unconfirmed; refusing to stop pid %d", pid)
	}
	return server.RequestLocalShutdown(cfg.Port)
}

func gracefulStopTimeout(cfg *config.RuntimeConfig) time.Duration {
	d := 10 * time.Second
	if cfg != nil && cfg.ShutdownTimeout > 0 {
		d = cfg.ShutdownTimeout
	}
	return d + 2*time.Second
}

func waitForExit(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return true
		}
		time.Sleep(200 * time.Millisecond)
	}
	return !processAlive(pid)
}

func newBackgroundMarker() (string, error) {
	var b [backgroundMarkerBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func writeServerPID(stateDir string, info serverPIDInfo) error {
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal pid info: %w", err)
	}
	data = append(data, '\n')
	return os.WriteFile(serverPIDFilePath(stateDir), data, 0o600)
}

// recordServerPID writes the PID record for a freshly spawned server child,
// stamping the start time. Shared by the CLI auto-start and background server
// paths; each caller keeps its own write-error policy (best-effort vs fatal).
func recordServerPID(stateDir string, pid int, binary string, args []string, url, marker string) error {
	return writeServerPID(stateDir, serverPIDInfo{
		PID:        pid,
		Executable: binary,
		Args:       append([]string(nil), args...),
		URL:        url,
		Marker:     marker,
		StartedAt:  time.Now().UTC().Format(time.RFC3339Nano),
	})
}

func readServerPID(stateDir string) (serverPIDInfo, bool) {
	data, err := os.ReadFile(serverPIDFilePath(stateDir))
	if err != nil {
		return serverPIDInfo{}, false
	}
	var info serverPIDInfo
	if err := json.Unmarshal(data, &info); err == nil && info.PID > 0 {
		return info, true
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return serverPIDInfo{}, false
	}
	return serverPIDInfo{PID: pid}, true
}

func verifyServerPIDInfo(info serverPIDInfo) error {
	if info.PID <= 0 {
		return fmt.Errorf("invalid pid file: missing pid")
	}
	if strings.TrimSpace(info.Executable) == "" || strings.TrimSpace(info.Marker) == "" {
		return fmt.Errorf("pid file lacks verifiable background metadata; refusing to stop pid %d", info.PID)
	}
	command, err := readProcessCommand(info.PID)
	if err != nil {
		return fmt.Errorf("read process command for pid %d: %w", info.PID, err)
	}
	if !serverPIDCommandMatches(command, info) {
		return fmt.Errorf("pid %d does not match background server metadata; refusing to stop", info.PID)
	}
	return nil
}

func serverPIDCommandMatches(command string, info serverPIDInfo) bool {
	command = strings.TrimSpace(command)
	executable := strings.TrimSpace(info.Executable)
	if command == "" || executable == "" || info.Marker == "" {
		return false
	}
	if command != executable && !strings.HasPrefix(command, executable+" ") {
		return false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(command, executable))
	fields := strings.Fields(rest)
	if len(fields) == 0 || fields[0] != "server" {
		return false
	}
	return strings.Contains(command, info.Marker)
}

func defaultReadProcessCommand(pid int) (string, error) {
	return readNativeProcessCommand(pid)
}
