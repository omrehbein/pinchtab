GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/api.sh"
start_test "managed instance upstream redirects preserve status and refuse unregistered target"
BACKEND_URL="http://proxy-redirect-backend:80"
BACKEND_HEALTH=$(e2e_curl -sS -o /dev/null -w "%{http_code}" "$BACKEND_URL/health")
if [ "$BACKEND_HEALTH" = "200" ]; then pass_assert "controlled backend healthy"; else fail_assert "controlled backend health $BACKEND_HEALTH"; fi
pt_post /instances/attach-bridge "$(jq -nc --arg name proxy-redirect-e2e --arg baseUrl "$BACKEND_URL" '{name:$name,baseUrl:$baseUrl}')"
assert_http_status "201" "attach controlled upstream"
PROXY_ID=$(echo "$RESULT" | jq -r '.id // empty')
if [ -n "$PROXY_ID" ]; then pass_assert "synthetic attached bridge has ID"; else fail_assert "missing attached bridge ID"; fi
# The backend writes destination requests to a dedicated log exposed under /results.
SENTINEL_LOG=/results/proxy-redirect-reached.log
SENTINEL_STATUS=$(e2e_curl -sS -o /dev/null -w "%{http_code}" "$BACKEND_URL/proxy-redirect-reached")
if [ "$SENTINEL_STATUS" = "418" ] && [ -f "$SENTINEL_LOG" ]; then pass_assert "redirect destination log sentinel observable"; else fail_assert "redirect destination sentinel unavailable: $SENTINEL_STATUS"; fi
BEFORE_HITS=$(grep -c 'proxy-redirect-reached' "$SENTINEL_LOG" 2>/dev/null || true)
BEFORE_HITS=${BEFORE_HITS:-0}
SAME_HEADERS=$(mktemp)
e2e_curl -sS -D "$SAME_HEADERS" -o /dev/null "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=same"
SAME_STATUS=$(head -1 "$SAME_HEADERS" | grep -Eo 'HTTP/[0-9.]+ [0-9]+' | head -1)
SAME_LOCATION=$(grep -i '^location:' "$SAME_HEADERS" | cut -d ' ' -f 2 | head -1 | tr -d '\r')
if [[ "$SAME_STATUS" == *"302"* ]] && [ "$SAME_LOCATION" = "${BACKEND_URL}/proxy-redirect-reached" ]; then pass_assert "same-origin upstream 302 and Location preserved"; else fail_assert "same-origin 302 mismatch: $SAME_STATUS $SAME_LOCATION"; fi
FORBIDDEN_HEADERS=$(mktemp)
e2e_curl -sS -D "$FORBIDDEN_HEADERS" -o /dev/null "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=forbidden"
FORBIDDEN_STATUS=$(head -1 "$FORBIDDEN_HEADERS" | grep -Eo 'HTTP/[0-9.]+ [0-9]+' | head -1)
FORBIDDEN_LOCATION=$(grep -i '^location:' "$FORBIDDEN_HEADERS" | cut -d ' ' -f 2 | head -1 | tr -d '\r')
if [[ "$FORBIDDEN_STATUS" == *"302"* ]] && [ "$FORBIDDEN_LOCATION" = "http://proxy-forbidden-backend/proxy-redirect-reached" ]; then pass_assert "disallowed-host upstream 302 and Location preserved without following"; else fail_assert "disallowed-host 302 mismatch: $FORBIDDEN_STATUS $FORBIDDEN_LOCATION"; fi
AFTER_HITS=$(grep -c 'proxy-redirect-reached' "$SENTINEL_LOG" 2>/dev/null || true)
AFTER_HITS=${AFTER_HITS:-0}
if [ "$BEFORE_HITS" = "$AFTER_HITS" ]; then pass_assert "neither upstream redirect destination contacted by gateway"; else fail_assert "unexpected redirect follow-up count: $BEFORE_HITS to $AFTER_HITS"; fi
pt_get "/instances/not-a-registered-instance/metrics?case=same"
assert_http_status "404" "unknown direct instance target rejected"
# A forbidden target host is not a registered managed instance, and must never be contacted.
FORBIDDEN_TARGET_STATUS=$(e2e_curl -sS -o /dev/null -w "%{http_code}" "${E2E_SERVER}/instances/pivot-target/metrics?case=forbidden")
if [ "$FORBIDDEN_TARGET_STATUS" = "404" ]; then pass_assert "unregistered forbidden target refused at gateway"; else fail_assert "unregistered forbidden target status $FORBIDDEN_TARGET_STATUS"; fi
rm -f "$SAME_HEADERS" "$FORBIDDEN_HEADERS"
end_test
