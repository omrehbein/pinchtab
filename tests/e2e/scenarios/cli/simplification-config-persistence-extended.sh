#!/bin/bash
# F14: isolated CLI persistence of explicit false/zero and nullable cookie policy.
GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/cli.sh"

scenario_cleanup() {
  if [ -n "${CFG:-}" ] && [ -n "${TMPDIR:-}" ] && [[ "$CFG" == "$TMPDIR/config.json" ]] && [ -d "$TMPDIR" ]; then
    config_cleanup
    CFG=""
  fi
}

start_test "F14: config set persists false and zero, and unsets nullable cookieSecure"
config_setup
config_init

# All writes use the fresh task-owned config, never the running E2E server config.
ORIGINAL_BIND=$(jq -r '.server.bind' "$CFG")
# Keep an unknown legacy member before an existing known field to verify ordering.
jq -c '.server |= ({legacyPinchtabField: {keep: "legacy"}} + .)' "$CFG" > "$CFG.tmp" && mv "$CFG.tmp" "$CFG"
PINCHTAB_CONFIG="$CFG" pt config set server.retainNetworkBodies true
assert_cli_ok "seed explicit true on isolated config"
PINCHTAB_CONFIG="$CFG" pt config set server.cookieSecure true
assert_cli_ok "seed explicit cookieSecure true on isolated config"
PINCHTAB_CONFIG="$CFG" pt config set server.retainNetworkBodies false
assert_cli_ok "set explicit false"
PINCHTAB_CONFIG="$CFG" pt config set server.retainNetworkBodyMaxBytes 0
assert_cli_ok "set explicit zero"
PINCHTAB_CONFIG="$CFG" pt config set server.cookieSecure null
assert_cli_ok "unset nullable cookieSecure"

if jq -e '.server.retainNetworkBodies == false and .server.retainNetworkBodyMaxBytes == 0 and (.server | has("cookieSecure") | not)' "$CFG" >/dev/null 2>&1; then
  pass_assert "reloaded file retains false and zero and leaves cookieSecure unset"
else
  fail_assert "reloaded file lost false/zero or retained cookieSecure after null unset"
fi
if jq -e --arg bind "$ORIGINAL_BIND" '.server.bind == $bind and .server.legacyPinchtabField.keep == "legacy"' "$CFG" >/dev/null 2>&1; then
  pass_assert "untouched server.bind and legacy member survive config writes"
else
  fail_assert "untouched server.bind or legacy member changed during config writes"
fi
if [ "$(jq -r '.server | keys_unsorted[0:2] | join(",")' "$CFG")" = "legacyPinchtabField,port" ]; then
  pass_assert "legacy and known server fields retain their original order"
else
  fail_assert "config writes reordered legacy and known server fields"
fi
PINCHTAB_CONFIG="$CFG" pt config get server.retainNetworkBodies
if [ "$PT_CODE" -eq 0 ] && [ "$PT_OUT" = "false" ]; then
  pass_assert "fresh CLI read reports effective false"
else
  fail_assert "fresh CLI read did not report false (exit $PT_CODE)"
fi
PINCHTAB_CONFIG="$CFG" pt config get server.retainNetworkBodyMaxBytes
if [ "$PT_CODE" -eq 0 ] && [ "$PT_OUT" = "0" ]; then
  pass_assert "fresh CLI read reports effective zero"
else
  fail_assert "fresh CLI read did not report zero (exit $PT_CODE)"
fi
PINCHTAB_CONFIG="$CFG" pt config get server.cookieSecure
if [ "$PT_CODE" -eq 0 ] && [ -z "$PT_OUT" ]; then
  pass_assert "fresh CLI read reports cookieSecure unset"
else
  fail_assert "fresh CLI read did not report cookieSecure unset (exit $PT_CODE)"
fi
scenario_cleanup
end_test
