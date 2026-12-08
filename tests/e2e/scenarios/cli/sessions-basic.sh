#!/bin/bash
# sessions-basic.sh — CLI agent session happy-path scenarios.

GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/cli.sh"

SESSION_PROFILE_ID=""
scenario_cleanup() {
  if [ -n "${SESSION_ID:-}" ]; then
    e2e_curl -s -X POST "${E2E_SERVER}/sessions/${SESSION_ID}/revoke" >/dev/null
  fi
  if [ -n "$SESSION_PROFILE_ID" ]; then
    e2e_curl -s -X DELETE "${E2E_SERVER}/profiles/${SESSION_PROFILE_ID}" >/dev/null
  fi
}

PROFILE_RESPONSE=$(e2e_curl -s -X POST "${E2E_SERVER}/profiles" -H "Content-Type: application/json" \
  -d "$(jq -nc --arg name "e2e-cli-session-$$-$(date +%s)" '{name:$name}')")
SESSION_PROFILE_ID=$(echo "$PROFILE_RESPONSE" | jq -r '.id // empty')

# ─────────────────────────────────────────────────────────────────
start_test "pinchtab session create"

pt_ok session create --agent-id "e2e-agent" --profile-id "$SESSION_PROFILE_ID" --label "e2e-test" --json
assert_output_contains "sessionToken" "output contains sessionToken"
assert_output_contains "e2e-agent" "output contains agentId"
assert_output_contains "active" "output contains status active"

SESSION_ID=$(echo "$PT_OUT" | jq -r '.id')
SESSION_TOKEN=$(echo "$PT_OUT" | jq -r '.sessionToken')

end_test

# ─────────────────────────────────────────────────────────────────
start_test "pinchtab session create without --agent-id fails"

pt_fail session create --profile-id "$SESSION_PROFILE_ID"
if echo "$PT_ERR" | grep -q "agent-id"; then
  echo -e "  ${GREEN}✓${NC} error mentions --agent-id"
  ((ASSERTIONS_PASSED++)) || true
else
  echo -e "  ${RED}✗${NC} error mentions --agent-id (stderr: $PT_ERR)"
  ((ASSERTIONS_FAILED++)) || true
fi

end_test

# ─────────────────────────────────────────────────────────────────
start_test "pinchtab session list"

pt_ok session list
assert_output_contains "$SESSION_ID" "list includes created session"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "pinchtab session info with session token"

PINCHTAB_SESSION="$SESSION_TOKEN" pt_ok session info
assert_output_contains "e2e-agent" "info shows agentId"
assert_output_contains "active" "info shows active status"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "pinchtab session revoke"

pt_ok session revoke "$SESSION_ID"
assert_output_contains "ok" "revoke returns ok status"

# Subsequent info with revoked token should fail
PINCHTAB_SESSION="$SESSION_TOKEN" pt_fail session info

end_test
