package bridge

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/chromedp/cdproto/target"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

func (tm *TabManager) CloseTab(tabID string) error {
	_, err := tm.closeRequestedTarget(context.Background(), tabID, false)
	return err
}

func (tm *TabManager) CloseTabWithReplacement(tabID string) (string, error) {
	if tm == nil {
		return "", fmt.Errorf("tab manager not initialized")
	}
	tm.createMu.Lock()
	defer tm.createMu.Unlock()
	return tm.closeRequestedTarget(context.Background(), tabID, true)
}

const tabCloseTimeout = 5 * time.Second

func (tm *TabManager) closeRequestedTarget(dispatch context.Context, tabID string, prepareReplacement bool) (string, error) {
	if tm == nil {
		return "", fmt.Errorf("tab manager not initialized")
	}
	tm.closeMu.Lock()
	defer tm.closeMu.Unlock()
	targets, err := tm.ListTargets()
	if err != nil {
		return "", fmt.Errorf("list targets: %w", err)
	}
	closing, err := tm.resolveClosingTarget(tabID, targets)
	if err != nil {
		return "", err
	}
	closeCtx, closeCancel := context.WithTimeout(tm.browserCtx, tabCloseTimeout)
	defer closeCancel()
	execCtx, err := browserExecutorContext(closeCtx)
	if err != nil {
		return "", err
	}
	replacement := ""
	var replacementTarget target.ID
	if len(targets) == 1 {
		replacement, replacementTarget, err = tm.prepareReplacementTab(execCtx, closing, prepareReplacement)
		if err != nil {
			return "", err
		}
		slog.Debug("last tab replacement created", "closedTabId", tabID, "replacementTabId", replacement)
	}
	if err := tm.closeTargetWithTimeout(dispatch, closing.TargetID); err != nil {
		return tm.reconcileCloseFailure(tabID, closing.TargetID, replacement, replacementTarget, err)
	}
	tm.purgeTrackedTabState(tabID, string(closing.TargetID))
	return replacement, nil
}

func (tm *TabManager) resolveClosingTarget(tabID string, targets []*target.Info) (*target.Info, error) {
	tm.mu.Lock()
	entry, tracked := tm.tabs[tabID]
	tm.mu.Unlock()
	cdpTargetID := tabID
	if tracked && entry.CDPID != "" {
		cdpTargetID = entry.CDPID
	}
	for _, candidate := range targets {
		if string(candidate.TargetID) == cdpTargetID {
			return candidate, nil
		}
	}
	return nil, tabNotFound(tabID)
}

func (tm *TabManager) prepareReplacementTab(execCtx context.Context, closing *target.Info, prepare bool) (string, target.ID, error) {
	params := target.CreateTarget("about:blank").WithBackground(true)
	if closing.BrowserContextID != "" {
		params = params.WithBrowserContextID(closing.BrowserContextID)
	}
	created, err := params.Do(execCtx)
	if err != nil {
		return "", "", fmt.Errorf("create replacement tab: %w", err)
	}
	replacement := string(created)
	if prepare {
		replacement, err = tm.adoptExistingTargetLocked(created, false)
		if err != nil {
			return "", "", fmt.Errorf("prepare replacement tab: %w", err)
		}
	}
	return replacement, created, nil
}

func (tm *TabManager) closeTargetWithTimeout(dispatch context.Context, targetID target.ID) error {
	ctx, cancel := context.WithTimeout(tm.browserCtx, tabCloseTimeout)
	defer cancel()
	execCtx, err := browserExecutorContext(ctx)
	if err != nil {
		return err
	}
	workspace.MarkActionDispatch(workspace.CarryActionDispatch(execCtx, dispatch))
	return target.CloseTarget(targetID).Do(execCtx)
}

func (tm *TabManager) reconcileCloseFailure(tabID string, original target.ID, replacement string, replacementTarget target.ID, closeErr error) (string, error) {
	remaining, err := tm.ListTargets()
	if err != nil {
		return replacement, fmt.Errorf("close target: %w; reconcile targets: %v", closeErr, err)
	}
	for _, candidate := range remaining {
		if candidate.TargetID != original {
			continue
		}
		if err := tm.rollbackReplacementTab(replacement, replacementTarget); err != nil {
			return replacement, fmt.Errorf("close target: %w; rollback replacement: %v", closeErr, err)
		}
		return "", fmt.Errorf("close target: %w", closeErr)
	}
	tm.purgeTrackedTabState(tabID, string(original))
	return replacement, nil
}

func (tm *TabManager) rollbackReplacementTab(tabID string, targetID target.ID) error {
	if targetID == "" {
		return nil
	}
	if err := tm.closeTargetWithTimeout(context.Background(), targetID); err != nil {
		return err
	}
	tm.purgeTrackedTabState(tabID, string(targetID))
	return nil
}
