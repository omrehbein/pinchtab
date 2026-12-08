#!/bin/bash
# F15 source-built, same-container process restarts. Parent drives ONLY this
# Compose project; this executor has no Docker socket. No token reaches /coord.
GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
E2E_DEBUG=0
source "${GROUP_DIR}/../../helpers/api.sh"
set +x

f15_stop() { fail_assert "$1"; end_test; return 1; }
f15_request() {
  local method="$1" path="$2" credential="$3" body="${4:-}" response="${5:-$F15_RESPONSE}" status
  local -a args=(--silent --show-error --max-time 10 --output "$response" --write-out '%{http_code}' -X "$method" -H "Authorization: $credential")
  if [ -n "$body" ]; then
    args+=(-H 'Content-Type: application/json' --data "$body")
  fi
  status=$(curl "${args[@]}" "${E2E_SERVER}${path}" 2>/dev/null) || return 1
  printf '%s' "$status"
}
f15_phase() {
  local phase="$1" prior_pid="$2" marker="/coord/restart-$1" deadline nonce container pid project marker_line
  printf '%s %s %s %s\n' "$F15_NONCE" "$E2E_F15_CONTAINER_ID" "$prior_pid" "$E2E_F15_PROJECT" > "/coord/ready-$phase.tmp" || return 1
  mv "/coord/ready-$phase.tmp" "/coord/ready-$phase" || return 1
  deadline=$(($(date +%s) + 120))
  until [ -f "$marker" ]; do
    if [ "$(date +%s)" -ge "$deadline" ]; then return 1; fi
    sleep 1
  done
  # Host writes a temporary file and atomically renames it to this marker.
  marker_line=$(cat "$marker") || return 1
  [ "$(wc -l < "$marker")" -eq 1 ] || return 1
  [ "$(wc -w < "$marker")" -eq 4 ] || return 1
  [[ "$marker_line" =~ ^[0-9a-f]{32}[[:space:]][0-9a-f]{64}[[:space:]][1-9][0-9]*[[:space:]]f15[a-z0-9_-]{5,61}$ ]] || return 1
  IFS=' ' read -r nonce container pid project < "$marker" || return 1
  [ "$nonce" = "$F15_NONCE" ] && [ "$container" = "$E2E_F15_CONTAINER_ID" ] &&
    [ "$project" = "$E2E_F15_PROJECT" ] && [[ "$pid" =~ ^[1-9][0-9]*$ ]] &&
    [ "$pid" != "$prior_pid" ] && [ "$pid" != "$E2E_F15_INITIAL_PID" ] || return 1
  F15_CURRENT_PID="$pid"
}
f15_session_status() {
  f15_request GET '/sessions/me' "Session $F15_TOKEN"
}
f15_scope_status() {
  f15_request GET '/clipboard/read' "Session $F15_TOKEN"
}

start_test 'F15 token and grants persist through restart; revocation persists through second restart'
# The parent must create a fresh unique Compose project; stale markers/state
# cannot supply a false positive. The parent verifies Docker identity and PID;
# this script verifies its nonce-bound attestation, not Docker independently.
if [[ ! "${E2E_F15_PROJECT:-}" =~ ^f15[a-z0-9_-]{5,61}$ ]] ||
   [[ ! "${E2E_F15_CONTAINER_ID:-}" =~ ^[0-9a-f]{64}$ ]] ||
   [[ ! "${E2E_F15_INITIAL_PID:-}" =~ ^[1-9][0-9]*$ ]] ||
    [ ! -d /coord ] || [ -n "$(ls -A /coord)" ] ||
    [ -e /data/f15-state/sessions.json ] ||
    [ "$E2E_SERVER" != 'http://pinchtab-f15:9999' ] ||
    [ "$E2E_SERVER_TOKEN" != 'e2e-token' ]; then
  f15_stop 'fresh isolated project, coordination volume and session state required'; return 1
fi
F15_TMP=$(mktemp -d) || { f15_stop 'private response directory unavailable'; return 1; }
F15_RESPONSE="$F15_TMP/response"
scenario_cleanup() { rm -f "$F15_RESPONSE" "$F15_TMP/touch" "$F15_TMP/touch-status"; rmdir "$F15_TMP"; }
F15_NONCE=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
[[ "$F15_NONCE" =~ ^[0-9a-f]{32}$ ]] || { scenario_cleanup; f15_stop 'run nonce generation failed'; return 1; }
F15_CURRENT_PID="$E2E_F15_INITIAL_PID"

F15_PROFILE_NAME="f15-profile-$F15_NONCE"
status=$(f15_request POST /profiles "Bearer $E2E_SERVER_TOKEN" "$(jq -nc --arg name "$F15_PROFILE_NAME" '{name:$name}')") || { f15_stop 'create profile transport failed'; return 1; }
[ "$status" = 200 ] || { f15_stop "create profile expected HTTP 200, got $status"; return 1; }
F15_PROFILE_ID=$(jq -er '.id' "$F15_RESPONSE") || { f15_stop 'missing profile id'; return 1; }

status=$(f15_request POST /sessions "Bearer $E2E_SERVER_TOKEN" "$(jq -nc --arg profileId "$F15_PROFILE_ID" '{agentId:"f15-persistence",profileId:$profileId,grants:["browse"]}')") || { f15_stop 'create session transport failed'; return 1; }
[ "$status" = 201 ] || { f15_stop "create session expected HTTP 201, got $status"; return 1; }
F15_ID=$(jq -er '.id' "$F15_RESPONSE" 2>/dev/null) || { f15_stop 'missing session id'; return 1; }
F15_TOKEN=$(jq -er '.sessionToken' "$F15_RESPONSE" 2>/dev/null) || { f15_stop 'missing session token'; return 1; }
[[ "$F15_ID" =~ ^ses_[0-9a-f]{16}$ && "$F15_TOKEN" =~ ^ses_[0-9a-f]{48}$ ]] || { f15_stop 'malformed session id or token'; return 1; }
F15_CREATED_SEEN=$(jq -er --arg id "$F15_ID" '.sessions[] | select(.id == $id) | .lastSeenAt' /data/f15-state/sessions.json) || { f15_stop 'created session missing on disk'; return 1; }
F15_TOUCH_START=$(get_time_ms)
status=$(f15_session_status) || { f15_stop 'initial session transport failed'; return 1; }
[ "$status" = 200 ] && jq -e --arg id "$F15_ID" '.id == $id and .agentId == "f15-persistence" and .status == "active" and .grants == ["browse"]' "$F15_RESPONSE" >/dev/null || { f15_stop 'initial token and browse grant mismatch'; return 1; }
# /sessions/me contains the pre-Touch clone; bearer lookup observes without touching.
status=$(f15_request GET "/sessions/$F15_ID" "Bearer $E2E_SERVER_TOKEN") || { f15_stop 'first touch lookup transport failed'; return 1; }
[ "$status" = 200 ] || { f15_stop 'first touch lookup failed'; return 1; }
F15_FIRST_SEEN=$(jq -er '.lastSeenAt' "$F15_RESPONSE") || { f15_stop 'first touch timestamp missing'; return 1; }
[ "$F15_FIRST_SEEN" != "$F15_CREATED_SEEN" ] && jq -e --arg id "$F15_ID" --arg seen "$F15_FIRST_SEEN" '.sessions[] | select(.id == $id) | .lastSeenAt == $seen' /data/f15-state/sessions.json >/dev/null || { f15_stop 'first touch did not update and persist lastSeenAt'; return 1; }
F15_FIRST_SNAPSHOT=$(jq -cS . /data/f15-state/sessions.json) || { f15_stop 'first touch snapshot unreadable'; return 1; }
pass_assert 'first authenticated touch updates and persists lastSeenAt'

status=$(f15_session_status) || { f15_stop 'second touch transport failed'; return 1; }
[ "$status" = 200 ] || { f15_stop 'second touch failed'; return 1; }
status=$(f15_request GET "/sessions/$F15_ID" "Bearer $E2E_SERVER_TOKEN") || { f15_stop 'second touch lookup transport failed'; return 1; }
[ "$status" = 200 ] || { f15_stop 'second touch lookup failed'; return 1; }
F15_SECOND_SEEN=$(jq -er '.lastSeenAt' "$F15_RESPONSE") || { f15_stop 'second touch timestamp missing'; return 1; }
[ $(( $(get_time_ms) - F15_TOUCH_START )) -lt 30000 ] || { f15_stop 'second touch observation exceeded debounce window'; return 1; }
[ "$F15_SECOND_SEEN" != "$F15_FIRST_SEEN" ] && [ "$(jq -cS . /data/f15-state/sessions.json)" = "$F15_FIRST_SNAPSHOT" ] || { f15_stop 'second touch did not update memory while preserving disk snapshot'; return 1; }
pass_assert 'second touch within 30 seconds advances memory without changing persisted snapshot'

# Creating owned A is a real mutation that must flush B's debounced lastSeenAt.
status=$(f15_request POST /sessions "Bearer $E2E_SERVER_TOKEN" "$(jq -nc --arg profileId "$F15_PROFILE_ID" '{agentId:"f15-overlap-a",profileId:$profileId,grants:["browse"]}')") || { f15_stop 'create A transport failed'; return 1; }
[ "$status" = 201 ] || { f15_stop 'create A failed'; return 1; }
F15_A_ID=$(jq -er '.id' "$F15_RESPONSE") || { f15_stop 'A id missing'; return 1; }
F15_A_TOKEN=$(jq -er '.sessionToken' "$F15_RESPONSE") || { f15_stop 'A token missing'; return 1; }
[[ "$F15_A_ID" =~ ^ses_[0-9a-f]{16}$ && "$F15_A_TOKEN" =~ ^ses_[0-9a-f]{48}$ ]] && [ "$F15_A_ID" != "$F15_ID" ] || { f15_stop 'A identity invalid'; return 1; }
jq -e --arg id "$F15_ID" --arg seen "$F15_SECOND_SEEN" '.sessions[] | select(.id == $id) | .lastSeenAt == $seen' /data/f15-state/sessions.json >/dev/null || { f15_stop 'real mutation did not flush debounced lastSeenAt'; return 1; }
pass_assert "real session creation flushes another session's debounced lastSeenAt"

status=$(f15_scope_status) || { f15_stop 'initial scope transport failed'; return 1; }
[ "$status" = 403 ] && jq -e '.code == "session_scope_forbidden"' "$F15_RESPONSE" >/dev/null || { f15_stop 'initial browse-only scope failed to deny clipboard'; return 1; }
status=$(f15_request GET /tabs "Session $F15_TOKEN") || { f15_stop 'initial browse transport failed'; return 1; }
[ "$status" = 200 ] || { f15_stop "browse grant expected HTTP 200, got $status"; return 1; }
pass_assert 'one token authenticates and browse-only grant denies clipboard before restart'

# A freshly written snapshot is the real persisted input; no mock store.
[ -s /data/f15-state/sessions.json ] && jq -e --arg id "$F15_ID" '.sessions[] | select(.id == $id and .status == "active" and .grants == ["browse"] and (.tokenHash | length == 64))' /data/f15-state/sessions.json >/dev/null || { f15_stop 'persisted scoped session missing before restart'; return 1; }
if grep -Fq "$F15_TOKEN" /data/f15-state/sessions.json; then f15_stop 'plaintext session token leaked into persisted state'; return 1; fi
f15_phase 1 "$F15_CURRENT_PID" || { f15_stop 'first verified same-container restart marker missing, stale or invalid'; return 1; }
status=$(f15_session_status) || { f15_stop 'first restart session transport failed'; return 1; }
[ "$status" = 200 ] && jq -e --arg id "$F15_ID" '.id == $id and .agentId == "f15-persistence" and .status == "active" and .grants == ["browse"]' "$F15_RESPONSE" >/dev/null || { f15_stop 'same token, id and grants did not survive first restart'; return 1; }
status=$(f15_scope_status) || { f15_stop 'first restart scope transport failed'; return 1; }
[ "$status" = 403 ] && jq -e '.code == "session_scope_forbidden"' "$F15_RESPONSE" >/dev/null || { f15_stop 'grant scope widened after first restart'; return 1; }
status=$(f15_request GET /tabs "Session $F15_TOKEN") || { f15_stop 'first restart browse transport failed'; return 1; }
[ "$status" = 200 ] || { f15_stop "browse grant expected HTTP 200 after restart, got $status"; return 1; }
pass_assert 'same token, id and restricted grants survive verified first process restart'

# Let the store-wide touch debounce expire without another authenticated touch.
F15_A_BEFORE=$(jq -er --arg id "$F15_A_ID" '.sessions[] | select(.id == $id) | .lastSeenAt' /data/f15-state/sessions.json) || { f15_stop 'A baseline missing'; return 1; }
sleep 31
# Bounded overlapping requests, not deterministic stale-writer ordering: HTTP
# cannot force saveSeq/saveMu acquisition order or the writtenSeq skip branch.
f15_request GET /sessions/me "Session $F15_A_TOKEN" '' "$F15_TMP/touch" > "$F15_TMP/touch-status" &
F15_TOUCH_PID=$!
F15_REVOKE_OK=1
status=$(f15_request POST "/sessions/$F15_ID/revoke" "Bearer $E2E_SERVER_TOKEN") || F15_REVOKE_OK=0
F15_TOUCH_OK=1
wait "$F15_TOUCH_PID" || F15_TOUCH_OK=0
# Capture disk before ANY later request/mutation can flush over a rollback.
F15_OVERLAP_SNAPSHOT=$(jq -cS . /data/f15-state/sessions.json) || { f15_stop 'overlap snapshot unreadable'; return 1; }
[ "$F15_REVOKE_OK" = 1 ] && [ "$status" = 200 ] || { f15_stop 'overlapping B revoke failed'; return 1; }
[ "$F15_TOUCH_OK" = 1 ] && [ "$(cat "$F15_TMP/touch-status")" = 200 ] && jq -e --arg id "$F15_A_ID" '.id == $id and .status == "active" and .grants == ["browse"]' "$F15_TMP/touch" >/dev/null || { f15_stop 'overlapping A touch failed'; return 1; }
jq -e --arg a "$F15_A_ID" --arg b "$F15_ID" --arg before "$F15_A_BEFORE" '
  ([.sessions[] | select(.id == $a and .status == "active" and .grants == ["browse"] and .lastSeenAt != $before)] | length) == 1 and
  ([.sessions[] | select(.id == $b and .status == "revoked")] | length) == 1
' <<< "$F15_OVERLAP_SNAPSHOT" >/dev/null || { f15_stop 'immediate overlap snapshot lost A touch or B revocation'; return 1; }
status=$(f15_request GET "/sessions/$F15_A_ID" "Bearer $E2E_SERVER_TOKEN") || { f15_stop 'A non-touching lookup transport failed'; return 1; }
[ "$status" = 200 ] || { f15_stop 'A non-touching lookup failed'; return 1; }
F15_A_SEEN=$(jq -er '.lastSeenAt' "$F15_RESPONSE") || { f15_stop 'A live timestamp missing'; return 1; }
jq -e --arg id "$F15_A_ID" --arg seen "$F15_A_SEEN" '.sessions[] | select(.id == $id) | .lastSeenAt == $seen' <<< "$F15_OVERLAP_SNAPSHOT" >/dev/null || { f15_stop 'captured disk timestamp differs from A live state'; return 1; }
pass_assert 'bounded A touch and B revoke overlap preserves both changes on disk before any later mutation'
status=$(f15_session_status) || { f15_stop 'revoked session transport failed'; return 1; }
[ "$status" = 401 ] && jq -e '.code == "bad_session"' "$F15_RESPONSE" >/dev/null || { f15_stop "revoked token expected bad_session HTTP 401 before second restart, got $status"; return 1; }
[ -s /data/f15-state/sessions.json ] && jq -e --arg id "$F15_ID" '.sessions[] | select(.id == $id and .status == "revoked")' /data/f15-state/sessions.json >/dev/null || { f15_stop 'revocation was not persisted before second restart'; return 1; }
pass_assert 'revocation immediately denies token and is persisted'

f15_phase 2 "$F15_CURRENT_PID" || { f15_stop 'second verified same-container restart marker missing, stale or invalid'; return 1; }
status=$(f15_session_status) || { f15_stop 'second restart revoked session transport failed'; return 1; }
[ "$status" = 401 ] && jq -e '.code == "bad_session"' "$F15_RESPONSE" >/dev/null || { f15_stop "revoked token expected bad_session HTTP 401 after second restart, got $status"; return 1; }
status=$(f15_request GET "/sessions/$F15_ID" "Bearer $E2E_SERVER_TOKEN") || { f15_stop 'admin revocation lookup transport failed'; return 1; }
[ "$status" = 404 ] && jq -e '.code == "session_not_found"' "$F15_RESPONSE" >/dev/null || { f15_stop 'revoked record unexpectedly active after second restart'; return 1; }
pass_assert 'revoked token remains denied after verified second process restart'
status=$(f15_request GET /sessions/me "Session $F15_A_TOKEN") || { f15_stop 'second restart A transport failed'; return 1; }
[ "$status" = 200 ] && jq -e --arg id "$F15_A_ID" --arg seen "$F15_A_SEEN" '.id == $id and .agentId == "f15-overlap-a" and .status == "active" and .grants == ["browse"] and .lastSeenAt == $seen' "$F15_RESPONSE" >/dev/null || { f15_stop 'A token, grants or persisted touch did not survive second restart'; return 1; }
pass_assert 'after second restart A authenticates with persisted lastSeenAt while B remains revoked'
end_test
