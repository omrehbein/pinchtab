#!/bin/bash
# orchestrator-extended.sh — API full orchestration scenarios.

GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/api.sh"

BRIDGE_URL="${E2E_BRIDGE_URL:-}"
BRIDGE_TOKEN="${E2E_BRIDGE_TOKEN:-}"

if [ -z "$BRIDGE_URL" ]; then
  echo "  E2E_BRIDGE_URL not set, skipping orchestrator full scenarios"
  return 0 2>/dev/null || exit 0
fi

# F01/F12: an isolated simple server starts without a managed browser.
start_test "orchestrator: simple strategy auto-launches shorthand from zero instances"

SIMPLE_SERVER="${E2E_SIMPLE_SERVER:-}"
if [ -z "$SIMPLE_SERVER" ]; then
  fail_assert "isolated simple strategy server URL missing"
else
  SIMPLE_BEFORE=$(e2e_curl -sS "$SIMPLE_SERVER/health")
  if echo "$SIMPLE_BEFORE" | jq -e '.instances == 0 and (has("defaultInstance") | not)' >/dev/null 2>&1; then
    pass_assert "simple strategy health confirms zero instances before shorthand request"
  else
    fail_assert "simple strategy did not start with zero instances: $SIMPLE_BEFORE"
  fi
  SIMPLE_RESPONSE=$(e2e_curl -sS -w '\n%{http_code}' -H 'Content-Type: application/json' -d "{\"url\":\"${FIXTURES_URL}/index.html\"}" "$SIMPLE_SERVER/navigate")
  SIMPLE_STATUS="${SIMPLE_RESPONSE##*$'\n'}"
  SIMPLE_BODY="${SIMPLE_RESPONSE%$'\n'*}"
  SIMPLE_TAB_ID=$(echo "$SIMPLE_BODY" | jq -r '.tabId // .id // empty' 2>/dev/null || true)
  SIMPLE_AFTER=$(e2e_curl -sS "$SIMPLE_SERVER/health")
  SIMPLE_INSTANCE_ID=$(echo "$SIMPLE_AFTER" | jq -r '.defaultInstance.id // empty' 2>/dev/null || true)
  SIMPLE_TABS=$(e2e_curl -sS "$SIMPLE_SERVER/instances/tabs")
  if [ "$SIMPLE_STATUS" = "200" ] && [ -n "$SIMPLE_TAB_ID" ] && [ -n "$SIMPLE_INSTANCE_ID" ] && echo "$SIMPLE_AFTER" | jq -e '.instances == 1' >/dev/null 2>&1 && echo "$SIMPLE_TABS" | jq -e --arg tab "$SIMPLE_TAB_ID" --arg inst "$SIMPLE_INSTANCE_ID" '[.[] | select((.id == $tab or .tabId == $tab) and .instanceId == $inst)] | length == 1' >/dev/null 2>&1; then
    pass_assert "shorthand request auto-launched exactly one default instance owning its tab"
  else
    fail_assert "simple shorthand auto-launch mismatch: status=$SIMPLE_STATUS tab=$SIMPLE_TAB_ID instance=$SIMPLE_INSTANCE_ID health=$SIMPLE_AFTER"
  fi
  if [ -n "$SIMPLE_TAB_ID" ]; then
    e2e_curl -sS -X POST -H 'Content-Type: application/json' -d '{}' "$SIMPLE_SERVER/tabs/$SIMPLE_TAB_ID/close" >/dev/null
  fi
fi

end_test

# ─────────────────────────────────────────────────────────────────
start_test "orchestrator: attach remote bridge and proxy tab traffic"

pt_post /instances/attach-bridge "{\"name\":\"e2e-remote-bridge\",\"baseUrl\":\"${BRIDGE_URL}\",\"token\":\"${BRIDGE_TOKEN}\"}"
assert_http_status "201" "attach bridge"
assert_json_eq "$RESULT" '.attachType' 'bridge' "instance attachType is bridge"
assert_json_eq "$RESULT" '.attached' 'true' "instance is marked attached"
assert_json_eq "$RESULT" '.url' "${BRIDGE_URL}" "instance stores remote bridge URL"

ATTACHED_INST_ID=$(echo "$RESULT" | jq -r '.id // empty')
if [ -n "$ATTACHED_INST_ID" ]; then
  echo -e "  ${GREEN}✓${NC} attached bridge instance id: ${ATTACHED_INST_ID}"
  ((ASSERTIONS_PASSED++)) || true
else
  echo -e "  ${RED}✗${NC} attach response missing instance id"
  ((ASSERTIONS_FAILED++)) || true
fi

pt_post "/instances/${ATTACHED_INST_ID}/tabs/open" "{\"url\":\"${FIXTURES_URL}/index.html\"}"
assert_ok "open tab on attached bridge"
assert_tab_id "attached bridge returned tabId"
ATTACHED_TAB_ID="${TAB_ID}"

pt_get "/tabs/${ATTACHED_TAB_ID}/text?format=text"
assert_ok "proxy text via attached bridge tab route"
assert_contains "$RESULT" "Welcome to the E2E test fixtures." "tab text came back through orchestrator proxy"

pt_get "/instances/${ATTACHED_INST_ID}/tabs"
assert_ok "list tabs for attached bridge instance"
assert_json_length_gte "$RESULT" '.' '1' "attached bridge has at least one tab"

pt_get /instances/tabs
assert_ok "aggregate tabs includes attached bridge"
if echo "$RESULT" | jq -e --arg inst "$ATTACHED_INST_ID" '.[] | select(.instanceId == $inst)' >/dev/null 2>&1; then
  echo -e "  ${GREEN}✓${NC} aggregate tab list includes attached bridge instance"
  ((ASSERTIONS_PASSED++)) || true
else
  echo -e "  ${RED}✗${NC} aggregate tab list missing attached bridge instance"
  ((ASSERTIONS_FAILED++)) || true
fi

DEFAULT_IDS=""
for _ in 1 2 3 4 5 6 7 8; do
  pt_get /health
  DEFAULT_IDS="${DEFAULT_IDS}$(echo "$RESULT" | jq -r '.defaultInstance.id // empty')"$'\n'
done
DEFAULT_ID=$(printf '%s' "$DEFAULT_IDS" | head -1)
if [ -n "$DEFAULT_ID" ] && [ "$(printf '%s' "$DEFAULT_IDS" | sort -u | wc -l | tr -d ' ')" = "1" ]; then
  pass_assert "health defaultInstance stays ${DEFAULT_ID} across calls with two instances"
else
  fail_assert "health defaultInstance changed between calls: $(printf '%s' "$DEFAULT_IDS" | tr '\n' ' ')"
fi
if [ "$DEFAULT_ID" != "$ATTACHED_INST_ID" ]; then
  pass_assert "health defaultInstance is the earlier instance, not the attached bridge"
else
  fail_assert "health defaultInstance named the later-attached bridge ${ATTACHED_INST_ID}"
fi

pt_post /navigate "{\"url\":\"${FIXTURES_URL}/index.html\"}"
assert_ok "shorthand navigate"
assert_tab_id "shorthand navigate returned tabId"
pt_get /instances/tabs
SHORTHAND_INST_ID=$(echo "$RESULT" | jq -r --arg tab "$TAB_ID" '[.[] | select(.id == $tab or .tabId == $tab)][0].instanceId // empty')
if [ -n "$SHORTHAND_INST_ID" ] && [ "$SHORTHAND_INST_ID" = "$DEFAULT_ID" ]; then
  pass_assert "health defaultInstance is the instance shorthand routes use"
else
  fail_assert "shorthand route used '${SHORTHAND_INST_ID}' but health defaultInstance is '${DEFAULT_ID}'"
fi

pt_post "/instances/${ATTACHED_INST_ID}/stop" '{}'
assert_ok "stop attached bridge instance"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "orchestrator: front door routes about:blank tabs on a second instance"

pt_post /instances/start '{"mode":"headless"}'
assert_ok "start a second instance"
TRANSIENT_INST_ID=$(echo "$RESULT" | jq -r '.id // empty')
wait_for_orchestrator_instance_status "${E2E_SERVER}" "${TRANSIENT_INST_ID}" "running" 60
pt_get /health
TRANSIENT_DEFAULT_ID=$(echo "$RESULT" | jq -r '.defaultInstance.id // empty')
if [ -n "$TRANSIENT_INST_ID" ] && [ -n "$TRANSIENT_DEFAULT_ID" ] && [ "$TRANSIENT_INST_ID" != "$TRANSIENT_DEFAULT_ID" ]; then
  pass_assert "two instances: default ${TRANSIENT_DEFAULT_ID}, second ${TRANSIENT_INST_ID}"
else
  fail_assert "two distinct instances (default '${TRANSIENT_DEFAULT_ID}', second '${TRANSIENT_INST_ID}')"
fi
pt_get "/instances/${TRANSIENT_DEFAULT_ID}"
DEFAULT_PROFILE_ID=$(echo "$RESULT" | jq -r '.profileId // empty')
pt_get "/instances/${TRANSIENT_INST_ID}"
SECOND_PROFILE_ID=$(echo "$RESULT" | jq -r '.profileId // empty')
if [ -n "$DEFAULT_PROFILE_ID" ] && [ -n "$SECOND_PROFILE_ID" ] && [ "$DEFAULT_PROFILE_ID" != "$SECOND_PROFILE_ID" ]; then
  pass_assert "default and second instance use distinct owned profiles"
else
  fail_assert "profile ownership not distinct: default=$DEFAULT_PROFILE_ID second=$SECOND_PROFILE_ID"
fi

pt_post "/instances/${TRANSIENT_INST_ID}/tabs/open" '{"url":"about:blank"}'
assert_ok "open about:blank tab to navigate"
assert_tab_id "about:blank tab to navigate returned tabId"
BLANK_NAV_TAB="${TAB_ID}"

pt_post "/instances/${TRANSIENT_INST_ID}/tabs/open" '{"url":"about:blank"}'
assert_ok "open about:blank tab to close"
assert_tab_id "about:blank tab to close returned tabId"
BLANK_CLOSE_TAB="${TAB_ID}"

pt_get "/instances/${TRANSIENT_INST_ID}/tabs"
assert_ok "list second instance tabs"
if echo "$RESULT" | jq -e --arg a "$BLANK_NAV_TAB" --arg b "$BLANK_CLOSE_TAB" 'map(select(.id == $a or .id == $b)) | length == 2' >/dev/null 2>&1; then
  pass_assert "GET /instances/{id}/tabs includes the about:blank tabs"
else
  fail_assert "GET /instances/{id}/tabs includes the about:blank tabs (got $RESULT)"
fi

pt_post "/tabs/${BLANK_NAV_TAB}/navigate" "{\"url\":\"${FIXTURES_URL}/buttons.html\"}"
assert_ok "front-door navigate of an about:blank tab on the second instance"
assert_contains "$RESULT" "buttons.html" "navigate landed on the fixture"
for _ in 1 2 3 4 5 6 7 8 9 10; do
  pt_get "/api/activity?tabId=${BLANK_NAV_TAB}&instanceId=${TRANSIENT_INST_ID}&limit=30"
  if echo "$RESULT" | jq -e --arg id "$TRANSIENT_INST_ID" --arg tab "$BLANK_NAV_TAB" --arg url "${FIXTURES_URL%:80}/buttons.html" '[.events[] | select(.instanceId == $id and .tabId == $tab and .url == $url and .action == "navigate" and .status == 200)] | length == 1' >/dev/null 2>&1; then break; fi
  sleep 0.1
done
assert_ok "query activity for the navigated second-instance tab"
if echo "$RESULT" | jq -e --arg id "$TRANSIENT_INST_ID" --arg tab "$BLANK_NAV_TAB" --arg url "${FIXTURES_URL%:80}/buttons.html" '[.events[] | select(.instanceId == $id and .tabId == $tab and .url == $url and .action == "navigate" and .status == 200)] | length == 1' >/dev/null 2>&1; then
  pass_assert "one navigate activity update links selected instance, tab and requested URL"
else
  fail_assert "second-instance navigate activity mismatch: $RESULT"
fi
pt_get "/tabs/${BLANK_NAV_TAB}/state"
assert_ok "navigated tab exposes owned runtime state"
if echo "$RESULT" | jq -e --arg id "$BLANK_NAV_TAB" --arg url "${FIXTURES_URL%:80}/buttons.html" '(.tabId == $id) and (.url == $url)' >/dev/null 2>&1; then
  pass_assert "tab runtime state names selected tab and resulting URL"
else
  fail_assert "navigated tab state mismatch: $RESULT"
fi
pt_get "/instances/tabs"
assert_ok "aggregate tab inventory after second-instance navigation"
if echo "$RESULT" | jq -e --arg id "$TRANSIENT_INST_ID" --arg tab "$BLANK_NAV_TAB" '[.[] | select((.id == $tab or .tabId == $tab) and .instanceId == $id)] | length == 1' >/dev/null 2>&1; then
  pass_assert "navigated tab remains owned by selected second instance"
else
  fail_assert "navigated tab owner mismatch: $RESULT"
fi

pt_get "/instances/tabs"
if [ "$HTTP_STATUS" = "200" ] && echo "$RESULT" | jq -e --arg id "$TRANSIENT_INST_ID" --arg tab "$BLANK_CLOSE_TAB" '[.[] | select(.id == $tab and .instanceId == $id)] | length == 1' >/dev/null 2>&1; then
  pass_assert "ordinary aggregate read primes the second-instance tab snapshot before close"
else
  fail_assert "ordinary aggregate read cannot establish owned tab before close: HTTP $HTTP_STATUS $RESULT"
fi
CACHE_CLOSE_START=${EPOCHREALTIME/./}
pt_post "/tabs/${BLANK_CLOSE_TAB}/close" '{}'
assert_ok "front-door close of an about:blank tab on the second instance"
pt_get "/instances/tabs"
CACHE_CLOSE_ELAPSED=$(( (${EPOCHREALTIME/./} - CACHE_CLOSE_START) / 1000 ))
if [ "$HTTP_STATUS" = "200" ] && [ "$CACHE_CLOSE_ELAPSED" -lt 1500 ] && echo "$RESULT" | jq -e --arg tab "$BLANK_CLOSE_TAB" --arg live "$BLANK_NAV_TAB" --arg id "$TRANSIENT_INST_ID" '([.[] | select(.id == $tab)] | length == 0) and ([.[] | select(.id == $live and .instanceId == $id)] | length == 1)' >/dev/null 2>&1; then
  pass_assert "ordinary aggregate read invalidated the closed-tab snapshot within ${CACHE_CLOSE_ELAPSED}ms (TTL 1500ms), retaining the sibling tab"
else
  fail_assert "ordinary aggregate snapshot stale, lost sibling or exceeded TTL: HTTP $HTTP_STATUS elapsed=${CACHE_CLOSE_ELAPSED}ms $RESULT"
fi

pt_get "/screencast/tabs?tabId=${BLANK_NAV_TAB}"
if echo "$RESULT" | jq -e --arg id "$BLANK_CLOSE_TAB" 'type == "array" and (map(select(.id == $id)) | length == 0)' >/dev/null 2>&1; then
  pass_assert "the closed tab is gone from the second instance's Chrome"
else
  fail_assert "the closed tab is gone from the second instance's Chrome (got $RESULT)"
fi
pt_post "/tabs/${BLANK_NAV_TAB}/close" '{}'
assert_ok "close the navigated tab"
pt_get "/tabs/${BLANK_NAV_TAB}/state"
assert_http_status "404" "closed tab runtime state refuses stale browser identity"
pt_get "/instances/tabs"
if echo "$RESULT" | jq -e --arg tab "$BLANK_NAV_TAB" '[.[] | select(.id == $tab or .tabId == $tab)] | length == 0' >/dev/null 2>&1; then
  pass_assert "closed tab removed from aggregate discovery without stale cache"
else
  fail_assert "closed tab remains in aggregate inventory: $RESULT"
fi
pt_get "/instances/tabs?fresh=1"
assert_ok "fresh aggregate tab inventory after second-instance close"
if echo "$RESULT" | jq -e --arg tab "$BLANK_NAV_TAB" '[.[] | select(.id == $tab or .tabId == $tab)] | length == 0' >/dev/null 2>&1; then
  pass_assert "fresh discovery does not resurrect the closed second-instance tab"
else
  fail_assert "fresh discovery resurrected the closed tab: $RESULT"
fi

pt_post "/instances/${TRANSIENT_DEFAULT_ID}/tabs/open" '{"url":"about:blank"}'
assert_ok "open about:blank tab on the default instance"
assert_tab_id "default-instance about:blank tab returned tabId"
DEFAULT_BLANK_TAB="${TAB_ID}"
pt_post "/instances/${TRANSIENT_INST_ID}/tabs/open" '{"url":"about:blank"}'
assert_ok "open a simultaneous tab on the second instance"
assert_tab_id "simultaneous second-instance tab returned tabId"
SIMULTANEOUS_SECOND_TAB="${TAB_ID}"
pt_get "/instances/tabs?fresh=1"
if [ "$HTTP_STATUS" = "200" ] && echo "$RESULT" | jq -e --arg first "$TRANSIENT_DEFAULT_ID" --arg second "$TRANSIENT_INST_ID" --arg firstTab "$DEFAULT_BLANK_TAB" --arg secondTab "$SIMULTANEOUS_SECOND_TAB" --arg closedTab "$BLANK_NAV_TAB" '($firstTab != $secondTab) and ([.[] | select(.id == $firstTab and .instanceId == $first)] | length == 1) and ([.[] | select(.id == $secondTab and .instanceId == $second)] | length == 1) and ([.[] | select((.id == $firstTab and .instanceId == $second) or (.id == $secondTab and .instanceId == $first))] | length == 0) and ([.[] | select(.id == $closedTab)] | length == 0)' >/dev/null 2>&1; then
  pass_assert "fresh inventory keeps simultaneously live tabs on distinct-profile owners without resurrecting closed tab"
else
  fail_assert "fresh cross-profile tab owner mismatch: HTTP $HTTP_STATUS $RESULT"
fi
for TABS_QUERY in "" "?includeTransient=1"; do
  pt_get "/tabs${TABS_QUERY}"
  assert_ok "public GET /tabs${TABS_QUERY}"
  if echo "$RESULT" | jq -e --arg id "$DEFAULT_BLANK_TAB" '(.tabs | type == "array") and (.tabs | map(select(.id == $id)) | length == 1)' >/dev/null 2>&1; then
    pass_assert "public GET /tabs${TABS_QUERY} includes the about:blank tab"
  else
    fail_assert "public GET /tabs${TABS_QUERY} includes the about:blank tab (got $RESULT)"
  fi
done
pt_post "/tabs/${DEFAULT_BLANK_TAB}/close" '{}'
assert_ok "front-door close of an about:blank tab on the default instance"
pt_post "/tabs/${SIMULTANEOUS_SECOND_TAB}/close" '{}'
assert_ok "front-door close of simultaneous second-instance tab"

pt_post "/instances/${TRANSIENT_INST_ID}/stop" '{}'
assert_ok "stop the second instance"
pt_get "/instances/${TRANSIENT_INST_ID}/tabs"
assert_http_status "404" "explicit stop removes second instance tab route"
pt_get "/instances/${TRANSIENT_INST_ID}"
assert_http_status "404" "explicit stop removes second instance from discovery"
pt_get /health
if [ "$HTTP_STATUS" = "200" ] && echo "$RESULT" | jq -e --arg id "$TRANSIENT_DEFAULT_ID" '.defaultInstance.id == $id' >/dev/null 2>&1; then
  pass_assert "explicit stop leaves the original default instance serving without replacement"
else
  fail_assert "original default instance changed after explicit stop: HTTP $HTTP_STATUS"
fi

end_test

# ─────────────────────────────────────────────────────────────────
start_test "orchestrator: task-owned profile retains browser storage after explicit restart"

RECOVERY_PROFILE_NAME="e2e-recovery-$$-$(date +%s)"
pt_post /profiles "{\"name\":\"${RECOVERY_PROFILE_NAME}\"}"
assert_ok "create isolated recovery profile"
RECOVERY_PROFILE_ID=$(echo "$RESULT" | jq -r ".id // empty")
if [ -n "$RECOVERY_PROFILE_ID" ]; then
  pt_post "/profiles/${RECOVERY_PROFILE_ID}/start" '{"headless":true}'
  assert_http_status "201" "start isolated recovery instance"
  RECOVERY_INSTANCE_ID=$(echo "$RESULT" | jq -r ".id // empty")
  RECOVERY_PORT=$(echo "$RESULT" | jq -r ".port // empty")
  if [[ "$RECOVERY_PORT" =~ ^[0-9]+$ ]]; then
    pass_assert "initial owned instance has a numeric reserved port"
  else
    fail_assert "initial owned instance has no numeric port: $RECOVERY_PORT"
  fi
  if [ -n "$RECOVERY_INSTANCE_ID" ] && wait_for_orchestrator_instance_status "${E2E_SERVER}" "$RECOVERY_INSTANCE_ID" "running" 30; then
    pt_post "/instances/${RECOVERY_INSTANCE_ID}/tabs/open" "{\"url\":\"${FIXTURES_URL}/index.html\"}"
    assert_ok "open owned recovery tab"
    assert_tab_id "owned recovery tab returned tabId"
    RECOVERY_TAB_ID="$TAB_ID"
    pt_post "/tabs/${RECOVERY_TAB_ID}/storage" '{"key":"e2e_recovery_key","value":"e2e_recovery_value","type":"local"}'
    assert_ok "store task-owned persistent browser value"
    pt_post "/profiles/${RECOVERY_PROFILE_ID}/stop" '{}'
    assert_ok "stop isolated profile before restart"
    if wait_for_instances_gone "${E2E_SERVER}" 15 "$RECOVERY_INSTANCE_ID"; then
      pass_assert "predecessor instance exited before replacement start"
    else
      fail_assert "predecessor instance did not exit before replacement start"
    fi
    pt_post "/profiles/${RECOVERY_PROFILE_ID}/start" '{"headless":true}'
    assert_http_status "201" "restart same owned profile"
    RESTARTED_INSTANCE_ID=$(echo "$RESULT" | jq -r ".id // empty")
    RESTARTED_PORT=$(echo "$RESULT" | jq -r ".port // empty")
    if [[ "$RESTARTED_PORT" =~ ^[0-9]+$ ]]; then
      pass_assert "replacement has a numeric reserved port after predecessor removal"
    else
      fail_assert "replacement has no numeric port: $RESTARTED_PORT"
    fi
    if [ -n "$RESTARTED_INSTANCE_ID" ] && wait_for_orchestrator_instance_status "${E2E_SERVER}" "$RESTARTED_INSTANCE_ID" "running" 30; then
      pt_get "/instances/${RESTARTED_INSTANCE_ID}"
      if [ "$HTTP_STATUS" = "200" ] && echo "$RESULT" | jq -e --arg profile "$RECOVERY_PROFILE_ID" --arg previous "$RECOVERY_INSTANCE_ID" '(.profileId == $profile) and (.id != $previous)' >/dev/null 2>&1; then
        pass_assert "replacement instance preserves owned profile with a distinct instance id"
      else
        fail_assert "replacement instance did not retain owned profile: HTTP $HTTP_STATUS $RESULT"
      fi
      pt_post "/instances/${RESTARTED_INSTANCE_ID}/tabs/open" "{\"url\":\"${FIXTURES_URL}/index.html\"}"
      assert_ok "reopen owned fixture origin after profile restart"
      assert_tab_id "replacement tab returned tabId"
      RESTORED_TAB_ID="$TAB_ID"
      pt_get "/tabs/${RESTORED_TAB_ID}/storage?type=local&key=e2e_recovery_key"
      if [ "$HTTP_STATUS" = "200" ] && echo "$RESULT" | jq -e '.. | strings | select(. == "e2e_recovery_value")' >/dev/null 2>&1; then
        pass_assert "task-owned localStorage value survived profile restart"
      else
        fail_assert "profile restart lost task-owned localStorage value: HTTP $HTTP_STATUS $RESULT"
      fi
    else
      fail_assert "restarted recovery instance did not become running"
    fi
  else
    fail_assert "initial recovery instance did not become running"
  fi
  pt_post "/profiles/${RECOVERY_PROFILE_ID}/stop" '{}' >/dev/null 2>&1 || true
  pt_delete "/profiles/${RECOVERY_PROFILE_ID}" >/dev/null 2>&1 || true
else
  fail_assert "isolated recovery profile creation returned no id"
fi

end_test
# ─────────────────────────────────────────────────────────────────
start_test "orchestrator: health shows dashboard mode"

pt_get /health
assert_ok "health"
assert_json_eq "$RESULT" '.mode' 'dashboard'

end_test

# ─────────────────────────────────────────────────────────────────
start_test "orchestrator: list instances"

pt_get /instances
assert_ok "list instances"
assert_json_length_gte "$RESULT" '.' '1' "at least 1 instance"
INST_ID=$(echo "$RESULT" | jq -r '.[0].id // empty')
if [ -n "$INST_ID" ] && [ "$INST_ID" != "null" ]; then
  pass_assert "selected instance id: $INST_ID"
else
  fail_assert "list response did not include an instance id"
fi

end_test

# ─────────────────────────────────────────────────────────────────
start_test "orchestrator: get instance by id"

pt_get "/instances/${INST_ID}"
assert_ok "get instance"
assert_json_eq "$RESULT" '.id' "$INST_ID"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "orchestrator: instance logs"

pt_get "/instances/${INST_ID}/logs"
assert_ok "get logs"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "orchestrator: aggregate tabs"

pt_post /navigate "{\"url\":\"${FIXTURES_URL}/index.html\"}"
assert_ok "navigate"

pt_get /instances/tabs
assert_ok "aggregate tabs"
assert_json_length_gte "$RESULT" '.' '1' "at least 1 tab"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "orchestrator: instance tabs"

wait_for_orchestrator_instance_status "${E2E_SERVER}" "${INST_ID}" "running" 10

pt_get "/instances/${INST_ID}/tabs"
assert_ok "instance tabs"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "orchestrator: ID format (inst_ prefix)"

assert_instance_id_prefix "$INST_ID"

end_test

start_test "orchestrator: proxy with query params"

pt_post /navigate '{"url":"'"${FIXTURES_URL}"'/index.html?foo=bar&baz=qux"}'
assert_ok "navigate with query params"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "orchestrator: stop non-existent instance"

pt_post "/instances/nonexistent_xyz/stop" '{}'
assert_not_ok "rejects bad instance id"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "orchestrator: proxy routing"

pt_post /navigate "{\"url\":\"${FIXTURES_URL}/buttons.html\"}"
assert_ok "navigate via proxy"

pt_get /snapshot
assert_ok "snapshot via proxy"
assert_json_exists "$RESULT" '.nodes' "has nodes"

end_test
