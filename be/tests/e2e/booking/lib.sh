#!/usr/bin/env bash
# Shared setup for Booking end-to-end scripts. Source it after setting
# E2E_DATABASE; it needs E2E_POSTGRES_URL (a disposable PostgreSQL 17+ server
# with btree_gist) and psql. Kafka is not started: sync_projection copies the
# Identity outbox into Catalog's projection with the consumer's
# last-write-wins rule (the consumer itself is covered by Catalog tests).
: "${E2E_POSTGRES_URL:?E2E_POSTGRES_URL must point to a disposable PostgreSQL server}"
GATEWAY_PORT="${E2E_GATEWAY_PORT:-18381}"
ADMIN_GATEWAY_PORT="${E2E_ADMIN_GATEWAY_PORT:-18382}"

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../.." && pwd)"
run_dir="$(mktemp -d "${TMPDIR:-/tmp}/badminton-e2e.XXXXXX")"
exec > >(tee "$run_dir/verification.log") 2>&1
pids=()
cleanup() { for pid in "${pids[@]:-}"; do kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; done; }
trap cleanup EXIT

base="${E2E_POSTGRES_URL%/*}"
query="${E2E_POSTGRES_URL#*\?}"; [[ "$query" == "$E2E_POSTGRES_URL" ]] && query="sslmode=disable"
db_url="$base/$E2E_DATABASE?$query"
psql "$E2E_POSTGRES_URL" -v ON_ERROR_STOP=1 -qc "DROP DATABASE IF EXISTS $E2E_DATABASE" -c "CREATE DATABASE $E2E_DATABASE"

migrate() { (cd "$repo_root/be" && go run -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@v4.19.1 -path "$1" -database "$2" up); }
migrate services/identity/internal/storage/postgres/schema/migrations "$db_url"
migrate services/catalog/internal/storage/postgres/schema/migrations "$db_url&x-migrations-table=catalog_schema_migrations"
migrate services/booking/internal/storage/postgres/schema/migrations "$db_url&x-migrations-table=booking_schema_migrations"
migrate services/payment/internal/storage/postgres/schema/migrations "$db_url&x-migrations-table=payment_schema_migrations"
for seed in identity/internal/storage/postgres/schema/seed/dev.sql identity/internal/storage/postgres/schema/seed/tenant-dev.sql catalog/internal/storage/postgres/schema/seed/dev.sql; do
  psql "$db_url" -q -v ON_ERROR_STOP=1 -f "$repo_root/be/services/$seed" >/dev/null
done

for module in services/identity:identity services/catalog:catalog services/booking:booking services/cron:cron services/payment:payment gateways/user:user-gateway gateways/admin:admin-gateway; do
  (cd "$repo_root/be/${module%%:*}" && go build -o "$run_dir/${module##*:}" "./cmd/${module##*:}")
done

jwt=e2e-user-signing-secret-with-at-least-32-chars
gateway_catalog=e2e-gateway-catalog-context-secret-32-chars
gateway_booking=e2e-gateway-booking-context-secret-32-chars
booking_catalog=e2e-booking-catalog-context-secret-32-chars
cron_booking=e2e-cron-booking-context-secret-32-chars-x
gateway_payment=e2e-gateway-payment-context-secret-32-chars
payment_booking=e2e-payment-booking-context-secret-32-chars
cron_payment=e2e-cron-payment-context-secret-32-chars-xx
admin_booking=e2e-admin-gateway-booking-context-secret-32

start() { local name="$1"; shift; env "$@" "$run_dir/$name" >"$run_dir/$name.log" 2>&1 & pids+=($!); }
grpc_address() {
  for _ in {1..100}; do
    address="$(sed -n 's/.*"msg":"grpc server started".*"address":"\([^"]*\)".*/\1/p' "$run_dir/$1.log" | head -1)"
    [[ -n "$address" ]] && { printf '%s' "$address"; return; }
    sleep 0.1
  done
  cat "$run_dir/$1.log"; return 1
}

start identity IDENTITY_GRPC_ADDR=127.0.0.1:0 IDENTITY_DATABASE_URL="$db_url" IDENTITY_JWT_SECRET="$jwt"
start catalog CATALOG_GRPC_ADDR=127.0.0.1:0 CATALOG_DATABASE_URL="$db_url" CATALOG_GATEWAY_CONTEXT_SECRET="$gateway_catalog" CATALOG_BOOKING_CONTEXT_SECRET="$booking_catalog"
identity_target="$(grpc_address identity)"
catalog_target="$(grpc_address catalog)"
start booking BOOKING_GRPC_ADDR=127.0.0.1:0 BOOKING_DATABASE_URL="$db_url" BOOKING_GATEWAY_CONTEXT_SECRET="$gateway_booking" \
  BOOKING_CATALOG_CONTEXT_SECRET="$booking_catalog" BOOKING_CATALOG_GRPC_TARGET="$catalog_target" BOOKING_CRON_CONTEXT_SECRET="$cron_booking" \
  BOOKING_PAYMENT_CONTEXT_SECRET="$payment_booking" BOOKING_ADMIN_CONTEXT_SECRET="$admin_booking"
booking_target="$(grpc_address booking)"
start payment PAYMENT_GRPC_ADDR=127.0.0.1:0 PAYMENT_DATABASE_URL="$db_url" PAYMENT_GATEWAY_CONTEXT_SECRET="$gateway_payment" \
  PAYMENT_BOOKING_CONTEXT_SECRET="$payment_booking" PAYMENT_BOOKING_GRPC_TARGET="$booking_target" PAYMENT_CRON_CONTEXT_SECRET="$cron_payment"
payment_target="$(grpc_address payment)"
start user-gateway USER_GATEWAY_HTTP_ADDR="127.0.0.1:$GATEWAY_PORT" USER_GATEWAY_JWT_SECRET="$jwt" \
  USER_GATEWAY_CATALOG_CONTEXT_SECRET="$gateway_catalog" USER_GATEWAY_BOOKING_CONTEXT_SECRET="$gateway_booking" \
  USER_GATEWAY_PAYMENT_CONTEXT_SECRET="$gateway_payment" USER_GATEWAY_PAYMENT_GRPC_TARGET="$payment_target" \
  USER_GATEWAY_IDENTITY_GRPC_TARGET="$identity_target" USER_GATEWAY_CATALOG_GRPC_TARGET="$catalog_target" USER_GATEWAY_BOOKING_GRPC_TARGET="$booking_target"
start admin-gateway ADMIN_GATEWAY_HTTP_ADDR="127.0.0.1:$ADMIN_GATEWAY_PORT" ADMIN_GATEWAY_IDENTITY_GRPC_TARGET="$identity_target" \
  ADMIN_GATEWAY_JWT_SECRET="$jwt" ADMIN_GATEWAY_BOOKING_CONTEXT_SECRET="$admin_booking" ADMIN_GATEWAY_BOOKING_GRPC_TARGET="$booking_target"
gateway="http://127.0.0.1:$GATEWAY_PORT"
admin_gateway="http://127.0.0.1:$ADMIN_GATEWAY_PORT"
for _ in {1..100}; do curl -fs "$gateway/ready" >/dev/null && curl -fs "$admin_gateway/ready" >/dev/null && break; sleep 0.1; done

# start_cron runs the hold-expiry and payment-sync jobs against these instances.
start_cron() {
  start cron CRON_BOOKING_GRPC_TARGET="$booking_target" CRON_BOOKING_CONTEXT_SECRET="$cron_booking" CRON_HOLD_EXPIRY_INTERVAL="${1:-1s}" \
    CRON_PAYMENT_GRPC_TARGET="$payment_target" CRON_PAYMENT_CONTEXT_SECRET="$cron_payment" CRON_PAYMENT_SYNC_INTERVAL="${1:-1s}"
}

sync_projection() {
  psql "$db_url" -q -v ON_ERROR_STOP=1 <<'SQL'
WITH pending AS (
  UPDATE identity.outbox_events SET published_at = NOW()
  WHERE published_at IS NULL AND event_type = 'identity.venue.upserted.v1'
  RETURNING payload->'payload' AS p)
INSERT INTO catalog.venue_schedules (venue_id, organization_id, timezone, venue_status, venue_version)
SELECT DISTINCT ON ((p->>'venue_id')::uuid) (p->>'venue_id')::uuid, (p->>'organization_id')::uuid, p->>'timezone', p->>'status', (p->>'version')::bigint
FROM pending ORDER BY (p->>'venue_id')::uuid, (p->>'version')::bigint DESC
ON CONFLICT (venue_id) DO UPDATE SET organization_id = EXCLUDED.organization_id, timezone = EXCLUDED.timezone,
  venue_status = EXCLUDED.venue_status, venue_version = EXCLUDED.venue_version, synced_at = NOW()
WHERE catalog.venue_schedules.venue_version < EXCLUDED.venue_version;
SQL
}

failures=0
# expect STATUS DESCRIPTION curl-args... ; prints the body and checks the HTTP status.
expect() {
  local want="$1" description="$2"; shift 2
  local body status
  body="$(curl -s -w $'\n%{http_code}' "$@")"; status="${body##*$'\n'}"; body="${body%$'\n'*}"
  if [[ "$status" == "$want" ]]; then printf 'ok   %s [%s]\n' "$description" "$status"
  else printf 'FAIL %s: want %s got %s %s\n' "$description" "$want" "$status" "$body"; failures=$((failures + 1)); fi
  LAST_BODY="$body"
}
json() { python3 -c "import json,sys; print(eval(sys.argv[1], {}, {'d': json.loads(sys.argv[2])}))" "$1" "$LAST_BODY"; }
# login EMAIL [AUTH_PATH [BASE_URL]] prints an access token for a seeded account.
login() {
  curl -s "${3:-$gateway}${2:-/api/v1/tenant/auth}/login" -H 'Content-Type: application/json' -d "{\"email\":\"$1\",\"password\":\"Password@123\"}" |
    python3 -c 'import json,sys; d=json.load(sys.stdin); print(d.get("tokens", d)["access_token"])'
}
check() { # check DESCRIPTION PYTHON_EXPR EXPECTED
  [[ "$(json "$2")" == "$3" ]] || { echo "FAIL $1: got $(json "$2") want $3"; failures=$((failures + 1)); }
}
finish() {
  if ((failures > 0)); then printf '%d check(s) failed. Evidence: %s\n' "$failures" "$run_dir"; exit 1; fi
  printf '%s checks passed. Evidence: %s\n' "$1" "$run_dir"
}

