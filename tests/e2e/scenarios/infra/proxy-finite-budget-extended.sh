GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/api.sh"
start_test "managed finite response ends at actual 135-second HTTP budget"
BACKEND_URL="http://proxy-redirect-backend:80"
pt_post /instances/attach-bridge "$(jq -nc --arg name proxy-finite-e2e --arg baseUrl "$BACKEND_URL" '{name:$name,baseUrl:$baseUrl}')"
assert_http_status "201" "attach slow controlled upstream"
PROXY_ID=$(echo "$RESULT" | jq -r '.id // empty')
SLOW_BODY=$(mktemp)
START_EPOCH=$(date +%s)
e2e_curl -sS --max-time 150 -o "$SLOW_BODY" -w "
%{http_code}" "${E2E_SERVER}/instances/${PROXY_ID}/metrics?case=slow" >/tmp/proxy-finite-curl.out 2>/tmp/proxy-finite-curl.err
CURL_EXIT=$?
ELAPSED=$(( $(date +%s) - START_EPOCH ))
STATUS=$(tail -1 /tmp/proxy-finite-curl.out)
BODY_BYTES=$(wc -c < "$SLOW_BODY" | tr -d '[:space:]')
if [ "$CURL_EXIT" -eq 52 ] && [ "$STATUS" = "000" ] && [ "$ELAPSED" -ge 132 ] && [ "$ELAPSED" -le 146 ] && [ "$BODY_BYTES" -eq 0 ]; then
  pass_assert "finite proxy canceled after ${ELAPSED}s: curl=$CURL_EXIT status=$STATUS bytes=$BODY_BYTES"
else
  fail_assert "finite proxy deadline mismatch: curl=$CURL_EXIT elapsed=${ELAPSED}s status=$STATUS bytes=$BODY_BYTES"
fi
rm -f "$SLOW_BODY" /tmp/proxy-finite-curl.out /tmp/proxy-finite-curl.err
end_test
