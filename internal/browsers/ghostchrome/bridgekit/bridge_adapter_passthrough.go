package bridgekit

import (
	"context"
	"fmt"
	"time"

	"github.com/pinchtab/pinchtab/internal/bridge"
)

func (a *BridgeAdapter) FocusTab(tabID string) error {
	if chromeID, ok := a.proxy.ChromeTabID(tabID); ok {
		return a.BridgeAPI.FocusTab(chromeID)
	}
	return a.BridgeAPI.FocusTab(tabID)
}

func (a *BridgeAdapter) CloseTab(tabID string) error {
	if chromeID, ok := a.proxy.ChromeTabID(tabID); ok {
		err := a.BridgeAPI.CloseTab(chromeID)
		a.proxy.ReleaseTab(tabID)
		return err
	}
	if sb := a.StaticBrowser(); sb != nil && sb.CloseTab(tabID) {
		a.proxy.ReleaseTab(tabID)
		return nil
	}
	return a.BridgeAPI.CloseTab(tabID)
}

func (a *BridgeAdapter) CreateTabForDispatch(ctx context.Context, browserContextID string) (string, context.Context, context.CancelFunc, error) {
	if creator, ok := a.BridgeAPI.(interface {
		CreateTabForDispatch(context.Context, string) (string, context.Context, context.CancelFunc, error)
	}); ok {
		return creator.CreateTabForDispatch(ctx, browserContextID)
	}
	if browserContextID == "" {
		return a.CreateTab("")
	}
	if creator, ok := a.BridgeAPI.(interface {
		CreateTabInBrowserContext(string, string) (string, context.Context, context.CancelFunc, error)
	}); ok {
		return creator.CreateTabInBrowserContext("", browserContextID)
	}
	return "", nil, nil, fmt.Errorf("browser-context tab creation is unavailable")
}

func (a *BridgeAdapter) FocusTabForDispatch(ctx context.Context, tabID string) error {
	focuser, ok := a.BridgeAPI.(interface {
		FocusTabForDispatch(context.Context, string) error
	})
	if !ok {
		return a.FocusTab(tabID)
	}
	if chromeID, mapped := a.proxy.ChromeTabID(tabID); mapped {
		tabID = chromeID
	}
	return focuser.FocusTabForDispatch(ctx, tabID)
}

func (a *BridgeAdapter) CloseTabWithReplacementForDispatch(ctx context.Context, tabID string) (string, error) {
	if chromeID, mapped := a.proxy.ChromeTabID(tabID); mapped {
		defer a.proxy.ReleaseTab(tabID)
		tabID = chromeID
	} else if sb := a.StaticBrowser(); sb != nil && sb.CloseTabForDispatch(ctx, tabID) {
		a.proxy.ReleaseTab(tabID)
		return "", nil
	}
	if closer, ok := a.BridgeAPI.(interface {
		CloseTabWithReplacementForDispatch(context.Context, string) (string, error)
	}); ok {
		return closer.CloseTabWithReplacementForDispatch(ctx, tabID)
	}
	if legacy, ok := a.BridgeAPI.(interface{ CloseTabWithReplacement(string) (string, error) }); ok {
		return legacy.CloseTabWithReplacement(tabID)
	}
	return "", a.BridgeAPI.CloseTab(tabID)
}

func (a *BridgeAdapter) LockForDispatch(ctx context.Context, tabID, owner string, ttl time.Duration) error {
	if op, ok := a.BridgeAPI.(interface {
		LockForDispatch(context.Context, string, string, time.Duration) error
	}); ok {
		return op.LockForDispatch(ctx, tabID, owner, ttl)
	}
	return a.BridgeAPI.Lock(tabID, owner, ttl)
}

func (a *BridgeAdapter) UnlockForDispatch(ctx context.Context, tabID, owner string) error {
	if op, ok := a.BridgeAPI.(interface {
		UnlockForDispatch(context.Context, string, string) error
	}); ok {
		return op.UnlockForDispatch(ctx, tabID, owner)
	}
	return a.BridgeAPI.Unlock(tabID, owner)
}

func (a *BridgeAdapter) AddRouteRuleForDispatch(ctx context.Context, tabID string, rule bridge.RouteRule) error {
	if op, ok := a.BridgeAPI.(interface {
		AddRouteRuleForDispatch(context.Context, string, bridge.RouteRule) error
	}); ok {
		return op.AddRouteRuleForDispatch(ctx, tabID, rule)
	}
	return a.BridgeAPI.AddRouteRule(tabID, rule)
}

func (a *BridgeAdapter) RemoveRouteRuleForDispatch(ctx context.Context, tabID, pattern string) (int, error) {
	if op, ok := a.BridgeAPI.(interface {
		RemoveRouteRuleForDispatch(context.Context, string, string) (int, error)
	}); ok {
		return op.RemoveRouteRuleForDispatch(ctx, tabID, pattern)
	}
	return a.BridgeAPI.RemoveRouteRule(tabID, pattern)
}

func (a *BridgeAdapter) ListRouteRulesForDispatch(ctx context.Context, tabID string) ([]bridge.RouteRule, error) {
	if op, ok := a.BridgeAPI.(interface {
		ListRouteRulesForDispatch(context.Context, string) ([]bridge.RouteRule, error)
	}); ok {
		return op.ListRouteRulesForDispatch(ctx, tabID)
	}
	return a.BridgeAPI.ListRouteRules(tabID)
}

func (a *BridgeAdapter) GetConsoleLogsForDispatch(ctx context.Context, tabID string, limit int) []bridge.LogEntry {
	if op, ok := a.BridgeAPI.(interface {
		GetConsoleLogsForDispatch(context.Context, string, int) []bridge.LogEntry
	}); ok {
		return op.GetConsoleLogsForDispatch(ctx, tabID, limit)
	}
	return a.BridgeAPI.GetConsoleLogs(tabID, limit)
}

func (a *BridgeAdapter) GetErrorLogsForDispatch(ctx context.Context, tabID string, limit int) []bridge.ErrorEntry {
	if op, ok := a.BridgeAPI.(interface {
		GetErrorLogsForDispatch(context.Context, string, int) []bridge.ErrorEntry
	}); ok {
		return op.GetErrorLogsForDispatch(ctx, tabID, limit)
	}
	return a.BridgeAPI.GetErrorLogs(tabID, limit)
}

func (a *BridgeAdapter) ClearConsoleLogsForDispatch(ctx context.Context, tabID string) {
	if op, ok := a.BridgeAPI.(interface{ ClearConsoleLogsForDispatch(context.Context, string) }); ok {
		op.ClearConsoleLogsForDispatch(ctx, tabID)
		return
	}
	a.BridgeAPI.ClearConsoleLogs(tabID)
}

func (a *BridgeAdapter) ClearErrorLogsForDispatch(ctx context.Context, tabID string) {
	if op, ok := a.BridgeAPI.(interface{ ClearErrorLogsForDispatch(context.Context, string) }); ok {
		op.ClearErrorLogsForDispatch(ctx, tabID)
		return
	}
	a.BridgeAPI.ClearErrorLogs(tabID)
}

func (a *BridgeAdapter) ListTargetsForDispatch(ctx context.Context) ([]bridge.TabTarget, error) {
	if reader, ok := a.BridgeAPI.(interface {
		ListTargetsForDispatch(context.Context) ([]bridge.TabTarget, error)
	}); ok {
		return reader.ListTargetsForDispatch(ctx)
	}
	return a.BridgeAPI.ListTargets()
}

func (a *BridgeAdapter) GetAggregatedMemoryMetricsForDispatch(ctx context.Context) (*bridge.MemoryMetrics, error) {
	if reader, ok := a.BridgeAPI.(interface {
		GetAggregatedMemoryMetricsForDispatch(context.Context) (*bridge.MemoryMetrics, error)
	}); ok {
		return reader.GetAggregatedMemoryMetricsForDispatch(ctx)
	}
	return a.BridgeAPI.GetAggregatedMemoryMetrics()
}

func (a *BridgeAdapter) AvailableActions() []string {
	return a.proxy.AvailableActions()
}

func (a *BridgeAdapter) FingerprintRotateActive(tabID string) bool {
	type getter interface {
		FingerprintRotateActive(string) bool
	}
	g, ok := a.BridgeAPI.(getter)
	if !ok {
		return false
	}
	if g.FingerprintRotateActive(tabID) {
		return true
	}
	if chromeID, mapped := a.proxy.ChromeTabID(tabID); mapped {
		return g.FingerprintRotateActive(chromeID)
	}
	return false
}
