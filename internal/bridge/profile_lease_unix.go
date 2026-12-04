//go:build !windows

package bridge

import (
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
)

func resolveProfileDirectory(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}

func lockProfileFile(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}
