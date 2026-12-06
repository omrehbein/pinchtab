# MCP stdio against isolated E2E fixture; no unit tests.
GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/cli.sh"
mcp_call() {
  local request
  request=$(jq -nc --arg name "$1" --argjson arguments "$2" '{jsonrpc:"2.0",id:2,method:"tools/call",params:{name:$name,arguments:$arguments}}')
  printf '%s\n%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"e2e-mcp-actions","version":"1.0"}}}' "$request" | PINCHTAB_SERVER="$E2E_SERVER" PINCHTAB_TOKEN="$E2E_SERVER_TOKEN" pinchtab mcp 2>/dev/null | tail -1
}
mcp_body() { jq -r '.result.content[0].text // empty' <<< "$1"; }
mcp_ok() { jq -e '.result.isError != true and (.result.content | length > 0)' <<< "$1" >/dev/null 2>&1; }
mcp_count() {
  local response
  response=$(mcp_call pinchtab_get_text "$(jq -nc --arg id "$TAB_ID" '{tabId:$id,mode:"raw"}')")
  mcp_body "$response" | grep -Eo 'Count: [0-9]+' | head -1 | grep -Eo '[0-9]+$'
}
start_test "MCP stdio actions preserve typed-input and browser-state contracts"
RESPONSE=$(mcp_call pinchtab_navigate "$(jq -nc --arg url "${FIXTURES_URL}/buttons.html" '{url:$url}')")
TAB_ID=$(mcp_body "$RESPONSE" | jq -r '.tabId // empty' 2>/dev/null)
if [ -z "$TAB_ID" ]; then
  fail_assert "MCP navigation did not return a task-owned fixture tab: $RESPONSE"
else
  pass_assert "MCP navigated the isolated buttons fixture"
  BEFORE=$(mcp_count)
  if [ "$BEFORE" = "0" ]; then pass_assert "fixture counter starts at zero"; else fail_assert "initial counter unreadable or nonzero: $BEFORE"; fi
  for INPUT in '{"x":"not-a-number","y":"10"}' '{"selector":"#increment","typoCoordinate":1}'; do
    RESPONSE=$(mcp_call pinchtab_click "$(jq -nc --arg id "$TAB_ID" --argjson input "$INPUT" '$input + {tabId:$id}')")
    if jq -e '.result.isError == true' <<< "$RESPONSE" >/dev/null 2>&1 && [ "$(mcp_count)" = "$BEFORE" ]; then
      pass_assert "invalid click refused without changing the fixture counter"
    else
      fail_assert "invalid click changed counter or bypassed validation: $RESPONSE"
    fi
  done
  RESPONSE=$(mcp_call pinchtab_click "$(jq -nc --arg id "$TAB_ID" '{tabId:$id,ref:"#increment"}')")
  if mcp_ok "$RESPONSE" && [ "$(mcp_count)" = "1" ]; then pass_assert "declared ref alias clicked real increment button"; else fail_assert "ref alias click did not increment: $RESPONSE"; fi
  RESPONSE=$(mcp_call pinchtab_find "$(jq -nc --arg id "$TAB_ID" '{tabId:$id,query:"Increment button"}')")
  REF=$(mcp_body "$RESPONSE" | jq -r '.bestRef // empty' 2>/dev/null)
  if mcp_ok "$RESPONSE" && [ -n "$REF" ]; then
    RESPONSE=$(mcp_call pinchtab_click "$(jq -nc --arg id "$TAB_ID" --arg ref "$REF" '{tabId:$id,selector:$ref}')")
    if mcp_ok "$RESPONSE" && [ "$(mcp_count)" = "2" ]; then pass_assert "semantic query resolved and clicked real button"; else fail_assert "semantic click did not increment: $RESPONSE"; fi
  else
    fail_assert "semantic query found no real increment button: $RESPONSE"
  fi
  RESPONSE=$(mcp_call pinchtab_snapshot "$(jq -nc --arg id "$TAB_ID" '{tabId:$id,compact:false,interactive:true}')")
  NODE_ID=$(mcp_body "$RESPONSE" | jq -r '[.. | objects | select(.name? == "Increment" and (.nodeId? > 0)) | .nodeId][0] // empty' 2>/dev/null)
  if mcp_ok "$RESPONSE" && [ -n "$NODE_ID" ]; then
    RESPONSE=$(mcp_call pinchtab_click "$(jq -nc --arg id "$TAB_ID" --arg node "$NODE_ID" '{tabId:$id,nodeId:$node}')")
    if mcp_ok "$RESPONSE" && [ "$(mcp_count)" = "3" ]; then pass_assert "fresh numeric-string backend nodeId clicked real button"; else fail_assert "fresh nodeId click did not increment: $RESPONSE"; fi
  else
    fail_assert "fresh snapshot did not expose Increment nodeId: $RESPONSE"
  fi
  RESPONSE=$(mcp_call pinchtab_close_tab "$(jq -nc --arg id "$TAB_ID" '{tabId:$id}')")
  if mcp_ok "$RESPONSE"; then pass_assert "MCP closed its task-owned tab"; else fail_assert "MCP could not close owned tab: $RESPONSE"; fi
fi
end_test
