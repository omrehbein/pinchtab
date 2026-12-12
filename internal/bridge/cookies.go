package bridge

import (
	"context"

	"github.com/chromedp/cdproto/storage"
	"github.com/chromedp/chromedp"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

// ClearCookies clears all cookies in the browser context.
// This affects all origins and does not require an active tab.
func (b *Bridge) ClearCookies(ctx context.Context) error {
	execCtx, err := browserExecutorContext(ctx)
	if err != nil {
		return err
	}
	params := storage.ClearCookies()
	if id := chromedp.FromContext(ctx).BrowserContextID; id != "" {
		params = params.WithBrowserContextID(id)
	}
	workspace.MarkActionDispatch(execCtx)
	return params.Do(execCtx)
}
