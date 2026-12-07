#!/bin/bash
# F16: one owned fixture tab across real API actions; UI and WS need main-agent observation.
GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/api.sh"

F16_TAB=""
scenario_cleanup() {
  if [ -n "$F16_TAB" ]; then
    pinchtab POST "/tabs/$F16_TAB/close" -d '{}' >/dev/null 2>&1 || true
    if [[ "$HTTP_STATUS" == 2* ]]; then F16_TAB=""; fi
  fi
}
f16_eval() {
  local body
  body=$(jq -nc --arg tab "$F16_TAB" --arg expression "$1" '{tabId:$tab,expression:$expression}')
  pt_post /evaluate -d "$body"
}

start_test "F16 browser form state agrees with API actions and snapshot"
pt_post /navigate -d "$(jq -nc --arg url "$FIXTURES_URL/form.html" '{url:$url,newTab:true}')"
F16_TAB=$(jq -r ".tabId // empty" <<< "$RESULT" 2>/dev/null)
if [ "$HTTP_STATUS" = "200" ] && [ -n "$F16_TAB" ]; then
  pass_assert "opened owned form fixture"
  pt_get "/snapshot?tabId=$F16_TAB"
  if [ "$HTTP_STATUS" = "200" ] && [[ "$RESULT" == *Username* ]] && [[ "$RESULT" == *Country* ]]; then pass_assert "snapshot reports fixture controls"; else fail_assert "snapshot lacks form controls"; fi
  pt_post /find -d "$(jq -nc --arg tab "$F16_TAB" '{tabId:$tab,query:"Username input"}')"
  if [ "$HTTP_STATUS" = "200" ] && jq -e '[.matches[] | select(.role == "textbox" and (.ref | length > 0))] | length > 0' <<< "$RESULT" >/dev/null 2>&1; then pass_assert "semantic find resolves fixture username control"; else fail_assert "semantic find failed to resolve fixture control"; fi
  pt_get "/tabs/$F16_TAB/capture?output=inline"
  if [ "$HTTP_STATUS" = "200" ] && jq -e '.image.bytes > 0 and (.image.base64 | length > 0) and (.epoch.domEpoch != null) and (.snapshot.nodes | length > 0)' <<< "$RESULT" >/dev/null 2>&1; then
    pass_assert "paired capture has image bytes and snapshot epoch"
  else
    fail_assert "paired capture image is empty or snapshot epoch missing"
  fi
  pt_get "/tabs/$F16_TAB/screenshot?output=inline&format=png"
  if [ "$HTTP_STATUS" = "200" ] && jq -e '.format == "png" and (.base64 | length > 0)' <<< "$RESULT" >/dev/null 2>&1; then pass_assert "owned tab returned standalone PNG screenshot"; else fail_assert "standalone owned screenshot missing (HTTP $HTTP_STATUS)"; fi
  pt_post /action -d "$(jq -nc --arg tab "$F16_TAB" '{tabId:$tab,kind:"fill",selector:"#username",text:"f16-owned"}')"
  if [ "$HTTP_STATUS" = "200" ]; then pass_assert "filled owned username"; else fail_assert "fill failed (HTTP $HTTP_STATUS)"; fi
  pt_post /action -d "$(jq -nc --arg tab "$F16_TAB" '{tabId:$tab,kind:"select",selector:"#country",value:"uk"}')"
  if [ "$HTTP_STATUS" = "200" ]; then pass_assert "selected owned country"; else fail_assert "select failed (HTTP $HTTP_STATUS)"; fi
  f16_eval 'JSON.stringify([document.querySelector("#username").value,document.querySelector("#country").value])'
  if [ "$HTTP_STATUS" = "200" ] && [ "$(jq -r ".result // empty" <<< "$RESULT")" = '["f16-owned","uk"]' ]; then pass_assert "browser DOM agrees with fill and select"; else fail_assert "browser DOM differs from API actions"; fi
  CLI_CODE=0
  CLI_READ=$(PINCHTAB_SERVER="$E2E_SERVER" PINCHTAB_TOKEN="$E2E_SERVER_TOKEN" command pinchtab --server "$E2E_SERVER" eval 'document.querySelector("#username").value' --tab "$F16_TAB" 2>/dev/null) || CLI_CODE=$?
  if [ "$CLI_CODE" -eq 0 ] && [ "$CLI_READ" = "f16-owned" ]; then pass_assert "CLI observes API-mutated owned form"; else fail_assert "CLI read diverged from API-mutated form (exit $CLI_CODE)"; fi
  pt_post /action -d "$(jq -nc --arg tab "$F16_TAB" '{tabId:$tab,kind:"click",selector:"#submit-btn"}')"
  if [ "$HTTP_STATUS" = "200" ]; then pass_assert "clicked owned form submit button"; else fail_assert "owned form submit click failed (HTTP $HTTP_STATUS)"; fi
  f16_eval 'document.querySelector("#result").textContent'
  if [ "$HTTP_STATUS" = "200" ] && [ "$(jq -r '.result // empty' <<< "$RESULT")" = 'Form submitted!' ]; then pass_assert "browser DOM shows owned form click outcome"; else fail_assert "owned form did not show submitted result (HTTP $HTTP_STATUS)"; fi
  pt_get "/tabs/$F16_TAB/download?url=$FIXTURES_URL/sample.txt"
  if [ "$HTTP_STATUS" = "200" ] && jq -e '.size > 0 and (.data | length > 0)' <<< "$RESULT" >/dev/null 2>&1; then pass_assert "owned tab returned nonempty encoded fixture download"; else fail_assert "owned fixture download was empty or malformed (HTTP $HTTP_STATUS)"; fi
  pt_get "/console?tabId=$F16_TAB"
  if [ "$HTTP_STATUS" = "200" ] && jq -e '.console | all(.[]; .level != "error")' <<< "$RESULT" >/dev/null 2>&1; then pass_assert "owned tab has no console errors"; else fail_assert "console errors or unreadable tab log"; fi
  pt_get "/errors?tabId=$F16_TAB"
  if [ "$HTTP_STATUS" = "200" ] && jq -e ".errors | length == 0" <<< "$RESULT" >/dev/null 2>&1; then pass_assert "owned tab has no uncaught errors"; else fail_assert "uncaught errors or unreadable tab log"; fi
  scenario_cleanup
  if [ -z "$F16_TAB" ]; then pass_assert "closed only task-owned tab"; else fail_assert "task-owned tab close failed (HTTP $HTTP_STATUS)"; fi
else
  fail_assert "navigate did not return an owned tab (HTTP $HTTP_STATUS)"
fi
end_test