package bridge

import (
	"context"
	"errors"
	"fmt"
	"time"

	bridgeruntime "github.com/pinchtab/pinchtab/internal/bridge/runtime"
	"github.com/pinchtab/pinchtab/internal/workspace"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// ClearCache clears the browser's HTTP disk cache.
// This affects all origins and does not require an active tab.
func (b *Bridge) ClearCache(ctx context.Context) error {
	return b.withBrowserSession(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		workspace.MarkActionDispatch(ctx)
		return network.ClearBrowserCache().Do(ctx)
	}))
}

// withBrowserSession owns a temporary hidden target independently of user tabs.
func (b *Bridge) withBrowserSession(ctx context.Context, action chromedp.Action) (operationErr error) {
	if _, err := browserExecutorContext(ctx); err != nil {
		return err
	}
	endpoint := bridgeruntime.BrowserEndpoint(ctx)
	if endpoint == "" {
		return fmt.Errorf("no endpoint available for current browser connection")
	}
	// Hidden targets belong to their creating connection. Close that owner even
	// when cancellation loses the create response and its target ID. This does
	// not close the browser process or the shared bridge connection.
	ownerCtx, closeOwner := context.WithCancel(ctx)
	owner, err := chromedp.NewBrowser(ownerCtx, endpoint)
	if err != nil {
		closeOwner()
		return fmt.Errorf("connect cache session: %w", err)
	}
	defer func() {
		closeOwner()
		timer := time.NewTimer(tabCloseTimeout)
		defer timer.Stop()
		select {
		case <-owner.LostConnection:
		case <-timer.C:
			operationErr = errors.Join(operationErr, fmt.Errorf("cache session disconnect timed out"))
		}
	}()
	execCtx := cdp.WithExecutor(ownerCtx, owner)
	// Chromium rejects a present newWindow field even when false for hidden targets.
	// Omit it rather than using CreateTargetParams, which always serializes it.
	params := struct {
		URL              string               `json:"url"`
		Hidden           bool                 `json:"hidden"`
		Background       bool                 `json:"background"`
		BrowserContextID cdp.BrowserContextID `json:"browserContextId,omitempty"`
	}{URL: "about:blank", Hidden: true, Background: true, BrowserContextID: chromedp.FromContext(ctx).BrowserContextID}
	var result struct {
		TargetID target.ID `json:"targetId"`
	}
	if err := cdp.Execute(execCtx, "Target.createTarget", &params, &result); err != nil {
		return fmt.Errorf("prepare cache session: %w", err)
	}
	sessionCtx, cancel := chromedp.NewContext(ownerCtx, chromedp.WithTargetID(result.TargetID), func(c *chromedp.Context) {
		c.Browser = owner
	})
	defer cancel()
	return chromedp.Run(sessionCtx, action)
}

// CanClearCache reports protocol capability, not cache contents or browser health.
func (b *Bridge) CanClearCache(ctx context.Context) (bool, error) {
	execCtx, err := browserExecutorContext(ctx)
	if err != nil {
		return false, err
	}
	// The pinned Chromium protocol supports clearBrowserCache; transport errors never report capability.
	workspace.MarkActionDispatch(execCtx)
	_, _, _, _, _, err = browser.GetVersion().Do(execCtx)
	return err == nil, err
}
