package handlers

import (
	"context"
	"fmt"
	"net/http"

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

// HandleCacheClear clears the browser's HTTP disk cache.
// POST /cache/clear
func (h *Handlers) HandleCacheClear(w http.ResponseWriter, r *http.Request) {
	ctx, cancel, err := h.browserOperationContext(r)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, err)
		return
	}
	defer cancel()
	if err := h.Bridge.ClearCache(ctx); err != nil {
		if h.writeBridgeUnavailable(w, err) {
			return
		}
		httpx.Error(w, http.StatusInternalServerError, fmt.Errorf("clear cache: %w", err))
		return
	}

	h.recordActivity(r, activity.Update{Action: "cache.clear"})

	httpx.JSON(w, http.StatusOK, map[string]any{"status": "cleared"})
}

// HandleCacheStatus checks if the browser cache can be cleared.
// GET /cache/status
func (h *Handlers) HandleCacheStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel, err := h.browserOperationContext(r)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, err)
		return
	}
	defer cancel()
	canClear, err := h.Bridge.CanClearCache(ctx)
	if err != nil {
		if h.writeBridgeUnavailable(w, err) {
			return
		}
		httpx.Error(w, http.StatusInternalServerError, fmt.Errorf("cache status: %w", err))
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{"canClear": canClear})
}

// browserOperationContext preserves the browser executor while bounding only this request.
func (h *Handlers) browserOperationContext(r *http.Request) (context.Context, context.CancelFunc, error) {
	requestCtx, cancelRequest := context.WithTimeout(r.Context(), h.Config.ActionTimeout)
	if err := requestCtx.Err(); err != nil {
		cancelRequest()
		return nil, nil, err
	}
	ready := make(chan error, 1)
	// Initialization belongs to the shared browser; cancellation stops only this waiter.
	go func() { ready <- h.ensureBrowser(h.Config) }()
	select {
	case <-requestCtx.Done():
		err := requestCtx.Err()
		cancelRequest()
		return nil, nil, err
	case err := <-ready:
		if err != nil {
			cancelRequest()
			return nil, nil, err
		}
	}
	deadline, _ := requestCtx.Deadline()
	ctx, cancel := context.WithDeadline(h.Bridge.BrowserContext(), deadline)
	stop := context.AfterFunc(requestCtx, cancel)
	if err := requestCtx.Err(); err != nil {
		stop()
		cancel()
		cancelRequest()
		return nil, nil, err
	}
	return workspace.CarryActionDispatch(ctx, r.Context()), func() {
		stop()
		cancel()
		cancelRequest()
	}, nil
}
