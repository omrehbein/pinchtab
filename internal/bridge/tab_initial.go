package bridge

import (
	"context"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// takeInitialBlankTarget consumes the managed browser's one-shot candidate.
// The caller holds createMu, including during validation and subsequent creation.
func (tm *TabManager) takeInitialBlankTarget(browserExecCtx context.Context, browserContextID string) target.ID {
	var targetID target.ID
	if browserContextID == "" {
		tm.mu.Lock()
		candidate := tm.initialTarget
		tm.initialTarget = ""
		if candidate != "" && !tm.accessed[tm.idMgr.TabIDFromCDPTarget(string(candidate))] {
			targetID = candidate
		}
		tm.mu.Unlock()
		if targetID != "" {
			info, inspectErr := target.GetTargetInfo().WithTargetID(targetID).Do(browserExecCtx)
			if inspectErr != nil || info == nil || info.Type != "page" || info.URL != "about:blank" || info.OpenerID != "" {
				targetID = ""
			}
			if targetID != "" {
				// A return to about:blank is not an unused initial document.
				var entries []*page.NavigationEntry
				historyErr := chromedp.Run(tm.browserCtx, chromedp.ActionFunc(func(ctx context.Context) error {
					_, history, err := page.GetNavigationHistory().Do(ctx)
					entries = history
					return err
				}))
				if historyErr != nil || len(entries) != 1 || entries[0].URL != "about:blank" {
					targetID = ""
				}
			}
		}
	}
	return targetID
}
