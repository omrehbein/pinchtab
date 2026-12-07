package orchestrator

// WithRunningInstance calls visit synchronously while the instance is effectively
// running and the orchestrator read lock is held. visit must not call orchestrator methods.
func (o *Orchestrator) WithRunningInstance(id string, visit func()) {
	o.mu.RLock()
	defer o.mu.RUnlock()
	if inst := o.instances[id]; inst != nil && effectiveInstanceStatus(inst.Status, instanceIsActive(inst)) == "running" {
		visit()
	}
}
