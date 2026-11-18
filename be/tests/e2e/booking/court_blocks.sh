#!/usr/bin/env bash
# End-to-end check for MVP 2.4-2.7: HTTP -> User Gateway -> Catalog/Booking gRPC
# -> PostgreSQL. See lib.sh for requirements.
#
#   E2E_POSTGRES_URL=postgres://postgres@127.0.0.1:5432/postgres be/tests/e2e/booking/court_blocks.sh
set -euo pipefail
E2E_DATABASE="${E2E_DATABASE:-badminton_e2e_blocks}"
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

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

finish "Schedule, pricing and court block"
