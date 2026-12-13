package orchestrator

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pinchtab/pinchtab/internal/authn"
	"github.com/pinchtab/pinchtab/internal/bridge"
	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/remedy"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

var createMissingProfile = remedy.Declare("pinchtab profiles create <name>")

type startInstanceRequest struct {
	ProfileID       string                 `json:"profileId,omitempty"`
	Mode            string                 `json:"mode,omitempty"`
	Port            string                 `json:"port,omitempty"`
	ExtensionPaths  []string               `json:"extensionPaths,omitempty"`
	SecurityPolicy  *bridge.SecurityPolicy `json:"securityPolicy,omitempty"`
	Browser         string                 `json:"browser,omitempty"`
	FallbackTargets []string               `json:"fallbackTargets,omitempty"`
}

// A live bridge PID never upgrades a stopped or starting browser to running.
func workspaceInstanceView(inst *InstanceInternal) bridge.Instance {
	view := inst.Instance
	if !instanceIsActive(inst) {
		view.Status = effectiveInstanceStatus(view.Status, false)
	}
	return view
}

// Workspace readiness discovers a compatible running profile without lending lifecycle authority.
type workspaceReadinessView struct {
	ID             string `json:"id"`
	ProfileID      string `json:"profileId"`
	ProfileName    string `json:"profileName"`
	Mode           string `json:"mode"`
	Headless       bool   `json:"headless"`
	Status         string `json:"status"`
	LifecycleOwner bool   `json:"lifecycleOwner"`
	startTime      time.Time
}

func workspaceInstanceReadiness(owner workspace.WorkspaceKey, inst *InstanceInternal) (workspaceReadinessView, bool) {
	if inst == nil || owner.ProfileID == "" || owner.WorkspaceID == "" || inst.ProfileID != owner.ProfileID {
		return workspaceReadinessView{}, false
	}
	ownsLifecycle := workspaceOwnsInstance(owner, inst)
	if !ownsLifecycle && (inst.Status != "running" || !instanceIsActive(inst)) {
		return workspaceReadinessView{}, false
	}
	view := workspaceInstanceView(inst)
	return workspaceReadinessView{
		ID: view.ID, ProfileID: view.ProfileID, ProfileName: view.ProfileName,
		Mode: view.Mode, Headless: view.Headless, Status: view.Status,
		LifecycleOwner: ownsLifecycle, startTime: view.StartTime,
	}, true
}
func (o *Orchestrator) handleGetInstance(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	o.mu.RLock()
	inst, ok := o.instances[id]
	if !ok {
		o.mu.RUnlock()
		httpx.Error(w, 404, fmt.Errorf("instance %q not found", id))
		return
	}

	if owner, owned := workspace.WorkspaceKeyFromRequest(r); owned {
		view, ok := workspaceInstanceReadiness(owner, inst)
		if !ok {
			o.mu.RUnlock()
			writeSessionResourceNotFound(w)
			return
		}
		o.mu.RUnlock()
		httpx.JSON(w, http.StatusOK, view)
		return
	}
	copyInst := inst.Instance
	active := instanceIsActive(inst)
	o.mu.RUnlock()

	copyInst.Status = effectiveInstanceStatus(copyInst.Status, active)

	httpx.JSON(w, 200, copyInst)
}

func (o *Orchestrator) handleLaunchByName(w http.ResponseWriter, r *http.Request) {
	var req struct {
		startInstanceRequest
		Name string `json:"name,omitempty"`
	}

	if err := httpx.DecodeOptionalJSONBody(w, r, 0, &req); err != nil {
		httpx.Error(w, httpx.StatusForJSONDecodeError(err), err)
		return
	}

	if req.Name != "" {
		httpx.Error(w, 400, fmt.Errorf("name is not supported on /instances/launch; create the profile first via /profiles and then use profileId"))
		return
	}

	o.startInstanceWithRequest(w, r, req.startInstanceRequest, "instance.launched")
}

func (o *Orchestrator) handleStopByInstanceID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if owner, owned := workspace.WorkspaceKeyFromRequest(r); owned {
		o.mu.RLock()
		allowed := workspaceOwnsInstance(owner, o.instances[id])
		managedRecovery := o.stopRequestHandler != nil
		o.mu.RUnlock()
		if !allowed {
			writeSessionResourceNotFound(w)
			return
		}
		if managedRecovery {
			writeWorkspaceRecoveryConflict(w)
			return
		}
		// The exact-ID primitive cannot invoke a profile-scoped recovery hook.
		if err := o.StopForRestart(id); err != nil {
			httpx.Error(w, http.StatusNotFound, err)
			return
		}
	} else if err := o.Stop(id); err != nil {
		httpx.Error(w, http.StatusNotFound, err)
		return
	}
	authn.AuditLog(r, "instance.stopped", "instanceId", id)
	httpx.JSON(w, 200, map[string]string{"status": "stopped", "id": id})
}

func (o *Orchestrator) handleRestartByInstanceID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	o.mu.RLock()
	inst, ok := o.instances[id]
	o.mu.RUnlock()
	if !ok {
		httpx.Error(w, 404, fmt.Errorf("instance %q not found", id))
		return
	}
	if !instanceIsActive(inst) || inst.Status != "running" {
		httpx.Error(w, 503, fmt.Errorf("instance %q is not running (status: %s)", id, inst.Status))
		return
	}

	targetURL, err := o.instancePathURL(inst, "/browser/restart", "")
	if err != nil {
		httpx.Error(w, 502, err)
		return
	}
	o.proxyToSelectedInstance(w, r, targetURL, inst.ID)
}

func (o *Orchestrator) handleStartByInstanceID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	owner, owned := workspace.WorkspaceKeyFromRequest(r)

	o.mu.RLock()
	inst, ok := o.instances[id]
	if !ok {
		o.mu.RUnlock()
		httpx.Error(w, 404, fmt.Errorf("instance %q not found", id))
		return
	}
	if owned && !workspaceOwnsInstance(owner, inst) {
		o.mu.RUnlock()
		writeSessionResourceNotFound(w)
		return
	}
	if owned && o.stopRequestHandler != nil {
		o.mu.RUnlock()
		writeWorkspaceRecoveryConflict(w)
		return
	}
	active := instanceIsActive(inst)
	view := workspaceInstanceView(inst)
	confirmedStopped := inst.Status == "stopped" && !active && inst.cohortReaped
	port := inst.Port
	profileName := inst.ProfileName
	headless := inst.Headless
	o.mu.RUnlock()

	if inst.Attached && inst.AttachType != "bridge" {
		httpx.Error(w, 409, fmt.Errorf("attached instance %q cannot be started by the orchestrator", id))
		return
	}

	if owned && active {
		switch view.Status {
		case "running", "starting":
			httpx.JSON(w, http.StatusOK, view)
		default:
			httpx.Error(w, http.StatusConflict, fmt.Errorf("instance is not ready to start"))
		}
		return
	}
	if active {
		targetURL, targetErr := o.instancePathURL(inst, "/ensure-browser", "")
		if targetErr != nil {
			httpx.Error(w, 502, targetErr)
			return
		}
		o.proxyToSelectedInstance(w, r, targetURL, inst.ID)
		return
	}

	if inst.Attached {
		httpx.Error(w, 409, fmt.Errorf("attached instance %q cannot be started by the orchestrator", id))
		return
	}

	opts := LaunchOptions{SecurityPolicy: inst.requestedSecurityPolicy, workspaceOwner: owner}
	if owned {
		if !confirmedStopped {
			httpx.Error(w, http.StatusConflict, fmt.Errorf("previous browser cohort is not confirmed stopped"))
			return
		}
		opts.replaceStopped = inst
	}
	started, err := o.LaunchWithOptions(profileName, port, headless, opts)
	if err != nil {
		writeLaunchError(w, err)
		return
	}
	authn.AuditLog(r, "instance.started", "instanceId", started.ID, "profileName", profileName)
	httpx.JSON(w, 201, started)
}

func (o *Orchestrator) handleLogsByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	logs, err := o.Logs(id)
	if err != nil {
		httpx.Error(w, 404, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte(logs))
}

func (o *Orchestrator) handleLogsStreamByID(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpx.Problem(w, http.StatusInternalServerError, "streaming_not_supported", "streaming not supported", false, nil)
		return
	}

	if err := http.NewResponseController(w).SetWriteDeadline(time.Time{}); err != nil {
		httpx.Problem(w, http.StatusInternalServerError, "streaming_deadline_unsupported", "streaming deadline unsupported", false, nil)
		return
	}

	id := r.PathValue("id")
	initial, offset, _, err := o.LogsSince(id, 0)
	if err != nil {
		httpx.Error(w, 404, err)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	writeLog := func(chunk string, reset bool) bool {
		data, err := json.Marshal(map[string]any{"logs": chunk, "reset": reset})
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: log\ndata: %s\n\n", data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	if !writeLog(initial, true) {
		return
	}

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	last := offset
	for {
		select {
		case <-ticker.C:
			chunk, newOffset, reset, err := o.LogsSince(id, last)
			if err != nil {
				return
			}
			if chunk != "" {
				last = newOffset
				if !writeLog(chunk, reset) {
					return
				}
				continue
			}
			if _, err := fmt.Fprintf(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func (o *Orchestrator) handleStartInstance(w http.ResponseWriter, r *http.Request) {
	var req startInstanceRequest

	if err := httpx.DecodeOptionalJSONBody(w, r, 0, &req); err != nil {
		httpx.Error(w, httpx.StatusForJSONDecodeError(err), err)
		return
	}

	o.startInstanceWithRequest(w, r, req, "instance.started")
}

func (o *Orchestrator) startInstanceWithRequest(w http.ResponseWriter, r *http.Request, req startInstanceRequest, auditEvent string) {
	if len(req.ExtensionPaths) > 0 {
		httpx.Error(w, 400, fmt.Errorf("extensionPaths are not supported on instance start requests; configure browser.extensionPaths on the server instead"))
		return
	}
	if err := validateStartInstanceSecurityPolicy(req.SecurityPolicy); err != nil {
		httpx.Error(w, 400, err)
		return
	}

	owner, owned := workspace.WorkspaceKeyFromRequest(r)
	var profileName string
	var err error

	if owned {
		if req.ProfileID != owner.ProfileID || o.profiles == nil {
			writeSessionResourceNotFound(w)
			return
		}
		profileName, err = o.profiles.FindByID(owner.ProfileID)
		if err != nil {
			writeSessionResourceNotFound(w)
			return
		}
	} else if req.ProfileID != "" {
		profileName, err = o.resolveProfileName(req.ProfileID)
		if err != nil {
			details := remedy.Details("Creating and authenticating a reusable profile is a human setup step.", createMissingProfile.Fill(req.ProfileID))
			details["profile"] = req.ProfileID
			httpx.ErrorCode(w, http.StatusNotFound, "profile_not_found", fmt.Sprintf("profile %q not found", req.ProfileID), false, details)
			return
		}
	} else {
		var rnd [4]byte
		_, _ = rand.Read(rnd[:])
		profileName = fmt.Sprintf("instance-%d-%x", time.Now().UnixNano(), rnd)
	}

	headless := req.Mode != "headed"

	opts := LaunchOptions{
		workspaceOwner: owner,
		ExtensionPaths: req.ExtensionPaths,
		SecurityPolicy: req.SecurityPolicy,
		Browser:        req.Browser,
	}

	inst, err := o.LaunchWithTargetSelection(profileName, req.Port, headless, req.Browser, req.FallbackTargets, opts)
	if err != nil {
		writeLaunchError(w, err)
		return
	}

	authn.AuditLog(r, auditEvent, "instanceId", inst.ID, "profileName", profileName)
	httpx.JSON(w, 201, inst)
}

// writeLaunchError maps launch / fallback errors to 400 (unknown target), 502 (exhaustion), or the legacy classifier.
func writeWorkspaceRecoveryConflict(w http.ResponseWriter) {
	httpx.Error(w, http.StatusConflict, errWorkspaceRecoveryStrategy)
}

func writeLaunchError(w http.ResponseWriter, err error) {
	if errors.Is(err, errWorkspaceRestartSelection) {
		httpx.Error(w, http.StatusConflict, err)
		return
	}
	if errors.Is(err, errWorkspaceRecoveryStrategy) {
		writeWorkspaceRecoveryConflict(w)
		return
	}
	var unknown *UnknownBrowserError
	if errors.As(err, &unknown) {
		httpx.Error(w, http.StatusBadRequest, err)
		return
	}
	var exhausted *FallbackExhaustedError
	if errors.As(err, &exhausted) {
		attempts := make([]map[string]string, 0, len(exhausted.Attempts))
		for _, a := range exhausted.Attempts {
			attempts = append(attempts, map[string]string{
				"target": a.Target,
				"reason": string(a.Reason),
			})
		}
		httpx.ErrorCode(w, http.StatusBadGateway, "browser_target_unavailable", err.Error(), true, map[string]any{
			"attempts": attempts,
		})
		return
	}
	httpx.Error(w, classifyLaunchError(err), err)
}

func validateStartInstanceSecurityPolicy(policy *bridge.SecurityPolicy) error {
	if policy == nil {
		return nil
	}
	errs := config.ValidateFileConfig(&config.FileConfig{
		Security: config.SecurityConfig{
			AllowedDomains: append([]string(nil), policy.AllowedDomains...),
			IDPI: &config.IDPIConfig{
				Enabled: true,
			},
		},
	})
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("invalid securityPolicy.allowedDomains: %w", errs[0])
}

func (o *Orchestrator) handleInstanceTabs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	o.mu.RLock()
	inst, ok := o.instances[id]
	o.mu.RUnlock()

	if !ok {
		httpx.Error(w, 404, fmt.Errorf("instance %q not found", id))
		return
	}
	if !o.authorizeSessionInstance(w, r, inst) {
		return
	}

	if inst.Status != "running" || !instanceIsActive(inst) {
		httpx.Error(w, 503, fmt.Errorf("instance %q is not running (status: %s)", id, inst.Status))
		return
	}

	fresh := r.URL.Query().Get("fresh") == "1"
	if tabs, authenticated := o.sessionOwnedTabs(r, id, fresh); authenticated {
		httpx.JSON(w, 200, tabs)
		return
	}
	tabs, err := o.instanceTabsCached(inst, fresh)
	if err != nil {
		httpx.Error(w, 502, fmt.Errorf("failed to fetch tabs for instance %q: %w", id, err))
		return
	}

	result := make([]map[string]any, 0, len(tabs))
	for _, tab := range tabs {
		result = append(result, map[string]any{
			"id":         tab.ID,
			"instanceId": inst.ID,
			"url":        tab.URL,
			"title":      tab.Title,
		})
	}

	httpx.JSON(w, 200, result)
}

func (o *Orchestrator) handleAttachInstance(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CdpURL   string `json:"cdpUrl"`
		Name     string `json:"name,omitempty"`
		Provider string `json:"provider,omitempty"`
		Browser  string `json:"browser,omitempty"`
	}

	if err := httpx.DecodeJSONBody(w, r, 0, &req); err != nil {
		httpx.Error(w, httpx.StatusForJSONDecodeError(err), err)
		return
	}

	if req.CdpURL == "" {
		httpx.Error(w, 400, fmt.Errorf("cdpUrl is required"))
		return
	}

	if req.Browser != "" && req.Provider != "" {
		normBrowser := config.NormalizeBrowser(req.Browser)
		normProvider := config.NormalizeBrowser(req.Provider)
		if normBrowser != normProvider {
			httpx.Error(w, 400, fmt.Errorf("browser provider %q conflicts with browserTarget %q provider %q", req.Provider, req.Browser, normBrowser))
			return
		}
	}

	attachBrowser := req.Browser
	if attachBrowser == "" && req.Provider != "" {
		attachBrowser = req.Provider
	}

	if cfg := o.cfg(); attachBrowser != "" && cfg != nil && len(cfg.Targets) > 0 {
		matches := config.TargetsForBrowser(cfg, attachBrowser)
		if len(matches) == 0 {
			httpx.Error(w, 400, fmt.Errorf("no browser target configured for browser %q", attachBrowser))
			return
		}
	}

	attachOpts, ok := o.prepareAttachOptions(w, attachBrowser, config.BrowserChrome, req.CdpURL)
	if !ok {
		return
	}

	name := defaultAttachName(req.Name, "attached")

	inst, err := o.AttachWithOptions(name, req.CdpURL, attachOpts)
	if err != nil {
		writeLaunchError(w, err)
		return
	}

	auditAndRespondAttach(w, r, inst, 201, "instance.attached", "cdp-bridge")
}

func (o *Orchestrator) handleAttachBridge(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BaseURL string `json:"baseUrl"`
		Name    string `json:"name,omitempty"`
		Browser string `json:"browser,omitempty"`
	}

	if err := httpx.DecodeJSONBody(w, r, 0, &req); err != nil {
		httpx.Error(w, httpx.StatusForJSONDecodeError(err), err)
		return
	}
	if req.BaseURL == "" {
		httpx.Error(w, 400, fmt.Errorf("baseUrl is required"))
		return
	}

	attachOpts, ok := o.prepareAttachOptions(w, req.Browser, "", req.BaseURL)
	if !ok {
		return
	}
	if err := o.probeAttachBridge(req.BaseURL); err != nil {
		httpx.Error(w, 502, err)
		return
	}

	name := defaultAttachName(req.Name, "bridge")

	inst, created, err := o.AttachBridgeWithOptions(name, req.BaseURL, attachOpts)
	if err != nil {
		writeLaunchError(w, err)
		return
	}
	if created {
		auditAndRespondAttach(w, r, inst, 201, "instance.attached", "bridge")
	} else {
		auditAndRespondAttach(w, r, inst, 200, "instance.reattached", "bridge")
	}
}

// prepareAttachOptions resolves attach options for the given browser/default and
// validates the attach URL. ok=false means an error response was already written
// (400 for option resolution, 403 for an unsafe URL).
func (o *Orchestrator) prepareAttachOptions(w http.ResponseWriter, browser, defaultProvider, attachURL string) (AttachOptions, bool) {
	opts, err := o.resolveAttachOptions(AttachOptions{Browser: browser}, defaultProvider)
	if err != nil {
		httpx.Error(w, 400, err)
		return AttachOptions{}, false
	}
	if err := o.validateAttachURL(attachURL); err != nil {
		httpx.Error(w, 403, err)
		return AttachOptions{}, false
	}
	return opts, true
}

// defaultAttachName returns name, or a synthesized "<prefix>-<nanos>" when empty.
func defaultAttachName(name, prefix string) string {
	if name == "" {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return name
}

// auditAndRespondAttach audit-logs the attach and writes the instance JSON.
func auditAndRespondAttach(w http.ResponseWriter, r *http.Request, inst *bridge.Instance, status int, auditAction, attachType string) {
	authn.AuditLog(r, auditAction, "instanceId", inst.ID, "instanceName", inst.ProfileName, "attachType", attachType)
	httpx.JSON(w, status, inst)
}

// The baseURL MUST have been validated by validateAttachURL before calling this.
func (o *Orchestrator) probeAttachBridge(baseURL string) error {
	targetBaseURL, err := o.validatedHealthProbeBaseURL(strings.TrimRight(baseURL, "/"), "", healthProbePolicyAttachAllowlist)
	if err != nil {
		return fmt.Errorf("invalid bridge baseUrl: %w", err)
	}

	req, err := http.NewRequest(http.MethodGet, healthProbeURL(targetBaseURL), nil)
	if err != nil {
		return fmt.Errorf("build bridge health request: %w", err)
	}
	resp, err := o.healthClientWithoutRedirect().Do(req)
	if err != nil {
		return fmt.Errorf("bridge health check failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bridge health check returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func (o *Orchestrator) validateAttachURL(rawURL string) error {
	cfg := o.cfg()
	if cfg == nil {
		return fmt.Errorf("attach not configured")
	}

	if !cfg.AttachEnabled {
		return fmt.Errorf("attach is disabled")
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid attach URL: %w", err)
	}

	schemeAllowed := false
	for _, allowed := range cfg.AttachAllowSchemes {
		if parsed.Scheme == allowed {
			schemeAllowed = true
			break
		}
	}
	if !schemeAllowed {
		return fmt.Errorf("scheme %q not allowed (allowed: %v)", parsed.Scheme, cfg.AttachAllowSchemes)
	}

	if parsed.Scheme == "http" || parsed.Scheme == "https" {
		// CDP attach allows /json/version; attach-bridge requires bare origin.
		if parsed.Path != "" && parsed.Path != "/" && parsed.Path != "/json/version" {
			return fmt.Errorf("HTTP attach URL must be the bare origin or end with /json/version")
		}
		if parsed.User != nil {
			return fmt.Errorf("attach URL must not include userinfo")
		}
		if parsed.RawQuery != "" || parsed.Fragment != "" {
			return fmt.Errorf("attach URL must not include query or fragment")
		}
	}

	host := parsed.Hostname()
	if !isAllowedAttachHost(host, cfg.AttachAllowHosts) {
		return fmt.Errorf("host %q not allowed (allowed: %v)", host, cfg.AttachAllowHosts)
	}

	return nil
}

func isAllowedAttachHost(host string, allowedHosts []string) bool {
	for _, allowed := range allowedHosts {
		if allowed == "*" || host == allowed {
			return true
		}
	}
	return false
}
