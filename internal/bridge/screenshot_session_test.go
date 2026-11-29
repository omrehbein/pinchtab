package bridge

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/page"
)

// Removing temporary compositor capture must break this regression: a hidden
// renderer otherwise leaves Page.captureScreenshot waiting for presentation.
func TestBackgroundScreenshotOwnsTemporaryCompositor(t *testing.T) {
	exec := &screenshotExecutor{}
	ctx := cdp.WithExecutor(context.Background(), exec)
	got, err := captureScreenshotWithoutActivation(ctx, page.CaptureScreenshot(), true)
	if err != nil || string(got) != "png" {
		t.Fatalf("capture = %q, %v", got, err)
	}
	want := []string{emulation.CommandSetFocusEmulationEnabled, page.CommandStartScreencast, page.CommandCaptureScreenshot, page.CommandStopScreencast, emulation.CommandSetFocusEmulationEnabled}
	if !reflect.DeepEqual(exec.methods, want) {
		t.Fatalf("commands = %v, want %v", exec.methods, want)
	}
}

// An active stream must keep its configuration and ownership through capture.
func TestBackgroundScreenshotPreservesExistingStream(t *testing.T) {
	exec := &screenshotExecutor{}
	session, release := retainCaptureSession(exec)
	defer release()
	session.streaming = true
	ctx := cdp.WithExecutor(context.Background(), exec)
	got, err := captureScreenshotWithoutActivation(ctx, page.CaptureScreenshot(), true)
	if err != nil || string(got) != "png" {
		t.Fatalf("capture = %q, %v", got, err)
	}
	want := []string{emulation.CommandSetFocusEmulationEnabled, page.CommandCaptureScreenshot, emulation.CommandSetFocusEmulationEnabled}
	if !reflect.DeepEqual(exec.methods, want) {
		t.Fatalf("commands = %v, want %v", exec.methods, want)
	}
	if !session.streaming {
		t.Fatal("capture released another stream")
	}
}

func TestBackgroundScreenshotStopsCompositorAfterFailure(t *testing.T) {
	failure := errors.New("screenshot failed")
	exec := &screenshotExecutor{captureErr: failure}
	_, err := captureScreenshotWithoutActivation(cdp.WithExecutor(context.Background(), exec), page.CaptureScreenshot(), true)
	if !errors.Is(err, failure) {
		t.Fatalf("capture error = %v", err)
	}
	want := []string{emulation.CommandSetFocusEmulationEnabled, page.CommandStartScreencast, page.CommandCaptureScreenshot, page.CommandStopScreencast, emulation.CommandSetFocusEmulationEnabled}
	if !reflect.DeepEqual(exec.methods, want) {
		t.Fatalf("cleanup commands = %v, want %v", exec.methods, want)
	}
}

// A canceled queued capture must leave the in-flight capture untouched.
func TestBackgroundScreenshotCanceledWhileQueued(t *testing.T) {
	exec := &screenshotExecutor{}
	session, release := retainCaptureSession(exec)
	defer release()
	if err := session.lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer session.unlock()
	ctx, cancel := context.WithCancel(cdp.WithExecutor(context.Background(), exec))
	cancel()
	_, err := captureScreenshotWithoutActivation(ctx, page.CaptureScreenshot(), true)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("capture error = %v", err)
	}
	if len(exec.methods) != 0 {
		t.Fatalf("canceled capture issued %v", exec.methods)
	}
}
