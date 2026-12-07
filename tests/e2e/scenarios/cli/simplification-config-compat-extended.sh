#!/bin/bash
# F14: compatibility of legacy config and CLI schema on a task-owned file.
GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/cli.sh"

scenario_cleanup() {
  if [ -n "${CFG:-}" ] && [ -n "${TMPDIR:-}" ] && [[ "$CFG" == "$TMPDIR/config.json" ]] && [ -d "$TMPDIR" ]; then
    config_cleanup
    CFG=""
  fi
}

start_test "F14 legacy config stays effective; removed provider is refused"
config_setup
cat > "$CFG" <<'EOF'
{"port":"8765","headless":true,"maxTabs":30}
EOF
PINCHTAB_CONFIG="$CFG" pt config show
if [ "$PT_CODE" -eq 0 ] && [[ "$PT_OUT" == *"Port:           8765"* ]] && [[ "$PT_OUT" == *"Max Tabs:       30"* ]]; then
  pass_assert "legacy port 8765 and maxTabs 30 are effective in config show"
else
  fail_assert "legacy port or maxTabs missing from effective config show (exit $PT_CODE)"
fi
PINCHTAB_CONFIG="$CFG" pt config schema
SCHEMA_URL="$PT_OUT"
if [ "$PT_CODE" -eq 0 ] && [[ "$SCHEMA_URL" == https://*/main/schema/config.json ]]; then
  pass_assert "config schema reports the main JSON schema URL"
else
  fail_assert "schema URL missing or unexpected: $SCHEMA_URL (exit $PT_CODE)"
fi
PINCHTAB_CONFIG="$CFG" pt config schema --print
if [ "$PT_CODE" -eq 0 ] && [ "$(jq -r '."$id" // empty' <<< "$PT_OUT" 2>/dev/null)" = "$SCHEMA_URL" ]; then
  pass_assert "printed schema identifier matches schema URL"
else
  fail_assert "printed schema identifier diverges from schema URL (exit $PT_CODE)"
fi
cp "$CFG" "$TMPDIR/legacy-before.json"
PINCHTAB_CONFIG="$CFG" pt config set browser.provider unsupported-e2e-provider
if [ "$PT_CODE" -ne 0 ] && [[ "$PT_OUT $PT_ERR" == *"browser.provider is no longer supported"* ]] && cmp -s "$CFG" "$TMPDIR/legacy-before.json"; then
  pass_assert "removed provider refused without mutating legacy file"
else
  fail_assert "removed provider accepted, wrong error, or changed original file (exit $PT_CODE)"
fi
scenario_cleanup
end_test