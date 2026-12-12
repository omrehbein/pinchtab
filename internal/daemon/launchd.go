package daemon

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type launchdManager struct {
	env    environment
	runner commandRunner
}

func (m *launchdManager) ServicePath() string {
	return filepath.Join(m.env.homeDir, "Library", "LaunchAgents", pinchtabLaunchdLabel+".plist")
}

func (m *launchdManager) Preflight() error {
	if strings.TrimSpace(m.env.userID) == "" {
		return fmt.Errorf("macOS daemon install requires a logged-in user session with a launchd GUI domain")
	}
	if _, err := runCommand(m.runner, "launchctl", "print", launchdDomainTarget(m.env)); err != nil {
		return fmt.Errorf("macOS daemon install requires an active launchd GUI session: %w", err)
	}
	return nil
}

func (m *launchdManager) Install(configPath string, port int) (string, error) {
	if err := validateInstallationPort(port); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(m.ServicePath()), 0755); err != nil {
		return "", fmt.Errorf("create LaunchAgents directory: %w", err)
	}
	if err := ensureDaemonLogDir(m.env); err != nil {
		return "", err
	}
	if err := os.WriteFile(m.ServicePath(), []byte(renderLaunchdPlist(m.env.execPath, configPath, m.env.homeDir, daemonStdoutLogPath(m.env), daemonStderrLogPath(m.env), port)), 0644); err != nil {
		return "", fmt.Errorf("write launchd plist: %w", err)
	}
	_, _ = runCommand(m.runner, "launchctl", "bootout", launchdDomainTarget(m.env), m.ServicePath())
	if _, err := runCommand(m.runner, "launchctl", "bootstrap", launchdDomainTarget(m.env), m.ServicePath()); err != nil {
		return "", err
	}
	if _, err := runCommand(m.runner, "launchctl", "kickstart", "-k", launchdDomainTarget(m.env)+"/"+pinchtabLaunchdLabel); err != nil {
		return "", err
	}
	return fmt.Sprintf("Installed launchd agent at %s", m.ServicePath()), nil
}

func (m *launchdManager) Start(port int) (string, error) {
	if err := m.checkServicePort(port); err != nil {
		return "", err
	}
	if err := ensureDaemonLogDir(m.env); err != nil {
		return "", err
	}
	if _, err := runCommand(m.runner, "launchctl", "bootstrap", launchdDomainTarget(m.env), m.ServicePath()); err != nil && !isLaunchdAlreadyBootstrapped(err) {
		return "", err
	}
	if _, err := runCommand(m.runner, "launchctl", "kickstart", launchdDomainTarget(m.env)+"/"+pinchtabLaunchdLabel); err != nil {
		return "", err
	}
	return "Pinchtab daemon started.", nil
}

func (m *launchdManager) Restart(port int) (string, error) {
	if err := m.checkServicePort(port); err != nil {
		return "", err
	}
	if err := ensureDaemonLogDir(m.env); err != nil {
		return "", err
	}
	if _, err := runCommand(m.runner, "launchctl", "kickstart", "-k", launchdDomainTarget(m.env)+"/"+pinchtabLaunchdLabel); err != nil {
		return "", err
	}
	return "Pinchtab daemon restarted.", nil
}

func (m *launchdManager) Stop() (string, error) {
	_, err := runCommand(m.runner, "launchctl", "bootout", launchdDomainTarget(m.env), m.ServicePath())
	if err != nil && !isLaunchdIgnorableError(err) {
		return "", err
	}
	return "Pinchtab daemon stopped.", nil
}

func (m *launchdManager) Status() (string, error) {
	output, err := runCommand(m.runner, "launchctl", "print", launchdDomainTarget(m.env)+"/"+pinchtabLaunchdLabel)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(output) == "" {
		return "Pinchtab daemon status returned no output.", nil
	}
	return output, nil
}

func (m *launchdManager) Uninstall() (string, error) {
	var errs []error
	_, err := runCommand(m.runner, "launchctl", "bootout", launchdDomainTarget(m.env), m.ServicePath())
	if err != nil && !isLaunchdIgnorableError(err) {
		errs = append(errs, err)
	}
	if err := os.Remove(m.ServicePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		errs = append(errs, fmt.Errorf("remove launchd plist: %w", err))
	}
	if len(errs) > 0 {
		return "", errors.Join(errs...)
	}
	return "Pinchtab daemon uninstalled.", nil
}

func (m *launchdManager) Pid() (string, error) {
	output, err := runCommand(m.runner, "launchctl", "print", launchdDomainTarget(m.env)+"/"+pinchtabLaunchdLabel)
	if err != nil {
		return "", err
	}
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "pid = ") {
			return strings.TrimPrefix(trimmed, "pid = "), nil
		}
	}
	return "", nil
}

func (m *launchdManager) Logs(n int) (string, error) {
	logPath := daemonStderrLogPath(m.env)
	if info, err := os.Stat(logPath); err == nil && info.Size() > 0 {
		return runCommand(m.runner, "tail", "-n", fmt.Sprintf("%d", n), logPath)
	}

	legacyLogPath := "/tmp/pinchtab.err.log"
	if _, err := os.Stat(legacyLogPath); err == nil {
		return runCommand(m.runner, "tail", "-n", fmt.Sprintf("%d", n), legacyLogPath)
	}

	return "No logs found at " + logPath, nil
}

func (m *launchdManager) ManualInstructions() string {
	path := m.ServicePath()
	target := launchdDomainTarget(m.env)
	var b strings.Builder
	fmt.Fprintln(&b, "Manual instructions (macOS/launchd):")
	fmt.Fprintln(&b, "To install manually:")
	fmt.Fprintf(&b, "  1. Create %s\n", path)
	fmt.Fprintf(&b, "  2. Run: launchctl bootstrap %s %s\n", target, path)
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "To uninstall manually:")
	fmt.Fprintf(&b, "  1. Run: launchctl bootout %s %s\n", target, path)
	fmt.Fprintf(&b, "  2. Remove: %s\n", path)
	return b.String()
}

// launchctl error-message substrings treated as benign. "already bootstrapped"
// is shared with isLaunchdAlreadyBootstrapped so the literal lives in one place.
const (
	launchdAlreadyBootstrapped = "already bootstrapped"
	launchdExitStatus5         = "exit status 5"
	launchdNoSuchProcess       = "No such process"
	launchdNotFound            = "not found"
)

// isLaunchdAlreadyBootstrapped reports whether a launchctl error means the
// service is already bootstrapped — for Start, that makes bootstrap an
// effective no-op success. It is deliberately narrower than
// isLaunchdIgnorableError (which also tolerates the teardown "service absent"
// cases that a failed Start must NOT swallow).
func isLaunchdAlreadyBootstrapped(err error) bool {
	return err != nil && strings.Contains(err.Error(), launchdAlreadyBootstrapped)
}

func isLaunchdIgnorableError(err error) bool {
	if err == nil {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, launchdExitStatus5) ||
		strings.Contains(msg, launchdNoSuchProcess) ||
		strings.Contains(msg, launchdNotFound) ||
		strings.Contains(msg, launchdAlreadyBootstrapped)
}

// plistString escapes a value for inclusion in a plist <string> element. The
// paths reaching here are user-influenced (--config / PINCHTAB_CONFIG, and the
// home directory), and a bare "&" — ordinary in a macOS directory name like
// "R&D" — otherwise makes launchctl reject the file as malformed XML.
func plistString(value string) string {
	var b strings.Builder
	if err := xml.EscapeText(&b, []byte(value)); err != nil {
		return ""
	}
	return b.String()
}

func (m *launchdManager) checkServicePort(port int) error {
	if err := validateInstallationPort(port); err != nil {
		return err
	}
	path := m.ServicePath()
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read launchd plist: %w", err)
	}
	var plist struct {
		XMLName xml.Name `xml:"plist"`
		Dict    struct {
			Entries []struct {
				XMLName xml.Name
				Text    string   `xml:",chardata"`
				Args    []string `xml:"string"`
			} `xml:",any"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal(data, &plist); err != nil {
		return fmt.Errorf("read launchd program arguments at %s: %w", path, err)
	}
	want := []string{m.env.execPath, "server", "--port", strconv.Itoa(port)}
	found := false
	for i, entry := range plist.Dict.Entries {
		if entry.XMLName.Local != "key" || entry.Text != "ProgramArguments" {
			continue
		}
		if found || i+1 == len(plist.Dict.Entries) {
			return servicePortMismatch(path, port)
		}
		next := plist.Dict.Entries[i+1]
		if next.XMLName.Local != "array" || !slices.Equal(next.Args, want) {
			return servicePortMismatch(path, port)
		}
		found = true
	}
	if !found {
		return servicePortMismatch(path, port)
	}
	return nil
}

func renderLaunchdPlist(execPath, configPath, homeDir, stdoutPath, stderrPath string, port int) string {
	execPath = plistString(execPath)
	configPath = plistString(configPath)
	homeDir = plistString(homeDir)
	stdoutPath = plistString(stdoutPath)
	stderrPath = plistString(stderrPath)
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>server</string>
    <string>--port</string>
    <string>%d</string>
  </array>
  <key>WorkingDirectory</key>
  <string>%s</string>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>ExitTimeOut</key>
  <integer>10</integer>
  <key>EnvironmentVariables</key>
  <dict>
    <key>HOME</key>
    <string>%s</string>
    <key>PINCHTAB_CONFIG</key>
    <string>%s</string>
  </dict>
  <key>StandardOutPath</key>
  <string>%s</string>
  <key>StandardErrorPath</key>
  <string>%s</string>
</dict>
</plist>
	`, pinchtabLaunchdLabel, execPath, port, homeDir, homeDir, configPath, stdoutPath, stderrPath)
}
