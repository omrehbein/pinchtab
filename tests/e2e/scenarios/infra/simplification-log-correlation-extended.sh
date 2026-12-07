GROUP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${GROUP_DIR}/../../helpers/api.sh"

start_test "front door and attached bridge log the same request ID"

if [ -z "${E2E_BRIDGE_URL:-}" ] || [ -z "${E2E_BRIDGE_TOKEN:-}" ]; then
  fail_assert "attached bridge URL or token missing"
else
  pt_post /instances/attach-bridge "$(jq -nc --arg name simplification-log-correlation-e2e --arg baseUrl "$E2E_BRIDGE_URL" --arg token "$E2E_BRIDGE_TOKEN" '{name:$name,baseUrl:$baseUrl,token:$token}')"
  assert_http_status 201 "attach independent bridge process"
  correlation_instance_id=$(echo "$RESULT" | jq -r '.id // empty')
  if [ -z "$correlation_instance_id" ]; then
    fail_assert "attached bridge returned no instance ID"
  else
    correlation_id="simplification-log-correlation-${correlation_instance_id}"
    correlation_headers=$(mktemp)
    correlation_status=$(e2e_curl --max-time 15 -sS -D "$correlation_headers" -o /dev/null -w '%{http_code}' -H "X-Request-Id: ${correlation_id}" "${E2E_SERVER}/instances/${correlation_instance_id}/metrics")
    if [ "$correlation_status" = "200" ] && grep -Fqi "x-request-id: ${correlation_id}" "$correlation_headers"; then
      pass_assert "proxied request preserves accepted response ID"
    else
      fail_assert "proxied metrics response did not preserve request ID: HTTP $correlation_status"
    fi
    rm -f "$correlation_headers"

    correlation_front=/results/correlation-pinchtab.log
    correlation_child=/results/correlation-pinchtab-bridge.log
    correlation_front_error=/results/correlation-pinchtab.error
    correlation_child_error=/results/correlation-pinchtab-bridge.error
    correlation_found=0
    for ((attempt=0; attempt<40; attempt++)); do
      if [ ! -f "$correlation_front_error" ] && [ ! -f "$correlation_child_error" ] &&
         [ -f "$correlation_front" ] && [ -f "$correlation_child" ] &&
         grep -F "requestId=${correlation_id}" "$correlation_front" | grep -F 'msg=request ' | grep -F "path=/instances/${correlation_instance_id}/metrics" | grep -F 'status=200' >/dev/null &&
         grep -F "requestId=${correlation_id}" "$correlation_child" | grep -F 'msg=request ' | grep -F 'path=/metrics' | grep -F 'status=200' >/dev/null; then
        correlation_found=1
        break
      fi
      sleep 0.25
    done
    if [ "$correlation_found" -eq 1 ]; then
      pass_assert "same request ID appears in front-door and child service process access logs"
    elif [ -f "$correlation_front_error" ] || [ -f "$correlation_child_error" ]; then
      fail_assert "bounded Compose log capture failed; inspect /results/correlation-{pinchtab,pinchtab-bridge}.error"
    else
      fail_assert "request ID $correlation_id missing from bounded front-door or bridge process logs"
    fi
  fi
fi

end_test
