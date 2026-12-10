package orchestrator

import (
	"crypto/rand"
	"encoding/hex"
	"sort"
	"strings"
	"sync"

	"github.com/pinchtab/pinchtab/internal/workspace"
)

type BindingState string

const BindingActive BindingState = "active"

type TabBinding struct {
	Handle      string       `json:"handle"`
	ProfileID   string       `json:"profileId"`
	WorkspaceID string       `json:"workspaceId"`
	InstanceID  string       `json:"instanceId"`
	TargetID    string       `json:"targetId"`
	Generation  uint64       `json:"generation"`
	State       BindingState `json:"state"`
}

type Bindings struct {
	mu       sync.RWMutex
	byHandle map[string]TabBinding
	byTarget map[string]string
	nextGen  uint64
}

func NewBindings(interface{}) *Bindings {
	return &Bindings{byHandle: make(map[string]TabBinding), byTarget: make(map[string]string)}
}

func principalFor(profileID, workspaceID string) (workspace.WorkspaceKey, bool) {
	p := workspace.WorkspaceKey{ProfileID: profileID, WorkspaceID: workspaceID}
	return p, p.ProfileID != "" && p.WorkspaceID != ""
}

func (b *Bindings) BindTab(p workspace.WorkspaceKey, instanceID, targetID string) (TabBinding, bool) {
	if b == nil || p.ProfileID == "" || p.WorkspaceID == "" || instanceID == "" || targetID == "" {
		return TabBinding{}, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if handle := b.byTarget[targetID]; handle != "" {
		old := b.byHandle[handle]
		if old.ProfileID == p.ProfileID && old.WorkspaceID == p.WorkspaceID {
			old.InstanceID = instanceID
			b.byHandle[handle] = old
			return old, true
		}
		return TabBinding{}, false
	}
	handle, ok := newTabHandle()
	if !ok {
		return TabBinding{}, false
	}
	b.nextGen++
	binding := TabBinding{Handle: handle, ProfileID: p.ProfileID, WorkspaceID: p.WorkspaceID, InstanceID: instanceID,
		TargetID: targetID, Generation: b.nextGen, State: BindingActive}
	b.byHandle[handle] = binding
	b.byTarget[targetID] = handle
	return binding, true
}

func (b *Bindings) ResolveOwned(p workspace.WorkspaceKey, handle string) (TabBinding, bool) {
	if b == nil {
		return TabBinding{}, false
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	binding, ok := b.byHandle[strings.TrimSpace(handle)]
	return binding, ok && binding.State == BindingActive && binding.ProfileID == p.ProfileID && binding.WorkspaceID == p.WorkspaceID
}

func (b *Bindings) ResolveTargetOwned(p workspace.WorkspaceKey, targetID string) (TabBinding, bool) {
	if b == nil {
		return TabBinding{}, false
	}
	b.mu.RLock()
	handle := b.byTarget[strings.TrimSpace(targetID)]
	binding, ok := b.byHandle[handle]
	b.mu.RUnlock()
	return binding, ok && binding.State == BindingActive && binding.ProfileID == p.ProfileID && binding.WorkspaceID == p.WorkspaceID
}

func (b *Bindings) ReleaseTab(id string) {
	if b == nil || id == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	handle := id
	if mapped := b.byTarget[id]; mapped != "" {
		handle = mapped
	}
	binding, ok := b.byHandle[handle]
	if !ok {
		return
	}
	delete(b.byTarget, binding.TargetID)
	delete(b.byHandle, handle)
}

func (b *Bindings) OwnedTabs(p workspace.WorkspaceKey) []TabBinding {
	if b == nil || p.ProfileID == "" || p.WorkspaceID == "" {
		return []TabBinding{}
	}
	b.mu.RLock()
	tabs := make([]TabBinding, 0)
	for _, binding := range b.byHandle {
		if binding.ProfileID == p.ProfileID && binding.WorkspaceID == p.WorkspaceID && binding.State == BindingActive {
			tabs = append(tabs, binding)
		}
	}
	b.mu.RUnlock()
	sort.Slice(tabs, func(i, j int) bool { return tabs[i].Generation < tabs[j].Generation })
	return tabs
}

func (b *Bindings) PrincipalTabIDs(profileID, workspaceID string) []string {
	if b == nil {
		return []string{}
	}
	b.mu.RLock()
	ids := make([]string, 0)
	for _, binding := range b.byHandle {
		if binding.ProfileID == profileID && binding.WorkspaceID == workspaceID && binding.State == BindingActive {
			ids = append(ids, binding.Handle)
		}
	}
	b.mu.RUnlock()
	sort.Strings(ids)
	return ids
}

func (b *Bindings) ClearInstance(instanceID string) {
	if b == nil || instanceID == "" {
		return
	}
	b.mu.Lock()
	for handle, binding := range b.byHandle {
		if binding.InstanceID == instanceID {
			delete(b.byTarget, binding.TargetID)
			delete(b.byHandle, handle)
		}
	}
	b.mu.Unlock()
}

func (b *Bindings) Counts() (int, int) {
	if b == nil {
		return 0, 0
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.byHandle), 0
}

func newTabHandle() (string, bool) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", false
	}
	return "tab_" + hex.EncodeToString(buf), true
}
