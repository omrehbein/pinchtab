package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	bridgeruntime "github.com/pinchtab/pinchtab/internal/bridge/runtime"
	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/stealth"
)

func (b *Bridge) installWorkerStealthParity(ctx context.Context) {
	if b == nil || b.Config == nil {
		return
	}
	if config.PinchTabStealthDefaultsDisabled(b.Config) {
		return
	}

	chromedp.ListenTarget(ctx, func(ev any) {
		attached, ok := ev.(*target.EventAttachedToTarget)
		if !ok || attached.TargetInfo == nil || !strings.Contains(attached.TargetInfo.Type, "worker") {
			return
		}

		targetID := string(attached.TargetInfo.TargetID)
		if _, loaded := b.workerStealthTargets.LoadOrStore(targetID, struct{}{}); loaded {
			return
		}

		go b.applyWorkerStealth(ctx, attached.TargetInfo.TargetID, attached.TargetInfo.Type)
	})
}

func (b *Bridge) applyWorkerStealth(parent context.Context, targetID target.ID, targetType string) {
	if b == nil || config.PinchTabStealthDefaultsDisabled(b.Config) {
		return
	}

	ua := ""
	if b.StealthBundle != nil {
		ua = b.StealthBundle.LaunchUserAgent()
	}
	persona := workerStealthPersona(ua, stealth.ResolveBrowserVersion(b.Config))

	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	if err := withWorkerSession(ctx, bridgeruntime.BrowserEndpoint(parent), targetID, func(ctx context.Context) error {
		emulationErr := stealth.ApplyTargetEmulation(ctx, b.Config, ua)
		_, exception, err := runtime.Evaluate(workerStealthParityScript(persona)).Do(ctx)
		if err == nil && exception != nil {
			err = exception
		}
		if err != nil {
			return errors.Join(emulationErr, fmt.Errorf("configure worker navigator: %w", err))
		}
		if emulationErr != nil {
			slog.Debug("worker navigator configured with partial emulation", "targetId", targetID, "targetType", targetType, "err", emulationErr)
		}
		return nil
	}); err != nil {
		slog.Debug("worker debugger session failed", "targetId", targetID, "targetType", targetType, "err", err)
	}
}

// withWorkerSession owns the debugger connection, not the worker target.
// Closing the transport also releases the session if a timeout loses the attach response.
func withWorkerSession(ctx context.Context, endpoint string, id target.ID, apply func(context.Context) error) (sessionErr error) {
	if endpoint == "" {
		return fmt.Errorf("no endpoint available for worker session")
	}
	conn, err := chromedp.DialContext(ctx, endpoint)
	if err != nil {
		return fmt.Errorf("connect worker session: %w", err)
	}
	closeTransport := sync.OnceValue(conn.Close)
	stop := context.AfterFunc(ctx, func() { _ = closeTransport() })
	defer func() {
		stop()
		if err := closeTransport(); err != nil {
			sessionErr = errors.Join(sessionErr, fmt.Errorf("close worker session transport: %w", err))
		}
	}()

	exec := &workerSessionExecutor{conn: conn}
	session, err := target.AttachToTarget(id).WithFlatten(true).Do(cdp.WithExecutor(ctx, exec))
	if err != nil {
		return fmt.Errorf("attach worker session: %w", err)
	}
	defer func() {
		exec.session = ""
		_ = target.DetachFromTarget().WithSessionID(session).Do(cdp.WithExecutor(ctx, exec))
	}()
	exec.session = session
	return apply(cdp.WithExecutor(ctx, exec))
}

type workerSessionExecutor struct {
	conn    chromedp.Transport
	session target.SessionID
	nextID  int64
}

func (e *workerSessionExecutor) Execute(ctx context.Context, method string, params, result any) error {
	var payload []byte
	if params != nil {
		var err error
		payload, err = json.Marshal(params)
		if err != nil {
			return err
		}
	}
	e.nextID++
	request := cdproto.Message{ID: e.nextID, SessionID: e.session, Method: cdproto.MethodType(method), Params: payload}
	if err := e.conn.Write(ctx, &request); err != nil {
		return err
	}
	for {
		var response cdproto.Message
		if err := e.conn.Read(ctx, &response); err != nil {
			return err
		}
		if response.ID != request.ID || response.SessionID != request.SessionID {
			continue
		}
		if response.Error != nil {
			return response.Error
		}
		if result != nil {
			return json.Unmarshal(response.Result, result)
		}
		return nil
	}
}

// workerStealthPersona returns the persona the worker-stealth parity script
// should impose on a worker's navigator.
//
// When no explicit custom UA is configured (launch.go no longer pins
// --user-agent in that case), the PAGE uses Chrome's native userAgent.
// Synthesizing a config-derived UA here would force a static major onto the
// worker that the page does not carry — a page/worker mismatch a real Chrome
// never exhibits. Leaving UserAgent / NavigatorPlatform empty lets
// workerStealthParityScript fall back to the worker's own native values
// (which Chrome keeps consistent with the page).
func workerStealthPersona(launchUA, chromeVersion string) stealth.BrowserPersona {
	if strings.TrimSpace(launchUA) == "" {
		return stealth.BrowserPersona{
			Language:       "en-US",
			Languages:      []string{"en-US", "en"},
			AcceptLanguage: "en-US,en",
		}
	}
	return stealth.BuildPersona(launchUA, chromeVersion)
}

func workerStealthParityScript(persona stealth.BrowserPersona) string {
	languagesJSON := safeJSONStringArray(persona.Languages, `["en-US","en"]`)

	return fmt.Sprintf(`(() => {
  try {
    const nav = self.navigator;
    if (!nav) return;
    const target = Object.getPrototypeOf(nav) || nav;
    const define = (name, getter) => {
      try { Object.defineProperty(target, name, { get: getter, configurable: true }); } catch (e) {}
      try { Object.defineProperty(nav, name, { get: getter, configurable: true }); } catch (e) {}
    };
    const ua = %q || nav.userAgent || '';
    const platform = %q || nav.platform || '';
    const language = %q || nav.language || 'en-US';
    const languages = JSON.parse(%q);
    if (ua) define('userAgent', () => ua);
    if (platform) define('platform', () => platform);
    define('language', () => language);
    define('languages', () => languages.slice());
    define('webdriver', () => false);
  } catch (e) {}
})()`, persona.UserAgent, persona.NavigatorPlatform, persona.Language, languagesJSON)
}

// safeJSONStringArray marshals a string slice to JSON and validates the output
// is a JSON array of strings. Returns fallback on any error.
func safeJSONStringArray(values []string, fallback string) string {
	data, err := json.Marshal(values)
	if err != nil {
		return fallback
	}
	// Round-trip to verify output is a valid string array
	var check []string
	if json.Unmarshal(data, &check) != nil {
		return fallback
	}
	return string(data)
}
