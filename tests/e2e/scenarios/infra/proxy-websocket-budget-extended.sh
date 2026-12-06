GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/api.sh"
start_test "managed screencast websocket survives finite 135-second HTTP budget"
STREAM_SERVER="${E2E_FULL_SERVER}"
with_server "$STREAM_SERVER" pt_post /navigate "$(jq -nc --arg url "${FIXTURES_URL}/buttons.html" '{url:$url}')"
assert_ok "open screencast tab"
assert_tab_id "owned screencast tab"
STREAM_TAB="$TAB_ID"
with_server "$STREAM_SERVER" pt_get /instances/tabs?fresh=1
STREAM_INSTANCE=$(echo "$RESULT" | jq -r --arg tab "$STREAM_TAB" '.[] | select(.id == $tab) | .instanceId // empty' | head -n 1)
if [ -n "$STREAM_INSTANCE" ]; then pass_assert "screencast tab owner found"; else fail_assert "screencast tab owner missing"; fi
INVALID_BODY=$(mktemp)
INVALID_STATUS=$(e2e_curl -sS --http1.1 --max-time 5 -o "$INVALID_BODY" -w "%{http_code}" "${STREAM_SERVER}/instances/${STREAM_INSTANCE}/proxy/screencast?tabId=${STREAM_TAB}" -H "Connection: Upgrade" -H "Upgrade: h2c")
if [ "$INVALID_STATUS" = "400" ] && grep -q "unsupported proxy upgrade" "$INVALID_BODY"; then
  pass_assert "unsupported non-WebSocket upgrade refused before upstream"
else
  fail_assert "unsupported upgrade: status=$INVALID_STATUS body=$(head -c 180 "$INVALID_BODY")"
fi
rm -f "$INVALID_BODY"
WS_HEADERS=$(mktemp)
WS_BODY=$(mktemp)
START_EPOCH=$(date +%s)
e2e_curl -sS --http1.1 --max-time 157 -D "$WS_HEADERS" -o "$WS_BODY" "${STREAM_SERVER}/instances/${STREAM_INSTANCE}/proxy/screencast?tabId=${STREAM_TAB}&fps=1&quality=20&maxWidth=160" -H "Origin: ${STREAM_SERVER}" -H "Connection: Upgrade" -H "Upgrade: websocket" -H "Sec-WebSocket-Version: 13" -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" >/dev/null 2>/dev/null
CURL_EXIT=$?
ELAPSED=$(( $(date +%s) - START_EPOCH ))
STATUS=$(grep -E '^HTTP/' "$WS_HEADERS" | tail -1 | awk '{print $2}')
BYTES=$(wc -c < "$WS_BODY" | tr -d '[:space:]')
if [ "$CURL_EXIT" -eq 28 ] && [ "$ELAPSED" -ge 150 ] && [ "$STATUS" = "101" ] && [ "$BYTES" -gt 0 ]; then
  pass_assert "managed websocket returned 101 and $BYTES frame bytes over ${ELAPSED}s; client ended after 157s"
else
  fail_assert "managed websocket deadline: curl=$CURL_EXIT elapsed=${ELAPSED}s status=$STATUS bytes=$BYTES"
fi
rm -f "$WS_HEADERS" "$WS_BODY"
with_server "$STREAM_SERVER" pt_post /close "$(jq -nc --arg tabId "$STREAM_TAB" '{tabId:$tabId}')"
assert_ok "close task-owned screencast tab"
end_test
