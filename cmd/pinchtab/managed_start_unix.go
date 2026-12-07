//go:build !windows

package main

// Unix retains its existing managed process group and browser parent-death signal.
func awaitManagedBridgeStart() error { return nil }
