GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/api.sh"

scenario_cleanup() {
  local file
  for file in "${TOKEN_ECHO_BODY:-}" "${TOKEN_PRIVATE_HEADERS:-}" "${TOKEN_PRIVATE_BODY:-}" "${TOKEN_FALLBACK_BODY:-}"; do
    [ -z "$file" ] || rm -f "$file"
  done
}

start_test "front-door and selected-instance credentials remain separate"
BACKEND_URL="http://proxy-fidelity-backend:80"
SELECTED_TOKEN="e2e-selected-instance-token"
FRONT_DOOR_TOKEN="${E2E_SERVER_TOKEN:-}"
if [ -n "$FRONT_DOOR_TOKEN" ] && [ "$FRONT_DOOR_TOKEN" != "$SELECTED_TOKEN" ]; then
  pass_assert "front-door and selected-instance tokens are distinct"
else
  fail_assert "front-door token missing or equal to selected-instance token"
fi

pt_post /instances/attach-bridge "$(jq -nc --arg name simplification-distinct-tokens-e2e --arg baseUrl "$BACKEND_URL" --arg token "$SELECTED_TOKEN" '{name:$name,baseUrl:$baseUrl,token:$token}')"
assert_http_status "201" "attach selected-token controlled backend"
SELECTED_ID=$(echo "$RESULT" | jq -r '.id // empty')
if [ -n "$SELECTED_ID" ]; then
  TOKEN_ECHO_BODY=$(mktemp)
  TOKEN_ECHO_STATUS=$(e2e_curl -sS -o "$TOKEN_ECHO_BODY" -w '%{http_code}' "${E2E_SERVER}/instances/${SELECTED_ID}/metrics?case=echo" -H 'X-Request-Id: simplification-distinct-tokens-e2e' -H 'Cookie: forged-client-cookie' -H 'X-Forwarded-For: 192.0.2.55' -H 'X-PinchTab-Agent-Id: forged-agent' -H 'X-PinchTab-Internal-Token: forged-internal-token' -H 'X-PinchTab-Instance-Id: forged-instance' -H 'X-PinchTab-Proxy-Authorization: Bearer forged-proxy-token')
  if [ "$TOKEN_ECHO_STATUS" = "200" ] && jq -e --arg selected "Bearer $SELECTED_TOKEN" --arg front "Bearer $FRONT_DOOR_TOKEN" --arg id "$SELECTED_ID" '.authorization == $selected and .authorization != $front and .proxyAuthorization == "" and .cookie == "" and .forwarded == "" and .agent == "" and .internalToken == "" and .instanceId == $id and .requestId == "simplification-distinct-tokens-e2e"' "$TOKEN_ECHO_BODY" >/dev/null 2>&1; then
    pass_assert "selected instance receives only its credential and trusted instance metadata"
  else
    fail_assert "selected instance credential or forged metadata boundary mismatch: HTTP $TOKEN_ECHO_STATUS"
  fi

  TOKEN_PRIVATE_HEADERS=$(mktemp)
  TOKEN_PRIVATE_BODY=$(mktemp)
  TOKEN_PRIVATE_STATUS=$(e2e_curl -sS -D "$TOKEN_PRIVATE_HEADERS" -o "$TOKEN_PRIVATE_BODY" -w '%{http_code}' "${E2E_SERVER}/instances/${SELECTED_ID}/metrics?case=private-response")
  if [ "$TOKEN_PRIVATE_STATUS" = "200" ] && jq -e '.status == "ok"' "$TOKEN_PRIVATE_BODY" >/dev/null 2>&1 && ! grep -Eiq '^x-pinchtab-internal-token:' "$TOKEN_PRIVATE_HEADERS" && ! grep -Fq 'controlled-response-private-marker' "$TOKEN_PRIVATE_BODY" && ! grep -Fq "$SELECTED_TOKEN" "$TOKEN_PRIVATE_HEADERS" "$TOKEN_PRIVATE_BODY" && ! grep -Fq "$FRONT_DOOR_TOKEN" "$TOKEN_PRIVATE_HEADERS" "$TOKEN_PRIVATE_BODY"; then
    pass_assert "private upstream marker and both credentials absent from public response"
  else
    fail_assert "private upstream response leaked metadata or credentials: HTTP $TOKEN_PRIVATE_STATUS"
  fi
else
  fail_assert "selected-token controlled backend returned no instance ID"
fi

# An attached bridge with no token has no instance credential: never substitute the front-door token.
pt_post /instances/attach-bridge "$(jq -nc --arg name simplification-no-instance-token-e2e --arg baseUrl "$BACKEND_URL" '{name:$name,baseUrl:$baseUrl}')"
assert_http_status "201" "attach controlled backend without instance token"
NO_TOKEN_ID=$(echo "$RESULT" | jq -r '.id // empty')
if [ -n "$NO_TOKEN_ID" ]; then
  TOKEN_FALLBACK_BODY=$(mktemp)
  TOKEN_FALLBACK_STATUS=$(e2e_curl -sS -o "$TOKEN_FALLBACK_BODY" -w '%{http_code}' "${E2E_SERVER}/instances/${NO_TOKEN_ID}/metrics?case=echo" -H 'X-PinchTab-Internal-Token: forged-internal-token' -H 'X-PinchTab-Instance-Id: forged-instance')
  if [ "$TOKEN_FALLBACK_STATUS" = "200" ] && jq -e --arg id "$NO_TOKEN_ID" '.authorization == "" and .internalToken == "" and .instanceId == $id' "$TOKEN_FALLBACK_BODY" >/dev/null 2>&1; then
    pass_assert "attached no-token instance receives no front-door fallback credential"
  else
    fail_assert "attached no-token instance received a credential or forged metadata: HTTP $TOKEN_FALLBACK_STATUS"
  fi
else
  fail_assert "no-token controlled backend returned no instance ID"
fi

scenario_cleanup
end_test
