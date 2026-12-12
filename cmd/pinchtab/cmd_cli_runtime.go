package main

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/browsers"
	"github.com/pinchtab/pinchtab/internal/browsers/runtimekit"
	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/daemon"
	"github.com/spf13/cobra"
)

type cliRuntime struct {
	client *http.Client
	base   string
}

func runCLI(fn func(cliRuntime)) {
	runCLIWith(loadConfig(), fn)
}

func runCLIWithError(fn func(cliRuntime) error) error {
	rt, err := newCLIRuntime(loadConfig())
	if err != nil {
		return newCommandExitError(2, err)
	}
	return fn(rt)
}

func runCLIWith(cfg *config.RuntimeConfig, fn func(cliRuntime)) {
	rt, err := newCLIRuntime(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "pinchtab: %v\n", err)
		osExit(2)
		return
	}
	fn(rt)
}

func runCLIEnsuringServer(command string, fn func(cliRuntime)) {
	runCLIWithServerCheck(loadConfig(), command, fn)
}

func runCLIWithServerCheck(cfg *config.RuntimeConfig, command string, fn func(cliRuntime)) {
	rt, err := newCLIRuntime(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "pinchtab: %v\n", err)
		osExit(2)
		return
	}
	// Only preflight when this command would auto-start the local server. For a
	// remote --server the browser lives on that host, so local discovery is moot.
	if canAutoStartServerForCLI(cfg, rt.base) {
		if err := preflightBrowserBinary(cfg); err != nil {
			fmt.Fprintf(os.Stderr, "pinchtab: %v\n", err)
			os.Exit(1)
		}
	}
	if err := ensureServerForCLI(cfg, rt.base, command); err != nil {
		fmt.Fprintf(os.Stderr, "pinchtab: %v\n", err)
		os.Exit(1)
	}
	fn(rt)
}

// preflightBrowserBinary fails fast with an actionable message when the active
// provider has no usable browser, instead of letting the launch silently retry
// and surface only the bridge's generic "instance not ready after 10s" timeout.
// It shares runtimekit.ResolveEffectiveBrowser with bridge/runtime.InitBrowser,
// so it cannot diverge from what actually runs.
func preflightBrowserBinary(cfg *config.RuntimeConfig) error {
	if cfg == nil || strings.TrimSpace(cfg.CDPAttachURL) != "" {
		return nil // attaching to an external CDP endpoint; no local binary needed
	}
	effective := runtimekit.ResolveEffectiveBrowser(cfg)
	browserID := effective.ID
	if _, ok := browsers.Get(browserID); !ok {
		return nil // unknown provider — let the normal path report it
	}
	if override := strings.TrimSpace(effective.Binary); override != "" {
		if info, err := os.Stat(override); err != nil || info.IsDir() {
			return fmt.Errorf("configured browser executable does not point at a usable executable: %s\n"+
				"       Point the active browser config at an existing browser binary, or unset it to use auto-discovery. "+
				"Run `pinchtab doctor` for details", override)
		}
		return nil
	}
	if effective.Binary == "" {
		return fmt.Errorf("no %s browser found on this machine.\n"+
			"       Install one (%s) or set a browser binary in your config.\n"+
			"       Run `pinchtab doctor` for the full diagnosis",
			browserID, browsers.InstallHint(runtime.GOOS))
	}
	return nil
}

func newCLIRuntime(_ *config.RuntimeConfig) (cliRuntime, error) {
	base, err := resolveCLIBase()
	if err != nil {
		return cliRuntime{}, err
	}
	return cliRuntime{
		client: newCLIHTTPClient(resolveCLIAgentID()),
		base:   base,
	}, nil
}

func newCLIHTTPClient(agentID string) *http.Client {
	baseTransport := http.DefaultTransport
	return &http.Client{
		Timeout: 60 * time.Second,
		Transport: agentHeaderTransport{
			base:    baseTransport,
			agentID: normalizeCLIAgentID(agentID),
		},
	}
}

func resolveCLIBase() (string, error) {
	return resolveBaseURL("")
}

func installationCLIBase() (string, error) {
	port, err := daemon.InstallationPort()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port), nil
}

// resolveTabStateEndpoint resolves the CLI base URL for tab state.
var resolveTabStateEndpoint = func() string {
	base, _ := resolveCLIBase()
	return base
}

func resolveBaseURL(defaultBase string) (string, error) {
	source, value := "--server", serverURL
	if value == "" {
		source, value = "PINCHTAB_SERVER", os.Getenv("PINCHTAB_SERVER")
	}
	if value == "" {
		if defaultBase != "" {
			return defaultBase, nil
		}
		return installationCLIBase()
	}
	base := strings.TrimRight(value, "/")
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%s must be an absolute http(s) URL: got %q", source, value)
	}
	return base, nil
}

func canAutoStartServerForCLI(_ *config.RuntimeConfig, baseURL string) bool {
	if serverURL != "" || os.Getenv("PINCHTAB_SERVER") != "" {
		return false
	}
	base, err := installationCLIBase()
	return err == nil && baseURL == base
}

var osExit = os.Exit

func resolveCLIAgentID() string {
	if trimmed := strings.TrimSpace(cliAgentID); trimmed != "" {
		return trimmed
	}
	return strings.TrimSpace(os.Getenv("PINCHTAB_AGENT_ID"))
}

func normalizeCLIAgentID(raw string) string {
	return strings.TrimSpace(raw)
}

type agentHeaderTransport struct {
	base    http.RoundTripper
	agentID string
}

func (t agentHeaderTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}

	cloned := req.Clone(req.Context())
	cloned.Header = req.Header.Clone()
	cloned.Header.Set(activity.HeaderPTSource, activity.SourceClient)
	if id := normalizeCLIAgentID(t.agentID); id != "" {
		cloned.Header.Set(activity.HeaderAgentID, id)
	}

	return base.RoundTrip(cloned)
}

func optionalArg(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

func stringFlag(cmd *cobra.Command, name string) string {
	value, _ := cmd.Flags().GetString(name)
	return value
}
