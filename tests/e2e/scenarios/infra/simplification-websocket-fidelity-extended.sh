GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/api.sh"

probe_fidelity() {
  local description="$1" endpoint="$2" mode="$3" output
  if output=$(WSPROBE_TOKEN="${E2E_SERVER_TOKEN}" wsprobe probe "$endpoint" "$mode" 2>&1); then
    pass_assert "$description"
  else
    fail_assert "$description: $output"
  fi
}

scenario_cleanup() {
  [ -z "${WS_H2C_BODY:-}" ] || rm -f "$WS_H2C_BODY"
}

start_test "source-built WebSocket forwarding preserves data and Close frames"
WS_BACKEND="http://wsprobe:8080"
WS_SELECTED_TOKEN="e2e-wsprobe-selected-token"
WS_HEALTH=$(curl -sS --max-time 5 "${WS_BACKEND}/health" 2>&1)
if [ "$WS_HEALTH" = "ok" ]; then
  pass_assert "controlled WebSocket backend healthy"
else
  fail_assert "controlled WebSocket backend health: $WS_HEALTH"
fi
if [ -n "${E2E_SERVER_TOKEN:-}" ] && [ "$E2E_SERVER_TOKEN" != "$WS_SELECTED_TOKEN" ]; then
  pass_assert "front-door and selected-instance tokens differ"
else
  fail_assert "front-door token missing or equal to selected-instance token"
fi
pt_post /instances/attach-bridge "$(jq -nc --arg name simplification-websocket-fidelity-e2e --arg baseUrl "$WS_BACKEND" --arg token "$WS_SELECTED_TOKEN" '{name:$name,baseUrl:$baseUrl,token:$token}')"
assert_http_status 201 "attach controlled WebSocket backend with selected-instance token"
WS_INSTANCE_ID=$(echo "$RESULT" | jq -r '.id // empty' 2>/dev/null)
if [ -n "$WS_INSTANCE_ID" ]; then
  WS_ENDPOINT="ws://${E2E_SERVER#*://}/instances/${WS_INSTANCE_ID}/metrics"
  probe_fidelity "text and binary payloads and client Close ack survive forwarding" "$WS_ENDPOINT" echo
  probe_fidelity "client Close code and reason survive forwarding and ack" "$WS_ENDPOINT" client-close
  probe_fidelity "server Close code and reason survive forwarding and ack" "$WS_ENDPOINT" server-close
  WS_H2C_BODY=$(mktemp)
  WS_H2C_STATUS=$(e2e_curl -sS --http1.1 --max-time 5 -o "$WS_H2C_BODY" -w '%{http_code}' "${E2E_SERVER}/instances/${WS_INSTANCE_ID}/metrics" -H 'Connection: Upgrade' -H 'Upgrade: h2c')
  if [ "$WS_H2C_STATUS" = "400" ] && grep -q 'unsupported proxy upgrade' "$WS_H2C_BODY"; then
    pass_assert "unsupported h2c upgrade refused before upstream"
  else
    fail_assert "unsupported h2c upgrade: status=$WS_H2C_STATUS body=$(head -c 180 "$WS_H2C_BODY")"
  fi
  scenario_cleanup
else
  fail_assert "controlled WebSocket backend returned no instance ID"
fi
end_test

start_test "isolated source-built screencast frames and Close ack"
if [ -z "${E2E_FULL_SERVER:-}" ]; then
  fail_assert "isolated full server URL missing"
else
  with_server "$E2E_FULL_SERVER" pt_post /navigate "$(jq -nc --arg url "${FIXTURES_URL}/buttons.html" '{url:$url}')"
  assert_ok "open task-owned screencast tab"
  WS_TAB=$(echo "$RESULT" | jq -r '.tabId // .id // empty' 2>/dev/null)
  if [ -n "$WS_TAB" ]; then
    WS_FULL_ENDPOINT="ws://${E2E_FULL_SERVER#*://}"
    probe_fidelity "direct screencast binary frame and client Close ack" "${WS_FULL_ENDPOINT}/screencast?tabId=$WS_TAB&fps=5&quality=20&maxWidth=160" screencast
    with_server "$E2E_FULL_SERVER" pt_get /instances/tabs?fresh=1
    WS_FULL_INSTANCE=$(echo "$RESULT" | jq -r --arg tab "$WS_TAB" '.[] | select(.id == $tab or .tabId == $tab) | .instanceId // empty' 2>/dev/null | head -n 1)
    if [ -n "$WS_FULL_INSTANCE" ]; then
      probe_fidelity "proxied screencast binary frame and client Close ack" "${WS_FULL_ENDPOINT}/instances/${WS_FULL_INSTANCE}/proxy/screencast?tabId=$WS_TAB&fps=5&quality=20&maxWidth=160" screencast
    else
      fail_assert "task-owned screencast tab owner missing"
    fi
    with_server "$E2E_FULL_SERVER" pt_post /close "$(jq -nc --arg tabId "$WS_TAB" '{tabId:$tabId}')"
    assert_ok "close task-owned screencast tab"
  else
    fail_assert "screencast navigate returned no tab ID"
  fi
fi
end_test

start_test "isolated source-built screencast server Close after task-owned tab closure"
if [ -z "${E2E_FULL_SERVER:-}" ]; then
  fail_assert "isolated full server URL missing"
else
  WS_FULL_ENDPOINT="ws://${E2E_FULL_SERVER#*://}"
  for WS_CLOSE_PATH in direct proxied; do
    with_server "$E2E_FULL_SERVER" pt_post /navigate "$(jq -nc --arg url "${FIXTURES_URL}/buttons.html" '{url:$url,newTab:true}')"
    assert_ok "open distinct $WS_CLOSE_PATH server-close screencast tab"
    WS_CLOSE_TAB=$(echo "$RESULT" | jq -r '.tabId // .id // empty' 2>/dev/null)
    if [ -z "$WS_CLOSE_TAB" ]; then
      fail_assert "$WS_CLOSE_PATH server-close navigate returned no tab ID"
      continue
    fi
    WS_CLOSE_ENDPOINT="${WS_FULL_ENDPOINT}/screencast?tabId=$WS_CLOSE_TAB&fps=5&quality=20&maxWidth=160"
    if [ "$WS_CLOSE_PATH" = proxied ]; then
      with_server "$E2E_FULL_SERVER" pt_get /instances/tabs?fresh=1
      WS_CLOSE_INSTANCE=$(echo "$RESULT" | jq -r --arg tab "$WS_CLOSE_TAB" '.[] | select(.id == $tab or .tabId == $tab) | .instanceId // empty' 2>/dev/null | head -n 1)
      if [ -z "$WS_CLOSE_INSTANCE" ]; then
        fail_assert "task-owned server-close screencast tab owner missing"
        with_server "$E2E_FULL_SERVER" pt_post /close "$(jq -nc --arg tabId "$WS_CLOSE_TAB" '{tabId:$tabId}')"
        continue
      fi
      WS_CLOSE_ENDPOINT="${WS_FULL_ENDPOINT}/instances/${WS_CLOSE_INSTANCE}/proxy/screencast?tabId=$WS_CLOSE_TAB&fps=5&quality=20&maxWidth=160"
    fi
    if WS_CLOSE_OUTPUT=$(WSPROBE_TOKEN="${E2E_SERVER_TOKEN}" wsprobe probe "$WS_CLOSE_ENDPOINT" screencast-server-close "${E2E_FULL_SERVER}/close" "$E2E_SERVER_TOKEN" "$WS_CLOSE_TAB" 2>&1); then
      pass_assert "$WS_CLOSE_PATH screencast binary then server Close 1001/tab-closed, client ack and EOF"
    else
      fail_assert "$WS_CLOSE_PATH screencast server Close: $WS_CLOSE_OUTPUT"
      # The probe may have failed before POST /close; clean up only its own tab.
      with_server "$E2E_FULL_SERVER" pt_post /close "$(jq -nc --arg tabId "$WS_CLOSE_TAB" '{tabId:$tabId}')"
    fi
  done
fi
end_test
