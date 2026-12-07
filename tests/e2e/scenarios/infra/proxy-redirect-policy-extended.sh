GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/api.sh"
scenario_cleanup() {
  local file
  for file in "${FIDELITY_HEADERS:-}" "${FIDELITY_BODY:-}" "${PRIVATE_HEADERS:-}" "${PRIVATE_BODY:-}" "${PRIVATE_UPSTREAM_HEADERS:-}" "${BUSINESS_HEADERS:-}" "${BUSINESS_BODY:-}" "${REFUSAL_HEADERS:-}" "${REFUSAL_BODY:-}" "${BINARY_POST_SOURCE:-}" "${BINARY_POST_ACTUAL:-}" "${INTERRUPTED_POST_OUTPUT:-}" "${RESPONSE_BODY:-}" "${RESPONSE_HEADERS:-}" "${BINARY_BODY:-}" "${BINARY_HEADERS:-}" "${UNKNOWN_BODY:-}" "${UNKNOWN_HEADERS:-}" "${UPSTREAM_HEADERS:-}" "${TRUNCATED_UPSTREAM_BODY:-}" "${TRUNCATED_UPSTREAM_HEADERS:-}" "${TRUNCATED_GATEWAY_HEADERS:-}" "${TRUNCATED_GATEWAY_BODY:-}" "${SAME_HEADERS:-}" "${FORBIDDEN_HEADERS:-}" "${SAME_ORIGIN_BODY:-}"; do
    [ -z "$file" ] || rm -f "$file"
  done
}
start_test "managed instance upstream redirects preserve status and refuse unregistered target"
BACKEND_URL="http://proxy-fidelity-backend:80"
BACKEND_HEALTH=$(e2e_curl -sS -o /dev/null -w "%{http_code}" "$BACKEND_URL/health")
if [ "$BACKEND_HEALTH" = "200" ]; then pass_assert "controlled backend healthy"; else fail_assert "controlled backend health $BACKEND_HEALTH"; fi
pt_post /instances/attach-bridge "$(jq -nc --arg name proxy-redirect-e2e --arg baseUrl "$BACKEND_URL" --arg token e2e-upstream-token '{name:$name,baseUrl:$baseUrl,token:$token}')"
assert_http_status "201" "attach controlled upstream"
PROXY_ID=$(echo "$RESULT" | jq -r '.id // empty')
if [ -n "$PROXY_ID" ]; then pass_assert "synthetic attached bridge has ID"; else fail_assert "missing attached bridge ID"; fi
# F02/F04: prove the selected upstream sees one final query and only its own authority.
FIDELITY_HEADERS=$(mktemp)
FIDELITY_BODY=$(mktemp)
FIDELITY_LOG=/results/proxy-fidelity.log
BEFORE_FIDELITY=$(wc -l < "$FIDELITY_LOG" 2>/dev/null || echo 0)
e2e_curl -sS --path-as-is --get --data-urlencode "k=a b" --data-urlencode "k=two%value" -D "$FIDELITY_HEADERS" -o "$FIDELITY_BODY" "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=echo" -H "Cookie: client=forbidden" -H "X-Forwarded-For: 192.0.2.2" -H "X-PinchTab-Agent-Id: untrusted-agent" -H "X-PinchTab-Internal-Token: forged-internal-token" -H "X-PinchTab-Instance-Id: forged-instance" -H "X-PinchTab-Proxy-Authorization: Bearer forged-client" -H "X-Request-Id: proxy-fidelity-e2e"
FIDELITY_STATUS=$(head -1 "$FIDELITY_HEADERS" | awk '{print $2}')
FIDELITY_RID=$(grep -i '^x-request-id:' "$FIDELITY_HEADERS" | head -1 | awk '{print $2}' | tr -d '\r')
if [ "$FIDELITY_STATUS" = "200" ] && [ "$(grep -ic '^x-request-id:' "$FIDELITY_HEADERS")" -eq 1 ] && jq -e --arg rid "$FIDELITY_RID" --arg id "$PROXY_ID" '.method == "GET" and .uri == "/metrics?case=echo&k=a+b&k=two%25value" and .authorization == "Bearer e2e-upstream-token" and .proxyAuthorization == "" and .cookie == "" and .forwarded == "" and .agent == "" and .internalToken == "" and .instanceId == $id and .requestId == $rid and $rid == "proxy-fidelity-e2e"' "$FIDELITY_BODY" >/dev/null 2>&1; then
  pass_assert "final method/query once, distinct upstream token, filtered forged credential/metadata and correlated request ID"
else
  fail_assert "controlled upstream request mismatch: status=$FIDELITY_STATUS body=$(head -c 350 "$FIDELITY_BODY") requestId=$FIDELITY_RID"
fi
AFTER_FIDELITY=$(wc -l < "$FIDELITY_LOG" 2>/dev/null || echo 0)
if [ "$AFTER_FIDELITY" -eq $((BEFORE_FIDELITY + 1)) ]; then pass_assert "one controlled upstream request recorded"; else fail_assert "controlled upstream requests: $BEFORE_FIDELITY to $AFTER_FIDELITY"; fi
MALFORMED_STATUS=$(e2e_curl --path-as-is -sS -o /dev/null -w "%{http_code}" "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=echo&k=%ZZ")
MALFORMED_HITS=$(wc -l < "$FIDELITY_LOG" 2>/dev/null || echo 0)
if [ "$MALFORMED_STATUS" = "400" ] && [ "$MALFORMED_HITS" -eq "$AFTER_FIDELITY" ]; then pass_assert "malformed query refused before upstream side effect"; else fail_assert "malformed query status=$MALFORMED_STATUS upstream hits $AFTER_FIDELITY to $MALFORMED_HITS"; fi
rm -f "$FIDELITY_HEADERS" "$FIDELITY_BODY"

# F04: first prove the controlled upstream emits a private hop credential;
# then refuse any public response that exposes its name or marker.
PRIVATE_UPSTREAM_HEADERS=$(mktemp)
PRIVATE_HEADERS=$(mktemp)
PRIVATE_BODY=$(mktemp)
e2e_curl -sS -D "$PRIVATE_UPSTREAM_HEADERS" -o /dev/null "$BACKEND_URL/metrics?case=private-response"
e2e_curl -sS -D "$PRIVATE_HEADERS" -o "$PRIVATE_BODY" "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=private-response"
PRIVATE_STATUS=$(head -1 "$PRIVATE_HEADERS" | awk '{print $2}')
if grep -Eiq '^x-pinchtab-internal-token: controlled-response-private-marker' "$PRIVATE_UPSTREAM_HEADERS" && [ "$PRIVATE_STATUS" = "200" ] && jq -e '.status == "ok"' "$PRIVATE_BODY" >/dev/null 2>&1 && ! grep -Eiq '^x-pinchtab-internal-token:' "$PRIVATE_HEADERS" && ! grep -q 'controlled-response-private-marker' "$PRIVATE_BODY"; then
  pass_assert "server-only upstream credential never reaches public response"
else
  fail_assert "private response boundary mismatch: upstream marker=$(grep -ic '^x-pinchtab-internal-token:' "$PRIVATE_UPSTREAM_HEADERS") gateway status=$PRIVATE_STATUS gateway marker=$(grep -ic '^x-pinchtab-internal-token:' "$PRIVATE_HEADERS")"
fi
rm -f "$PRIVATE_UPSTREAM_HEADERS" "$PRIVATE_HEADERS" "$PRIVATE_BODY"

# F05/F06: the same outer ID must identify the selected instance in activity,
# without retaining client-supplied proxy credentials in its public event.
pt_get "/api/activity?requestId=proxy-fidelity-e2e&instanceId=${PROXY_ID}&limit=10"
assert_http_status "200" "query selected-instance proxy activity by outer request ID"
if echo "$RESULT" | jq -e --arg id "$PROXY_ID" '[.events[] | select(.requestId == "proxy-fidelity-e2e" and .instanceId == $id and .method == "GET" and .path == ("/instances/" + $id + "/metrics") and .status == 200 and (.error // "") == "" and (.code // "") == "")] | length >= 1' >/dev/null 2>&1; then
  pass_assert "outer request ID correlates successful activity with selected instance and clean public status"
else
  fail_assert "selected-instance activity missing or mismatched for proxy-fidelity-e2e"
fi

# F05: a business rejection carried by HTTP 200 remains a proxied response.
BUSINESS_HEADERS=$(mktemp)
BUSINESS_BODY=$(mktemp)
e2e_curl -sS -D "$BUSINESS_HEADERS" -o "$BUSINESS_BODY" "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=business" -H "X-Request-Id: proxy-business-e2e"
BUSINESS_STATUS=$(head -1 "$BUSINESS_HEADERS" | awk '{print $2}')
BUSINESS_RID=$(grep -i '^x-request-id:' "$BUSINESS_HEADERS" | head -1 | awk '{print $2}' | tr -d '\r')
BUSINESS_HITS=$(wc -l < "$FIDELITY_LOG" 2>/dev/null || echo 0)
if [ "$BUSINESS_STATUS" = "200" ] && [ "$(cat "$BUSINESS_BODY")" = "business-rejected" ] && [ "$BUSINESS_RID" = "proxy-business-e2e" ] && [ "$BUSINESS_HITS" -eq $((AFTER_FIDELITY + 1)) ]; then
  pass_assert "HTTP 200 upstream business rejection preserved body, request ID and one backend hit"
else
  fail_assert "upstream business response mismatch: status=$BUSINESS_STATUS body=$(cat "$BUSINESS_BODY") requestId=$BUSINESS_RID hits=$AFTER_FIDELITY..$BUSINESS_HITS"
fi
rm -f "$BUSINESS_HEADERS" "$BUSINESS_BODY"
pt_get "/api/activity?requestId=proxy-business-e2e&instanceId=${PROXY_ID}&limit=10"
assert_http_status "200" "query business rejection activity by outer request ID"
if echo "$RESULT" | jq -e --arg id "$PROXY_ID" '[.events[] | select(.requestId == "proxy-business-e2e" and .instanceId == $id and .status == 200 and (.error // "") == "" and (.code // "") == "")] | length >= 1' >/dev/null 2>&1; then
  pass_assert "HTTP 200 business rejection remains successful transport activity without false failure reason"
else
  fail_assert "business response activity status or failure reason mismatch for proxy-business-e2e"
fi

# F05: healthy attached bridge with a controlled upstream close on one route.
# The generic public response must not expose the trusted failure reason.
REFUSAL_HEADERS=$(mktemp)
REFUSAL_BODY=$(mktemp)
BEFORE_REFUSAL=$(grep -c 'GET /metrics?case=refusal ' "$FIDELITY_LOG" 2>/dev/null || true)
BEFORE_REFUSAL=${BEFORE_REFUSAL:-0}
e2e_curl -sS -D "$REFUSAL_HEADERS" -o "$REFUSAL_BODY" "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=refusal" -H "X-Request-Id: proxy-refusal-e2e"
REFUSAL_STATUS=$(head -1 "$REFUSAL_HEADERS" | awk '{print $2}')
if [ "$REFUSAL_STATUS" = "502" ] && ! grep -Eiq 'proxy-fidelity-backend|upstream prematurely closed|x-pinchtab-failure-(code|message)' "$REFUSAL_BODY" "$REFUSAL_HEADERS"; then
  pass_assert "controlled upstream close returns generic HTTP 502 without trusted failure headers"
else
  fail_assert "upstream close public response mismatch: status=$REFUSAL_STATUS body=$(head -c 220 "$REFUSAL_BODY")"
fi
rm -f "$REFUSAL_HEADERS" "$REFUSAL_BODY"
AFTER_REFUSAL=$(grep -c 'GET /metrics?case=refusal ' "$FIDELITY_LOG" 2>/dev/null || true)
AFTER_REFUSAL=${AFTER_REFUSAL:-0}
if [ "$AFTER_REFUSAL" -gt "$BEFORE_REFUSAL" ]; then
  pass_assert "controlled upstream logged transport refusal (attempts $BEFORE_REFUSAL to $AFTER_REFUSAL)"
else
  fail_assert "upstream refusal log has no new request: $BEFORE_REFUSAL to $AFTER_REFUSAL"
fi
pt_get "/api/activity?requestId=proxy-refusal-e2e&instanceId=${PROXY_ID}&limit=10"
assert_http_status "200" "query transport refusal activity by outer request ID"
if echo "$RESULT" | jq -e --arg id "$PROXY_ID" '[.events[] | select(.requestId == "proxy-refusal-e2e" and .instanceId == $id and .status == 502 and .code == "backend_unavailable")] | length >= 1' >/dev/null 2>&1; then
  pass_assert "trusted activity correlates upstream close and backend_unavailable"
else
  fail_assert "trusted transport refusal activity missing backend_unavailable or selected instance"
fi
pt_get /metrics
assert_http_status "200" "query front-door failure view after upstream refusal"
if echo "$RESULT" | jq -e '(.layer == "frontDoor") and ([.failures.recent[] | select(.requestId == "proxy-refusal-e2e" and .layer == "frontDoor" and .status == 502 and .code == "backend_unavailable")] | length == 1)' >/dev/null 2>&1; then
  pass_assert "one front-door failure view entry retains outer request ID and trusted reason"
else
  fail_assert "front-door failure view missing correlated proxy-refusal-e2e"
fi

# F02: registered POST /instances/{id}/audit must deliver empty and nonempty bodies unchanged.
POST_LOG=/results/proxy-audit-body.log
for POST_BODY in "" "fidelity=one+two%25&line=literal"; do
  BEFORE_POST=$(wc -l < "$POST_LOG" 2>/dev/null || echo 0)
  POST_STATUS=$(e2e_curl -sS -o /dev/null -w "%{http_code}" -X POST --data-binary "$POST_BODY" "${E2E_SERVER}/instances/${PROXY_ID}/audit")
  AFTER_POST=$(wc -l < "$POST_LOG" 2>/dev/null || echo 0)
  RECORDED_POST=$(tail -n 1 "$POST_LOG" 2>/dev/null || true)
  RECORDED_BODY=${RECORDED_POST#*|*|*|}
  EXPECTED_HASH=$(printf '%s' "$POST_BODY" | sha256sum | awk '{print $1}')
  RECORDED_HASH=$(printf '%s' "$RECORDED_BODY" | sha256sum | awk '{print $1}')
  if [ "$POST_STATUS" = "200" ] && [ "$AFTER_POST" -eq $((BEFORE_POST + 1)) ] && [ "$RECORDED_POST" = "POST|/audit|${#POST_BODY}|${POST_BODY}" ] && [ "$RECORDED_HASH" = "$EXPECTED_HASH" ]; then
    pass_assert "registered POST /audit ${#POST_BODY} bytes delivered unchanged (SHA-256 $EXPECTED_HASH)"
  else
    fail_assert "registered POST /audit ${#POST_BODY} bytes mismatch: status=$POST_STATUS upstream hits $BEFORE_POST to $AFTER_POST expected SHA-256 $EXPECTED_HASH actual $RECORDED_HASH"
  fi
done

# F02: preserve a binary request body including NUL and high bytes through the registered gateway.
BINARY_POST_SOURCE=$(mktemp)
printf '\000\001\177\200\377' > "$BINARY_POST_SOURCE"
BINARY_POST_BYTES=$(wc -c < "$BINARY_POST_SOURCE" | tr -d '[:space:]')
BEFORE_BINARY_POST=$(wc -l < "$POST_LOG" 2>/dev/null || echo 0)
BINARY_POST_STATUS=$(e2e_curl -sS -o /dev/null -w "%{http_code}" -X POST --data-binary "@$BINARY_POST_SOURCE" "${E2E_SERVER}/instances/${PROXY_ID}/audit")
AFTER_BINARY_POST=$(wc -l < "$POST_LOG" 2>/dev/null || echo 0)
BINARY_POST_ACTUAL=$(mktemp)
tail -c "$((BINARY_POST_BYTES + 1))" "$POST_LOG" | head -c "$BINARY_POST_BYTES" > "$BINARY_POST_ACTUAL"
if [ "$BINARY_POST_STATUS" = "200" ] && [ "$AFTER_BINARY_POST" -eq $((BEFORE_BINARY_POST + 1)) ] && cmp -s "$BINARY_POST_SOURCE" "$BINARY_POST_ACTUAL"; then
  pass_assert "registered binary POST /audit ${BINARY_POST_BYTES} bytes including NUL delivered unchanged"
else
  fail_assert "registered binary POST /audit mismatch: status=$BINARY_POST_STATUS upstream hits $BEFORE_BINARY_POST to $AFTER_BINARY_POST expected=$(sha256sum "$BINARY_POST_SOURCE" | awk '{print $1}') actual=$(sha256sum "$BINARY_POST_ACTUAL" | awk '{print $1}')"
fi
rm -f "$BINARY_POST_SOURCE" "$BINARY_POST_ACTUAL"

# F02: close a rate-limited POST mid-upload and verify the controlled backend
# logged incomplete ingress, not a successful /audit dispatch. Request length
# includes headers, so it is only a conservative bound on body bytes received.
INTERRUPTED_POST_LOG=/results/proxy-upload-lifecycle.log
INTERRUPTED_AUDIT_LOG=/results/proxy-audit-body.log
BEFORE_INTERRUPTED_AUDIT=$(grep -c 'POST|/audit|65535|' "$INTERRUPTED_AUDIT_LOG" 2>/dev/null || true)
BEFORE_INTERRUPTED_AUDIT=${BEFORE_INTERRUPTED_AUDIT:-0}
BEFORE_INTERRUPTED_POST=$(grep -c 'POST|/audit?case=interrupted|' "$INTERRUPTED_POST_LOG" 2>/dev/null || true)
BEFORE_INTERRUPTED_POST=${BEFORE_INTERRUPTED_POST:-0}
INTERRUPTED_POST_OUTPUT=$(mktemp)
e2e_curl --http1.1 -sS --max-time 2 --limit-rate 1024 -o /dev/null -w '%{http_code}' -H 'X-Request-Id: proxy-interrupted-post-e2e' -X POST --data-binary @/e2e/fixtures/proxy-response-65535.json "${E2E_SERVER}/instances/${PROXY_ID}/audit?case=interrupted" > "$INTERRUPTED_POST_OUTPUT" 2>/dev/null
INTERRUPTED_POST_EXIT=$?
for _ in $(seq 1 20); do
  INTERRUPTED_OBSERVED=$(grep -c 'POST|/audit?case=interrupted|' "$INTERRUPTED_POST_LOG" 2>/dev/null || true)
  [ "${INTERRUPTED_OBSERVED:-0}" -gt "$BEFORE_INTERRUPTED_POST" ] && break
  sleep 0.25
done
AFTER_INTERRUPTED_POST=$(grep -c 'POST|/audit?case=interrupted|' "$INTERRUPTED_POST_LOG" 2>/dev/null || true)
AFTER_INTERRUPTED_POST=${AFTER_INTERRUPTED_POST:-0}
AFTER_INTERRUPTED_AUDIT=$(grep -c 'POST|/audit|65535|' "$INTERRUPTED_AUDIT_LOG" 2>/dev/null || true)
AFTER_INTERRUPTED_AUDIT=${AFTER_INTERRUPTED_AUDIT:-0}
INTERRUPTED_POST_RECORD=$(grep 'POST|/audit?case=interrupted|' "$INTERRUPTED_POST_LOG" 2>/dev/null | tail -n 1)
IFS='|' read -r INTERRUPTED_METHOD INTERRUPTED_URI INTERRUPTED_DECLARED INTERRUPTED_RECEIVED INTERRUPTED_STATUS INTERRUPTED_COMPLETED <<< "$INTERRUPTED_POST_RECORD"
if [ "$INTERRUPTED_POST_EXIT" -eq 28 ] && [ "$AFTER_INTERRUPTED_POST" -eq $((BEFORE_INTERRUPTED_POST + 1)) ] && [ "$INTERRUPTED_DECLARED" = "65535" ] && [[ "$INTERRUPTED_RECEIVED" =~ ^[0-9]+$ ]] && [ "$INTERRUPTED_RECEIVED" -gt 0 ] && [ "$INTERRUPTED_RECEIVED" -lt 65535 ] && [ "$INTERRUPTED_STATUS" = "400" ] && [ -z "$INTERRUPTED_COMPLETED" ] && [ "$AFTER_INTERRUPTED_AUDIT" -eq "$BEFORE_INTERRUPTED_AUDIT" ]; then
  pass_assert "interrupted POST reached backend with incomplete request bytes and HTTP 400, not successful completion"
else
  fail_assert "interrupted POST not proved: curl=$INTERRUPTED_POST_EXIT client=$(cat "$INTERRUPTED_POST_OUTPUT") upstream hits $BEFORE_INTERRUPTED_POST to $AFTER_INTERRUPTED_POST record=$INTERRUPTED_POST_RECORD"
fi
rm -f "$INTERRUPTED_POST_OUTPUT"

# F03: 64 KiB JSON body boundary must preserve exact bytes, status and type.
for RESPONSE_SIZE in 65535 65536 65537; do
  RESPONSE_BODY=$(mktemp)
  RESPONSE_HEADERS=$(mktemp)
  e2e_curl -sS -D "$RESPONSE_HEADERS" -o "$RESPONSE_BODY" "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=body${RESPONSE_SIZE}"
  RESPONSE_STATUS=$(head -1 "$RESPONSE_HEADERS" | awk '{print $2}')
  RESPONSE_TYPE=$(grep -i '^content-type:' "$RESPONSE_HEADERS" | head -1 | cut -d ' ' -f 2- | tr -d '\r')
  RESPONSE_BYTES=$(wc -c < "$RESPONSE_BODY" | tr -d '[:space:]')
  if [ "$RESPONSE_STATUS" = "200" ] && [[ "$RESPONSE_TYPE" == application/json* ]] && [ "$RESPONSE_BYTES" -eq "$RESPONSE_SIZE" ] && cmp -s "$RESPONSE_BODY" "/e2e/fixtures/proxy-response-${RESPONSE_SIZE}.json"; then
    pass_assert "proxied JSON ${RESPONSE_SIZE} bytes exact and untruncated"
  else
    fail_assert "proxied JSON ${RESPONSE_SIZE} mismatch: status=$RESPONSE_STATUS type=$RESPONSE_TYPE bytes=$RESPONSE_BYTES"
  fi
  rm -f "$RESPONSE_BODY" "$RESPONSE_HEADERS"
done

# F03: compare the controlled binary attachment with its exact source bytes.
BINARY_BODY=$(mktemp)
BINARY_HEADERS=$(mktemp)
e2e_curl -sS -D "$BINARY_HEADERS" -o "$BINARY_BODY" "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=binary"
BINARY_STATUS=$(head -1 "$BINARY_HEADERS" | awk '{print $2}')
BINARY_TYPE=$(grep -i '^content-type:' "$BINARY_HEADERS" | head -1 | cut -d ' ' -f 2- | tr -d '\r')
BINARY_DISPOSITION=$(grep -i '^content-disposition:' "$BINARY_HEADERS" | head -1 | cut -d ' ' -f 2- | tr -d '\r')
if [ "$BINARY_STATUS" = "200" ] && [ "$BINARY_TYPE" = "application/octet-stream" ] && [ "$BINARY_DISPOSITION" = "attachment; filename=sitemap.xml.gz" ] && cmp -s "$BINARY_BODY" /e2e/fixtures/sitemap.xml.gz; then
  pass_assert "proxied binary attachment matches source bytes, status, content type and disposition"
else
  fail_assert "proxied binary attachment mismatch: status=$BINARY_STATUS type=$BINARY_TYPE disposition=$BINARY_DISPOSITION bytes=$(wc -c < "$BINARY_BODY")"
fi
rm -f "$BINARY_BODY" "$BINARY_HEADERS"

# F03: verify missing upstream Content-Length and exact bytes from the chunked response.
UNKNOWN_BODY=$(mktemp)
UNKNOWN_HEADERS=$(mktemp)
UPSTREAM_HEADERS=$(mktemp)
e2e_curl -sS --compressed -H "Accept-Encoding: gzip" -D "$UPSTREAM_HEADERS" -o /dev/null "$BACKEND_URL/metrics?case=unknown"
e2e_curl -sS --compressed -H "Accept-Encoding: gzip" -D "$UNKNOWN_HEADERS" -o "$UNKNOWN_BODY" "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=unknown"
UNKNOWN_STATUS=$(head -1 "$UNKNOWN_HEADERS" | awk '{print $2}')
if [ "$UNKNOWN_STATUS" = "200" ] && ! grep -iq '^content-length:' "$UPSTREAM_HEADERS" && grep -iq '^transfer-encoding: chunked' "$UPSTREAM_HEADERS" && cmp -s "$UNKNOWN_BODY" /e2e/fixtures/proxy-slow-body.txt; then
  pass_assert "unknown-length chunked upstream preserved decoded source bytes"
else
  fail_assert "unknown-length response mismatch: status=$UNKNOWN_STATUS bytes=$(wc -c < "$UNKNOWN_BODY") upstream headers=$(tr '\r\n' '  ' < "$UPSTREAM_HEADERS")"
fi
rm -f "$UNKNOWN_BODY" "$UNKNOWN_HEADERS" "$UPSTREAM_HEADERS"

# F03: first prove that the controlled source itself ends before advertised EOF.
# Only then can the gateway's HTTP 502 qualify as a truncated-upstream result.
TRUNCATED_UPSTREAM_BODY=$(mktemp)
TRUNCATED_UPSTREAM_HEADERS=$(mktemp)
e2e_curl -sS --max-time 8 -D "$TRUNCATED_UPSTREAM_HEADERS" -o "$TRUNCATED_UPSTREAM_BODY" "$BACKEND_URL/metrics?case=truncated" 2>/dev/null
TRUNCATED_UPSTREAM_EXIT=$?
TRUNCATED_UPSTREAM_STATUS=$(head -1 "$TRUNCATED_UPSTREAM_HEADERS" | awk '{print $2}')
TRUNCATED_UPSTREAM_BYTES=$(wc -c < "$TRUNCATED_UPSTREAM_BODY" | tr -d '[:space:]')
if [ "$TRUNCATED_UPSTREAM_EXIT" -eq 18 ] && [ "$TRUNCATED_UPSTREAM_STATUS" = "200" ] && grep -iq '^content-type: application/json' "$TRUNCATED_UPSTREAM_HEADERS" && grep -iq '^content-length: 65535' "$TRUNCATED_UPSTREAM_HEADERS" && [ "$TRUNCATED_UPSTREAM_BYTES" -gt 0 ] && [ "$TRUNCATED_UPSTREAM_BYTES" -lt 65535 ]; then
  pass_assert "controlled JSON upstream advertises 65535 bytes and disconnects after $TRUNCATED_UPSTREAM_BYTES"
  TRUNCATED_GATEWAY_HEADERS=$(mktemp)
  TRUNCATED_GATEWAY_BODY=$(mktemp)
  e2e_curl -sS --max-time 8 -D "$TRUNCATED_GATEWAY_HEADERS" -o "$TRUNCATED_GATEWAY_BODY" "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=truncated" -H 'X-Request-Id: proxy-truncated-e2e' 2>/dev/null
  TRUNCATED_GATEWAY_STATUS=$(head -1 "$TRUNCATED_GATEWAY_HEADERS" | awk '{print $2}')
  if [ "$TRUNCATED_GATEWAY_STATUS" = "502" ] && ! cmp -s "$TRUNCATED_GATEWAY_BODY" /e2e/fixtures/proxy-response-65535.json; then
    pass_assert "truncated JSON upstream refused as HTTP 502 instead of complete HTTP 200"
  else
    fail_assert "truncated upstream gateway mismatch: status=$TRUNCATED_GATEWAY_STATUS delivered=$(wc -c < "$TRUNCATED_GATEWAY_BODY")"
  fi
  rm -f "$TRUNCATED_GATEWAY_HEADERS" "$TRUNCATED_GATEWAY_BODY"
else
  fail_assert "controlled truncated source not proved: curl=$TRUNCATED_UPSTREAM_EXIT status=$TRUNCATED_UPSTREAM_STATUS bytes=$TRUNCATED_UPSTREAM_BYTES headers=$(tr '\\r\\n' '  ' < "$TRUNCATED_UPSTREAM_HEADERS")"
fi
rm -f "$TRUNCATED_UPSTREAM_BODY" "$TRUNCATED_UPSTREAM_HEADERS"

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
if [[ "$SAME_STATUS" == *"302"* ]] && [ "$SAME_LOCATION" = "http://proxy-fidelity-backend:80/proxy-redirect-reached" ]; then pass_assert "same-origin upstream 302 and Location preserved"; else fail_assert "same-origin 302 mismatch: $SAME_STATUS $SAME_LOCATION"; fi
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

# F01/F04: two distinct attached IDs deliberately share exactly one origin.
# A direct instance route must select the addressed instance's own token,
# independent of registry iteration order. The isolated Compose teardown owns
# both synthetic registrations; attached bridges need no per-instance stop.
pt_post /instances/attach-bridge "$(jq -nc --arg name proxy-same-origin-second-e2e --arg baseUrl "$BACKEND_URL" --arg token e2e-second-upstream-token '{name:$name,baseUrl:$baseUrl,token:$token}')"
assert_http_status "201" "attach second controlled bridge on the same origin"
SECOND_PROXY_ID=$(echo "$RESULT" | jq -r '.id // empty')
if [ -n "$SECOND_PROXY_ID" ] && [ "$SECOND_PROXY_ID" != "$PROXY_ID" ]; then
  pass_assert "same-origin bridges retain distinct instance IDs"
  for INSTANCE_AND_TOKEN in "${PROXY_ID}|e2e-upstream-token" "${SECOND_PROXY_ID}|e2e-second-upstream-token"; do
    SELECTED_ID=${INSTANCE_AND_TOKEN%%|*}
    EXPECTED_TOKEN=${INSTANCE_AND_TOKEN#*|}
    SAME_ORIGIN_BODY=$(mktemp)
    BEFORE_SAME_ORIGIN=$(wc -l < "$FIDELITY_LOG" 2>/dev/null || echo 0)
    SAME_ORIGIN_STATUS=$(e2e_curl -sS -o "$SAME_ORIGIN_BODY" -w '%{http_code}' "${E2E_SERVER}/instances/${SELECTED_ID}/metrics?case=echo")
    AFTER_SAME_ORIGIN=$(wc -l < "$FIDELITY_LOG" 2>/dev/null || echo 0)
    if [ "$SAME_ORIGIN_STATUS" = "200" ] && [ "$AFTER_SAME_ORIGIN" -eq $((BEFORE_SAME_ORIGIN + 1)) ] && jq -e --arg token "Bearer $EXPECTED_TOKEN" '.authorization == $token and .method == "GET" and .uri == "/metrics?case=echo"' "$SAME_ORIGIN_BODY" >/dev/null 2>&1; then
      pass_assert "direct instance $SELECTED_ID selected its own synthetic upstream credential"
    else
      fail_assert "same-origin selected-token mismatch: id=$SELECTED_ID status=$SAME_ORIGIN_STATUS expected=$EXPECTED_TOKEN observed=$(jq -r '.authorization // empty' "$SAME_ORIGIN_BODY" 2>/dev/null) upstream hits $BEFORE_SAME_ORIGIN to $AFTER_SAME_ORIGIN"
    fi
    rm -f "$SAME_ORIGIN_BODY"
  done
else
  fail_assert "same-origin second bridge has no distinct instance ID"
fi
end_test
