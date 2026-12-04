# Known issues

## CDP attach fails before initializing the browser connection

- Recorded: 2026-12-03.
- Status: Deferred by the project owner; outside the duplicate-startup and exclusive-profile-ownership correction.
- Symptom: An authenticated GET /health after bridge --cdp-attach returns HTTP 503 with `browser executor: no browser executor available`.
- Evidence: Unmodified commit `71fa81131b47a518083880f3d7cc9ddbe7d90f88` and the working-tree candidate returned the identical error against the same isolated Chrome instance on Windows, without proxy authentication. The owner served port 19867 with CDP on 19970; baseline and candidate attach bridges served 19869 and 19870. The owner browser and original tab survived both attempts. No unit tests were run.
- Cause: [InitRemoteCDP](internal/bridge/runtime/init_remote.go) creates a chromedp context without initializing its browser connection when proxy authentication is absent. [ensureRemoteCDPLocked](internal/bridge/lifecycle_remote_cdp.go) marks initialization complete before target enumeration. [browserExecutorContext](internal/bridge/tab_manager.go) rejects the missing executor.
- Related observation: Attach processes stopped serving HTTP after /shutdown but remained alive and required identity-checked termination. Investigate cancellation of the uninitialized remote context together with initialization.
- Future correction: Initialize the remote connection before reporting readiness, propagate failures and release partially initialized resources. Disconnect without terminating the external browser or closing its existing tabs. Do not launch a replacement browser or claim its profile.
- Limits: Other platforms, proxy-authenticated attach and a corrected implementation were not validated. This comparison establishes that the observed failure predates the ownership changes; no attach fix was made.
