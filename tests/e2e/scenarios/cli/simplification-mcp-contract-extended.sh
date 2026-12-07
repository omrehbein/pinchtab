#!/bin/bash
# F13: validate registered real stdio schemas and typed input on an owned tab.
GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/cli.sh"

F13_TAB=""
f13_cleanup() {
  if [ -n "$F13_TAB" ]; then
    local response
    response=$(f13_call pinchtab_close_tab "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab}')")
    if f13_ok "$response"; then F13_TAB=""; fi
  fi
}
scenario_cleanup() { f13_cleanup; }
F13_INIT="{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"2024-11-05\",\"capabilities\":{},\"clientInfo\":{\"name\":\"e2e-f13\",\"version\":\"1.0\"}}}"
f13_rpc() {
  printf "%s\n%s\n" "$F13_INIT" "$1" | PINCHTAB_SERVER="$E2E_SERVER" PINCHTAB_TOKEN="$E2E_SERVER_TOKEN" pinchtab mcp 2>/dev/null | tail -1
}
f13_call() {
  local req
  req=$(jq -nc --arg name "$1" --argjson args "$2" '{jsonrpc:"2.0",id:2,method:"tools/call",params:{name:$name,arguments:$args}}')
  f13_rpc "$req"
}
f13_text() { jq -r ".result.content[0].text // empty" <<< "$1"; }
f13_ok() { jq -e ".result.isError != true and (.result.content | length > 0)" <<< "$1" >/dev/null 2>&1; }

start_test "F13 stdio schema inventory and typed aliases on task-owned tab"
LIST=$(f13_rpc "{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/list\",\"params\":{}}")
if jq -e '.result.tools | (length == 47 and all(.[]; (.name | startswith("pinchtab_")) and (.inputSchema.properties | type == "object")))' <<< "$LIST" >/dev/null 2>&1; then
  pass_assert "real stdio exposes 47 named tool schemas with property inventories"
else
  fail_assert "stdio tool count or schema properties diverged"
fi
if jq -e '
  .result.tools as $tools |
  (["pinchtab_navigate", "pinchtab_click", "pinchtab_get_text", "pinchtab_close_tab"] |
    all(.[]; . as $name | any($tools[]; .name == $name and (.inputSchema.type == "object")))) and
  ([$tools[] | select(.name == "pinchtab_navigate")][0].inputSchema.properties |
    .url.type == "string" and .newTab.type == "boolean" and .tabId.type == "string") and
  ([$tools[] | select(.name == "pinchtab_click")][0].inputSchema.properties |
    (.selector.type == "string" and .query.type == "string" and .ref.type == "string" and .element.type == "string" and .target.type == "string" and .onDialog.type == "string" and .promptText.type == "string" and .nodeId.type == "number" and .x.type == "number" and .y.type == "number"))
' <<< "$LIST" >/dev/null 2>&1; then
  pass_assert "live stdio declares navigation and click argument types"
else
  fail_assert "required navigation or click schema types diverged"
fi
RESPONSE=$(f13_call pinchtab_navigate "$(jq -nc --arg url "$FIXTURES_URL/buttons.html" '{url:$url,newTab:true}')")
F13_TAB=$(f13_text "$RESPONSE" | jq -r ".tabId // empty" 2>/dev/null)
if f13_ok "$RESPONSE" && [ -n "$F13_TAB" ]; then
  pass_assert "MCP navigated a task-owned fixture tab"
  BODY=$(f13_call pinchtab_get_text "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,mode:"raw"}')")
  if [[ "$(f13_text "$BODY")" == *"Count: 0"* ]]; then pass_assert "counter starts at zero"; else fail_assert "initial counter missing"; fi
  RESPONSE=$(f13_call pinchtab_click "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,selector:"#increment",unknownF13Field:1}')")
  BODY=$(f13_call pinchtab_get_text "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,mode:"raw"}')")
  if jq -e '.result.isError == true' <<< "$RESPONSE" >/dev/null 2>&1 && f13_ok "$BODY" && [[ "$(f13_text "$BODY")" == *"Count: 0"* ]]; then
    pass_assert "unknown click field refused without side effects"
  else
    fail_assert "unknown click field accepted or changed counter"
  fi
  RESPONSE=$(f13_call pinchtab_click "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,selector:"#increment",nodeId:"not-a-number"}')")
  BODY=$(f13_call pinchtab_get_text "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,mode:"raw"}')")
  if jq -e ".result.isError == true" <<< "$RESPONSE" >/dev/null 2>&1 && [[ "$(f13_text "$RESPONSE")" == *"nodeId expects a number"* ]] && f13_ok "$BODY" && [[ "$(f13_text "$BODY")" == *"Count: 0"* ]]; then
    pass_assert "malformed nodeId refused before real click side effect"
  else
    fail_assert "malformed nodeId was accepted, wrong error, or changed counter"
  fi
  # Keep the same owned tab and counter for every refused click.
  RESPONSE=$(f13_call pinchtab_click "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,selector:"#increment",x:"not-a-number",y:10}')")
  BODY=$(f13_call pinchtab_get_text "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,mode:"raw"}')")
  if jq -e '.result.isError == true' <<< "$RESPONSE" >/dev/null 2>&1 && f13_ok "$BODY" && [[ "$(f13_text "$BODY")" == *"Count: 0"* ]]; then
    pass_assert "malformed coordinate refused without changing owned tab or counter"
  else
    fail_assert "malformed coordinate changed counter/tab or bypassed validation"
  fi
  RESPONSE=$(f13_call pinchtab_navigate "$(jq -nc --arg tab "$F13_TAB" --arg url "$FIXTURES_URL/buttons.html" '{tabId:$tab,url:$url,newTab:"false"}')")
  ACTUAL=$(f13_text "$RESPONSE" | jq -r ".tabId // empty" 2>/dev/null)
  if f13_ok "$RESPONSE" && [ "$ACTUAL" = "$F13_TAB" ]; then pass_assert "declared boolean string retains owned tab"; else fail_assert "boolean alias changed tab or refused valid request"; fi
  # Each targeting mode goes through a fresh real stdio tools/call on this tab.
  EXPECTED=0
  for FIELD in query selector ref element target; do
    if [ "$FIELD" = query ]; then VALUE="Increment button"; else VALUE="#increment"; fi
    RESPONSE=$(f13_call pinchtab_click "$(jq -nc --arg tab "$F13_TAB" --arg field "$FIELD" --arg value "$VALUE" '{tabId:$tab} + {($field):$value}')")
    EXPECTED=$((EXPECTED + 1))
    BODY=$(f13_call pinchtab_get_text "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,mode:"raw"}')")
    if f13_ok "$RESPONSE" && f13_ok "$BODY" && [[ "$(f13_text "$BODY")" == *"Count: $EXPECTED"* ]]; then
      pass_assert "direct $FIELD click incremented owned counter to $EXPECTED"
    else
      fail_assert "direct $FIELD click did not increment owned counter to $EXPECTED"
    fi
  done
  # Query viewport coordinates from the task-owned fixture; never assume a screen position.
  PINCHTAB_TOKEN="$E2E_SERVER_TOKEN" pt eval '(() => { const r = document.querySelector("#increment").getBoundingClientRect(); return JSON.stringify({x:r.left+r.width/2,y:r.top+r.height/2}); })()' --tab "$F13_TAB"
  COORDS=$(jq -c 'select(.x | type == "number") | select(.y | type == "number")' <<< "$PT_OUT" 2>/dev/null)
  if [ "$PT_CODE" -eq 0 ] && [ -n "$COORDS" ]; then
    RESPONSE=$(f13_call pinchtab_click "$(jq -nc --arg tab "$F13_TAB" --argjson coords "$COORDS" '{tabId:$tab,x:$coords.x,y:$coords.y}')")
    EXPECTED=$((EXPECTED + 1))
    BODY=$(f13_call pinchtab_get_text "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,mode:"raw"}')")
    if f13_ok "$RESPONSE" && f13_ok "$BODY" && [[ "$(f13_text "$BODY")" == *"Count: $EXPECTED"* ]]; then
      pass_assert "numeric x/y click incremented owned counter to $EXPECTED"
    else
      fail_assert "numeric x/y click did not increment owned counter to $EXPECTED"
    fi
    RESPONSE=$(f13_call pinchtab_click "$(jq -nc --arg tab "$F13_TAB" --argjson coords "$COORDS" '{tabId:$tab,x:($coords.x|tostring),y:($coords.y|tostring),snap:"false"}')")
    EXPECTED=$((EXPECTED + 1))
    BODY=$(f13_call pinchtab_get_text "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,mode:"raw"}')")
    if f13_ok "$RESPONSE" && f13_ok "$BODY" && [[ "$(f13_text "$BODY")" == *"Count: $EXPECTED"* ]]; then
      pass_assert "numeric-string x/y and boolean-string snap clicked owned button"
    else
      fail_assert "numeric-string x/y or boolean-string snap failed on owned counter"
    fi
  else
    fail_assert "owned fixture button coordinates unavailable (exit $PT_CODE)"
  fi
  # Matrix: one live alias on each action declaring selector aliases; click above covers all three spellings.
  RESPONSE=$(f13_call pinchtab_navigate "$(jq -nc --arg tab "$F13_TAB" --arg url "$FIXTURES_URL/form.html" '{tabId:$tab,url:$url,newTab:false}')")
  if f13_ok "$RESPONSE" && [ "$(f13_text "$RESPONSE" | jq -r '.tabId // empty' 2>/dev/null)" = "$F13_TAB" ]; then
    pass_assert "form fixture loaded in the same owned tab"
    RESPONSE=$(f13_call pinchtab_fill "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,element:"#username",text:"fill-alias"}')")
    STATE=$(f13_call pinchtab_eval "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,expression:"document.querySelector(\"#username\").value"}')")
    if f13_ok "$RESPONSE" && f13_ok "$STATE" && [ "$(f13_text "$STATE" | jq -r '.result // empty' 2>/dev/null)" = "fill-alias" ]; then pass_assert "fill element/text aliases changed username"; else fail_assert "fill element/text aliases did not change username"; fi
    RESPONSE=$(f13_call pinchtab_fill "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,selector:"#username",value:""}')")
    if ! f13_ok "$RESPONSE"; then fail_assert "form username clear failed before type alias"; fi
    RESPONSE=$(f13_call pinchtab_type "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,ref:"#username",value:"type-alias"}')")
    STATE=$(f13_call pinchtab_eval "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,expression:"document.querySelector(\"#username\").value"}')")
    if f13_ok "$RESPONSE" && f13_ok "$STATE" && [ "$(f13_text "$STATE" | jq -r '.result // empty' 2>/dev/null)" = "type-alias" ]; then pass_assert "type ref/value aliases changed username"; else fail_assert "type ref/value aliases did not change username"; fi
    RESPONSE=$(f13_call pinchtab_select "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,target:"#country",option:"de"}')")
    STATE=$(f13_call pinchtab_eval "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,expression:"document.querySelector(\"#country\").value"}')")
    if f13_ok "$RESPONSE" && f13_ok "$STATE" && [ "$(f13_text "$STATE" | jq -r '.result // empty' 2>/dev/null)" = "de" ]; then pass_assert "select target/option aliases changed country"; else fail_assert "select target/option aliases did not change country"; fi
    RESPONSE=$(f13_call pinchtab_focus "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,element:"#email"}')")
    STATE=$(f13_call pinchtab_eval "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,expression:"document.activeElement.id"}')")
    if f13_ok "$RESPONSE" && f13_ok "$STATE" && [ "$(f13_text "$STATE" | jq -r '.result // empty' 2>/dev/null)" = "email" ]; then pass_assert "focus element alias moved focus to email"; else fail_assert "focus element alias did not focus email"; fi
    STATE=$(f13_call pinchtab_eval "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,expression:"window.f13Hovered = false; document.querySelector(\"#reset-btn\").addEventListener(\"mouseover\", () => window.f13Hovered = true, {once:true}); true"}')")
    if ! f13_ok "$STATE"; then fail_assert "could not arm owned reset button hover observer"; fi
    RESPONSE=$(f13_call pinchtab_hover "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,target:"#reset-btn"}')")
    STATE=$(f13_call pinchtab_eval "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,expression:"window.f13Hovered === true"}')")
    if f13_ok "$RESPONSE" && f13_ok "$STATE" && [ "$(f13_text "$STATE" | jq -r '.result // empty' 2>/dev/null)" = "true" ]; then pass_assert "hover target alias fired mouseover on reset button"; else fail_assert "hover target alias did not fire mouseover on reset button"; fi
    RESPONSE=$(f13_call pinchtab_scroll_into_view "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,ref:"#country"}')")
    if f13_ok "$RESPONSE"; then pass_assert "scroll_into_view ref alias resolved country"; else fail_assert "scroll_into_view ref alias refused country"; fi
    RESPONSE=$(f13_call pinchtab_wait "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,for:"function",value:"document.querySelector(\"#country\").value === \"de\"",timeout:"1000"}')")
    if f13_ok "$RESPONSE"; then pass_assert "wait numeric-string timeout alias observed country value"; else fail_assert "wait numeric-string timeout alias failed on owned form"; fi
    RESPONSE=$(f13_call pinchtab_scroll "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,element:"#test-form",direction:"down",steps:1}')")
    if f13_ok "$RESPONSE"; then pass_assert "scroll element alias accepted form target"; else fail_assert "scroll element alias refused form target"; fi
  else
    fail_assert "form fixture did not load in owned tab for alias matrix"
  fi
  RESPONSE=$(f13_call pinchtab_navigate "$(jq -nc --arg tab "$F13_TAB" --arg url "$FIXTURES_URL/buttons.html" '{tabId:$tab,url:$url,newTab:false}')")
  if f13_ok "$RESPONSE" && [ "$(f13_text "$RESPONSE" | jq -r '.tabId // empty' 2>/dev/null)" = "$F13_TAB" ]; then
    RESPONSE=$(f13_call pinchtab_click "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,selector:"#trigger-prompt",onDialog:"accept",promptText:"alias-proof"}')")
    STATE=$(f13_call pinchtab_eval "$(jq -nc --arg tab "$F13_TAB" '{tabId:$tab,expression:"document.querySelector(\"#dialog-result\").textContent"}')")
    if f13_ok "$RESPONSE" && f13_ok "$STATE" && [ "$(f13_text "$STATE" | jq -r '.result // empty' 2>/dev/null)" = "PROMPT_VALUE_alias-proof" ]; then pass_assert "click onDialog/promptText aliases accepted prompt value"; else fail_assert "click onDialog/promptText aliases did not accept prompt value"; fi
  else
    fail_assert "buttons fixture did not reload in owned tab for dialog aliases"
  fi
  f13_cleanup
  if [ -z "$F13_TAB" ]; then pass_assert "closed owned MCP tab"; else fail_assert "owned MCP tab close failed"; fi
else
  fail_assert "MCP failed to return an owned fixture tab"
fi
end_test