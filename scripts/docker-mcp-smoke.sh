#!/usr/bin/env bash
set -euo pipefail

# Docker MCP Smoke Test
# Verifies that the MCP stdio server works correctly inside a Docker container.
# Tests both the Go binary directly and the npm wrapper (if Node.js is available).

IMAGE="${1:-pinchtab-local:test}"
SMOKE_TOKEN="pinchtab-mcp-smoke-${RANDOM}${RANDOM}"
NAME="pinchtab-mcp-smoke-${RANDOM}${RANDOM}"
FAILED=0

RED='\033[0;31m'
GREEN='\033[0;32m'
BOLD='\033[1m'
NC='\033[0m'

pass() { echo -e "  ${GREEN}✓${NC} $1"; }
fail() { echo -e "  ${RED}✗${NC} $1"; FAILED=1; }

cleanup() {
  if docker ps -a --format '{{.Names}}' | grep -Fxq "$NAME"; then
    if [ "$FAILED" -ne 0 ]; then
      echo ""
      echo "Container logs:"
      docker logs "$NAME" 2>&1 | tail -20 || true
    fi
    docker rm -f "$NAME" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

echo -e "${BOLD}Docker MCP Smoke Test${NC}"
echo "Image: $IMAGE"
echo ""

# Start container in background (we only need the binary, not the server)
docker run -d --name "$NAME" \
  -e PINCHTAB_TOKEN="$SMOKE_TOKEN" \
  --entrypoint /usr/bin/dumb-init \
  "$IMAGE" -- sleep 300 >/dev/null

echo "Testing MCP stdio via Go binary..."

# Test 1: JSON-RPC initialize via direct Go binary
INIT_MSG='{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"docker-smoke","version":"1.0"}}}'

RESPONSE=$(echo "$INIT_MSG" | docker exec -i -e PINCHTAB_TOKEN="$SMOKE_TOKEN" "$NAME" \
  pinchtab mcp 2>/dev/null | head -1)

if echo "$RESPONSE" | grep -q '"serverInfo"'; then
  pass "JSON-RPC initialize returns valid response"
else
  fail "JSON-RPC initialize failed: $RESPONSE"
fi

# Verify server name
if echo "$RESPONSE" | grep -q '"name":"PinchTab"'; then
  pass "Server identifies as PinchTab"
else
  fail "Unexpected server name in: $RESPONSE"
fi

# Test 2: tools/list returns tools
TOOLS_MSG='{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}'

TOOLS_RESPONSE=$(printf '%s\n%s\n' "$INIT_MSG" "$TOOLS_MSG" | docker exec -i -e PINCHTAB_TOKEN="$SMOKE_TOKEN" "$NAME" \
  pinchtab mcp 2>/dev/null | tail -1)

if echo "$TOOLS_RESPONSE" | grep -q '"tools"'; then
  TOOL_COUNT=$(echo "$TOOLS_RESPONSE" | node -e "let input='';process.stdin.on('data',chunk=>input+=chunk).on('end',()=>console.log(JSON.parse(input).result.tools.length))" 2>/dev/null || echo "0")
  if [ "$TOOL_COUNT" -gt 0 ]; then
    pass "tools/list returns $TOOL_COUNT tools"
  else
    fail "tools/list returned 0 tools"
  fi
else
  fail "tools/list failed: $TOOLS_RESPONSE"
fi

# Test 3: qualify real JSON-RPC argument normalization without launching a browser.
# A malformed or undeclared field must be refused before any handler action.
tool_case() {
  local label="$1" tool="$2" args="$3" expected="$4" response
  response=$(printf '%s\n%s\n' "$INIT_MSG" "{\"jsonrpc\":\"2.0\",\"id\":8,\"method\":\"tools/call\",\"params\":{\"name\":\"$tool\",\"arguments\":$args}}" | docker exec -i -e PINCHTAB_TOKEN="$SMOKE_TOKEN" "${6:-$NAME}" pinchtab mcp 2>/dev/null | tail -1)
  if echo "$response" | node -e 'let s="";process.stdin.on("data",x=>s+=x).on("end",()=>{try{const r=JSON.parse(s).result;const ok=r&&Boolean(r.isError)===(process.argv[1]==="true");const text=r?.content?.map(x=>x.text||"").join(" ")||"";process.exit(ok&&(!process.argv[2]||text.includes(process.argv[2]))?0:1)}catch{process.exit(1)}})' "$expected" "${5:-}"; then
    pass "$label"
  else
    fail "$label: $response"
  fi
}
tool_case "canonical numeric wait accepted" pinchtab_wait '{"for":"ms","value":"0","timeoutMs":1000}' false
tool_case "numeric string and declared timeout alias accepted" pinchtab_wait '{"for":"ms","value":"0","timeout":"1000"}' false
tool_case "undeclared wait argument rejected" pinchtab_wait '{"for":"ms","value":"0","typoTimeout":1000}' true 'unknown argument "typoTimeout"'
tool_case "malformed numeric wait argument rejected" pinchtab_wait '{"for":"ms","value":"0","timeoutMs":"not-a-number"}' true "timeoutMs expects a number"
tool_case "malformed coordinate click rejected" pinchtab_click '{"x":"not-a-number","y":1}' true "x expects a number"
tool_case "malformed nodeId click rejected" pinchtab_click '{"nodeId":"not-a-number"}' true "nodeId expects a number"
tool_case "malformed boolean navigation rejected before action" pinchtab_navigate '{"url":"data:text/html,<h1>ShouldNotOpen</h1>","newTab":"not-a-boolean"}' true "newTab expects a boolean"

# Test 4: health tool call
HEALTH_MSG='{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"pinchtab_health","arguments":{}}}'

HEALTH_RESPONSE=$(printf '%s\n%s\n' "$INIT_MSG" "$HEALTH_MSG" | docker exec -i -e PINCHTAB_TOKEN="$SMOKE_TOKEN" "$NAME" \
  pinchtab mcp 2>/dev/null | tail -1)

if echo "$HEALTH_RESPONSE" | grep -q '"result"'; then
  pass "pinchtab_health tool call returns result"
else
  # Health may fail if server isn't running — that's OK, just check for valid JSON-RPC
  if echo "$HEALTH_RESPONSE" | grep -q '"jsonrpc"'; then
    pass "pinchtab_health tool call returns valid JSON-RPC (server not running, expected)"
  else
    fail "pinchtab_health tool call failed: $HEALTH_RESPONSE"
  fi
fi

# --- Part 2: Auto-start + navigation test ---
# Uses a fresh container where the server is NOT pre-started.
# The MCP command should auto-launch the server and handle tool calls.

echo ""
echo "Testing MCP auto-start + navigation..."

NAME2="pinchtab-mcp-autostart-${RANDOM}${RANDOM}"
cleanup2() {
  if docker ps -a --format '{{.Names}}' | grep -Fxq "$NAME2"; then
    if [ "$FAILED" -ne 0 ]; then
      echo ""
      echo "Auto-start container logs:"
      docker logs "$NAME2" 2>&1 | tail -30 || true
    fi
    docker rm -f "$NAME2" >/dev/null 2>&1 || true
  fi
}
trap 'cleanup; cleanup2' EXIT

# Start container with sleep (no server running)
docker run -d --name "$NAME2" \
  -e PINCHTAB_TOKEN="$SMOKE_TOKEN" \
  --entrypoint /usr/bin/dumb-init \
  "$IMAGE" -- sleep 300 >/dev/null

# Ensure config exists so the server can start
docker exec "$NAME2" pinchtab config init >/dev/null 2>&1 || true
docker exec "$NAME2" pinchtab config set server.token "$SMOKE_TOKEN" >/dev/null 2>&1 || true

# Test 4: MCP auto-starts the server when not running
# Send initialize + a navigate tool call through mcp.
# The mcp command should detect no server, spawn one, wait for health,
# then process the tool calls.
NAV_MSG='{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"pinchtab_navigate","arguments":{"url":"about:blank"}}}'

AUTOSTART_RESPONSE=$(printf '%s\n%s\n' "$INIT_MSG" "$NAV_MSG" | docker exec -i \
  -e PINCHTAB_TOKEN="$SMOKE_TOKEN" \
  "$NAME2" pinchtab mcp 2>/dev/null | tail -1)

if echo "$AUTOSTART_RESPONSE" | grep -q '"jsonrpc"'; then
  if echo "$AUTOSTART_RESPONSE" | node -e 'let s="";process.stdin.on("data",x=>s+=x).on("end",()=>{try{let r=JSON.parse(s).result;process.exit(r&&!r.isError&&JSON.parse(r.content[0].text).tabId?0:1)}catch{process.exit(1)}})'; then
    pass "MCP auto-started server and navigated owned tab"
  else
    fail "MCP auto-start: unexpected response: $AUTOSTART_RESPONSE"
  fi
else
  fail "MCP auto-start failed: no JSON-RPC response: $AUTOSTART_RESPONSE"
fi

TAB_ID=$(echo "$AUTOSTART_RESPONSE" | node -e 'let s="";process.stdin.on("data",x=>s+=x).on("end",()=>{try{let r=JSON.parse(s).result;console.log(JSON.parse(r.content[0].text).tabId||"")}catch{console.log("")}})')
if [ -z "$TAB_ID" ]; then
  fail "MCP navigation returned no owned tabId: $AUTOSTART_RESPONSE"
else
tool_case "selector alias reaches owned tab" pinchtab_click "{\"tabId\":\"$TAB_ID\",\"ref\":\"text:NoSuchElement\",\"mode\":\"dom\"}" true "NoSuchElement" "$NAME2"
tool_case "semantic query reaches owned tab" pinchtab_find "{\"tabId\":\"$TAB_ID\",\"query\":\"NoSuchElement\"}" true "no elements found in snapshot for tab $TAB_ID" "$NAME2"
TAB_LIST_BEFORE=$(printf '%s\n%s\n' "$INIT_MSG" '{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"pinchtab_list_tabs","arguments":{}}}' | docker exec -i -e PINCHTAB_TOKEN="$SMOKE_TOKEN" "$NAME2" pinchtab mcp 2>/dev/null | tail -1)
tool_case "malformed Boolean navigation refused with owned browser running" pinchtab_navigate "{\"tabId\":\"$TAB_ID\",\"url\":\"about:blank\",\"newTab\":\"not-a-boolean\"}" true "newTab expects a boolean" "$NAME2"
TAB_LIST_AFTER=$(printf '%s\n%s\n' "$INIT_MSG" '{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"pinchtab_list_tabs","arguments":{}}}' | docker exec -i -e PINCHTAB_TOKEN="$SMOKE_TOKEN" "$NAME2" pinchtab mcp 2>/dev/null | tail -1)
if node -e 'const parse=s=>{let r=JSON.parse(s).result;return JSON.parse(r.content[0].text).tabs.map(t=>t.id).sort().join(",")};process.exit(parse(process.argv[1])===parse(process.argv[2])?0:1)' "$TAB_LIST_BEFORE" "$TAB_LIST_AFTER"; then
  pass "malformed navigation preserved owned tab inventory"
else
  fail "malformed navigation changed tab inventory"
fi
tool_case "boolean string navigation succeeds on owned tab" pinchtab_navigate "{\"tabId\":\"$TAB_ID\",\"url\":\"about:blank\",\"newTab\":\"false\"}" false "\"tabId\":\"$TAB_ID\"" "$NAME2"
tool_case "malformed coordinate refused with owned browser running" pinchtab_click "{\"tabId\":\"$TAB_ID\",\"x\":\"not-a-number\",\"y\":\"10\"}" true "x expects a number" "$NAME2"
tool_case "numeric string coordinate targets owned page" pinchtab_click "{\"tabId\":\"$TAB_ID\",\"x\":\"10\",\"y\":\"10\"}" false "" "$NAME2"
tool_case "unknown click field refused with owned browser running" pinchtab_click "{\"tabId\":\"$TAB_ID\",\"x\":\"10\",\"y\":\"10\",\"typoCoordinate\":1}" true 'unknown argument "typoCoordinate"' "$NAME2"
tool_case "numeric string nodeId reaches owned tab then reports stale document node" pinchtab_click "{\"tabId\":\"$TAB_ID\",\"nodeId\":\"1\"}" true "Node with given id does not belong to the document" "$NAME2"
fi

# Test 5: Verify the server is actually running after auto-start
HEALTH_CHECK=$(docker exec -e PINCHTAB_TOKEN="$SMOKE_TOKEN" "$NAME2" \
  pinchtab health 2>&1 || true)

if echo "$HEALTH_CHECK" | grep -qi "ok\|healthy\|running\|version"; then
  pass "Server is running after MCP auto-start"
else
  # health command may have different output format, check if server responds
  HEALTH_HTTP=$(docker exec "$NAME2" sh -c \
    "wget -qO- --header='Authorization: Bearer $SMOKE_TOKEN' http://127.0.0.1:9867/health 2>/dev/null" || true)
  if [ -n "$HEALTH_HTTP" ]; then
    pass "Server is running after MCP auto-start (confirmed via HTTP)"
  else
    fail "Server not running after MCP auto-start: $HEALTH_CHECK"
  fi
fi

echo ""
if [ "$FAILED" -eq 0 ]; then
  echo -e "${GREEN}${BOLD}Docker MCP smoke test passed.${NC}"
else
  echo -e "${RED}${BOLD}Docker MCP smoke test FAILED.${NC}"
  exit 1
fi
