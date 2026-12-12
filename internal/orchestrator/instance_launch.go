package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pinchtab/pinchtab/internal/bridge"
	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/profiles"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

func forgetBridgePreferenceBootstrap(runner HostRunner, env []string) {
	if _, local := runner.(*LocalRunner); !local {
		return
	}
	// LocalRunner aliases this slice in exec.Cmd.Env and finishes Start before returning.
	for i, entry := range env {
		if strings.HasPrefix(entry, workspace.BridgePreferenceEnv+"=") {
			env[i] = ""
			return
		}
	}
}

// logLaunchBinaryFailure records what the exec actually tried, unredacted. The error
// the caller gets back crosses the HTTP boundary, where the absolute path is rewritten
// to [path] — leaving "fork/exec [path]: exec format error", which names no file. The
// binary's size and mode go with it because the two failures an operator hits here, a
// truncated install and a foreign-architecture build, are told apart by exactly those:
// a 0-byte candidate is self-evident, a full-size one is not.
func logLaunchBinaryFailure(instanceID, profile, binary string, cause error) {
	attrs := []any{
		"id", instanceID,
		"profile", profile,
		"binary", binary,
		"err", cause,
	}
	if info, statErr := os.Stat(binary); statErr == nil {
		attrs = append(attrs, "sizeBytes", info.Size(), "mode", info.Mode().String())
	} else {
		attrs = append(attrs, "statErr", statErr)
	}
	slog.Error("instance launch failed to exec the launch binary", attrs...)
}

func (o *Orchestrator) Launch(name, port string, headless bool, extensionPaths []string) (*bridge.Instance, error) {
	opts := LaunchOptions{
		ExtensionPaths: extensionPaths,
	}
	return o.LaunchWithTargetSelection(name, port, headless, "", nil, opts)
}

var errWorkspaceRecoveryStrategy = errors.New("workspace instance lifecycle is not supported by profile-scoped recovery")
var errWorkspaceRestartSelection = errors.New("stopped instance's effective browser selection or launch settings have changed")

// workspaceLaunchSettingsDigest compares only the browser configuration used
// by the child. Keep the digest in memory; never retain or report the payload.
func workspaceLaunchSettingsDigest(cfg *config.RuntimeConfig, target string) ([32]byte, error) {
	child := config.FileConfigFromRuntime(cfg)
	browser := child.Browser
	browser.BrowserDebugPort = nil // assigned per launch
	browser.DefaultTarget = ""
	browser.FallbackOrder = nil
	browser.Targets = nil
	defaults := child.InstanceDefaults
	input := struct {
		Browser      config.BrowserConfig
		Target       config.BrowserTargetConfig
		Timezone     string
		UserAgent    string
		StealthLevel string
		NoRestore    *bool
	}{
		Browser:      browser,
		Target:       child.Browser.Targets[target],
		Timezone:     defaults.Timezone,
		UserAgent:    defaults.UserAgent,
		StealthLevel: defaults.StealthLevel,
		NoRestore:    defaults.NoRestore,
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return [32]byte{}, errWorkspaceRestartSelection
	}
	return sha256.Sum256(payload), nil
}

func workspaceRestartConfig(cfg *config.RuntimeConfig, previous *InstanceInternal) (*config.RuntimeConfig, error) {
	if cfg == nil || previous.effectiveProvider == "" {
		return nil, errWorkspaceRestartSelection
	}
	if _, err := config.ParseBrowser(previous.effectiveProvider, cfg.BrowsersAvailable); err != nil {
		return nil, errWorkspaceRestartSelection
	}
	var effective *config.RuntimeConfig
	if previous.effectiveTarget != "" {
		resolved, err := config.ResolveExplicitBrowserTarget(cfg, previous.effectiveTarget)
		if err != nil || resolved == nil || resolved.Config == nil || resolved.Provider != previous.effectiveProvider {
			return nil, errWorkspaceRestartSelection
		}
		effective = resolved.Config
		effective.DefaultTarget = previous.effectiveTarget
	} else {
		// A legacy launch had no named target; do not replace it with a new target.
		if len(cfg.Targets) != 0 || config.NormalizeBrowser(cfg.DefaultBrowser) != previous.effectiveProvider {
			return nil, errWorkspaceRestartSelection
		}
		effective = config.CloneRuntimeConfig(cfg)
	}
	digest, err := workspaceLaunchSettingsDigest(effective, previous.effectiveTarget)
	if err != nil || digest != previous.launchSettingsDigest {
		return nil, errWorkspaceRestartSelection
	}
	return effective, nil
}

func (o *Orchestrator) LaunchWithOptions(name, port string, headless bool, opts LaunchOptions) (*bridge.Instance, error) {
	// Validate profile name to prevent path traversal attacks
	if err := profiles.ValidateProfileName(name); err != nil {
		return nil, err
	}
	// Resolve a stopped workspace's exact selection before reserving ports,
	// replacing its record, or writing the child configuration.
	cfg := o.cfg()
	var restartCfg *config.RuntimeConfig
	if previous := opts.replaceStopped; previous != nil {
		var err error
		restartCfg, err = workspaceRestartConfig(cfg, previous)
		if err != nil {
			return nil, err
		}
		opts.Browser = previous.effectiveProvider
		opts.TargetName = previous.effectiveTarget
		opts.RequestedProvider = previous.requestedProvider
	}
	reservedPorts := make([]int, 0, 2)
	defer func() {
		for _, reserved := range reservedPorts {
			o.ports().ReleasePort(reserved)
		}
	}()

	o.mu.Lock()

	// A confirmed, reaped predecessor still owns its allocator reservation.
	// Keep that reservation in place until its replacement is published.
	previous := opts.replaceStopped
	if previous != nil {
		if o.instances[previous.ID] != previous || !workspaceOwnsInstance(opts.workspaceOwner, previous) ||
			previous.Status != "stopped" || !previous.cohortReaped || instanceIsActive(previous) || previous.Port != port || previous.ProfileName != name {
			o.mu.Unlock()
			return nil, fmt.Errorf("stopped workspace instance changed before launch")
		}
	} else if port == "" || port == "0" {
		o.mu.Unlock()
		allocatedPort, err := o.ports().AllocatePort()
		if err != nil {
			return nil, fmt.Errorf("failed to allocate port: %w", err)
		}
		port = fmt.Sprintf("%d", allocatedPort)
		reservedPorts = append(reservedPorts, allocatedPort)
		o.mu.Lock()
	} else {
		o.mu.Unlock()
		portInt, err := parsePortNumber(port)
		if err != nil {
			return nil, err
		}
		port = strconv.Itoa(portInt)
		if err := o.ports().ReservePort(portInt); err != nil {
			return nil, fmt.Errorf("failed to reserve port %s: %w", port, err)
		}
		if portInt >= o.ports().start && portInt <= o.ports().end {
			reservedPorts = append(reservedPorts, portInt)
		}
		o.mu.Lock()
	}

	if opts.workspaceOwner.ProfileID != "" && o.stopRequestHandler != nil {
		o.mu.Unlock()
		return nil, errWorkspaceRecoveryStrategy
	}
	if _, launching := o.launchingProfiles[name]; launching {
		o.mu.Unlock()
		return nil, fmt.Errorf("profile %q already has a launch in progress", name)
	}
	for _, inst := range o.instances {
		if inst == previous {
			continue
		}
		if inst.Port == port && (instanceIsActive(inst) || inst.cmd != nil) {
			o.mu.Unlock()
			return nil, fmt.Errorf("port %s already in use by instance %q", port, inst.ProfileName)
		}
		if inst.ProfileName == name && (instanceIsActive(inst) || inst.cmd != nil) {
			o.mu.Unlock()
			return nil, fmt.Errorf("profile %q already has an instance or unreaped cohort (%s)", name, inst.Status)
		}
	}
	portInspection := o.runner.InspectPort(port)
	if !portInspection.Available {
		o.mu.Unlock()
		err := portConflictError(port, portInspection)
		slog.Error("instance launch blocked by port conflict", "profile", name, "port", port, "pid", portInspection.PID, "command", portInspection.Command, "error", err.Error())
		return nil, err
	}

	if o.launchingProfiles == nil {
		o.launchingProfiles = make(map[string]struct{})
	}
	o.launchingProfiles[name] = struct{}{}
	if previous != nil {
		delete(o.instances, previous.ID)
	}
	o.mu.Unlock()
	launchRegistered := false
	defer func() {
		if launchRegistered {
			return
		}
		o.mu.Lock()
		if previous != nil {
			o.instances[previous.ID] = previous
		}
		delete(o.launchingProfiles, name)
		o.mu.Unlock()
	}()
	finishReplacement := func() {
		if previous == nil {
			return
		}
		o.removeInstanceFromManager(previous.ID)
		if previous.cdpPort > 0 {
			o.ports().ReleasePort(previous.cdpPort)
		}
	}

	cdpPort, err := o.ports().AllocatePort()
	if err != nil {
		return nil, fmt.Errorf("failed to allocate browser debug port: %w", err)
	}
	reservedPorts = append(reservedPorts, cdpPort)

	profileManager := o.profiles
	if profileManager == nil {
		profileManager = profiles.NewProfileManager(o.baseDir)
	}
	if !profileManager.Exists(name) {
		if opts.workspaceOwner.ProfileID != "" {
			return nil, fmt.Errorf("workspace launch profile no longer exists")
		}
		if err := profileManager.Create(name); err != nil && !errors.Is(err, profiles.ErrProfileExists) {
			return nil, fmt.Errorf("create launch profile: %w", err)
		}
	}
	profilePath, err := profileManager.ProfilePath(name)
	if err != nil {
		return nil, fmt.Errorf("resolve launch profile: %w", err)
	}
	profileID := filepath.Base(profilePath)
	if opts.workspaceOwner.ProfileID != "" && profileID != opts.workspaceOwner.ProfileID {
		return nil, fmt.Errorf("workspace launch profile does not match the registered pair")
	}
	if _, err := profileManager.FindByID(profileID); err != nil {
		return nil, fmt.Errorf("resolve persisted launch profile id: %w", err)
	}
	instanceID := o.idMgr.InstanceID(profileID, name)
	if err := os.MkdirAll(filepath.Join(profilePath, "Default"), 0755); err != nil {
		return nil, fmt.Errorf("create profile dir: %w", err)
	}
	instanceStateDir := filepath.Join(profilePath, ".pinchtab-state")
	if err := os.MkdirAll(instanceStateDir, 0700); err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}
	if err := os.Chmod(instanceStateDir, 0700); err != nil {
		return nil, fmt.Errorf("set state dir permissions: %w", err)
	}

	requestedPolicy := cloneSecurityPolicy(opts.SecurityPolicy)
	// One read of the published config for the whole launch: a save landing
	// mid-launch must not have the policy come from one value and the target
	// from the next.
	effectivePolicy := effectiveSecurityPolicy(cfg, requestedPolicy)

	effectiveCfg := cfg
	effectiveTarget := ""
	if restartCfg != nil {
		effectiveCfg = restartCfg
		effectiveTarget = opts.TargetName
	}
	hasTargets := cfg != nil && len(cfg.Targets) > 0
	targetPromoted := restartCfg != nil
	// A resolved target name is authoritative: re-deriving from the provider
	// picks the wrong target when several targets share one provider.
	if targetName := strings.TrimSpace(opts.TargetName); restartCfg == nil && targetName != "" && hasTargets {
		resolved, err := config.ResolveExplicitBrowserTarget(cfg, targetName)
		if err == nil {
			effectiveCfg = resolved.Config
			effectiveTarget = resolved.Name
			targetPromoted = true
		} else {
			slog.Warn("launch: resolved target name no longer resolves; falling back to provider-derived config", "target", targetName, "err", err)
		}
	}
	if browser := strings.TrimSpace(opts.Browser); !targetPromoted && browser != "" && hasTargets {
		// Lenient: only promote a target when the provider maps to an unambiguous
		// winner (single match, or the configured default among several); an
		// ambiguous/zero match leaves the provider-derived config in place.
		if target, _ := config.MatchBrowserToTarget(cfg, browser); target != "" {
			if resolved, err := config.ResolveExplicitBrowserTarget(cfg, target); err == nil {
				effectiveCfg = resolved.Config
				effectiveTarget = resolved.Name
			}
		}
	}

	if opts.workspaceOwner.ProfileID != "" {
		if effectiveTarget == "" && hasTargets {
			// Record the default the child would actually select, not the request.
			if resolved, err := config.ResolveDefaultBrowserTarget(cfg); err == nil && resolved != nil && !resolved.Legacy {
				effectiveCfg = resolved.Config
				effectiveTarget = resolved.Name
			}
		}
		if effectiveTarget != "" {
			// The bridge can resolve its own default; pin it to the actual attempt.
			effectiveCfg.DefaultTarget = effectiveTarget
		}
	}
	effectiveProvider := config.BrowserChrome
	if effectiveCfg != nil {
		effectiveProvider = config.NormalizeBrowser(effectiveCfg.DefaultBrowser)
	}

	var launchSettingsDigest [32]byte
	if opts.workspaceOwner.ProfileID != "" {
		var err error
		launchSettingsDigest, err = workspaceLaunchSettingsDigest(effectiveCfg, effectiveTarget)
		if err != nil {
			return nil, err
		}
	}

	childConfigPath, err := o.writeChildConfig(effectiveCfg, port, cdpPort, profilePath, instanceStateDir, headless, opts.ExtensionPaths, effectivePolicy)
	if err != nil {
		return nil, fmt.Errorf("write child config: %w", err)
	}

	preferenceKey := workspace.NewBridgePreferenceKey()
	envOverrides := map[string]string{
		workspace.BridgePreferenceEnv:  preferenceKey.BootstrapValue(),
		"PINCHTAB_PORT":                port,
		"PINCHTAB_CONFIG":              childConfigPath,
		"PINCHTAB_WORKSPACE_STATE_DIR": o.workspaceStateDir,
	}
	env := mergeEnvWithOverrides(filterEnvWithPrefixes(os.Environ(), "PINCHTAB_"), envOverrides)
	delete(envOverrides, workspace.BridgePreferenceEnv)

	if opts.Browser != "" {
		var configured []string
		if cfg != nil {
			configured = cfg.BrowsersAvailable
		}
		if _, err := config.ParseBrowser(opts.Browser, configured); err != nil {
			return nil, fmt.Errorf("invalid browser %q: %w", opts.Browser, err)
		}
	}

	logBuf := newRingBuffer(256 * 1024)
	slog.Info("starting instance process", "id", instanceID, "profile", name, "port", port)

	cmd, err := o.runner.Run(context.Background(), o.binary, []string{"bridge", "--port", port}, env, logBuf, logBuf)
	forgetBridgePreferenceBootstrap(o.runner, env)
	if err != nil {
		if cmd != nil && errors.Is(err, ErrOwnedCohortUnreaped) {
			// The child exited, but its job still owns the profile. Retain its
			// command and ports until Stop confirms the whole cohort is gone.
			o.mu.Lock()
			o.instances[instanceID] = &InstanceInternal{
				Instance:       bridge.Instance{ID: instanceID, ProfileID: profileID, ProfileName: name, Port: port, Status: "error", Error: err.Error()},
				workspaceOwner: opts.workspaceOwner,
				cmd:            cmd, cdpPort: cdpPort, logBuf: logBuf,
			}
			delete(o.launchingProfiles, name)
			launchRegistered = true
			o.mu.Unlock()
			finishReplacement()
			reservedPorts = nil
		}
		logLaunchBinaryFailure(instanceID, name, o.binary, err)
		return nil, fmt.Errorf("failed to start: %w", err)
	}

	browser := opts.Browser
	if browser == "" && cfg != nil {
		browser = config.NormalizeBrowser(cfg.DefaultBrowser)
	}

	inst := &InstanceInternal{
		Instance: bridge.Instance{
			ID:             instanceID,
			ProfileID:      profileID,
			ProfileName:    name,
			Port:           port,
			URL:            o.childInstanceBaseURL(port),
			Mode:           bridge.ModeFromHeadless(headless),
			Headless:       headless,
			Status:         "starting",
			StartTime:      time.Now(),
			SecurityPolicy: effectivePolicy,
			Browser:        browser,
		},
		workspaceOwner:      opts.workspaceOwner,
		bridgePreferenceKey: preferenceKey,
		URL:                 o.childInstanceBaseURL(port),
		cdpPort:             cdpPort,
		cmd:                 cmd,
		logBuf:              logBuf,

		requestedSecurityPolicy: requestedPolicy,
		requestedProvider:       opts.RequestedProvider,
		browser:                 opts.Browser,
		effectiveBinary:         effectiveBinaryFromCfg(effectiveCfg),
		effectiveTarget:         effectiveTarget,
		effectiveProvider:       effectiveProvider,
		launchSettingsDigest:    launchSettingsDigest,
	}

	// Snapshot under the same lock that guards the monitor's writes, and before
	// the monitor exists. monitor -> applyStartupOutcome writes Status, URL and
	// Error on this very struct; returning &inst.Instance handed the caller a
	// live pointer into it, and POST /instances/start serializes that pointer to
	// the response with no lock held. The race detector reports it as
	// applyStartupOutcome (health.go) against bridge.Instance.MarshalJSON.
	//
	// snapshotWithFallbackMetadata already returns a detached copy for the
	// fallback path; this makes the plain path agree.
	o.mu.Lock()
	o.instances[instanceID] = inst
	delete(o.launchingProfiles, name)
	launchRegistered = true
	snapshot := inst.Instance
	if o.launchAcceptedHandler != nil {
		o.launchAcceptedHandler(&snapshot)
	}
	o.mu.Unlock()
	finishReplacement()
	reservedPorts = nil

	o.startMonitor(inst)

	return &snapshot, nil
}
