package bridge

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/png"
	"testing"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/pinchtab/pinchtab/internal/testbrowser"
)

// TestCaptureScreenshotOfBackgroundTabCompletesQuickly exercises a real
// background target without Page.bringToFront, including repeated scaled capture
// and an already-owned compositor stream. Mocked CDP cannot expose a stalled
// renderer, so this regression runs against the CI-provided Chromium.
func TestCaptureScreenshotOfBackgroundTabCompletesQuickly(t *testing.T) {
	chromePath := testbrowser.Path(t)
	profile := testbrowser.ProfileDir(t)

	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(), append(
		chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(chromePath),
		chromedp.UserDataDir(profile),
		chromedp.Flag("headless", true),
		chromedp.Flag("no-sandbox", true),
	)...)
	defer cancelAlloc()

	browserCtx, cancelBrowser := chromedp.NewContext(alloc)
	defer cancelBrowser()
	if err := chromedp.Run(browserCtx); err != nil {
		t.Fatalf("start browser: %v", err)
	}

	html := `<h1>background tab</h1>`
	dataURL := "data:text/html;base64," + base64.StdEncoding.EncodeToString([]byte(html))

	// Target.createTarget(background=true) is CDP's own mechanism for
	// opening a tab that never becomes the foreground/active one — the same
	// mechanism this codebase's tab manager uses, and exactly the situation
	// (capture on a tab that was never activated) that hung in production.
	var bgTarget target.ID
	if err := chromedp.Run(browserCtx, chromedp.ActionFunc(func(ctx context.Context) error {
		id, err := target.CreateTarget(dataURL).WithBackground(true).Do(ctx)
		bgTarget = id
		return err
	})); err != nil {
		t.Fatalf("create background target: %v", err)
	}

	bgCtx, cancelBg := chromedp.NewContext(browserCtx, chromedp.WithTargetID(bgTarget))
	defer cancelBg()

	// Tight but fair: production uses a 30s ActionTimeout, and a tab that
	// never resumes painting hangs for the whole window. 10s is generous for
	// a real capture to complete, but a regression (activation skipped)
	// fails this test loudly instead of quietly eating a 30s timeout.
	captureCtx, cancelCapture := context.WithTimeout(bgCtx, 10*time.Second)
	defer cancelCapture()

	if err := chromedp.Run(captureCtx); err != nil {
		t.Fatalf("attach to background target: %v", err)
	}

	for _, scale := range []float64{1, 0.5, 0.5} {
		buf, err := CaptureScreenshot(captureCtx, ScreenshotOpts{
			Format: page.CaptureScreenshotFormatPng, DisableActivation: true,
			Clip: &page.Viewport{X: 0, Y: 0, Width: 120, Height: 60, Scale: 1}, Scale: scale,
		})
		if err != nil {
			t.Fatalf("capture background tab scale %g: %v", scale, err)
		}
		img, err := png.Decode(bytes.NewReader(buf))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != int(120*scale) || img.Bounds().Dy() != int(60*scale) {
			t.Fatalf("scale %g image bounds = %v", scale, img.Bounds())
		}
	}

	// Start the real stream through its owner, then prove capture does not stop
	// it by receiving another frame after draining the pre-capture queue.
	b := &Bridge{}
	stream, err := b.startScreencastEventDriven(captureCtx, ScreencastOpts{Quality: 40, MaxWidth: 800, MaxHeight: 600, EveryNthFrame: 1, FPS: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if _, err := CaptureScreenshot(captureCtx, ScreenshotOpts{Format: page.CaptureScreenshotFormatPng, DisableActivation: true}); err != nil {
		t.Fatal(err)
	}
drain:
	for {
		select {
		case <-stream.Frames:
		default:
			break drain
		}
	}
	select {
	case frame := <-stream.Frames:
		if len(frame) == 0 {
			t.Fatal("existing stream returned no frame")
		}
	case <-captureCtx.Done():
		t.Fatal("existing stream stopped producing frames after capture")
	}
	stream.Close()
	if _, err := CaptureScreenshot(captureCtx, ScreenshotOpts{Format: page.CaptureScreenshotFormatPng, DisableActivation: true}); err != nil {
		t.Fatal(err)
	}
}
