package bridge

import (
	"sort"

	"github.com/pinchtab/pinchtab/internal/workspace"
)

func (tm *TabManager) RecordTabScope(tabID string, scope workspace.WorkspaceKey, created bool) {
	if tm == nil || tabID == "" {
		return
	}
	tm.mu.Lock()
	defer tm.mu.Unlock()
	entry, ok := tm.tabs[tabID]
	if !ok {
		return
	}
	if created && !entry.creatorScopeSet {
		entry.CreatorScope = scope
		entry.creatorScopeSet = true
	}
	if entry.creatorScopeSet && scope != entry.CreatorScope {
		entry.UsedByOtherScope = true
	}
}

func (tm *TabManager) TabsOnlyUsedByCreator(scope workspace.WorkspaceKey) []string {
	if tm == nil {
		return nil
	}
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	var ids []string
	for id, entry := range tm.tabs {
		if entry.creatorScopeSet && entry.CreatorScope == scope && !entry.UsedByOtherScope {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}
