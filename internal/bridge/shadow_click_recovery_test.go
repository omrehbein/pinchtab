package bridge

import (
	"context"
	"errors"
	"testing"

	"github.com/chromedp/chromedp"
	bridgecdpops "github.com/pinchtab/pinchtab/internal/bridge/cdpops"
)

// A recovery must preserve its own failure and cannot escape the action budget.
type testClickRecoveryPhase struct {
	error
	validate func(context.Context, int64) error
}

func (e testClickRecoveryPhase) Unwrap() error { return e.error }
func (e testClickRecoveryPhase) ValidateClickRecovery(ctx context.Context, id int64) error {
	return e.validate(ctx, id)
}

func TestClickRecoveryRefusesOverlayAfterMoveTimeout(t *testing.T) {
	ctx := newPointerFixture(t, `<body><button id="target" onclick="window.hits=(window.hits||0)+1">Target</button></body>`)
	id, err := ResolveCSSToNodeID(ctx, "#target")
	if err != nil {
		t.Fatal(err)
	}
	native := clickByNodeIDAction
	t.Cleanup(func() { clickByNodeIDAction = native })
	clickByNodeIDAction = func(ctx context.Context, id int64) error {
		if err := chromedp.Run(ctx, chromedp.Evaluate(`(()=>{const cover=document.createElement("div");cover.style="position:fixed;inset:0;background:black;z-index:999";document.body.append(cover)})()`, nil)); err != nil {
			return err
		}
		return testClickRecoveryPhase{errors.Join(bridgecdpops.ErrClickBeforePress, context.DeadlineExceeded), func(ctx context.Context, id int64) error {
			_, _, err := bridgecdpops.PointerPointForNode(ctx, id, true)
			return err
		}}
	}
	err = clickByNodeIDWithJSFallback(ctx, id)
	var hits int
	if e := chromedp.Run(ctx, chromedp.Evaluate(`window.hits||0`, &hits)); e != nil {
		t.Fatal(e)
	}
	if !errors.Is(err, bridgecdpops.ErrElementOccluded) || hits != 0 {
		t.Fatalf("covered fallback err=%v activations=%d", err, hits)
	}
}
