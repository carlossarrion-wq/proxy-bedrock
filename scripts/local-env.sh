#!/usr/bin/env bash
# Entorno LOCAL aislado del proxy-bedrock: PostgreSQL propio + secreto JWT propio.
# No toca la BD ni los secretos de AWS. Solo llama a Bedrock con tus credenciales del AWS CLI.
# Uso: scripts/local-env.sh {up|restart|down|status|token|test|logs|reset}
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
STATE="$ROOT/.local"; PGDATA="$STATE/pgdata"; ENVF="$STATE/env"; PIDF="$STATE/proxy.pid"
PG_BIN="${PG_BIN:-/opt/homebrew/opt/postgresql@18/bin}"
PG_PORT="${LOCAL_PG_PORT:-5433}"; PROXY_PORT="${LOCAL_PROXY_PORT:-8081}"
DB_NAME=identity_manager_local; DB_USER=proxy_local
AWS_PROFILE_BEDROCK="${AWS_PROFILE_BEDROCK:-bedrock-eval}"
MODEL_ID="${LOCAL_MODEL_ID:-eu.anthropic.claude-sonnet-4-5-20250929-v1:0}"
SQL="$ROOT/../database"
PROFILE_ID=11111111-1111-4111-8111-111111111111
U_ID=local-dev-user; U_EMAIL=local-dev@example.com

log() { printf '==> %s\n' "$*"; }
pgb() { local b=$1; shift; PGPASSWORD="$DB_PASS" "$PG_BIN/$b" -h 127.0.0.1 -p "$PG_PORT" -U "$DB_USER" "$@"; }
pgq() { pgb psql -d "$DB_NAME" -v ON_ERROR_STOP=1 -q "$@"; }
pg_running() { "$PG_BIN/pg_ctl" -D "$PGDATA" status >/dev/null 2>&1; }
proxy_running() { [ -f "$PIDF" ] && kill -0 "$(cat "$PIDF")" 2>/dev/null; }

init_state() {
  mkdir -p "$STATE"; chmod 700 "$STATE"
  [ -f "$ENVF" ] || (umask 077; printf 'DB_PASS=%s\nJWT_SECRET=%s\n' "$(openssl rand -hex 16)" "$(openssl rand -hex 32)" > "$ENVF")
  # shellcheck disable=SC1090
  . "$ENVF"
}

pg_up() {
  if [ ! -d "$PGDATA" ]; then
    log "Inicializando PostgreSQL en $PGDATA"
    "$PG_BIN/initdb" -D "$PGDATA" -U "$DB_USER" -E UTF8 --auth=scram-sha-256 --pwfile=<(printf '%s' "$DB_PASS") >/dev/null
  fi
  if ! pg_running; then
    log "Arrancando PostgreSQL en 127.0.0.1:$PG_PORT"
    "$PG_BIN/pg_ctl" -D "$PGDATA" -l "$STATE/pg.log" -w -o "-p $PG_PORT -c listen_addresses=127.0.0.1 -c unix_socket_directories=$STATE" start >/dev/null
  fi
  if ! pgb psql -d postgres -Atqc "select 1 from pg_database where datname='$DB_NAME'" | grep -q 1; then
    log "Creando BD $DB_NAME y cargando esquema del repo"
    pgb createdb "$DB_NAME"
    for f in 01_schema.sql 02_functions_views.sql 03_seed_data.sql migrations/012_add_quota_management_fields.sql; do
      pgq -f "$SQL/$f" >/dev/null
    done
  fi
  # Perfil local: el modelo se puede cambiar con LOCAL_MODEL_ID (idempotente)
  pgq -c "INSERT INTO \"identity-manager-profiles-tbl\" (id, profile_name, cognito_group_name, application_id, model_id, model_arn, description)
          VALUES ('$PROFILE_ID','local-dev-profile','local-dev-group','fdc63e70-8eb7-4bd7-86a6-3dca529f9dbe','18f38b61-a891-437e-9002-88c7b8a20cc7','$MODEL_ID','Solo entorno local')
          ON CONFLICT (id) DO UPDATE SET model_arn = EXCLUDED.model_arn, is_active = true"
}

make_token() {
  local out token hash jti
  out=$(LOCAL_JWT_SECRET="$JWT_SECRET" python3 "$ROOT/scripts/local-token.py" "$U_ID" "$U_EMAIL" "$PROFILE_ID" local-team "Local Dev" 30)
  token=$(sed -n 1p <<<"$out"); hash=$(sed -n 2p <<<"$out"); jti=$(sed -n 3p <<<"$out")
  pgq -c "INSERT INTO \"identity-manager-tokens-tbl\" (cognito_user_id, cognito_email, jti, token_hash, application_profile_id, expires_at)
          VALUES ('$U_ID','$U_EMAIL','$jti','$hash','$PROFILE_ID', now() + interval '30 days')"
  (umask 077; printf '%s\n' "$token" > "$STATE/token")
}


proxy_up() {
  if proxy_running; then log "Proxy ya en marcha (PID $(cat "$PIDF"))"; return; fi
  log "Compilando"; (cd "$ROOT" && go build -o "$STATE/proxy" ./cmd)
  local creds ak sk
  creds=$(aws configure export-credentials --profile "$AWS_PROFILE_BEDROCK" --format process)
  ak=$(python3 -c 'import sys,json;print(json.load(sys.stdin)["AccessKeyId"])' <<<"$creds")
  sk=$(python3 -c 'import sys,json;print(json.load(sys.stdin)["SecretAccessKey"])' <<<"$creds")
  log "Arrancando proxy en :$PROXY_PORT (entorno limpio: sin DB_SECRET_ARN ni secretos de AWS)"
  # env -i: no hereda variables del shell. LAMBDA_API_URL apunta a un puerto muerto para no regenerar tokens en AWS.
  nohup env -i PATH="$PATH" HOME="$HOME" PORT="$PROXY_PORT" LOG_LEVEL="${LOG_LEVEL:-INFO}" \
    DB_HOST=127.0.0.1 DB_PORT="$PG_PORT" DB_NAME="$DB_NAME" DB_USER="$DB_USER" DB_PASSWORD="$DB_PASS" DB_SSLMODE=disable \
    JWT_SECRET_KEY="$JWT_SECRET" LAMBDA_API_URL=http://127.0.0.1:9/regenerate-token \
    AWS_BEDROCK_ACCESS_KEY="$ak" AWS_BEDROCK_SECRET_KEY="$sk" AWS_BEDROCK_REGION=eu-west-1 \
    AWS_BEDROCK_ANTHROPIC_DEFAULT_VERSION=bedrock-2023-05-31 AWS_BEDROCK_ANTHROPIC_DEFAULT_MODEL="$MODEL_ID" \
    AWS_BEDROCK_MAX_TOKENS=8192 AWS_BEDROCK_FORCE_PROMPT_CACHING=true XML_BUFFER_MAX_SIZE=250 TOOL_CALL_MODE="${TOOL_CALL_MODE:-native}" MODEL_OVERRIDE="${MODEL_OVERRIDE:-}" MODEL_OVERRIDE_APPLIES_TO="${MODEL_OVERRIDE_APPLIES_TO-sonnet}" \
    "$STATE/proxy" > "$STATE/proxy.log" 2>&1 &
  echo $! > "$PIDF"
  for _ in $(seq 1 20); do
    curl -fsS --max-time 2 "http://127.0.0.1:$PROXY_PORT/health" >/dev/null 2>&1 && { log "Proxy listo: http://localhost:$PROXY_PORT"; return; }
    proxy_running || break; sleep 1
  done
  log "El proxy no arranco. Ultimas lineas del log:"; tail -5 "$STATE/proxy.log" | cut -c1-200; exit 1
}

proxy_down() { if proxy_running; then log "Parando proxy"; kill -TERM "$(cat "$PIDF")"; sleep 1; fi; rm -f "$PIDF"; }
all_down() { proxy_down; if pg_running; then log "Parando PostgreSQL"; "$PG_BIN/pg_ctl" -D "$PGDATA" -m fast stop >/dev/null; fi; }

cmd="${1:-status}"
case "$cmd" in
  up)      init_state; pg_up; [ -f "$STATE/token" ] || make_token; proxy_up
           log "Token local en $STATE/token  (uso: export SMOKE_TOKEN=\$(cat $STATE/token))" ;;
  restart) init_state; pg_up; proxy_down; proxy_up ;;
  down)    init_state; all_down ;;
  token)   init_state; pg_running || pg_up; make_token; cat "$STATE/token" ;;
  test)    SMOKE_TOKEN="$(cat "$STATE/token")" "$ROOT/scripts/smoke-test.sh" "http://localhost:$PROXY_PORT" ;;
  logs)    tail -f "$STATE/proxy.log" ;;
  reset)   if [ -f "$ENVF" ]; then init_state; all_down; fi; rm -rf "$STATE"; log "Estado local eliminado" ;;
  status)  init_state
           if pg_running; then echo "PostgreSQL : en marcha (:$PG_PORT)"; else echo "PostgreSQL : parado"; fi
           if proxy_running; then echo "Proxy      : en marcha (PID $(cat "$PIDF"), :$PROXY_PORT)"; else echo "Proxy      : parado"; fi ;;
  *)       echo "Uso: $0 {up|restart|down|status|token|test|logs|reset}"; exit 2 ;;
esac
