package bridge

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v4/process"
)

func sameProfilePath(left, right string) bool {
	leftInfo, leftErr := os.Stat(left)
	rightInfo, rightErr := os.Stat(right)
	if leftErr == nil && rightErr == nil && os.SameFile(leftInfo, rightInfo) {
		return true
	}
	left = filepath.Clean(left)
	right = filepath.Clean(right)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func exactChromeProfilePIDs(profileDir string) ([]int, error) {
	processes, err := findChromeProfileProcesses(profileDir)
	if err != nil {
		return nil, err
	}
	pids := make([]int, 0, len(processes))
	for _, proc := range processes {
		pid, err := strconv.Atoi(proc.PID)
		if err == nil {
			pids = append(pids, pid)
		}
	}
	return pids, nil
}

func findChromeProfileProcesses(profileDir string) ([]chromeProfileProcess, error) {
	if strings.TrimSpace(profileDir) == "" {
		return nil, nil
	}
	all, err := process.Processes()
	if err != nil {
		return nil, fmt.Errorf("list browser processes: %w", err)
	}
	var matches []chromeProfileProcess
	for _, proc := range all {
		name, err := proc.Name()
		if err != nil {
			if running, probeErr := proc.IsRunning(); probeErr == nil && !running {
				continue
			}
			return nil, fmt.Errorf("identify process %d: %w", proc.Pid, err)
		}
		switch strings.ToLower(name) {
		case "chrome", "chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "google chrome", "google chrome for testing", "microsoft edge", "msedge", "brave", "brave-browser", "brave browser", "chrome.exe", "chromium.exe", "msedge.exe", "brave.exe":
		default:
			continue
		}
		args, err := proc.CmdlineSlice()
		if err != nil {
			if running, probeErr := proc.IsRunning(); probeErr == nil && !running {
				continue
			}
			return nil, fmt.Errorf("inspect browser process %d: %w", proc.Pid, err)
		}
		for i, arg := range args {
			value := ""
			if strings.HasPrefix(arg, "--user-data-dir=") {
				value = strings.TrimPrefix(arg, "--user-data-dir=")
			} else if arg == "--user-data-dir" && i+1 < len(args) {
				value = args[i+1]
			}
			if value != "" && !filepath.IsAbs(value) {
				cwd, err := proc.Cwd()
				if err != nil {
					return nil, fmt.Errorf("resolve browser process %d profile: %w", proc.Pid, err)
				}
				value = filepath.Join(cwd, value)
			}
			if value != "" && sameProfilePath(value, profileDir) {
				matches = append(matches, chromeProfileProcess{PID: strconv.Itoa(int(proc.Pid)), Command: strings.Join(args, " ")})
				break
			}
		}
	}
	return matches, nil
}
