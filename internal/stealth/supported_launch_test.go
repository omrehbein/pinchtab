package stealth

import (
	"testing"

	"github.com/pinchtab/pinchtab/internal/config"
)

// Catch reintroduction of unsupported Blink overrides and false webdriver guarantees.
func TestBuildLaunchContractPreservesSupportedNativeWebdriver(t *testing.T) {
	for _, headless := range []bool{false, true} {
		for _, level := range []Level{LevelLight, LevelMedium, LevelFull} {
			cfg := &config.RuntimeConfig{BrowserVersion: "160.0.8184.0", Headless: headless, StealthLevel: string(level)}
			launch := BuildLaunchContract(cfg, level)
			for _, arg := range launch.Args {
				if len(arg) >= len("--disable-blink-features") && arg[:len("--disable-blink-features")] == "--disable-blink-features" {
					t.Errorf("headless=%t level=%s: unsupported Blink switch %q", headless, level, arg)
				}
			}
			if launch.Flags["automationControlledDisabled"] {
				t.Errorf("headless=%t level=%s: native automation must not be advertised as disabled", headless, level)
			}
			status := StatusFromBundle(NewBundle(cfg, 7), cfg, LaunchModeAllocator)
			if status.Capabilities["webdriverNotTrue"] {
				t.Errorf("headless=%t level=%s: native webdriver has no universal false guarantee", headless, level)
			}
			for _, id := range status.PatchIDs {
				if id == "webdriver-native-baseline" {
					t.Error("unmodified native webdriver must not be listed as a patch")
				}
			}
			if status.WebdriverMode != WebdriverModeNativeBaseline {
				t.Error("native webdriver mode must remain explicit")
			}
		}
	}
}
