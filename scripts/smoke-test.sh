#!/usr/bin/env bash
# Smoke test del proxy. Uso: SMOKE_TOKEN=<jwt> ./smoke-test.sh [URL]
# Sale con codigo 0 si todo esta bien, 1 si algo falla.
set -u

URL="${1:-https://bedrock-proxy.leancustomer.es}"
TOKEN="${SMOKE_TOKEN:-}"
FAIL=0

ok()   { printf '  [OK]    %s\n' "$1"; }
fail() { printf '  [FALLO] %s\n' "$1"; FAIL=1; }

echo "Smoke test contra $URL"

# 1) health
code=$(curl -s -o /tmp/smoke-health.txt -w '%{http_code}' --max-time 10 "$URL/health")
if [ "$code" = "200" ] && [ "$(cat /tmp/smoke-health.txt)" = "OK" ]; then ok "GET /health -> 200 OK"; else fail "GET /health -> $code"; fi

# 2) sin credenciales debe rechazarse con 401 missing_auth
code=$(curl -s -o /tmp/smoke-noauth.txt -w '%{http_code}' --max-time 10 -X POST "$URL/v1/messages" \
  -H 'content-type: application/json' -d '{}')
if [ "$code" = "401" ] && grep -q 'missing_auth' /tmp/smoke-noauth.txt; then ok "POST sin token -> 401 missing_auth"; else fail "POST sin token -> $code"; fi

# 3) token invalido debe rechazarse
code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 -X POST "$URL/v1/messages" \
  -H 'x-api-key: no-es-un-jwt' -H 'content-type: application/json' -d '{}')
if [ "$code" = "401" ]; then ok "POST con token invalido -> 401"; else fail "POST con token invalido -> $code"; fi

# 4) peticion real con streaming (requiere SMOKE_TOKEN)
if [ -z "$TOKEN" ]; then
  echo "  [SKIP]  peticion autenticada (define SMOKE_TOKEN)"
else
  code=$(curl -s -N -o /tmp/smoke-stream.txt -w '%{http_code}' --max-time 90 -X POST "$URL/v1/messages" \
    -H "x-api-key: $TOKEN" -H 'content-type: application/json' \
    -d '{"model":"claude","max_tokens":30,"stream":true,"messages":[{"role":"user","content":"Responde solo: pong"}]}')
  if [ "$code" = "200" ] && grep -q 'message_stop' /tmp/smoke-stream.txt && grep -q 'text_delta' /tmp/smoke-stream.txt \
     && ! grep -q 'event: error' /tmp/smoke-stream.txt; then
    ok "POST autenticado con streaming -> 200 + message_stop"
  else
    fail "POST autenticado -> $code ($(head -c 200 /tmp/smoke-stream.txt | tr '\n' ' '))"
  fi
fi

rm -f /tmp/smoke-health.txt /tmp/smoke-noauth.txt /tmp/smoke-stream.txt
if [ "$FAIL" = "0" ]; then echo "RESULTADO: OK"; else echo "RESULTADO: FALLO"; fi
exit "$FAIL"
