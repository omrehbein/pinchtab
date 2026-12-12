package handlers

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/pinchtab/pinchtab/internal/fileout"
	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/routes"
)

// HandleRecordStart starts a recording session for a tab.
func (h *Handlers) HandleRecordStart(w http.ResponseWriter, r *http.Request) {
	if !h.Config.AllowScreencast {
		h.writeCapabilityDisabled(w, routes.CapScreencast)
		return
	}
	owner, ok := WorkspaceOwner(r)
	if !ok {
		httpx.ErrorCode(w, http.StatusNotFound, "workspace_not_found", "workspace not found", false, nil)
		return
	}

	if !h.ensureBrowserOrRespond(w, h.Config) {
		return
	}

	var req struct {
		TabID   string  `json:"tabId"`
		Format  string  `json:"format"`
		FPS     int     `json:"fps"`
		Quality int     `json:"quality"`
		Scale   float64 `json:"scale"`
	}
	if err := httpx.DecodeJSONBody(w, r, 0, &req); err != nil {
		httpx.Error(w, httpx.StatusForJSONDecodeError(err), err)
		return
	}

	if req.Format == "" {
		req.Format = "gif"
	}
	if req.FPS <= 0 {
		req.FPS = 5
	}
	if req.FPS > maxFPS {
		req.FPS = maxFPS
	}
	if req.Quality <= 0 {
		req.Quality = 80
	}
	if req.Quality > maxQuality {
		req.Quality = maxQuality
	}
	if req.Scale <= 0 {
		req.Scale = 1.0
	}
	if req.Scale > maxScale {
		req.Scale = maxScale
	}

	switch req.Format {
	case "gif":
	case "webm", "mp4":
		if !ffmpegAvailable() {
			httpx.ErrorCode(w, 400, "ffmpeg_required",
				fmt.Sprintf("recording to .%s requires ffmpeg; install it or use .gif", req.Format),
				false, nil)
			return
		}
	default:
		httpx.ErrorCode(w, 400, "invalid_format",
			"supported formats: gif, webm, mp4", false, nil)
		return
	}

	ctx, resolvedTabID, err := h.tabContext(r, req.TabID)
	if err != nil {
		WriteTabContextError(w, err, http.StatusNotFound)
		return
	}

	if err := h.recorder.startForDispatch(r.Context(), ctx, resolvedTabID, owner, req.Format, req.FPS, req.Quality, req.Scale); err != nil {
		httpx.ErrorCode(w, 409, "recording_error", err.Error(), false, nil)
		return
	}

	slog.Info("recording started", "tab", resolvedTabID, "format", req.Format, "fps", req.FPS)
	httpx.JSON(w, 200, map[string]any{
		"status":  "recording",
		"format":  req.Format,
		"fps":     req.FPS,
		"quality": req.Quality,
		"tabId":   resolvedTabID,
	})
}

// HandleRecordStop stops the active recording. If discard is false (default),
// encoding runs in the background into a server-controlled recordings directory
// and the endpoint returns the path immediately. If discard is true, frames are
// dropped without encoding. Use /record/status to check encoding progress.
func (h *Handlers) HandleRecordStop(w http.ResponseWriter, r *http.Request) {
	if !h.Config.AllowScreencast {
		h.writeCapabilityDisabled(w, routes.CapScreencast)
		return
	}
	owner, ok := WorkspaceOwner(r)
	if !ok {
		httpx.ErrorCode(w, http.StatusNotFound, "workspace_not_found", "workspace not found", false, nil)
		return
	}

	var req struct {
		Discard bool `json:"discard"`
	}
	if err := httpx.DecodeOptionalJSONBody(w, r, 0, &req); err != nil {
		httpx.Error(w, httpx.StatusForJSONDecodeError(err), err)
		return
	}

	var reserveOutput func(string) (string, error)
	var outputErr error
	if !req.Discard {
		reserveOutput = func(format string) (string, error) {
			var path string
			path, outputErr = h.recordingsOutputPath(format)
			return path, outputErr
		}
	}

	result, err := h.recorder.stopForDispatch(r.Context(), owner, reserveOutput)
	if err != nil {
		status := http.StatusBadRequest
		if outputErr != nil {
			status = http.StatusInternalServerError
		}
		httpx.ErrorCode(w, status, "recording_error", err.Error(), false, nil)
		return
	}

	if req.Discard {
		httpx.JSON(w, 200, map[string]any{
			"status": "discarded",
			"format": result.Format,
			"frames": result.Frames,
		})
		return
	}

	slog.Info("recording stopped, encoding in background",
		"format", result.Format, "frames", result.Frames, "path", result.OutputPath)
	httpx.JSON(w, 200, map[string]any{
		"status": "encoding",
		"path":   result.OutputPath,
		"format": result.Format,
		"frames": result.Frames,
		"hint":   fmt.Sprintf("Encoding %d frames to %s. Use `record status` to check progress — the file will appear at the path once encoding completes.", result.Frames, result.OutputPath),
	})
}

// recordingsOutputPath returns a reserved output path inside the server-controlled
// recordings directory. The caller never chooses the path — only the server does. The
// encoder writes over the 0-byte placeholder fileout leaves behind.
func (h *Handlers) recordingsOutputPath(format string) (string, error) {
	dir := filepath.Join(h.Config.StateDir, "recordings")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("create recordings dir: %w", err)
	}
	base := "rec_" + time.Now().Format("20060102_150405")
	path, err := fileout.ReserveUnique(dir, base, "."+format)
	if err != nil {
		return "", fmt.Errorf("reserve recording path: %w", err)
	}
	return path, nil
}

// HandleRecordStatus returns the current recording status.
func (h *Handlers) HandleRecordStatus(w http.ResponseWriter, r *http.Request) {
	if !h.Config.AllowScreencast {
		h.writeCapabilityDisabled(w, routes.CapScreencast)
		return
	}
	owner, ok := WorkspaceOwner(r)
	if !ok {
		httpx.ErrorCode(w, http.StatusNotFound, "workspace_not_found", "workspace not found", false, nil)
		return
	}
	status, err := h.recorder.statusForDispatch(r.Context(), owner)
	if err != nil {
		httpx.ErrorCode(w, http.StatusNotFound, "recording_not_found", "recording not found", false, nil)
		return
	}
	httpx.JSON(w, 200, status)
}
