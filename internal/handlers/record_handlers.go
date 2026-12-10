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

	owner := authenticatedOwner(r)

	if err := h.recorder.start(ctx, resolvedTabID, owner, req.Format, req.FPS, req.Quality, req.Scale); err != nil {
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

	var req struct {
		Discard bool `json:"discard"`
	}
	if err := httpx.DecodeOptionalJSONBody(w, r, 0, &req); err != nil {
		httpx.Error(w, httpx.StatusForJSONDecodeError(err), err)
		return
	}

	var outputPath string
	if !req.Discard {
		var err error
		outputPath, err = h.recordingsOutputPath()
		if err != nil {
			httpx.ErrorCode(w, 500, "recording_error", err.Error(), false, nil)
			return
		}
	}

	owner := authenticatedOwner(r)
	result, err := h.recorder.stop(owner, outputPath)
	if err != nil {
		// The path is RESERVED before stop, because stop needs it. Reserving now
		// creates a real file, so a refused stop — no active recording, a foreign
		// owner — has to give the name back or every rejected request leaves a
		// 0-byte recording behind.
		if outputPath != "" {
			_ = os.Remove(outputPath)
		}
		httpx.ErrorCode(w, 400, "recording_error", err.Error(), false, nil)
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
func (h *Handlers) recordingsOutputPath() (string, error) {
	dir := filepath.Join(h.Config.StateDir, "recordings")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("create recordings dir: %w", err)
	}
	base := "rec_" + time.Now().Format("20060102_150405")
	path, err := fileout.ReserveUnique(dir, base, "."+h.recorder.activeFormat())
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
	// A verified child-hop bearer must not override its workspace owner.
	if _, scoped := WorkspaceOwner(r); !scoped && authenticatedAdmin(r) {
		httpx.JSON(w, http.StatusOK, h.recorder.status())
		return
	}
	status, err := h.recorder.statusForOwner(authenticatedOwner(r))
	if err != nil {
		httpx.ErrorCode(w, http.StatusNotFound, "recording_not_found", "recording not found", false, nil)
		return
	}
	httpx.JSON(w, 200, status)
}

// authenticatedOwner adapts the stable profile/workspace pair to recorder ownership.
// Credential rotation and trusted forwarding do not change this key.
func authenticatedOwner(r *http.Request) string {
	owner, ok := WorkspaceOwner(r)
	if !ok {
		return ""
	}
	return workspaceOwnerString(owner)
}
