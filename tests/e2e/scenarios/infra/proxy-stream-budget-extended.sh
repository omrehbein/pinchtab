# Managed SSE acceptance across 135-second finite HTTP budget.
GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/api.sh"
start_test "managed network SSE survives the 135-second finite HTTP budget"
pt_post /navigate "$(jq -nc --arg url "${FIXTURES_URL}/buttons.html" '{url:$url}')"
assert_ok "open task-owned network tab"
assert_tab_id "network tab for SSE"
STREAM_TAB_ID="$TAB_ID"
STREAM_BODY=$(mktemp)
STREAM_HEADERS=$(mktemp)
START_EPOCH=$(date +%s)
e2e_curl -sS -N --max-time 157 -D "$STREAM_HEADERS" -o "$STREAM_BODY" "${E2E_SERVER}/tabs/${STREAM_TAB_ID}/network/stream" >/dev/null 2>/dev/null
CURL_EXIT=$?
ELAPSED=$(( $(date +%s) - START_EPOCH ))
STATUS=$(head -1 "$STREAM_HEADERS" | grep -Eo 'HTTP/[0-9.]+ [0-9]+' | head -1)
KEEPALIVES=$(grep -c ": keepalive" "$STREAM_BODY" || true)
if [ "$CURL_EXIT" -eq 28 ] && [ "$ELAPSED" -ge 150 ] && [ "$KEEPALIVES" -ge 10 ] && [[ "$STATUS" == *"200"* ]]; then
  pass_assert "managed SSE returned HTTP 200 and $KEEPALIVES keepalives over ${ELAPSED}s; client ended after 157s"
else
  fail_assert "managed SSE did not survive finite deadline: curl=$CURL_EXIT elapsed=${ELAPSED}s keepalives=$KEEPALIVES status=$STATUS"
fi
rm -f "$STREAM_BODY" "$STREAM_HEADERS"
pt_post /close "$(jq -nc --arg tabId "$STREAM_TAB_ID" '{tabId:$tabId}')"
assert_ok "close task-owned network tab"
end_test
