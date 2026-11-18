#!/usr/bin/env bash
# End-to-end check for MVP 2.4-2.7: HTTP -> User Gateway -> Catalog/Booking gRPC
# -> PostgreSQL. Requires a disposable PostgreSQL server (17+, btree_gist) and
# psql. The database named in E2E_DATABASE is dropped and recreated.
#
#   E2E_POSTGRES_URL=postgres://postgres@127.0.0.1:5432/postgres be/tests/e2e/booking/court_blocks.sh
#
# Kafka is not started: the venue projection is copied from the Identity outbox
# with the same last-write-wins rule the Catalog consumer applies. The consumer
# itself is covered by Catalog tests.
set -euo pipefail

: "${E2E_POSTGRES_URL:?E2E_POSTGRES_URL must point to a disposable PostgreSQL server}"
E2E_DATABASE="${E2E_DATABASE:-badminton_e2e_blocks}"
GATEWAY_PORT="${E2E_GATEWAY_PORT:-18381}"

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../.." && pwd)"
run_dir="$(mktemp -d "${TMPDIR:-/tmp}/badminton-blocks.XXXXXX")"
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
for seed in identity/internal/storage/postgres/schema/seed/dev.sql identity/internal/storage/postgres/schema/seed/tenant-dev.sql catalog/internal/storage/postgres/schema/seed/dev.sql; do
  psql "$db_url" -q -v ON_ERROR_STOP=1 -f "$repo_root/be/services/$seed" >/dev/null
done

for module in services/identity:identity services/catalog:catalog services/booking:booking gateways/user:user-gateway; do
  (cd "$repo_root/be/${module%%:*}" && go build -o "$run_dir/${module##*:}" "./cmd/${module##*:}")
done

jwt=e2e-user-signing-secret-with-at-least-32-chars
gateway_catalog=e2e-gateway-catalog-context-secret-32-chars
gateway_booking=e2e-gateway-booking-context-secret-32-chars
booking_catalog=e2e-booking-catalog-context-secret-32-chars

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
  BOOKING_CATALOG_CONTEXT_SECRET="$booking_catalog" BOOKING_CATALOG_GRPC_TARGET="$catalog_target"
booking_target="$(grpc_address booking)"
start user-gateway USER_GATEWAY_HTTP_ADDR="127.0.0.1:$GATEWAY_PORT" USER_GATEWAY_JWT_SECRET="$jwt" \
  USER_GATEWAY_CATALOG_CONTEXT_SECRET="$gateway_catalog" USER_GATEWAY_BOOKING_CONTEXT_SECRET="$gateway_booking" \
  USER_GATEWAY_IDENTITY_GRPC_TARGET="$identity_target" USER_GATEWAY_CATALOG_GRPC_TARGET="$catalog_target" USER_GATEWAY_BOOKING_GRPC_TARGET="$booking_target"
gateway="http://127.0.0.1:$GATEWAY_PORT"
for _ in {1..100}; do curl -fs "$gateway/ready" >/dev/null && break; sleep 0.1; done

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
login() { curl -s "$gateway/api/v1/tenant/auth/login" -H 'Content-Type: application/json' -d "{\"email\":\"$1\",\"password\":\"Password@123\"}" | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d.get("tokens", d)["access_token"])'; }

venue=20000000-0000-4000-8000-000000000001
court=30000000-0000-4000-8000-000000000001
owner="Authorization: Bearer $(login owner@badmintonhub.local)"
staff="Authorization: Bearer $(login venue-staff@badmintonhub.local)"
json_header='Content-Type: application/json'
future="$(python3 -c 'import datetime; print((datetime.date.today() + datetime.timedelta(days=14)).isoformat())')"

expect 409 "schedule before venue projection" "$gateway/api/v1/tenant/venues/$venue/operating-hours" -H "$owner"
[[ "$(json 'd["error"]["code"]')" == VENUE_NOT_SYNCED ]] || { echo "FAIL expected VENUE_NOT_SYNCED"; failures=$((failures + 1)); }
sync_projection

week='{"version":0,"days":[{"day_of_week":0,"opens":"06:00","closes":"22:00"},{"day_of_week":1,"opens":"06:00","closes":"22:00"},{"day_of_week":2,"opens":"06:00","closes":"22:00"},{"day_of_week":3,"opens":"06:00","closes":"22:00"},{"day_of_week":4,"opens":"06:00","closes":"22:00"},{"day_of_week":5,"opens":"06:00","closes":"22:00"},{"day_of_week":6,"opens":"06:00","closes":"22:00"}]}'
expect 403 "venue staff cannot change hours" -X PUT "$gateway/api/v1/tenant/venues/$venue/operating-hours" -H "$staff" -H "$json_header" -d "$week"
expect 200 "owner saves weekly hours" -X PUT "$gateway/api/v1/tenant/venues/$venue/operating-hours" -H "$owner" -H "$json_header" -d "$week"
expect 409 "stale hours version" -X PUT "$gateway/api/v1/tenant/venues/$venue/operating-hours" -H "$owner" -H "$json_header" -d "$week"
rules='{"version":0,"rules":[{"court_id":null,"day_type":"WEEKDAY","start":"06:00","end":"22:00","price_per_hour_vnd":100000,"priority":0},{"court_id":null,"day_type":"WEEKDAY","start":"17:00","end":"21:00","price_per_hour_vnd":150000,"priority":10}]}'
expect 200 "owner saves pricing" -X PUT "$gateway/api/v1/tenant/venues/$venue/pricing-rules" -H "$owner" -H "$json_header" -d "$rules"
[[ "$(json 'len(d["uncovered"])')" == 1 ]] || { echo "FAIL expected weekend uncovered range"; failures=$((failures + 1)); }
expect 400 "overlapping rules rejected" -X PUT "$gateway/api/v1/tenant/venues/$venue/pricing-rules" -H "$owner" -H "$json_header" \
  -d '{"version":1,"rules":[{"court_id":null,"day_type":"WEEKDAY","start":"06:00","end":"12:00","price_per_hour_vnd":1,"priority":0},{"court_id":null,"day_type":"WEEKDAY","start":"11:00","end":"13:00","price_per_hour_vnd":1,"priority":0}]}'

weekday="$(python3 -c 'import datetime; d=datetime.date.today()+datetime.timedelta(days=14); d+=datetime.timedelta(days=(2-d.weekday())%7); print(d.isoformat())')"
expect 200 "staff previews weekday peak price" -X POST "$gateway/api/v1/tenant/venues/$venue/price-quotes" -H "$staff" -H "$json_header" -d "{\"court_id\":\"$court\",\"date\":\"$weekday\",\"start\":\"16:30\",\"end\":\"18:30\"}"
[[ "$(json 'd["total_vnd"]')" == 275000 ]] || { echo "FAIL expected 275000 VND"; failures=$((failures + 1)); }
expect 422 "outside opening hours" -X POST "$gateway/api/v1/tenant/venues/$venue/price-quotes" -H "$staff" -H "$json_header" -d "{\"court_id\":\"$court\",\"date\":\"$weekday\",\"start\":\"22:00\",\"end\":\"23:00\"}"

block="{\"date\":\"$future\",\"start\":\"10:00\",\"end\":\"12:00\",\"reason\":\"MAINTENANCE\"}"
expect 201 "venue staff blocks a court" -X POST "$gateway/api/v1/tenant/courts/$court/blocks" -H "$staff" -H "$json_header" -H 'Idempotency-Key: e2e-block-0001' -d "$block"
block_id="$(json 'd["block"]["id"]')"
expect 201 "same key replays the block" -X POST "$gateway/api/v1/tenant/courts/$court/blocks" -H "$staff" -H "$json_header" -H 'Idempotency-Key: e2e-block-0001' -d "$block"
[[ "$(json 'd["block"]["id"]')" == "$block_id" ]] || { echo "FAIL replay returned another block"; failures=$((failures + 1)); }
expect 422 "same key with another body" -X POST "$gateway/api/v1/tenant/courts/$court/blocks" -H "$staff" -H "$json_header" -H 'Idempotency-Key: e2e-block-0001' -d "{\"date\":\"$future\",\"start\":\"10:00\",\"end\":\"13:00\",\"reason\":\"MAINTENANCE\"}"
expect 409 "overlapping block" -X POST "$gateway/api/v1/tenant/courts/$court/blocks" -H "$staff" -H "$json_header" -H 'Idempotency-Key: e2e-block-0002' -d "{\"date\":\"$future\",\"start\":\"11:00\",\"end\":\"13:00\",\"reason\":\"OTHER\"}"
[[ "$(json 'len(d["error"]["details"]["conflicts"])')" == 1 ]] || { echo "FAIL expected conflict details"; failures=$((failures + 1)); }
expect 201 "touching block" -X POST "$gateway/api/v1/tenant/courts/$court/blocks" -H "$staff" -H "$json_header" -H 'Idempotency-Key: e2e-block-0003' -d "{\"date\":\"$future\",\"start\":\"12:00\",\"end\":\"13:00\",\"reason\":\"OTHER\"}"
expect 200 "list blocks" "$gateway/api/v1/tenant/venues/$venue/court-blocks?date=$future" -H "$staff"
[[ "$(json 'len(d["items"])')" == 2 ]] || { echo "FAIL expected two blocks"; failures=$((failures + 1)); }
expect 200 "release block" -X DELETE "$gateway/api/v1/tenant/court-blocks/$block_id" -H "$staff"
expect 409 "release twice" -X DELETE "$gateway/api/v1/tenant/court-blocks/$block_id" -H "$staff"

expect 200 "owner changes venue timezone in Identity" -X PATCH "$gateway/api/v1/tenant/venues/$venue" -H "$owner" -H "$json_header" -d '{"timezone":"Asia/Tokyo"}'
sync_projection
expect 200 "Catalog reflects the new timezone" "$gateway/api/v1/tenant/venues/$venue/operating-hours" -H "$owner"
[[ "$(json 'd["timezone"]')" == Asia/Tokyo ]] || { echo "FAIL timezone not propagated"; failures=$((failures + 1)); }
expect 200 "public opening hours" "$gateway/api/v1/venues/$venue/operating-hours"

if ((failures > 0)); then printf '%d check(s) failed. Evidence: %s\n' "$failures" "$run_dir"; exit 1; fi
printf 'Schedule, pricing and court block checks passed. Evidence: %s\n' "$run_dir"
