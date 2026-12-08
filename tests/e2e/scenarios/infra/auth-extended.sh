#!/bin/bash
# auth-extended.sh — API auth, session, and elevation scenarios.

GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/api.sh"

AUTH_COOKIE_FILE="/tmp/pinchtab-auth-cookie-$$.txt"
AUTH_HEADERS_FILE="/tmp/pinchtab-auth-headers-$$.txt"
AUTH_BODY_FILE="/tmp/pinchtab-auth-body-$$.txt"

scenario_cleanup() {
  if declare -F natural_ws_cleanup >/dev/null 2>&1; then
    natural_ws_cleanup
  fi
  if declare -F expiry_cleanup >/dev/null 2>&1; then
    if [ "${NAT_WS_ACTIVE:-0}" = "1" ]; then
      with_server "${E2E_FULL_SERVER:-$E2E_SERVER}" expiry_cleanup
    else
      expiry_cleanup
    fi
  fi
  if declare -F grant_cleanup >/dev/null 2>&1; then
    grant_cleanup
  fi
  if declare -F concurrent_stream_cleanup >/dev/null 2>&1; then
    concurrent_stream_cleanup
  fi
  if declare -F ordinary_proxy_ws_cleanup >/dev/null 2>&1; then
    ordinary_proxy_ws_cleanup
  fi
  if declare -F agent_ws_cleanup >/dev/null 2>&1; then
    with_server "${E2E_FULL_SERVER:-$E2E_SERVER}" agent_ws_cleanup
  fi
  if [ -n "${STREAM_PID:-}" ]; then
    if kill -0 "$STREAM_PID" 2>/dev/null; then kill "$STREAM_PID" 2>/dev/null || true; fi
    wait "$STREAM_PID" 2>/dev/null || true
    STREAM_PID=""
  fi
  [ -z "${STREAM_HEADERS:-}" ] || rm -f "$STREAM_HEADERS"
  [ -z "${STREAM_BODY:-}" ] || rm -f "$STREAM_BODY"
  rm -f "$AUTH_COOKIE_FILE" "$AUTH_HEADERS_FILE" "$AUTH_BODY_FILE"
}

# Restore the exact persisted agent lifetime and optional idle timeout after a short-lived session.
# When the original field was absent, first remove the temporary persisted
# field, then reset the effective default and remove the temporary field again.
expiry_cleanup() {
  if [ "${EXPIRY_CONFIG_CHANGED:-0}" = "1" ]; then
    local status restore_body
    if [ "${EXPIRY_IDLE_CONFIG_CHANGED:-0}" = "1" ]; then
      restore_body=$(jq -nc --argjson lifetime "$EXPIRY_PREVIOUS_MAX" --argjson idle "$EXPIRY_PREVIOUS_IDLE" '{sessions:{agent:{maxLifetimeSec:$lifetime,idleTimeoutSec:$idle}}}')
    else
      restore_body=$(jq -nc --argjson lifetime "$EXPIRY_PREVIOUS_MAX" '{sessions:{agent:{maxLifetimeSec:$lifetime}}}')
    fi
    status=$(e2e_curl -s -o /dev/null -w "%{http_code}" -X PUT -H "Content-Type: application/json" -d "$restore_body" "${E2E_SERVER}/api/config")
    if [ "$status" = "200" ]; then
      if [ "${EXPIRY_PREVIOUS_MAX:-null}" = "null" ]; then
        status=$(e2e_curl -s -o /dev/null -w "%{http_code}" -X PUT -H "Content-Type: application/json" -d '{"sessions":{"agent":{"maxLifetimeSec":86400}}}' "${E2E_SERVER}/api/config")
        if [ "$status" = "200" ]; then
          status=$(e2e_curl -s -o /dev/null -w "%{http_code}" -X PUT -H "Content-Type: application/json" -d "$restore_body" "${E2E_SERVER}/api/config")
        fi
      fi
      if [ "$status" = "200" ] && [ "${EXPIRY_IDLE_CONFIG_CHANGED:-0}" = "1" ] && [ "$EXPIRY_PREVIOUS_IDLE" = "null" ]; then
        status=$(e2e_curl -s -o /dev/null -w "%{http_code}" -X PUT -H "Content-Type: application/json" -d '{"sessions":{"agent":{"idleTimeoutSec":604800}}}' "${E2E_SERVER}/api/config")
        if [ "$status" = "200" ]; then
          status=$(e2e_curl -s -o /dev/null -w "%{http_code}" -X PUT -H "Content-Type: application/json" -d "$restore_body" "${E2E_SERVER}/api/config")
        fi
      fi
      if [ "$status" = "200" ]; then
        EXPIRY_CONFIG_CHANGED=0
        EXPIRY_IDLE_CONFIG_CHANGED=0
        pass_assert "restore original persisted agent lifetime, idle timeout and effective defaults"
      else
        fail_assert "restore effective agent lifetime after persisted restoration: HTTP $status"
      fi
    else
      fail_assert "restore original persisted agent lifetime: HTTP $status"
    fi
  fi
  if [ -n "${EXPIRY_PID:-}" ] && kill -0 "$EXPIRY_PID" 2>/dev/null; then
    fail_assert "natural-expiry SSE client still active at cleanup"
  fi
  if [ -n "${EXPIRY_SESSION_ID:-}" ]; then
    pt_post "/sessions/${EXPIRY_SESSION_ID}/revoke" '{}'
    if [ "$HTTP_STATUS" = "200" ] || { [ "$HTTP_STATUS" = "404" ] && echo "$RESULT" | jq -e '.code == "session_not_found"' >/dev/null 2>&1; }; then
      pass_assert "task-owned expiry session revoked or already removed on expiry"
    else
      fail_assert "revoke task-owned expiry session: HTTP $HTTP_STATUS"
    fi
    EXPIRY_SESSION_ID=""
  fi
  if [ -n "${EXPIRY_TAB_ID:-}" ] && [ "$EXPIRY_TAB_ID" != "null" ]; then
    pt_post /close "$(jq -nc --arg tabId "$EXPIRY_TAB_ID" '{tabId:$tabId}')"
    if [ "$HTTP_STATUS" = "200" ]; then
      pass_assert "close task-owned expiry tab"
    else
      fail_assert "close task-owned expiry tab: HTTP $HTTP_STATUS"
    fi
    EXPIRY_TAB_ID=""
  fi
  [ -z "${EXPIRY_HEADERS:-}" ] || rm -f "$EXPIRY_HEADERS"
  [ -z "${EXPIRY_BODY:-}" ] || rm -f "$EXPIRY_BODY"
  EXPIRY_HEADERS=""
  EXPIRY_BODY=""
  EXPIRY_PID=""
}

grant_cleanup() {
  if [ -n "${GRANT_INVALID_SESSION_ID:-}" ]; then
    pt_post "/sessions/${GRANT_INVALID_SESSION_ID}/revoke" '{}'
    if [ "$HTTP_STATUS" = "200" ]; then
      pass_assert "revoke unexpectedly created invalid-grant session"
    else
      fail_assert "cleanup invalid-grant session: HTTP $HTTP_STATUS"
    fi
    [ "$HTTP_STATUS" != "200" ] || GRANT_INVALID_SESSION_ID=""
  fi
  if [ -n "${GRANT_TAB_ID:-}" ] && [ "$GRANT_TAB_ID" != "null" ]; then
    pt_post /close "$(jq -nc --arg tabId "$GRANT_TAB_ID" '{tabId:$tabId}')"
    if [ "$HTTP_STATUS" = "200" ]; then
      pass_assert "close task-owned grant-check tab"
    else
      fail_assert "close task-owned grant-check tab: HTTP $HTTP_STATUS"
    fi
    [ "$HTTP_STATUS" != "200" ] || GRANT_TAB_ID=""
  fi
  if [ -n "${GRANT_SESSION_ID:-}" ]; then
    pt_post "/sessions/${GRANT_SESSION_ID}/revoke" '{}'
    if [ "$HTTP_STATUS" = "200" ]; then
      pass_assert "revoke task-owned grant-check session"
    else
      fail_assert "revoke task-owned grant-check session: HTTP $HTTP_STATUS"
    fi
    [ "$HTTP_STATUS" != "200" ] || GRANT_SESSION_ID=""
  fi
  if [ -n "${GRANT_ALL_SESSION_ID:-}" ]; then
    pt_post "/sessions/${GRANT_ALL_SESSION_ID}/revoke" '{}'
    if [ "$HTTP_STATUS" = "200" ]; then
      pass_assert "revoke task-owned all-grants session"
    else
      fail_assert "revoke task-owned all-grants session: HTTP $HTTP_STATUS"
    fi
    [ "$HTTP_STATUS" != "200" ] || GRANT_ALL_SESSION_ID=""
  fi
  if [ -n "${GRANT_PROFILE_ID:-}" ]; then
    pt_delete "/profiles/${GRANT_PROFILE_ID}"
    assert_ok "delete task-owned grant profile"
    [ "$HTTP_STATUS" != "200" ] || GRANT_PROFILE_ID=""
  fi
}

concurrent_stream_has_event() {
  jq -Rne --arg marker "$2" 'any(inputs | select(startswith("data: ")) | .[6:] | fromjson?; .method == "GET" and (.url | contains($marker)))' "$1" >/dev/null 2>&1
}

# Only the two sessions, tabs, and curl processes created by the concurrency check
# belong to this cleanup. Never stop a shared runner server or unrelated instance.
concurrent_stream_cleanup() {
  local pid file id owner profile instance
  for pid in "${CONCURRENT_PID_A:-}" "${CONCURRENT_PID_B:-}"; do
    if [ -n "$pid" ]; then
      if kill -0 "$pid" 2>/dev/null; then kill "$pid" 2>/dev/null || true; fi
      wait "$pid" 2>/dev/null || true
    fi
  done
  CONCURRENT_PID_A=""
  CONCURRENT_PID_B=""
  for id in "${CONCURRENT_SESSION_A:-}" "${CONCURRENT_SESSION_B:-}"; do
    if [ -n "$id" ]; then
      pt_post "/sessions/${id}/revoke" '{}'
      if [ "$HTTP_STATUS" = "200" ] || { [ "$HTTP_STATUS" = "404" ] && echo "$RESULT" | jq -e '.code == "session_not_found"' >/dev/null 2>&1; }; then
        pass_assert "revoke task-owned concurrent session ${id}"
      else
        fail_assert "revoke task-owned concurrent session ${id}: HTTP $HTTP_STATUS"
      fi
    fi
  done
  CONCURRENT_SESSION_A=""
  CONCURRENT_SESSION_B=""
  for id in "${CONCURRENT_TAB_A:-}" "${CONCURRENT_TAB_B:-}"; do
    if [ -n "$id" ]; then
      pt_post /close "$(jq -nc --arg tabId "$id" '{tabId:$tabId}')"
      if [ "$HTTP_STATUS" = "200" ]; then
        pass_assert "close task-owned concurrent tab ${id}"
      else
        fail_assert "close task-owned concurrent tab ${id}: HTTP $HTTP_STATUS"
      fi
    fi
  done
  CONCURRENT_TAB_A=""
  CONCURRENT_TAB_B=""
  for owner in A B; do
    profile="CONCURRENT_PROFILE_${owner}"
    instance="CONCURRENT_INSTANCE_${owner}"
    if [ -n "${!instance:-}" ]; then
      pt_get "/instances/${!instance}"
      if [ "$HTTP_STATUS" != "200" ] || ! echo "$RESULT" | jq -e --arg id "${!instance}" --arg profile "${!profile}" '.id == $id and .profileId == $profile' >/dev/null 2>&1; then
        fail_assert "concurrent instance ${owner} ownership unavailable; preserve resources"
        continue
      fi
      pt_post "/instances/${!instance}/stop" '{}'
      if [ "$HTTP_STATUS" != "200" ] || ! wait_for_instances_gone "${E2E_SERVER}" 15 "${!instance}"; then
        fail_assert "stop task-owned concurrent instance ${owner}: HTTP $HTTP_STATUS"
        continue
      fi
      pass_assert "task-owned concurrent instance ${owner} stopped"
      printf -v "$instance" '%s' ""
    fi
    if [ -n "${!profile:-}" ]; then
      pt_delete "/profiles/${!profile}"
      assert_ok "delete task-owned concurrent profile ${owner}"
      if [ "$HTTP_STATUS" = "200" ]; then printf -v "$profile" '%s' ""; fi
    fi
  done
  for file in "${CONCURRENT_HEADERS_A:-}" "${CONCURRENT_HEADERS_B:-}" "${CONCURRENT_BODY_A:-}" "${CONCURRENT_BODY_B:-}"; do
    [ -z "$file" ] || rm -f "$file"
  done
  CONCURRENT_HEADERS_A=""; CONCURRENT_HEADERS_B=""
  CONCURRENT_BODY_A=""; CONCURRENT_BODY_B=""
}

# The ordinary route test owns only this tab and its header/body captures.
ordinary_proxy_ws_cleanup() {
  local id
  id="${ORDINARY_WS_TAB:-}"
  if [ -n "$id" ] && [ "$id" != "null" ]; then
    with_server "${E2E_FULL_SERVER:-$E2E_SERVER}" pt_post /close "$(jq -nc --arg tabId "$id" '{tabId:$tabId}')"
    if [ "$HTTP_STATUS" = "200" ]; then
      pass_assert "close task-owned ordinary WebSocket tab"
    else
      fail_assert "close task-owned ordinary WebSocket tab: HTTP $HTTP_STATUS"
    fi
    ORDINARY_WS_TAB=""
  fi
  [ -z "${ORDINARY_WS_HEADERS:-}" ] || rm -f "$ORDINARY_WS_HEADERS"
  [ -z "${ORDINARY_WS_BODY:-}" ] || rm -f "$ORDINARY_WS_BODY"
  ORDINARY_WS_HEADERS=""; ORDINARY_WS_BODY=""
}

auth_reset_session() {
  rm -f "$AUTH_COOKIE_FILE" "$AUTH_HEADERS_FILE" "$AUTH_BODY_FILE"
  : > "$AUTH_COOKIE_FILE"
  : > "$AUTH_HEADERS_FILE"
  : > "$AUTH_BODY_FILE"
}

capture_session_cookie() {
  local cookie_line
  cookie_line=$(grep -i '^Set-Cookie: pinchtab_auth_token=' "$AUTH_HEADERS_FILE" | tail -n 1 | sed 's/\r$//' || true)
  if [[ -z "$cookie_line" ]]; then
    return
  fi

  echo "$cookie_line" | sed -E 's/^Set-Cookie: ([^;]+).*/\1/I' > "$AUTH_COOKIE_FILE"
}

auth_request() {
  local method="$1"
  local path="$2"
  shift 2

  echo -e "${BLUE}→ curl -X $method ${E2E_SERVER}$path $(printf "%q " "$@")${NC}" >&2

  local -a cookie_args=()
  if [[ -s "$AUTH_COOKIE_FILE" ]]; then
    cookie_args=(-H "Cookie: $(cat "$AUTH_COOKIE_FILE")")
  fi

  local response
  response=$(e2e_curl --token "" -s -D "$AUTH_HEADERS_FILE" -w "\n%{http_code}" \
    -X "$method" \
    "${E2E_SERVER}$path" \
    "${cookie_args[@]}" \
    "$@")

  capture_session_cookie

  RESULT=$(echo "$response" | head -n -1)
  HTTP_STATUS=$(echo "$response" | tail -n 1)

  if [[ ! "$HTTP_STATUS" =~ ^2 ]]; then
    echo -e "${ERROR}  HTTP $HTTP_STATUS: $RESULT${NC}" >&2
  fi
}

auth_get() {
  local path="$1"
  shift
  auth_request GET "$path" "$@"
  _echo_truncated
}

auth_post_json() {
  local path="$1"
  local body="$2"
  shift 2
  auth_request POST "$path" -H "Content-Type: application/json" -d "$body" "$@"
  _echo_truncated
}

auth_put_json() {
  local path="$1"
  local body="$2"
  shift 2
  auth_request PUT "$path" -H "Content-Type: application/json" -d "$body" "$@"
  _echo_truncated
}

assert_auth_header_contains() {
  local needle="$1"
  local desc="${2:-header contains '$needle'}"
  local headers
  headers=$(cat "$AUTH_HEADERS_FILE" 2>/dev/null || true)
  assert_contains "$headers" "$needle" "$desc"
}

assert_session_cookie_present() {
  local desc="${1:-session cookie persisted}"
  local cookie
  cookie=$(cat "$AUTH_COOKIE_FILE" 2>/dev/null || true)
  assert_contains "$cookie" "pinchtab_auth_token=" "$desc"
}

auth_ws_get() {
  local path="$1"
  shift

  rm -f "$AUTH_HEADERS_FILE" "$AUTH_BODY_FILE"
  : > "$AUTH_HEADERS_FILE"
  : > "$AUTH_BODY_FILE"

  echo -e "${BLUE}→ curl -X GET ${E2E_SERVER}$path [websocket] $(printf "%q " "$@")${NC}" >&2

  local -a cookie_args=()
  if [[ -s "$AUTH_COOKIE_FILE" ]]; then
    cookie_args=(-H "Cookie: $(cat "$AUTH_COOKIE_FILE")")
  fi

  (
    e2e_curl --token "" -s --http1.1 \
      -X GET \
      "${E2E_SERVER}$path" \
      "${cookie_args[@]}" \
      -D "$AUTH_HEADERS_FILE" \
      -o "$AUTH_BODY_FILE" \
      -H "Connection: Upgrade" \
      -H "Upgrade: websocket" \
      -H "Sec-WebSocket-Version: 13" \
      -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" \
      --max-time 2 \
      "$@" >/dev/null 2>&1 || true
  ) &
  local curl_pid=$!

  HTTP_STATUS=""
  for _ in $(seq 1 40); do
    HTTP_STATUS=$(grep '^HTTP/' "$AUTH_HEADERS_FILE" | tail -n 1 | awk '{print $2}')
    if [ -n "$HTTP_STATUS" ]; then
      break
    fi
    sleep 0.05
  done

  if [ "$HTTP_STATUS" = "101" ]; then
    kill "$curl_pid" 2>/dev/null || true
    wait "$curl_pid" 2>/dev/null || true
  else
    wait "$curl_pid" 2>/dev/null || true
  fi

  capture_session_cookie

  RESULT=$(cat "$AUTH_BODY_FILE" 2>/dev/null || true)
  [ -n "$HTTP_STATUS" ] || HTTP_STATUS=$(grep '^HTTP/' "$AUTH_HEADERS_FILE" | tail -n 1 | awk '{print $2}')

  if [[ "$HTTP_STATUS" != "101" && ! "$HTTP_STATUS" =~ ^2 && -n "$RESULT" ]]; then
    echo -e "${ERROR}  HTTP $HTTP_STATUS: $RESULT${NC}" >&2
  fi
}

start_test "auth: query token is rejected"

auth_reset_session
auth_get "/health?token=${E2E_SERVER_TOKEN}"
assert_http_status 401 "query token auth rejected"
assert_contains "$RESULT" "missing_token" "query token ignored"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: login sets session cookie"

auth_reset_session
auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}"
assert_http_status 200 "login succeeds"
assert_json_value "$RESULT" ".status" "ok" "login status ok"
assert_auth_header_contains "Set-Cookie: pinchtab_auth_token=" "session cookie set"
assert_session_cookie_present "session cookie stored in cookie jar"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: session cookie can access allowed dashboard route"

auth_reset_session
auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}"
assert_http_status 200 "login succeeds"
auth_get /api/config -H "Origin: ${E2E_SERVER}"
assert_http_status 200 "cookie auth can access config"
assert_json_exists "$RESULT" ".config" "config payload returned"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: cookie auth rejects cross-origin requests"

auth_reset_session
auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}"
assert_http_status 200 "login succeeds"
auth_get /api/config -H "Origin: http://evil.example"
assert_http_status 403 "cross-origin cookie request blocked"
assert_contains "$RESULT" "origin_forbidden" "origin error code returned"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: cookie auth allows same-origin requests"

auth_reset_session
auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}"
assert_http_status 200 "login succeeds"
auth_get /api/config -H "Origin: ${E2E_SERVER}"
assert_http_status 200 "same-origin cookie request allowed"
assert_json_exists "$RESULT" ".config" "config payload returned"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: dashboard config update does not require elevation by default"

auth_reset_session
auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}"
assert_http_status 200 "login succeeds"
auth_put_json /api/config '{"server":{"trustProxyHeaders":true}}' -H "Origin: ${E2E_SERVER}"
assert_http_status 200 "config update succeeds without elevation"
assert_json_exists "$RESULT" ".config" "config payload returned"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: elevation unlocks config update when elevation is enabled"

pt PUT /api/config -d '{"sessions":{"dashboard":{"requireElevation":true}}}'
assert_http_status 200 "header auth enables elevation requirement"

auth_reset_session
auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}"
assert_http_status 200 "login succeeds"
auth_put_json /api/config '{"server":{"trustProxyHeaders":false}}' -H "Origin: ${E2E_SERVER}"
assert_http_status 403 "config update requires elevation when enabled"
assert_contains "$RESULT" "elevation_required" "elevation error code returned"
auth_post_json /api/auth/elevate "{\"token\":\"${E2E_SERVER_TOKEN}\"}" -H "Origin: ${E2E_SERVER}"
assert_http_status 200 "session elevated"
assert_json_exists "$RESULT" ".elevationWindowSec" "elevation window returned"
auth_put_json /api/config '{"server":{"trustProxyHeaders":false}}' -H "Origin: ${E2E_SERVER}"
assert_http_status 200 "elevated request reaches config handler"
assert_json_exists "$RESULT" ".config" "config payload returned"

pt PUT /api/config -d '{"sessions":{"dashboard":{"requireElevation":false}}}'
assert_http_status 200 "header auth disables elevation requirement"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: header auth bypasses dashboard elevation flow for config updates"

pt PUT /api/config -d '{"server":{"token":"forbidden-from-dashboard"}}'
assert_http_status 400 "header auth reaches config handler directly"
assert_contains "$RESULT" "token_write_only" "write-only token guard returned"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: cookie session cannot use download endpoint"

auth_reset_session
auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}"
assert_http_status 200 "login succeeds"
auth_get "/download?url=${FIXTURES_URL}/sample.txt" -H "Origin: ${E2E_SERVER}"
assert_http_status 403 "cookie session blocked on download endpoint"
assert_contains "$RESULT" "header_auth_required" "download requires authorization header"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: cookie session cannot use tab download endpoint"

pt_post /navigate -d "{\"url\":\"${FIXTURES_URL}/table.html\"}"
DOWNLOAD_TAB_ID=$(get_tab_id)
assert_ok "navigate for tab download auth boundary"

auth_reset_session
auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}"
assert_http_status 200 "login succeeds"
auth_get "/tabs/${DOWNLOAD_TAB_ID}/download?url=${FIXTURES_URL}/sample.txt" -H "Origin: ${E2E_SERVER}"
assert_http_status 403 "cookie session blocked on download endpoint"
assert_contains "$RESULT" "header_auth_required" "download requires authorization header"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: screencast websocket rejects bad origin for cookie session"

screencast_bad_origin_checks() {
  pt_get /instances
  SCREENCAST_INST_ID=$(echo "$RESULT" | jq -r '.[0].id')
  assert_ok "list instances for screencast"

  pt_post /navigate -d "{\"url\":\"${FIXTURES_URL}/table.html\"}"
  SCREENCAST_TAB_ID=$(get_tab_id)
  assert_ok "navigate for screencast auth boundary"

  auth_reset_session
  auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}"
  assert_http_status 200 "login succeeds"
  auth_ws_get "/instances/${SCREENCAST_INST_ID}/proxy/screencast?tabId=${SCREENCAST_TAB_ID}" -H "Origin: http://evil.example"
  assert_http_status 403 "bad origin websocket upgrade blocked"
  assert_contains "$RESULT" "origin_forbidden" "websocket origin error returned"
}

with_server "${E2E_FULL_SERVER:-$E2E_SERVER}" screencast_bad_origin_checks

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: screencast websocket allows same-origin cookie session"

screencast_same_origin_checks() {
  pt_get /instances
  SCREENCAST_INST_ID=$(echo "$RESULT" | jq -r '.[0].id')
  assert_ok "list instances for same-origin screencast"

  pt_post /navigate -d "{\"url\":\"${FIXTURES_URL}/table.html\"}"
  SCREENCAST_TAB_ID=$(get_tab_id)
  assert_ok "navigate for same-origin screencast"

  auth_reset_session
  auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}"
  assert_http_status 200 "login succeeds"
  auth_ws_get "/instances/${SCREENCAST_INST_ID}/proxy/screencast?tabId=${SCREENCAST_TAB_ID}" -H "Origin: ${E2E_SERVER}"
  assert_http_status 101 "same-origin websocket upgrade allowed"
  assert_auth_header_contains "101 Switching Protocols" "websocket handshake completed"
}

with_server "${E2E_FULL_SERVER:-$E2E_SERVER}" screencast_same_origin_checks

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: logout revokes the session cookie"

auth_reset_session
auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}"
assert_http_status 200 "login succeeds"
auth_request POST /api/auth/logout
assert_http_status 200 "logout succeeds"
assert_json_value "$RESULT" ".status" "ok" "logout status ok"
auth_get /api/config
assert_http_status 401 "logged out session cannot access config"
assert_contains "$RESULT" "missing_token" "session cookie no longer accepted"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: logout closes an already-open cookie-authenticated SSE stream"

auth_reset_session
auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}"
assert_http_status 200 "login succeeds before SSE"
STREAM_COOKIE=$(cat "$AUTH_COOKIE_FILE")
pt_get /instances
assert_ok "list task-owned instances for log stream"
STREAM_INST_ID=$(echo "$RESULT" | jq -r '.[0].id')
if [ -n "$STREAM_INST_ID" ] && [ "$STREAM_INST_ID" != "null" ]; then
  pass_assert "task-owned instance is available for SSE"
else
  fail_assert "no task-owned instance for SSE"
fi
STREAM_HEADERS=$(mktemp)
STREAM_BODY=$(mktemp)
STREAM_START=$(date +%s)
e2e_curl --token "" -sS -N --max-time 28 -H "Cookie: ${STREAM_COOKIE}" -H "Origin: ${E2E_SERVER}" -D "$STREAM_HEADERS" -o "$STREAM_BODY" "${E2E_SERVER}/instances/${STREAM_INST_ID}/logs/stream" >/dev/null 2>/dev/null &
STREAM_PID=$!
STREAM_READY=""
for _ in $(seq 1 60); do
  STREAM_READY=$(head -1 "$STREAM_HEADERS" | awk '{print $2}')
  [ -n "$STREAM_READY" ] && break
  sleep 0.1
done
if [ "$STREAM_READY" = "200" ] && kill -0 "$STREAM_PID" 2>/dev/null; then
  pass_assert "cookie-authenticated SSE returned 200 and remained open before logout"
else
  fail_assert "cookie-authenticated SSE not active before logout: status=$STREAM_READY"
fi
auth_request POST /api/auth/logout
assert_http_status 200 "logout revokes active stream credential"
wait "$STREAM_PID" 2>/dev/null
STREAM_EXIT=$?
STREAM_ELAPSED=$(( $(date +%s) - STREAM_START ))
if [ "$STREAM_READY" = "200" ] && [ "$STREAM_EXIT" -eq 0 ] && [ "$STREAM_ELAPSED" -lt 28 ]; then
  pass_assert "open SSE closed after logout in ${STREAM_ELAPSED}s before the 28s client limit"
else
  fail_assert "open SSE did not close on logout: status=$STREAM_READY curl=$STREAM_EXIT elapsed=${STREAM_ELAPSED}s"
fi
REVOKED_STATUS=$(e2e_curl --token "" -s -o /dev/null -w "%{http_code}" -H "Cookie: ${STREAM_COOKIE}" -H "Origin: ${E2E_SERVER}" "${E2E_SERVER}/health")
if [ "$REVOKED_STATUS" = "401" ]; then
  pass_assert "original session cookie rejected after logout"
else
  fail_assert "original session cookie still accepted after logout: HTTP $REVOKED_STATUS"
fi
rm -f "$STREAM_HEADERS" "$STREAM_BODY"
end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: revoking agent session closes an already-open network SSE stream"

pt_get /instances/tabs?fresh=1
STREAM_INSTANCE_ID=$(echo "$RESULT" | jq -r --arg tab "$STREAM_TAB_ID" '.[] | select(.id == $tab or .tabId == $tab) | .instanceId // empty' | head -n 1)
pt_get "/instances/${STREAM_INSTANCE_ID}"
STREAM_PROFILE_ID=$(echo "$RESULT" | jq -r '.profileId // empty')
pt_post /sessions "$(jq -nc --arg profileId "$STREAM_PROFILE_ID" '{agentId:"e2e-stream-agent",profileId:$profileId,label:"stream-revocation"}')"
assert_ok "create task-owned agent session for live stream"
STREAM_SESSION_ID=$(echo "$RESULT" | jq -r '.id')
STREAM_SESSION_TOKEN=$(echo "$RESULT" | jq -r '.sessionToken')
pt_post /navigate "$(jq -nc --arg url "${FIXTURES_URL}/buttons.html" '{url:$url}')"
assert_ok "open task-owned network tab for agent stream"
STREAM_TAB_ID=$(get_tab_id)
STREAM_HEADERS=$(mktemp)
STREAM_BODY=$(mktemp)
STREAM_START=$(date +%s)
e2e_curl --token "" -sS -N --max-time 28 -H "Authorization: Session ${STREAM_SESSION_TOKEN}" -D "$STREAM_HEADERS" -o "$STREAM_BODY" "${E2E_SERVER}/tabs/${STREAM_TAB_ID}/network/stream" >/dev/null 2>/dev/null &
STREAM_PID=$!
STREAM_READY=""
for _ in $(seq 1 60); do
  STREAM_READY=$(head -1 "$STREAM_HEADERS" | awk '{print $2}')
  [ -n "$STREAM_READY" ] && break
  sleep 0.1
done
if [ "$STREAM_READY" = "200" ] && kill -0 "$STREAM_PID" 2>/dev/null; then
  pass_assert "agent-authenticated network SSE returned 200 and remained open before revocation"
else
  fail_assert "agent-authenticated network SSE not active before revocation: status=$STREAM_READY"
fi
pt_post "/sessions/${STREAM_SESSION_ID}/revoke" '{}'
assert_http_status 200 "revoke task-owned agent session while its SSE remains open"
wait "$STREAM_PID" 2>/dev/null
STREAM_EXIT=$?
STREAM_ELAPSED=$(( $(date +%s) - STREAM_START ))
if [ "$STREAM_READY" = "200" ] && { [ "$STREAM_EXIT" -eq 0 ] || [ "$STREAM_EXIT" -eq 18 ]; } && [ "$STREAM_ELAPSED" -lt 28 ]; then
  pass_assert "agent network SSE closed after revocation in ${STREAM_ELAPSED}s (curl=${STREAM_EXIT})"
else
  fail_assert "agent network SSE remained after revocation: status=$STREAM_READY curl=$STREAM_EXIT elapsed=${STREAM_ELAPSED}s"
fi
REVOKED_STATUS=$(e2e_curl --token "" -s -o /dev/null -w "%{http_code}" -H "Authorization: Session ${STREAM_SESSION_TOKEN}" "${E2E_SERVER}/health")
if [ "$REVOKED_STATUS" = "401" ]; then
  pass_assert "revoked agent session cannot start a new request"
else
  fail_assert "revoked agent session still accepted: HTTP $REVOKED_STATUS"
fi
rm -f "$STREAM_HEADERS" "$STREAM_BODY"
pt_post /close "$(jq -nc --arg tabId "$STREAM_TAB_ID" '{tabId:$tabId}')"
assert_ok "close task-owned network tab after stream revocation"
end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: scoped agent grants never grant administrative access"

GRANT_SESSION_ID=""
GRANT_ALL_SESSION_ID=""
GRANT_TAB_ID=""
GRANT_INVALID_SESSION_ID=""
GRANT_PROFILE_ID=""
pt_post /profiles "$(jq -nc --arg name "e2e-grant-session-$$-$(date +%s)" '{name:$name}')"
GRANT_PROFILE_ID=$(echo "$RESULT" | jq -r '.id // empty')
pt_post /sessions "$(jq -nc --arg profileId "$GRANT_PROFILE_ID" '{agentId:"e2e-grant-agent",profileId:$profileId,label:"network-only",grants:["network"]}')"
assert_ok "create task-owned network-scoped agent session"
GRANT_SESSION_ID=$(echo "$RESULT" | jq -r '.id // empty')
GRANT_SESSION_TOKEN=$(echo "$RESULT" | jq -r '.sessionToken // empty')
if [ -n "$GRANT_SESSION_ID" ] && [ -n "$GRANT_SESSION_TOKEN" ]; then
  pass_assert "network-scoped session id and token available"
  pt_get "/sessions/${GRANT_SESSION_ID}"
  if [ "$HTTP_STATUS" = "200" ] && echo "$RESULT" | jq -e --arg id "$GRANT_SESSION_ID" '.id == $id and .grants == ["network"] and (has("sessionToken") | not)' >/dev/null 2>&1; then
    pass_assert "session detail retains network-only grant without exposing credential"
  else
    fail_assert "session detail lost network-only grant or exposed credential: HTTP $HTTP_STATUS"
  fi
  pt_post /navigate "$(jq -nc --arg url "${FIXTURES_URL}/buttons.html" '{url:$url}')"
  assert_ok "open task-owned tab for scoped network request"
  GRANT_TAB_ID=$(get_tab_id)
  if [ -n "$GRANT_TAB_ID" ] && [ "$GRANT_TAB_ID" != "null" ]; then
    GRANT_RESPONSE=$(e2e_curl --token "" -s -w "\n%{http_code}" -H "Authorization: Session ${GRANT_SESSION_TOKEN}" "${E2E_SERVER}/tabs/${GRANT_TAB_ID}/network")
    GRANT_STATUS=$(echo "$GRANT_RESPONSE" | tail -n 1)
    if [ "$GRANT_STATUS" = "200" ]; then
      pass_assert "network-scoped agent session can use task-owned tab network route"
    else
      fail_assert "network grant refused task-owned tab network route: HTTP $GRANT_STATUS"
    fi
  else
    fail_assert "no task-owned tab for scoped network request"
  fi
  GRANT_RESPONSE=$(e2e_curl --token "" -s -w "\n%{http_code}" -H "Authorization: Session ${GRANT_SESSION_TOKEN}" "${E2E_SERVER}/tabs")
  GRANT_STATUS=$(echo "$GRANT_RESPONSE" | tail -n 1)
  GRANT_BODY=$(echo "$GRANT_RESPONSE" | head -n -1)
  if [ "$GRANT_STATUS" = "403" ] && echo "$GRANT_BODY" | jq -e '.code == "session_scope_forbidden"' >/dev/null 2>&1; then
    pass_assert "network-only grant rejects unrelated tabs route with 403 session_scope_forbidden"
  else
    fail_assert "network-only grant did not reject unrelated tabs route: HTTP $GRANT_STATUS body=$GRANT_BODY"
  fi
else
  fail_assert "network-scoped session lacks id or token"
fi
invalid_grant_agent="e2e-grant-invalid-$$"
pt_post /sessions "$(jq -nc --arg agentId "$invalid_grant_agent" --arg profileId "$GRANT_PROFILE_ID" '{agentId:$agentId,profileId:$profileId,label:"invalid-grant",grants:["not-a-grant"]}')"
GRANT_INVALID_SESSION_ID=$(echo "$RESULT" | jq -r 'if type == "object" then .id // empty else empty end' 2>/dev/null || true)
if [ "$HTTP_STATUS" = "400" ] && echo "$RESULT" | jq -e '.code == "invalid_grant" and (has("sessionToken") | not)' >/dev/null 2>&1; then
  pass_assert "invalid grant rejected without issuing a session credential"
else
  fail_assert "invalid grant was not rejected before session creation: HTTP $HTTP_STATUS"
fi
pt_get /sessions
if [ "$HTTP_STATUS" = "200" ]; then
  listed_invalid_session_id=$(echo "$RESULT" | jq -r --arg id "$invalid_grant_agent" '[.[] | select(.agentId == $id) | .id][0] // empty')
  [ -z "$listed_invalid_session_id" ] || GRANT_INVALID_SESSION_ID="$listed_invalid_session_id"
fi
if [ "$HTTP_STATUS" = "200" ] && [ -z "$GRANT_INVALID_SESSION_ID" ]; then
  pass_assert "rejected grant created no agent session"
else
  fail_assert "invalid grant created an agent session or list failed: HTTP $HTTP_STATUS"
fi
pt_post /sessions "$(jq -nc --arg profileId "$GRANT_PROFILE_ID" '{agentId:"e2e-grant-agent",profileId:$profileId,label:"all-grants",grants:["*"]}')"
assert_ok "create task-owned GrantAll agent session"
GRANT_ALL_SESSION_ID=$(echo "$RESULT" | jq -r '.id // empty')
GRANT_ALL_SESSION_TOKEN=$(echo "$RESULT" | jq -r '.sessionToken // empty')
if [ -n "$GRANT_ALL_SESSION_ID" ] && [ -n "$GRANT_ALL_SESSION_TOKEN" ]; then
  GRANT_RESPONSE=$(e2e_curl --token "" -s -w "\n%{http_code}" -H "Authorization: Session ${GRANT_ALL_SESSION_TOKEN}" "${E2E_SERVER}/api/config")
  GRANT_STATUS=$(echo "$GRANT_RESPONSE" | tail -n 1)
  GRANT_BODY=$(echo "$GRANT_RESPONSE" | head -n -1)
  if [ "$GRANT_STATUS" = "403" ] && echo "$GRANT_BODY" | jq -e '.code == "session_scope_forbidden"' >/dev/null 2>&1; then
    pass_assert "GrantAll cannot read administrative config: 403 session_scope_forbidden"
  else
    fail_assert "GrantAll admin config access not refused: HTTP $GRANT_STATUS body=$GRANT_BODY"
  fi
else
  fail_assert "GrantAll session lacks id or token"
fi
grant_cleanup
end_test

# ─────────────────────────────────────────────────────────────────
# A short maximum lifetime is applied only to the task-owned runner's config,
# then restored by scenario_cleanup even when an assertion fails.
start_test "auth: agent session naturally expires during a live network SSE stream"

EXPIRY_CONFIG_CHANGED=0
EXPIRY_SESSION_ID=""
EXPIRY_TAB_ID=""
EXPIRY_HEADERS=""
EXPIRY_BODY=""
EXPIRY_PID=""
pt_get /api/config
assert_ok "read original agent lifetime before expiry check"
EXPIRY_CONFIG_READ_OK=0
if [ "$HTTP_STATUS" = "200" ]; then
  EXPIRY_CONFIG_READ_OK=1
fi
EXPIRY_PREVIOUS_MAX=$(echo "$RESULT" | jq -r '.config.sessions.agent.maxLifetimeSec // "null"')
if [ "$EXPIRY_CONFIG_READ_OK" = "1" ] && [[ "$EXPIRY_PREVIOUS_MAX" =~ ^(null|[1-9][0-9]*)$ ]]; then
  pass_assert "capture original persisted agent lifetime"
else
  fail_assert "cannot safely restore original agent lifetime: $EXPIRY_PREVIOUS_MAX"
fi

# Do not change the config if the original lifetime cannot be restored.
if [ "$EXPIRY_CONFIG_READ_OK" = "1" ] && [[ "$EXPIRY_PREVIOUS_MAX" =~ ^(null|[1-9][0-9]*)$ ]]; then
  pt_post /navigate "$(jq -nc --arg url "${FIXTURES_URL}/buttons.html" '{url:$url}')"
  assert_ok "open task-owned tab for natural expiry stream"
  EXPIRY_TAB_ID=$(get_tab_id)
  if [ -n "$EXPIRY_TAB_ID" ] && [ "$EXPIRY_TAB_ID" != "null" ]; then
    pass_assert "expiry stream tab id is available"
    EXPIRY_CONFIG_CHANGED=1
    EXPIRY_STATUS=$(e2e_curl -s -o /dev/null -w "%{http_code}" -X PUT -H "Content-Type: application/json" -d '{"sessions":{"agent":{"maxLifetimeSec":4}}}' "${E2E_SERVER}/api/config")
    if [ "$EXPIRY_STATUS" = "200" ]; then
      pass_assert "apply four-second agent lifetime to task-owned server"
      pt_get /instances/tabs?fresh=1
      EXPIRY_INSTANCE_ID=$(echo "$RESULT" | jq -r --arg tab "$EXPIRY_TAB_ID" '.[] | select(.id == $tab or .tabId == $tab) | .instanceId // empty' | head -n 1)
      pt_get "/instances/${EXPIRY_INSTANCE_ID}"
      EXPIRY_PROFILE_ID=$(echo "$RESULT" | jq -r '.profileId // empty')
      pt_post /sessions "$(jq -nc --arg profileId "$EXPIRY_PROFILE_ID" '{agentId:"e2e-expiry-agent",profileId:$profileId,label:"natural-stream-expiry",grants:["network","browse"]}')"
      assert_ok "create network-scoped four-second agent session"
      EXPIRY_SESSION_ID=$(echo "$RESULT" | jq -r '.id // empty')
      EXPIRY_SESSION_TOKEN=$(echo "$RESULT" | jq -r '.sessionToken // empty')
      EXPIRY_EXPIRES=$(echo "$RESULT" | jq -r '.expiresAt // empty')
      if [ -n "$EXPIRY_SESSION_ID" ] && [ -n "$EXPIRY_SESSION_TOKEN" ] && [ -n "$EXPIRY_EXPIRES" ]; then
        pass_assert "agent session includes id, token and natural expiry time"
        EXPIRY_HEADERS=$(mktemp)
        EXPIRY_BODY=$(mktemp)
        EXPIRY_START=$(date +%s)
        e2e_curl --token "" -sS -N --max-time 35 -H "Authorization: Session ${EXPIRY_SESSION_TOKEN}" -D "$EXPIRY_HEADERS" -o "$EXPIRY_BODY" "${E2E_SERVER}/tabs/${EXPIRY_TAB_ID}/network/stream" >/dev/null 2>/dev/null &
        EXPIRY_PID=$!
        EXPIRY_READY=""
        for _ in $(seq 1 60); do
          EXPIRY_READY=$(head -1 "$EXPIRY_HEADERS" | awk '{print $2}')
          [ -n "$EXPIRY_READY" ] && break
          sleep 0.1
        done
        if [ "$EXPIRY_READY" = "200" ] && kill -0 "$EXPIRY_PID" 2>/dev/null; then
          pass_assert "network-scoped SSE authenticated and stayed open before natural expiry"
        else
          fail_assert "natural-expiry SSE did not stay open: HTTP $EXPIRY_READY"
        fi
        wait "$EXPIRY_PID" 2>/dev/null
        EXPIRY_EXIT=$?
        EXPIRY_ELAPSED=$(( $(date +%s) - EXPIRY_START ))
        if [ "$EXPIRY_READY" = "200" ] && { [ "$EXPIRY_EXIT" -eq 0 ] || [ "$EXPIRY_EXIT" -eq 18 ]; } && [ "$EXPIRY_ELAPSED" -lt 35 ]; then
          pass_assert "natural agent expiry closed live SSE in ${EXPIRY_ELAPSED}s before client timeout (curl=${EXPIRY_EXIT})"
        else
          fail_assert "natural agent expiry did not close SSE: HTTP $EXPIRY_READY curl=$EXPIRY_EXIT elapsed=${EXPIRY_ELAPSED}s"
        fi
        EXPIRY_RESPONSE=$(e2e_curl --token "" -s -w "\n%{http_code}" -H "Authorization: Session ${EXPIRY_SESSION_TOKEN}" "${E2E_SERVER}/health")
        EXPIRY_NEW_STATUS=$(echo "$EXPIRY_RESPONSE" | tail -n 1)
        EXPIRY_NEW_BODY=$(echo "$EXPIRY_RESPONSE" | head -n -1)
        if [ "$EXPIRY_NEW_STATUS" = "401" ] && echo "$EXPIRY_NEW_BODY" | jq -e '.code == "bad_session"' >/dev/null 2>&1; then
          pass_assert "naturally expired token refused a new request with 401 bad_session"
        else
          fail_assert "expired token new request: HTTP $EXPIRY_NEW_STATUS body=$EXPIRY_NEW_BODY"
        fi
      else
        fail_assert "session creation lacked id, token or expiry; SSE not attempted"
      fi
    else
      fail_assert "cannot apply short agent lifetime: HTTP $EXPIRY_STATUS"
    fi
  else
    fail_assert "no task-owned tab for natural expiry stream"
  fi
fi
expiry_cleanup
end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: logout closes an already-open cookie-authenticated screencast websocket"

screencast_logout_checks() {
  pt_post /navigate "$(jq -nc --arg url "${FIXTURES_URL}/buttons.html" '{url:$url}')"
  assert_ok "open task-owned tab for protected screencast"
  STREAM_TAB_ID=$(get_tab_id)
  pt_get /instances/tabs?fresh=1
  assert_ok "find owner for protected screencast tab"
  STREAM_INST_ID=$(echo "$RESULT" | jq -r --arg tab "$STREAM_TAB_ID" '.[] | select(.id == $tab) | .instanceId // empty' | head -n 1)
  if [ -n "$STREAM_INST_ID" ]; then pass_assert "screencast owner resolved"; else fail_assert "screencast owner missing"; fi
  auth_reset_session
  auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}" -H "Origin: ${E2E_SERVER}"
  assert_http_status 200 "login before screencast"
  STREAM_COOKIE=$(cat "$AUTH_COOKIE_FILE")
  STREAM_HEADERS=$(mktemp)
  STREAM_BODY=$(mktemp)
  STREAM_START=$(date +%s)
  e2e_curl --token "" -sS --http1.1 --max-time 28 -H "Cookie: ${STREAM_COOKIE}" -H "Origin: ${E2E_SERVER}" -H "Connection: Upgrade" -H "Upgrade: websocket" -H "Sec-WebSocket-Version: 13" -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" -D "$STREAM_HEADERS" -o "$STREAM_BODY" "${E2E_SERVER}/instances/${STREAM_INST_ID}/proxy/screencast?tabId=${STREAM_TAB_ID}&fps=5&quality=20&maxWidth=160" >/dev/null 2>/dev/null &
  STREAM_PID=$!
  STREAM_READY=""
  for _ in $(seq 1 40); do
    STREAM_READY=$(grep '^HTTP/' "$STREAM_HEADERS" | tail -1 | awk '{print $2}')
    [ -n "$STREAM_READY" ] && break
    sleep 0.2
  done
  STREAM_BYTES=0
  for _ in $(seq 1 40); do
    STREAM_BYTES=$(wc -c < "$STREAM_BODY" | tr -d '[:space:]')
    [ "$STREAM_BYTES" -gt 0 ] && break
    sleep 0.2
  done
  if [ "$STREAM_READY" = "101" ] && [ "$STREAM_BYTES" -gt 0 ] && kill -0 "$STREAM_PID" 2>/dev/null; then
    pass_assert "cookie-authenticated WebSocket delivered $STREAM_BYTES frame bytes while open"
  else
    fail_assert "protected screencast not active: HTTP $STREAM_READY bytes=$STREAM_BYTES"
  fi
  auth_request POST /api/auth/logout
  assert_http_status 200 "logout revokes open WebSocket credential"
  wait "$STREAM_PID" 2>/dev/null
  STREAM_EXIT=$?
  STREAM_PID=""
  STREAM_ELAPSED=$(( $(date +%s) - STREAM_START ))
  if [ "$STREAM_READY" = "101" ] && [ "$STREAM_ELAPSED" -lt 28 ] && { [ "$STREAM_EXIT" -eq 0 ] || [ "$STREAM_EXIT" -eq 18 ]; }; then
    pass_assert "protected screencast stopped after logout in ${STREAM_ELAPSED}s (curl=${STREAM_EXIT})"
  else
    fail_assert "protected screencast continued after logout: status=$STREAM_READY curl=$STREAM_EXIT elapsed=${STREAM_ELAPSED}s"
  fi
  REVOKED_STATUS=$(e2e_curl --token "" -s -o /dev/null -w "%{http_code}" -H "Cookie: ${STREAM_COOKIE}" -H "Origin: ${E2E_SERVER}" "${E2E_SERVER}/health")
  if [ "$REVOKED_STATUS" = "401" ]; then pass_assert "revoked screencast cookie rejected"; else fail_assert "revoked screencast cookie accepted: HTTP $REVOKED_STATUS"; fi
  rm -f "$STREAM_HEADERS" "$STREAM_BODY"
  pt_post /close "$(jq -nc --arg tabId "$STREAM_TAB_ID" '{tabId:$tabId}')"
  assert_ok "close task-owned screencast tab after logout"
}

with_server "${E2E_FULL_SERVER:-$E2E_SERVER}" screencast_logout_checks
end_test


# ─────────────────────────────────────────────────────────────────
# Existing /instances/{id}/proxy/screencast proves direct handling; this
# distinct /instances/{id}/screencast path exercises ordinary proxy forwarding.
# curl sends only a handshake and reads bytes; it cannot assert bidirectional
# WebSocket frame equality or independently initiate both close handshakes.
start_test "auth: ordinary proxied screencast upgrades and carries frame bytes"
ORDINARY_WS_TAB=""; ORDINARY_WS_HEADERS=""; ORDINARY_WS_BODY=""
ordinary_proxy_ws_checks() {
  pt_post /navigate "$(jq -nc --arg url "${FIXTURES_URL}/buttons.html" '{url:$url}')"
  assert_ok "open task-owned tab for ordinary proxied WebSocket"
  ORDINARY_WS_TAB=$(get_tab_id)
  if [ "$HTTP_STATUS" != "200" ] || [ -z "$ORDINARY_WS_TAB" ] || [ "$ORDINARY_WS_TAB" = "null" ]; then
    fail_assert "ordinary WebSocket tab id missing"
    ORDINARY_WS_TAB=""
    return
  fi
  pt_get /instances/tabs?fresh=1
  assert_ok "discover task-owned ordinary proxy tab owner"
  local owner
  owner=$(echo "$RESULT" | jq -r --arg tab "$ORDINARY_WS_TAB" '.[] | select(.id == $tab) | .instanceId // empty' | head -n 1)
  if [ -n "$owner" ]; then
    pass_assert "ordinary WebSocket has an identified tab and instance"
  else
    fail_assert "ordinary WebSocket has no identified tab or instance"
    return
  fi
  ORDINARY_WS_HEADERS=$(mktemp)
  ORDINARY_WS_BODY=$(mktemp)
  local exit_code status bytes
  e2e_curl -sS --http1.1 --max-time 7 -D "$ORDINARY_WS_HEADERS" -o "$ORDINARY_WS_BODY" "${E2E_SERVER}/instances/${owner}/screencast?tabId=${ORDINARY_WS_TAB}&fps=5&quality=20&maxWidth=160" -H "Origin: ${E2E_SERVER}" -H "Connection: Upgrade" -H "Upgrade: websocket" -H "Sec-WebSocket-Version: 13" -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" >/dev/null 2>/dev/null
  exit_code=$?
  status=$(grep '^HTTP/' "$ORDINARY_WS_HEADERS" | tail -1 | awk '{print $2}')
  bytes=$(wc -c < "$ORDINARY_WS_BODY" | tr -d '[:space:]')
  if [ "$status" = "101" ] && [ "$exit_code" -eq 28 ] && [ "$bytes" -gt 0 ]; then
    pass_assert "ordinary proxied WebSocket 101, $bytes bytes, client timeout after 7s"
  else
    fail_assert "ordinary proxied WebSocket: HTTP $status curl=$exit_code bytes=$bytes"
  fi
  ordinary_proxy_ws_cleanup
}
with_server "${E2E_FULL_SERVER:-$E2E_SERVER}" ordinary_proxy_ws_checks
end_test

# Distinct profiles own the browser instances and tabs; agent credentials remain
# independently scoped. Revocation of A must not close B's live stream.
start_test "auth: concurrent agent streams isolate identity and revocation"
CONCURRENT_SESSION_A=""; CONCURRENT_SESSION_B=""
CONCURRENT_PROFILE_A=""; CONCURRENT_PROFILE_B=""
CONCURRENT_INSTANCE_A=""; CONCURRENT_INSTANCE_B=""
CONCURRENT_TAB_A=""; CONCURRENT_TAB_B=""
CONCURRENT_PID_A=""; CONCURRENT_PID_B=""
CONCURRENT_HEADERS_A=""; CONCURRENT_HEADERS_B=""
CONCURRENT_BODY_A=""; CONCURRENT_BODY_B=""

CONCURRENT_OWNERS_READY=0
CONCURRENT_PROFILE_PREFIX="e2e-concurrent-$$-$(date +%s)"
for owner in A B; do
  pt_post /profiles "$(jq -nc --arg name "${CONCURRENT_PROFILE_PREFIX}-${owner}" '{name:$name}')"
  assert_ok "create task-owned concurrent profile ${owner}"
  profile=""
  if [ "$HTTP_STATUS" = "200" ] || [ "$HTTP_STATUS" = "201" ]; then profile=$(echo "$RESULT" | jq -r '.id // empty'); fi
  printf -v "CONCURRENT_PROFILE_${owner}" '%s' "$profile"
  [ -n "$profile" ] || continue
  pt_post "/profiles/${profile}/start" '{"headless":true}'
  assert_http_status 201 "start task-owned concurrent instance ${owner}"
  instance=""
  if [ "$HTTP_STATUS" = "201" ]; then instance=$(echo "$RESULT" | jq -r '.id // empty'); fi
  printf -v "CONCURRENT_INSTANCE_${owner}" '%s' "$instance"
  if [ -z "$instance" ] || ! wait_for_orchestrator_instance_status "${E2E_SERVER}" "$instance" "running" 30; then
    fail_assert "task-owned concurrent instance ${owner} did not become running"
    continue
  fi
  pt_get "/instances/${instance}"
  if [ "$HTTP_STATUS" != "200" ] || ! echo "$RESULT" | jq -e --arg id "$instance" --arg profile "$profile" '.id == $id and .profileId == $profile' >/dev/null 2>&1; then
    fail_assert "concurrent instance ${owner} does not belong to its created profile"
    continue
  fi
  if [ "$owner" = A ]; then fixture="buttons.html"; else fixture="form.html"; fi
  pt_post "/instances/${instance}/tabs/open" "$(jq -nc --arg url "${FIXTURES_URL}/${fixture}" '{url:$url}')"
  assert_ok "open concurrent tab ${owner} on its explicit instance"
  tab=""
  if [ "$HTTP_STATUS" = "200" ]; then tab=$(echo "$RESULT" | jq -r '.tabId // .id // empty'); fi
  printf -v "CONCURRENT_TAB_${owner}" '%s' "$tab"
done
if [ -n "$CONCURRENT_PROFILE_A" ] && [ -n "$CONCURRENT_PROFILE_B" ] && [ "$CONCURRENT_PROFILE_A" != "$CONCURRENT_PROFILE_B" ] && [ -n "$CONCURRENT_INSTANCE_A" ] && [ -n "$CONCURRENT_INSTANCE_B" ] && [ "$CONCURRENT_INSTANCE_A" != "$CONCURRENT_INSTANCE_B" ] && [ -n "$CONCURRENT_TAB_A" ] && [ -n "$CONCURRENT_TAB_B" ] && [ "$CONCURRENT_TAB_A" != "$CONCURRENT_TAB_B" ]; then
  pt_get /instances/tabs?fresh=1
  if [ "$HTTP_STATUS" = "200" ] && echo "$RESULT" | jq -e --arg a "$CONCURRENT_TAB_A" --arg b "$CONCURRENT_TAB_B" --arg ia "$CONCURRENT_INSTANCE_A" --arg ib "$CONCURRENT_INSTANCE_B" '([.[] | select((.id == $a or .tabId == $a) and .instanceId == $ia)] | length == 1) and ([.[] | select((.id == $b or .tabId == $b) and .instanceId == $ib)] | length == 1)' >/dev/null 2>&1; then
    CONCURRENT_OWNERS_READY=1
    pass_assert "two distinct task-owned profiles, instances and explicitly owned tabs"
  else
    fail_assert "concurrent tab inventory does not match the two created instances"
  fi
else
  fail_assert "concurrent profiles, instances or tabs are missing or not distinct"
fi

pt_post /sessions "$(jq -nc --arg profileId "$CONCURRENT_PROFILE_A" '{agentId:"e2e-stream-owner-a",profileId:$profileId,label:"concurrent-a",grants:["network","browse"]}')"
assert_ok "create scoped concurrent session A"
if [ "$HTTP_STATUS" = "200" ] || [ "$HTTP_STATUS" = "201" ]; then CONCURRENT_SESSION_A=$(echo "$RESULT" | jq -r '.id // empty'); fi
CONCURRENT_TOKEN_A=""
if [ -n "$CONCURRENT_SESSION_A" ]; then CONCURRENT_TOKEN_A=$(echo "$RESULT" | jq -r '.sessionToken // empty'); fi
pt_post /sessions "$(jq -nc --arg profileId "$CONCURRENT_PROFILE_B" '{agentId:"e2e-stream-owner-b",profileId:$profileId,label:"concurrent-b",grants:["network","browse"]}')"
assert_ok "create scoped concurrent session B"
if [ "$HTTP_STATUS" = "200" ] || [ "$HTTP_STATUS" = "201" ]; then CONCURRENT_SESSION_B=$(echo "$RESULT" | jq -r '.id // empty'); fi
CONCURRENT_TOKEN_B=""
if [ -n "$CONCURRENT_SESSION_B" ]; then CONCURRENT_TOKEN_B=$(echo "$RESULT" | jq -r '.sessionToken // empty'); fi
if [ -n "$CONCURRENT_SESSION_A" ] && [ -n "$CONCURRENT_SESSION_B" ] && [ "$CONCURRENT_SESSION_A" != "$CONCURRENT_SESSION_B" ] && [ -n "$CONCURRENT_TOKEN_A" ] && [ -n "$CONCURRENT_TOKEN_B" ] && [ "$CONCURRENT_TOKEN_A" != "$CONCURRENT_TOKEN_B" ]; then
  pass_assert "concurrent sessions and credentials are distinct"
else
  fail_assert "concurrent session identifiers or credentials unavailable/distinctness failed"
fi

# Do not call /instances with an agent session: middleware rejects all
# administrative instance routes even when the agent holds GrantAll.
if [ "$CONCURRENT_OWNERS_READY" = "1" ] && [ -n "$CONCURRENT_SESSION_A" ] && [ -n "$CONCURRENT_SESSION_B" ] && [ "$CONCURRENT_SESSION_A" != "$CONCURRENT_SESSION_B" ] && [ -n "$CONCURRENT_TOKEN_A" ] && [ -n "$CONCURRENT_TOKEN_B" ] && [ "$CONCURRENT_TOKEN_A" != "$CONCURRENT_TOKEN_B" ]; then
  for owner in A B; do
    if [ "$owner" = A ]; then token="$CONCURRENT_TOKEN_A"; expected="$CONCURRENT_SESSION_A"; else token="$CONCURRENT_TOKEN_B"; expected="$CONCURRENT_SESSION_B"; fi
    reply=$(e2e_curl --token "" -sS -w "\n%{http_code}" -H "Authorization: Session ${token}" "${E2E_SERVER}/sessions/me")
    status=${reply##*$'\n'}
    response=${reply%$'\n'*}
    if [ "$status" = "200" ] && echo "$response" | jq -e --arg id "$expected" '.id == $id' >/dev/null 2>&1; then
      pass_assert "concurrent session ${owner} keeps its own identity"
    else
      fail_assert "concurrent session ${owner} identity mismatch: HTTP $status"
    fi
  done
  CONCURRENT_HEADERS_A=$(mktemp); CONCURRENT_BODY_A=$(mktemp)
  CONCURRENT_HEADERS_B=$(mktemp); CONCURRENT_BODY_B=$(mktemp)
  # Direct curl makes each recorded PID the cancellable client, not a shell wrapper.
  # The fuse covers marked requests, bounded event waits and the existing revocation check.
  curl -sS -N --max-time 120 -H "Authorization: Session ${CONCURRENT_TOKEN_A}" -D "$CONCURRENT_HEADERS_A" -o "$CONCURRENT_BODY_A" "${E2E_SERVER}/tabs/${CONCURRENT_TAB_A}/network/stream" >/dev/null 2>/dev/null &
  CONCURRENT_PID_A=$!
  curl -sS -N --max-time 120 -H "Authorization: Session ${CONCURRENT_TOKEN_B}" -D "$CONCURRENT_HEADERS_B" -o "$CONCURRENT_BODY_B" "${E2E_SERVER}/tabs/${CONCURRENT_TAB_B}/network/stream" >/dev/null 2>/dev/null &
  CONCURRENT_PID_B=$!
  ready_a=""; ready_b=""
  for _ in $(seq 1 60); do
    ready_a=$(head -1 "$CONCURRENT_HEADERS_A" | awk '{print $2}')
    ready_b=$(head -1 "$CONCURRENT_HEADERS_B" | awk '{print $2}')
    [ -n "$ready_a" ] && [ -n "$ready_b" ] && break
    sleep 0.1
  done
  if [ "$ready_a" = "200" ] && [ "$ready_b" = "200" ] && kill -0 "$CONCURRENT_PID_A" 2>/dev/null && kill -0 "$CONCURRENT_PID_B" 2>/dev/null; then
    pass_assert "A and B independently opened concurrent network SSE streams"
  else
    fail_assert "concurrent network SSE not active: A=$ready_a B=$ready_b"
  fi

  # Tab-scoped subscriptions select a tab's buffer; this is not a session ACL.
  # Fresh markers bound the observation window; headers and keepalives are not payload proof.
  marker_a="f11_sse=${CONCURRENT_PROFILE_PREFIX}-A-"
  marker_b="f11_sse=${CONCURRENT_PROFILE_PREFIX}-B-"
  for phase in before-cancel after-cancel after-reopen; do
    if [ "$phase" = "after-cancel" ]; then
      cancelled_a=0
      if kill -0 "$CONCURRENT_PID_A" 2>/dev/null && kill -TERM "$CONCURRENT_PID_A" 2>/dev/null; then
        wait "$CONCURRENT_PID_A" 2>/dev/null || cancelled_a=$?
        CONCURRENT_PID_A=""
      fi
      if [ "$cancelled_a" -eq 143 ]; then
        pass_assert "A stream client deliberately cancelled and reaped without revoking its session"
      else
        fail_assert "A client cancellation was not observed: wait=$cancelled_a"
      fi
    elif [ "$phase" = "after-reopen" ]; then
      ready_a=""
      if [ -z "$CONCURRENT_PID_A" ]; then
        : > "$CONCURRENT_HEADERS_A"
        echo >> "$CONCURRENT_BODY_A"
        curl -sS -N --max-time 120 -H "Authorization: Session ${CONCURRENT_TOKEN_A}" -D "$CONCURRENT_HEADERS_A" "${E2E_SERVER}/tabs/${CONCURRENT_TAB_A}/network/stream" >> "$CONCURRENT_BODY_A" 2>/dev/null &
        CONCURRENT_PID_A=$!
        for _ in $(seq 1 60); do
          ready_a=$(head -1 "$CONCURRENT_HEADERS_A" | awk '{print $2}')
          [ -n "$ready_a" ] && break
          sleep 0.1
        done
      fi
      if [ "$ready_a" = "200" ] && kill -0 "$CONCURRENT_PID_A" 2>/dev/null; then
        pass_assert "A reopened its own stream with the same session before revocation"
      else
        fail_assert "A stream did not reopen after client cancellation: HTTP $ready_a"
      fi
    fi
    owners="A B"
    if [ "$phase" = "after-cancel" ]; then owners="B"; fi
    for owner in $owners; do
      if [ "$owner" = "A" ]; then
        tab="$CONCURRENT_TAB_A"; token="$CONCURRENT_TOKEN_A"; body="$CONCURRENT_BODY_A"
        marker="${marker_a}${phase}"; fixture="buttons.html"
      else
        tab="$CONCURRENT_TAB_B"; token="$CONCURRENT_TOKEN_B"; body="$CONCURRENT_BODY_B"
        marker="${marker_b}${phase}"; fixture="form.html"
      fi
      marked_navigation=$(e2e_curl --token "" -sS --max-time 10 -o /dev/null -w "%{http_code}" -H "Authorization: Session ${token}" -H "Content-Type: application/json" -d "$(jq -nc --arg tab "$tab" --arg url "${FIXTURES_URL}/${fixture}?${marker}" '{tabId:$tab,url:$url}')" "${E2E_SERVER}/navigate")
      if [ "$marked_navigation" = "200" ]; then
        if wait_until "concurrent_stream_has_event '$body' '$marker'" 6 0.1; then
          pass_assert "stream ${owner} delivered its own marked network payload ${phase}"
        fi
      else
        fail_assert "marked tab navigation ${owner}/${phase} failed: HTTP $marked_navigation"
      fi
    done
    if [ "$phase" = "after-cancel" ]; then
      if [ "$cancelled_a" -eq 143 ] && kill -0 "$CONCURRENT_PID_B" 2>/dev/null && concurrent_stream_has_event "$CONCURRENT_BODY_B" "${marker_b}after-cancel"; then
        pass_assert "B original stream delivered a fresh payload after A client cancellation"
      else
        fail_assert "B original stream did not survive deliberate A client cancellation"
      fi
    fi
  done
  if concurrent_stream_has_event "$CONCURRENT_BODY_A" "${marker_a}before-cancel" && concurrent_stream_has_event "$CONCURRENT_BODY_A" "${marker_a}after-reopen" && concurrent_stream_has_event "$CONCURRENT_BODY_B" "${marker_b}before-cancel" && concurrent_stream_has_event "$CONCURRENT_BODY_B" "${marker_b}after-reopen" && ! concurrent_stream_has_event "$CONCURRENT_BODY_A" "$marker_b" && ! concurrent_stream_has_event "$CONCURRENT_BODY_B" "$marker_a"; then
    pass_assert "tab-scoped SSE payload windows contain only their own marked requests"
  else
    fail_assert "tab-scoped SSE payloads are missing or crossed between A and B"
  fi

  # Scope failure on A must neither grant administration nor interrupt B.
  forbidden=$(e2e_curl --token "" -sS -w "\n%{http_code}" -H "Authorization: Session ${CONCURRENT_TOKEN_A}" "${E2E_SERVER}/api/config")
  forbidden_status=${forbidden##*$'\n'}
  forbidden_body=${forbidden%$'\n'*}
  if [ "$forbidden_status" = "403" ] && echo "$forbidden_body" | jq -e '.code == "session_scope_forbidden"' >/dev/null 2>&1; then
    pass_assert "A administrative failure is exactly 403 session_scope_forbidden"
  else
    fail_assert "A administrative failure unexpectedly succeeded: HTTP $forbidden_status"
  fi
  CONCURRENT_REVOKED_AT=$(date +%s)
  pt_post "/sessions/${CONCURRENT_SESSION_A}/revoke" '{}'
  assert_http_status 200 "revoke only task-owned session A"
  revoked_a_status="$HTTP_STATUS"
  if [ "$revoked_a_status" = "200" ]; then
    CONCURRENT_SESSION_A=""
    if [ -n "$CONCURRENT_PID_A" ]; then
      wait "$CONCURRENT_PID_A" 2>/dev/null
      closed_a=$?
    else
      closed_a=0
    fi
  else
    closed_a=0
  fi
  closed_elapsed=$(( $(date +%s) - CONCURRENT_REVOKED_AT ))
  if [ "$revoked_a_status" = "200" ]; then CONCURRENT_PID_A=""; fi
  if [ "$revoked_a_status" = "200" ] && [ -n "$CONCURRENT_TOKEN_A" ] && [ "$ready_a" = "200" ] && { [ "$closed_a" -eq 0 ] || [ "$closed_a" -eq 18 ]; } && [ "$closed_elapsed" -lt 20 ]; then
    pass_assert "A live SSE ceased after revocation (curl=$closed_a)"
  else
    fail_assert "A live SSE not properly closed after revocation: curl=$closed_a elapsed=${closed_elapsed}s"
  fi
  rejected=$(e2e_curl --token "" -sS -w "\n%{http_code}" -H "Authorization: Session ${CONCURRENT_TOKEN_A}" "${E2E_SERVER}/sessions/me")
  rejected_status=${rejected##*$'\n'}
  rejected_body=${rejected%$'\n'*}
  if [ "$revoked_a_status" = "200" ] && [ "$rejected_status" = "401" ] && echo "$rejected_body" | jq -e '.code == "bad_session"' >/dev/null 2>&1; then
    pass_assert "A revoked token rejected with 401 bad_session"
  else
    fail_assert "A revoked token not rejected: HTTP $rejected_status"
  fi
  if [ "$ready_b" = "200" ] && [ "$forbidden_status" = "403" ] && [ "$revoked_a_status" = "200" ] && [ -n "$CONCURRENT_PID_B" ] && kill -0 "$CONCURRENT_PID_B" 2>/dev/null; then
    pass_assert "B stream survives A scope failure and revocation"
  else
    fail_assert "B stream closed while only A was revoked"
  fi
  alive_b=$(e2e_curl --token "" -sS -w "\n%{http_code}" -H "Authorization: Session ${CONCURRENT_TOKEN_B}" "${E2E_SERVER}/sessions/me")
  alive_status=${alive_b##*$'\n'}
  alive_body=${alive_b%$'\n'*}
  if [ "$revoked_a_status" = "200" ] && [ "$alive_status" = "200" ] && echo "$alive_body" | jq -e --arg id "$CONCURRENT_SESSION_B" '.id == $id' >/dev/null 2>&1; then
    pass_assert "B session remains independently authenticated"
  else
    fail_assert "B session lost identity after A revocation: HTTP $alive_status"
  fi
  # A surviving session must link its own tab request to the recorded owner.
  owner_request_id="e2e-concurrent-b-${CONCURRENT_SESSION_B}"
  owned_status=$(e2e_curl --token "" -sS -o /dev/null -w "%{http_code}" -H "Authorization: Session ${CONCURRENT_TOKEN_B}" -H "X-Request-Id: ${owner_request_id}" "${E2E_SERVER}/tabs/${CONCURRENT_TAB_B}/text")
  pt_get "/api/activity?requestId=${owner_request_id}&limit=10"
  if [ "$owned_status" = "200" ] && [ "$HTTP_STATUS" = "200" ] && echo "$RESULT" | jq -e --arg sid "$CONCURRENT_SESSION_B" --arg tab "$CONCURRENT_TAB_B" --arg inst "$CONCURRENT_INSTANCE_B" --arg rid "$owner_request_id" '[.events[] | select(.sessionId == $sid and .tabId == $tab and .instanceId == $inst and .requestId == $rid and .status == 200)] | length == 1' >/dev/null 2>&1; then
    pass_assert "B owned tab request correlates one activity event with B session, tab and instance"
  else
    fail_assert "B tab/session activity mismatch: tab HTTP $owned_status activity HTTP $HTTP_STATUS"
  fi
fi
concurrent_stream_cleanup
end_test

# /instances/* requires admin credentials, so exercise media-granted agent
# sessions through the direct /screencast route on the isolated full server.
agent_ws_cleanup() {
  if [ -n "${AGENT_WS_PID:-}" ]; then
    if kill -0 "$AGENT_WS_PID" 2>/dev/null; then kill "$AGENT_WS_PID" 2>/dev/null || true; fi
    wait "$AGENT_WS_PID" 2>/dev/null || true
    AGENT_WS_PID=""
  fi
  [ -z "${AGENT_WS_HEADERS:-}" ] || rm -f "$AGENT_WS_HEADERS"
  [ -z "${AGENT_WS_BODY:-}" ] || rm -f "$AGENT_WS_BODY"
  AGENT_WS_HEADERS=""; AGENT_WS_BODY=""
  if [ -n "${AGENT_WS_SESSION:-}" ]; then
    pt_post "/sessions/${AGENT_WS_SESSION}/revoke" '{}'
    if [ "$HTTP_STATUS" = "200" ] || { [ "$HTTP_STATUS" = "404" ] && echo "$RESULT" | jq -e '.code == "session_not_found"' >/dev/null 2>&1; }; then
      pass_assert "revoke task-owned WebSocket agent session during cleanup"
      AGENT_WS_SESSION=""
    else
      fail_assert "cleanup WebSocket agent session: HTTP $HTTP_STATUS"
    fi
  fi
  if [ -n "${AGENT_WS_TAB:-}" ]; then
    pt_post /close "$(jq -nc --arg tabId "$AGENT_WS_TAB" '{tabId:$tabId}')"
    if [ "$HTTP_STATUS" = "200" ]; then
      pass_assert "close task-owned WebSocket agent tab"
      AGENT_WS_TAB=""
    else
      fail_assert "cleanup WebSocket agent tab: HTTP $HTTP_STATUS"
    fi
  fi
}

start_test "auth: revoking agent session closes active screencast websocket"
AGENT_WS_SESSION=""; AGENT_WS_TAB=""; AGENT_WS_PID=""
AGENT_WS_HEADERS=""; AGENT_WS_BODY=""
agent_ws_checks() {
  pt_post /navigate "$(jq -nc --arg url "${FIXTURES_URL}/buttons.html" '{url:$url}')"
  assert_ok "open task-owned full-server tab for agent WebSocket"
  [ "$HTTP_STATUS" = "200" ] || return
  AGENT_WS_TAB=$(get_tab_id)
  if [ -z "$AGENT_WS_TAB" ] || [ "$AGENT_WS_TAB" = "null" ]; then
    AGENT_WS_TAB=""
    fail_assert "agent WebSocket task-owned tab ID missing"
    return
  fi
  pt_get /instances/tabs?fresh=1
  AGENT_WS_INSTANCE_ID=$(echo "$RESULT" | jq -r --arg tab "$AGENT_WS_TAB" '.[] | select(.id == $tab or .tabId == $tab) | .instanceId // empty' | head -n 1)
  pt_get "/instances/${AGENT_WS_INSTANCE_ID}"
  AGENT_WS_PROFILE_ID=$(echo "$RESULT" | jq -r '.profileId // empty')
  pt_post /sessions "$(jq -nc --arg profileId "$AGENT_WS_PROFILE_ID" '{agentId:"e2e-websocket-agent",profileId:$profileId,label:"revocation",grants:["media","browse"]}')"
  assert_ok "create task-owned media-granted agent session"
  [ "$HTTP_STATUS" = "200" ] || [ "$HTTP_STATUS" = "201" ] || return
  AGENT_WS_SESSION=$(echo "$RESULT" | jq -r '.id // empty')
  local token status bytes started elapsed exit_code new_status new_body
  token=$(echo "$RESULT" | jq -r '.sessionToken // empty')
  if [ -z "$AGENT_WS_SESSION" ] || [ -z "$token" ]; then
    fail_assert "agent WebSocket session ID or credential missing"
    return
  fi
  AGENT_WS_HEADERS=$(mktemp); AGENT_WS_BODY=$(mktemp)
  : > "$AGENT_WS_HEADERS"; : > "$AGENT_WS_BODY"
  started=$(date +%s)
  e2e_curl --token "" -sS --http1.1 --max-time 28 -H "Authorization: Session ${token}" -H "Connection: Upgrade" -H "Upgrade: websocket" -H "Sec-WebSocket-Version: 13" -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" -D "$AGENT_WS_HEADERS" -o "$AGENT_WS_BODY" "${E2E_SERVER}/screencast?tabId=${AGENT_WS_TAB}&fps=5&quality=20&maxWidth=160" >/dev/null 2>/dev/null &
  AGENT_WS_PID=$!
  status=""; bytes=0
  for _ in $(seq 1 40); do
    status=$(grep '^HTTP/' "$AGENT_WS_HEADERS" | tail -1 | awk '{print $2}')
    [ -n "$status" ] && break
    sleep 0.2
  done
  for _ in $(seq 1 40); do
    bytes=$(wc -c < "$AGENT_WS_BODY" | tr -d '[:space:]')
    [ "$bytes" -gt 0 ] && break
    sleep 0.2
  done
  if [ "$status" != "101" ] || [ "$bytes" -le 0 ] || ! kill -0 "$AGENT_WS_PID" 2>/dev/null; then
    fail_assert "agent WebSocket did not deliver frames while active: HTTP $status bytes=$bytes"
    return
  fi
  pass_assert "media-granted agent WebSocket upgraded to 101 and delivered $bytes bytes"
  pt_post "/sessions/${AGENT_WS_SESSION}/revoke" '{}'
  assert_http_status 200 "revoke task-owned agent session while WebSocket is active"
  [ "$HTTP_STATUS" = "200" ] || return
  wait "$AGENT_WS_PID" 2>/dev/null
  exit_code=$?
  AGENT_WS_PID=""
  elapsed=$(( $(date +%s) - started ))
  if [ "$elapsed" -lt 28 ] && { [ "$exit_code" -eq 0 ] || [ "$exit_code" -eq 18 ]; }; then
    pass_assert "agent WebSocket ended after revocation before 28s client timeout (curl=$exit_code elapsed=${elapsed}s)"
  else
    fail_assert "agent WebSocket remained open after revocation: curl=$exit_code elapsed=${elapsed}s"
  fi
  new_status=$(e2e_curl --token "" -s -o "$AGENT_WS_HEADERS" -w "%{http_code}" -H "Authorization: Session ${token}" "${E2E_SERVER}/sessions/me")
  new_body=$(cat "$AGENT_WS_HEADERS")
  if [ "$new_status" = "401" ] && echo "$new_body" | jq -e '.code == "bad_session"' >/dev/null 2>&1; then
    pass_assert "revoked WebSocket agent credential rejects new request with 401 bad_session"
  else
    fail_assert "revoked WebSocket credential accepted: HTTP $new_status"
  fi
}
with_server "${E2E_FULL_SERVER:-$E2E_SERVER}" agent_ws_checks
with_server "${E2E_FULL_SERVER:-$E2E_SERVER}" agent_ws_cleanup
end_test

# Natural lifetime expiry must end the direct root WebSocket without revocation
# or any request that could extend the agent session while it streams.
natural_ws_cleanup() {
  if [ -n "${NAT_WS_PID:-}" ]; then
    if kill -0 "$NAT_WS_PID" 2>/dev/null; then kill "$NAT_WS_PID" 2>/dev/null || true; fi
    wait "$NAT_WS_PID" 2>/dev/null || true
    NAT_WS_PID=""
  fi
  [ -z "${NAT_WS_HEADERS:-}" ] || rm -f "$NAT_WS_HEADERS"
  [ -z "${NAT_WS_BODY:-}" ] || rm -f "$NAT_WS_BODY"
  NAT_WS_HEADERS=""; NAT_WS_BODY=""
}

natural_ws_checks() {
  local original status token expires bytes started elapsed exit_code new_status new_body idle_case="${1:-0}" short_config
  pt_get /api/config
  assert_ok "read original full-server agent lifetime before WebSocket expiry"
  [ "$HTTP_STATUS" = "200" ] || return
  original=$(echo "$RESULT" | jq -r '.config.sessions.agent.maxLifetimeSec // "null"')
  if ! [[ "$original" =~ ^(null|[1-9][0-9]*)$ ]]; then
    fail_assert "cannot safely restore full-server agent lifetime: $original"
    return
  fi
  EXPIRY_PREVIOUS_MAX="$original"
  if [ "$idle_case" = "1" ]; then
    EXPIRY_PREVIOUS_IDLE=$(echo "$RESULT" | jq -r '.config.sessions.agent.idleTimeoutSec // "null"')
    if ! [[ "$EXPIRY_PREVIOUS_IDLE" =~ ^(null|[1-9][0-9]*)$ ]]; then
      fail_assert "cannot safely restore full-server agent idle timeout: $EXPIRY_PREVIOUS_IDLE"
      return
    fi
  fi
  pt_post /navigate "$(jq -nc --arg url "${FIXTURES_URL}/buttons.html" '{url:$url}')"
  assert_ok "open task-owned full-server tab for natural WebSocket expiry"
  [ "$HTTP_STATUS" = "200" ] || return
  EXPIRY_TAB_ID=$(get_tab_id)
  if [ -z "$EXPIRY_TAB_ID" ] || [ "$EXPIRY_TAB_ID" = "null" ]; then
    EXPIRY_TAB_ID=""
    fail_assert "natural WebSocket expiry task-owned tab ID missing"
    return
  fi
  EXPIRY_CONFIG_CHANGED=1
  if [ "$idle_case" = "1" ]; then
    EXPIRY_IDLE_CONFIG_CHANGED=1
    short_config='{"sessions":{"agent":{"idleTimeoutSec":4,"maxLifetimeSec":60}}}'
  else
    short_config='{"sessions":{"agent":{"maxLifetimeSec":4}}}'
  fi
  status=$(e2e_curl -s -o /dev/null -w "%{http_code}" -X PUT -H "Content-Type: application/json" -d "$short_config" "${E2E_SERVER}/api/config")
  if [ "$status" != "200" ]; then
    fail_assert "apply short full-server agent expiry settings: HTTP $status"
    return
  fi
  pt_get /instances/tabs?fresh=1
  EXPIRY_INSTANCE_ID=$(echo "$RESULT" | jq -r --arg tab "$EXPIRY_TAB_ID" '.[] | select(.id == $tab or .tabId == $tab) | .instanceId // empty' | head -n 1)
  pt_get "/instances/${EXPIRY_INSTANCE_ID}"
  EXPIRY_PROFILE_ID=$(echo "$RESULT" | jq -r '.profileId // empty')
  pt_post /sessions "$(jq -nc --arg profileId "$EXPIRY_PROFILE_ID" '{agentId:"e2e-natural-websocket-agent",profileId:$profileId,label:"natural-websocket-expiry",grants:["media","browse"]}')"
  assert_ok "create task-owned media-granted agent session for natural expiry"
  [ "$HTTP_STATUS" = "200" ] || [ "$HTTP_STATUS" = "201" ] || return
  EXPIRY_SESSION_ID=$(echo "$RESULT" | jq -r '.id // empty')
  token=$(echo "$RESULT" | jq -r '.sessionToken // empty')
  expires=$(echo "$RESULT" | jq -r '.expiresAt // empty')
  if [ -z "$EXPIRY_SESSION_ID" ] || [ -z "$token" ] || [ -z "$expires" ]; then
    fail_assert "natural WebSocket expiry agent session lacks ID, token or expiry"
    return
  fi
  NAT_WS_HEADERS=$(mktemp); NAT_WS_BODY=$(mktemp)
  : > "$NAT_WS_HEADERS"; : > "$NAT_WS_BODY"
  started=$(date +%s)
  e2e_curl --token "" -sS --http1.1 --max-time 28 -H "Authorization: Session ${token}" -H "Connection: Upgrade" -H "Upgrade: websocket" -H "Sec-WebSocket-Version: 13" -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" -D "$NAT_WS_HEADERS" -o "$NAT_WS_BODY" "${E2E_SERVER}/screencast?tabId=${EXPIRY_TAB_ID}&fps=5&quality=20&maxWidth=160" >/dev/null 2>/dev/null &
  NAT_WS_PID=$!
  status=""; bytes=0
  for _ in $(seq 1 40); do
    status=$(grep '^HTTP/' "$NAT_WS_HEADERS" | tail -1 | awk '{print $2}')
    [ -n "$status" ] && break
    sleep 0.2
  done
  for _ in $(seq 1 40); do
    bytes=$(wc -c < "$NAT_WS_BODY" | tr -d '[:space:]')
    [ "$bytes" -gt 0 ] && break
    sleep 0.2
  done
  if [ "$status" != "101" ] || [ "$bytes" -le 0 ] || ! kill -0 "$NAT_WS_PID" 2>/dev/null; then
    fail_assert "natural-expiry WebSocket did not deliver frames while active: HTTP $status bytes=$bytes"
    return
  fi
  pass_assert "natural-expiry agent WebSocket upgraded to 101 and delivered $bytes bytes"
  wait "$NAT_WS_PID" 2>/dev/null
  exit_code=$?
  NAT_WS_PID=""
  elapsed=$(( $(date +%s) - started ))
  if [ "$elapsed" -lt 28 ] && { [ "$exit_code" -eq 0 ] || [ "$exit_code" -eq 18 ]; }; then
    pass_assert "natural agent expiry closed direct WebSocket before 28s client timeout (curl=$exit_code elapsed=${elapsed}s)"
  else
    fail_assert "natural agent expiry did not close direct WebSocket: curl=$exit_code elapsed=${elapsed}s"
  fi
  new_status=$(e2e_curl --token "" -s -o "$NAT_WS_HEADERS" -w "%{http_code}" -H "Authorization: Session ${token}" "${E2E_SERVER}/sessions/me")
  new_body=$(cat "$NAT_WS_HEADERS")
  if [ "$new_status" = "401" ] && echo "$new_body" | jq -e '.code == "bad_session"' >/dev/null 2>&1; then
    pass_assert "naturally expired WebSocket agent credential rejects /sessions/me with 401 bad_session"
  else
    fail_assert "naturally expired WebSocket credential accepted: HTTP $new_status body=$new_body"
  fi
  if [ "$idle_case" = "1" ]; then
    elapsed=$(( $(date +%s) - started ))
    if [ "$new_status" = "401" ] && [ "$elapsed" -lt 60 ]; then
      pass_assert "idle revalidation rejected agent before 60s absolute lifetime (elapsed=${elapsed}s)"
    else
      fail_assert "idle revalidation not proven before absolute lifetime: HTTP $new_status elapsed=${elapsed}s"
    fi
  fi
}
start_test "auth: agent session naturally expires during direct screencast websocket"
NAT_WS_ACTIVE=1; NAT_WS_PID=""; NAT_WS_HEADERS=""; NAT_WS_BODY=""
EXPIRY_CONFIG_CHANGED=0; EXPIRY_IDLE_CONFIG_CHANGED=0; EXPIRY_SESSION_ID=""; EXPIRY_TAB_ID=""; EXPIRY_PID=""
with_server "${E2E_FULL_SERVER:-$E2E_SERVER}" natural_ws_checks
natural_ws_cleanup
with_server "${E2E_FULL_SERVER:-$E2E_SERVER}" expiry_cleanup
end_test

start_test "auth: agent idle-revalidation closes active direct screencast websocket"
NAT_WS_ACTIVE=1; NAT_WS_PID=""; NAT_WS_HEADERS=""; NAT_WS_BODY=""
EXPIRY_CONFIG_CHANGED=0; EXPIRY_IDLE_CONFIG_CHANGED=0; EXPIRY_SESSION_ID=""; EXPIRY_TAB_ID=""; EXPIRY_PID=""
if declare -F natural_ws_checks >/dev/null 2>&1; then
  with_server "${E2E_FULL_SERVER:-$E2E_SERVER}" natural_ws_checks 1
else
  fail_assert "natural WebSocket idle-revalidation helper is unavailable"
fi
natural_ws_cleanup
with_server "${E2E_FULL_SERVER:-$E2E_SERVER}" expiry_cleanup
end_test

start_test "auth: forwarded proxy headers ignored by default"

# Login with real origin to get a valid session cookie
auth_reset_session
auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}" -H "Origin: ${E2E_SERVER}"
assert_http_status 200 "login succeeds with real origin"
assert_session_cookie_present "session cookie set"

# Session works with real origin
auth_get /health -H "Origin: ${E2E_SERVER}"
assert_http_status 200 "health ok with real origin"

# Forwarded headers should NOT override — request still uses real host
auth_get /health -H "Origin: https://proxy.example.com" -H "X-Forwarded-Proto: https" -H "X-Forwarded-Host: proxy.example.com"
assert_http_status 403 "forwarded headers ignored when trustProxyHeaders is off"

end_test

# ─────────────────────────────────────────────────────────────────
start_test "auth: forwarded proxy headers trusted when enabled"

# Enable trustProxyHeaders via bearer token (bypasses origin checks)
RESULT=$(e2e_curl -s -w "\n%{http_code}" -X PUT "${E2E_SERVER}/api/config" \
  -H "Content-Type: application/json" \
  -d '{"server":{"trustProxyHeaders":true}}')
HTTP_STATUS=$(echo "$RESULT" | tail -n 1)
RESULT=$(echo "$RESULT" | head -n -1)
assert_http_status 200 "enable trustProxyHeaders"

# Now login with forwarded origin
auth_reset_session
auth_post_json /api/auth/login "{\"token\":\"${E2E_SERVER_TOKEN}\"}" \
  -H "Origin: https://proxy.example.com" \
  -H "X-Forwarded-Proto: https" \
  -H "X-Forwarded-Host: proxy.example.com"
assert_http_status 200 "login succeeds with forwarded origin"
assert_session_cookie_present "session cookie set via proxy"

# Session requests work with forwarded headers
auth_get /health \
  -H "Origin: https://proxy.example.com" \
  -H "X-Forwarded-Proto: https" \
  -H "X-Forwarded-Host: proxy.example.com"
assert_http_status 200 "health ok with forwarded proxy headers"

# Disable trustProxyHeaders again
RESULT=$(e2e_curl -s -w "\n%{http_code}" -X PUT "${E2E_SERVER}/api/config" \
  -H "Content-Type: application/json" \
  -d '{"server":{"trustProxyHeaders":false}}')
HTTP_STATUS=$(echo "$RESULT" | tail -n 1)
RESULT=$(echo "$RESULT" | head -n -1)
assert_http_status 200 "disable trustProxyHeaders"

end_test

# ─────────────────────────────────────────────────────────────────
# Keep this rate-limit scenario last in the file.
#
# It intentionally exhausts the shared login-attempt bucket for the runner's
# client IP. auth_reset_session only clears cookies and headers; it does not
# reset the server-side login limiter. Moving this block earlier will cause
# subsequent auth/login scenarios from the same runner container to fail with
# 429 before they exercise their intended assertions.
start_test "auth: login attempts are rate limited"

auth_reset_session

for attempt in $(seq 1 10); do
  auth_post_json /api/auth/login '{"token":"wrong-token"}'
  assert_http_status 401 "bad login attempt ${attempt}"
  assert_contains "$RESULT" "bad_token" "bad token rejected on attempt ${attempt}"
done

auth_post_json /api/auth/login '{"token":"wrong-token"}'
assert_http_status 429 "rate limit triggers after repeated failures"
assert_contains "$RESULT" "login_rate_limited" "rate limit error code returned"
assert_json_exists "$RESULT" ".details.retryAfterSec" "retry-after details returned"
assert_auth_header_contains "Retry-After: " "retry-after header returned"

end_test
