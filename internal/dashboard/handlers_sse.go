package dashboard

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	apiTypes "github.com/pinchtab/pinchtab/internal/api/types"
	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

func (d *Dashboard) handleAgentSSE(w http.ResponseWriter, r *http.Request) {
	d.streamRegisteredAgentEvents(w, r)
}

func (d *Dashboard) streamRegisteredAgentEvents(w http.ResponseWriter, r *http.Request) {
	owner, ok := workspace.WorkspaceKeyFromRequest(r)
	if !ok {
		httpx.ErrorCode(w, http.StatusBadRequest, "workspace_pair_required", "profileId and workspaceId are required", false, nil)
		return
	}
	if r.URL.Query().Has("agentId") {
		httpx.ErrorCode(w, http.StatusBadRequest, "agent_filter_not_supported", "use the agent ID from the route", false, nil)
		return
	}
	agentID := agentIDOrAnonymous(r.PathValue("id"))
	d.streamEvents(w, r, func(evt apiTypes.ActivityEvent) bool {
		// The route label narrows the result; only the validated pair authorizes delivery.
		return evt.WorkspaceOwner == owner && evt.AgentID == agentID
	})
}

func (d *Dashboard) handleSSE(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("agentId") {
		httpx.ErrorCode(w, http.StatusBadRequest, "agent_filter_not_supported", "the global event stream does not accept agentId", false, nil)
		return
	}

	d.streamEvents(w, r, nil)
}

// A filter is mandatory for a private stream. Only the aggregate stream
// subscribes to system events or emits global snapshots.
func (d *Dashboard) streamEvents(w http.ResponseWriter, r *http.Request, filter func(apiTypes.ActivityEvent) bool) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpx.Problem(w, http.StatusInternalServerError, "streaming_not_supported", "streaming not supported", false, nil)
		return
	}

	// SSE connections are intentionally long-lived. Clear the server-level write
	// deadline for this response so the stream is not terminated after
	// http.Server.WriteTimeout elapses.
	if err := http.NewResponseController(w).SetWriteDeadline(time.Time{}); err != nil {
		httpx.Problem(w, http.StatusInternalServerError, "streaming_deadline_unsupported", "streaming deadline unsupported", false, nil)
		return
	}

	mode := strings.TrimSpace(r.URL.Query().Get("mode"))
	if mode == "" {
		mode = "tool_calls"
	}
	if mode != "tool_calls" && mode != "progress" && mode != "both" {
		httpx.ErrorCode(w, http.StatusBadRequest, "bad_mode", "mode must be tool_calls, progress, or both", false, nil)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	activityCh := make(chan apiTypes.ActivityEvent, d.cfg.SSEBufferSize)
	var sysCh chan SystemEvent
	d.mu.Lock()
	d.activityConns[activityCh] = struct{}{}
	if filter == nil {
		sysCh = make(chan SystemEvent, d.cfg.SSEBufferSize)
		d.sysConns[sysCh] = struct{}{}
	}
	d.mu.Unlock()

	defer func() {
		d.mu.Lock()
		delete(d.activityConns, activityCh)
		delete(d.sysConns, sysCh)
		d.mu.Unlock()
	}()

	includeMemory := r.URL.Query().Get("memory") == "1"
	if filter == nil {
		emitSSE(w, flusher, "init", d.Agents())
	} else {
		// Open the stream even when this workspace has no replayable events.
		w.WriteHeader(http.StatusOK)
		flusher.Flush()
	}
	emit := func(evt apiTypes.ActivityEvent) {
		if matchesMode(mode, evt.Channel) && (filter == nil || filter(evt)) {
			d.emitActivityEvent(w, flusher, evt)
		}
	}
	for _, evt := range d.RecentEvents() {
		emit(evt)
	}

	keepalive := time.NewTicker(30 * time.Second)
	defer keepalive.Stop()
	var monitoring <-chan time.Time
	if filter == nil {
		d.emitMonitoring(w, flusher, includeMemory)
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		monitoring = ticker.C
	}

	for {
		select {
		case evt := <-activityCh:
			emit(evt)
		case evt := <-sysCh:
			emitSSE(w, flusher, "system", evt)
			d.emitMonitoring(w, flusher, includeMemory)
		case <-monitoring:
			d.emitMonitoring(w, flusher, includeMemory)
		case <-keepalive.C:
			_, _ = fmt.Fprintf(w, ": keepalive\n\n")
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

// emitSSE marshals payload and writes one SSE frame, then flushes.
func emitSSE(w http.ResponseWriter, flusher http.Flusher, event string, payload any) {
	data, _ := json.Marshal(payload)
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
	flusher.Flush()
}

// emitMonitoring sends a monitoring snapshot when a monitoring/instances source
// exists, reusing a shared TTL-cached marshaled payload so concurrent connections
// do not each recompute + marshal the full snapshot.
func (d *Dashboard) emitMonitoring(w http.ResponseWriter, flusher http.Flusher, includeMemory bool) {
	if d.monitoring != nil || d.instances != nil {
		data := d.monitoringPayloadBytes(includeMemory)
		_, _ = fmt.Fprintf(w, "event: monitoring\ndata: %s\n\n", data)
		flusher.Flush()
	}
}

func (d *Dashboard) emitActivityEvent(w http.ResponseWriter, flusher http.Flusher, evt apiTypes.ActivityEvent) {
	name := "action"
	if evt.Channel == "progress" {
		name = "progress"
	}
	emitSSE(w, flusher, name, evt)
}

func matchesMode(mode, channel string) bool {
	switch mode {
	case "both":
		return channel == "tool_call" || channel == "progress"
	case "progress":
		return channel == "progress"
	default:
		return channel == "tool_call"
	}
}
