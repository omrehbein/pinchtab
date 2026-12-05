package bridge

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pinchtab/pinchtab/internal/config"
)

// profileLease reserves a managed profile until its owner finishes teardown.
// The lock lives beside the profile so quarantine cannot replace its identity.
type profileLease struct {
	file       *os.File
	profileDir string
}

func profileLeasePath(profileDir string) string {
	return filepath.Join(filepath.Dir(profileDir), "."+filepath.Base(profileDir)+".pinchtab.lock")
}

func acquireProfileLease(profileDir string) (*profileLease, error) {
	if strings.TrimSpace(profileDir) == "" {
		return nil, fmt.Errorf("managed browser profile directory is required")
	}
	absolute, err := filepath.Abs(profileDir)
	if err != nil {
		return nil, fmt.Errorf("resolve profile directory: %w", err)
	}
	if err := os.MkdirAll(absolute, 0755); err != nil {
		return nil, fmt.Errorf("create profile directory: %w", err)
	}
	resolved, err := resolveProfileDirectory(absolute)
	if err != nil {
		return nil, fmt.Errorf("resolve profile links: %w", err)
	}
	file, err := os.OpenFile(profileLeasePath(resolved), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("open profile lease: %w", err)
	}
	if err := lockProfileFile(file); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("profile %s is unavailable; refusing a duplicate launch: %w", resolved, err)
	}
	processes, err := chromeProfileProcessLister(resolved)
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("inspect browser profile before reservation: %w", err)
	}
	if len(processes) != 0 {
		_ = file.Close()
		return nil, fmt.Errorf("browser profile is still in use: %s", resolved)
	}
	lease := &profileLease{file: file, profileDir: resolved}
	if err := AcquireProfileLock(resolved); err != nil {
		_ = file.Close()
		return nil, err
	}
	return lease, nil
}

func (lease *profileLease) release() {
	if lease == nil || lease.file == nil {
		return
	}
	pidFile := filepath.Join(lease.profileDir, "pinchtab.pid")
	if data, err := os.ReadFile(pidFile); err == nil && strings.TrimSpace(string(data)) == strconv.Itoa(os.Getpid()) {
		if err := os.Remove(pidFile); err != nil && !os.IsNotExist(err) {
			slog.Warn("remove profile owner metadata", "err", err)
		}
	}
	// Never unlink the lease file: waiters must keep locking the same file.
	if err := lease.file.Close(); err != nil {
		slog.Warn("release profile lease", "err", err)
	}
	lease.file = nil
}

// ReserveProfile claims a managed bridge's profile before the server accepts work.
// Attached browsers remain owned by their external launcher.
func (b *Bridge) ReserveProfile() error {
	b.initMu.Lock()
	defer b.initMu.Unlock()
	return b.reserveProfileLocked(b.Config)
}

func (b *Bridge) reserveProfileLocked(cfg *config.RuntimeConfig) error {
	if cfg == nil {
		return fmt.Errorf("runtime config is required")
	}
	if strings.TrimSpace(cfg.CDPAttachURL) != "" || strings.TrimSpace(cfg.RemoteCDPURL) != "" {
		return nil
	}
	if b.profileLease != nil {
		resolved, err := resolveProfileDirectory(cfg.ProfileDir)
		if err != nil {
			return fmt.Errorf("resolve reserved profile: %w", err)
		}
		absolute, err := filepath.Abs(resolved)
		if err != nil {
			return err
		}
		if !sameProfilePath(absolute, b.profileLease.profileDir) {
			return fmt.Errorf("cannot change a reserved browser profile")
		}
		return nil
	}
	lease, err := acquireProfileLease(cfg.ProfileDir)
	if err != nil {
		return err
	}
	b.profileLease = lease
	cfg.ProfileDir = lease.profileDir
	return nil
}

// WithUnusedProfile serializes profile maintenance with managed browser owners.
// A live browser is preserved even when its launcher no longer holds a lease.
func WithUnusedProfile(profileDir string, operation func(string) error) error {
	if _, err := os.Stat(profileDir); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	lease, err := acquireProfileLease(profileDir)
	if err != nil {
		return err
	}
	defer lease.release()
	processes, err := chromeProfileProcessLister(lease.profileDir)
	if err != nil {
		return err
	}
	if len(processes) != 0 {
		return fmt.Errorf("browser profile is still in use: %s", lease.profileDir)
	}
	return operation(lease.profileDir)
}

// profileLeaseHeld checks native ownership without modifying PID metadata.
// Inspection errors fail closed; legacy profiles without a lease use PID checks.
func profileLeaseHeld(profileDir string) (bool, error) {
	resolved, err := resolveProfileDirectory(profileDir)
	if os.IsNotExist(err) {
		parent, parentErr := resolveProfileDirectory(filepath.Dir(profileDir))
		if parentErr != nil {
			return false, parentErr
		}
		resolved = filepath.Join(parent, filepath.Base(profileDir))
	} else if err != nil {
		return false, err
	}
	file, err := os.OpenFile(profileLeasePath(resolved), os.O_RDWR, 0)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() {
		if err := file.Close(); err != nil {
			slog.Warn("close profile lease probe", "err", err)
		}
	}()
	if err := lockProfileFile(file); err != nil {
		return true, nil
	}
	return false, nil
}

func (b *Bridge) releaseProfileLocked() {
	b.profileLease.release()
	b.profileLease = nil
}
