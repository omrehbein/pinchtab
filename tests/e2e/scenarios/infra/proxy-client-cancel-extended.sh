GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/api.sh"
start_test "managed HTTP client cancellation closes upstream before finite budget"
BACKEND_URL="http://proxy-redirect-backend:80"
pt_post /instances/attach-bridge "$(jq -nc --arg name proxy-cancel-e2e --arg baseUrl "$BACKEND_URL" '{name:$name,baseUrl:$baseUrl}')"
assert_http_status "201" "attach controlled slow backend"
PROXY_ID=$(echo "$RESULT" | jq -r '.id // empty')
# An attached bridge with no token must not receive the orchestrator credential.
NO_TOKEN_BODY=$(mktemp)
NO_TOKEN_STATUS=$(e2e_curl -sS -o "$NO_TOKEN_BODY" -w "%{http_code}" "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=echo" -H "Cookie: client=forbidden" -H "X-Forwarded-For: 192.0.2.3" -H "X-PinchTab-Agent-Id: forged-agent" -H "X-PinchTab-Proxy-Authorization: Bearer forged-client" -H "X-Request-Id: proxy-no-token-e2e")
if [ "$NO_TOKEN_STATUS" = "200" ] && jq -e '.authorization == "" and .proxyAuthorization == "" and .cookie == "" and .forwarded == "" and .agent == "" and .requestId == "proxy-no-token-e2e"' "$NO_TOKEN_BODY" >/dev/null 2>&1; then
  pass_assert "uncredentialed attached bridge receives no global token or forged metadata and keeps outer request ID"
else
  fail_assert "empty instance token mismatch: status=$NO_TOKEN_STATUS body=$(head -c 350 "$NO_TOKEN_BODY")"
fi
rm -f "$NO_TOKEN_BODY"
UPSTREAM_LOG=/results/proxy-slow.log
SLOW_BODY=$(mktemp)
START_EPOCH=$(date +%s)
e2e_curl -sS --max-time 4 -o "$SLOW_BODY" "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=slow" >/dev/null 2>/dev/null
CURL_EXIT=$?
ELAPSED=$(( $(date +%s) - START_EPOCH ))
for _ in $(seq 1 20); do
  [ -s "$UPSTREAM_LOG" ] && break
  sleep 0.25
done
ACCESS=$(tail -1 "$UPSTREAM_LOG" 2>/dev/null || true)
if [ "$CURL_EXIT" -eq 28 ] && [ "$ELAPSED" -lt 15 ] && [[ "$ACCESS" == *"GET /metrics?case=slow"* ]] && [[ "$ACCESS" == *" 200 "* ]]; then
  pass_assert "client ended at ${ELAPSED}s and upstream logged close before 135s"
else
  fail_assert "client/upstream cancellation: curl=$CURL_EXIT elapsed=$ELAPSED backend=$ACCESS"
fi
rm -f "$SLOW_BODY"
end_test
