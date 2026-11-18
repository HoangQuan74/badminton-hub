#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../.." && pwd)"
compose_file="$repo_root/be/tests/integration/catalog/compose.yml"
project_name="badminton-catalog-auth-$$"
run_dir="$(mktemp -d /private/tmp/badminton-catalog-auth.XXXXXX)"
exec > >(tee "$run_dir/verification.log") 2>&1
identity_pid=""
catalog_pid=""

cleanup() {
  for process_id in "$catalog_pid" "$identity_pid"; do
    if [[ -n "$process_id" ]]; then
      kill "$process_id" 2>/dev/null || true
      wait "$process_id" 2>/dev/null || true
    fi
  done
  docker compose -p "$project_name" -f "$compose_file" down --remove-orphans
}
trap cleanup EXIT

docker compose -p "$project_name" -f "$compose_file" up -d --wait postgres minio
docker compose -p "$project_name" -f "$compose_file" run --rm identity-migrate
docker compose -p "$project_name" -f "$compose_file" run --rm identity-unit-migrate
docker compose -p "$project_name" -f "$compose_file" run --rm catalog-migrate
db_address="$(docker compose -p "$project_name" -f "$compose_file" port postgres 5432)"
s3_address="$(docker compose -p "$project_name" -f "$compose_file" port minio 9000)"

export TEST_IDENTITY_JWT_SECRET="catalog-e2e-user-signing-secret-with-32-characters"
export TEST_CATALOG_CONTEXT_SECRET="catalog-e2e-context-signing-secret-with-32-characters"
export TEST_CATALOG_SEED_PASSWORD="Password@123"
export TEST_CATALOG_ALLOW_WRITES=1
export TEST_IDENTITY_DATABASE_URL="postgres://catalog_test:catalog_test_local@$db_address/identity_unit_test?sslmode=disable"
export TEST_CATALOG_DATABASE_URL="postgres://catalog_test:catalog_test_local@$db_address/catalog_test?sslmode=disable"
export TEST_CATALOG_S3_ENDPOINT="http://$s3_address"
export TEST_CATALOG_S3_ALLOW_BUCKET_CREATE=1

cd "$repo_root/be/services/identity"
go test -race -count=1 ./...
go build -o "$run_dir/identity" ./cmd/identity
docker compose -p "$project_name" -f "$compose_file" run --rm seed

cd "$repo_root/be/services/catalog"
go build -o "$run_dir/catalog" ./cmd/catalog
# Test fixtures provision only this disposable bucket; production startup never creates buckets.
go test -race -count=1 ./...

export TEST_IDENTITY_DATABASE_URL="postgres://catalog_test:catalog_test_local@$db_address/identity_test?sslmode=disable"
IDENTITY_DATABASE_URL="$TEST_IDENTITY_DATABASE_URL" IDENTITY_JWT_SECRET="$TEST_IDENTITY_JWT_SECRET" \
IDENTITY_GRPC_ADDR="127.0.0.1:0" "$run_dir/identity" >"$run_dir/identity.log" 2>&1 &
identity_pid=$!
CATALOG_DATABASE_URL="$TEST_CATALOG_DATABASE_URL" CATALOG_GATEWAY_CONTEXT_SECRET="$TEST_CATALOG_CONTEXT_SECRET" \
CATALOG_GRPC_ADDR="127.0.0.1:0" CATALOG_S3_ENABLED=true CATALOG_S3_ENDPOINT="$TEST_CATALOG_S3_ENDPOINT" \
CATALOG_S3_REGION=us-east-1 CATALOG_S3_BUCKET=catalog-test CATALOG_S3_ACCESS_KEY=catalogtest \
CATALOG_S3_SECRET_KEY=catalogtest "$run_dir/catalog" >"$run_dir/catalog.log" 2>&1 &
catalog_pid=$!

service_address() {
  local log_file="$1" process_id="$2" address=""
  for attempt in {1..100}; do
    if ! kill -0 "$process_id" 2>/dev/null; then cat "$log_file"; return 1; fi
    address="$(python3 - "$log_file" <<'PY'
import json, sys
for line in open(sys.argv[1]):
    try:
        record = json.loads(line)
    except ValueError:
        continue
    if record.get('msg') == 'grpc server started':
        print(record['address'])
        break
PY
)"
    if [[ -n "$address" ]]; then printf '%s' "$address"; return; fi
    sleep 0.1
  done
  return 1
}
TEST_IDENTITY_GRPC_TARGET="$(service_address "$run_dir/identity.log" "$identity_pid")"
TEST_CATALOG_GRPC_TARGET="$(service_address "$run_dir/catalog.log" "$catalog_pid")"
export TEST_IDENTITY_GRPC_TARGET TEST_CATALOG_GRPC_TARGET
cd "$repo_root/be/gateways/user"
go test -race -count=1 ./...
printf 'Catalog authorization HTTP -> gRPC -> PostgreSQL/S3 checks passed. Evidence: %s\n' "$run_dir"
