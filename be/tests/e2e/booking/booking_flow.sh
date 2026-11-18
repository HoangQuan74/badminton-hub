#!/usr/bin/env bash
# End-to-end check for MVP sections 1-4: venue publication review, search,
# availability, customer holds, history and hold expiry through Cron, using
# real Identity, Catalog, Booking, Cron and both Gateways. See lib.sh.
#
#   E2E_POSTGRES_URL=postgres://postgres@127.0.0.1:5432/postgres be/tests/e2e/booking/booking_flow.sh
set -euo pipefail
E2E_DATABASE="${E2E_DATABASE:-badminton_e2e_booking}"
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

venue=20000000-0000-4000-8000-000000000001
draft_venue=20000000-0000-4000-8000-000000000003
court=30000000-0000-4000-8000-000000000001
json_header='Content-Type: application/json'
owner="Authorization: Bearer $(login owner@badmintonhub.local)"
staff="Authorization: Bearer $(login venue-staff@badmintonhub.local)"
customer="Authorization: Bearer $(login user@badmintonhub.local /api/v1/auth)"
admin="Authorization: Bearer $(login admin@badmintonhub.local /api/v1/admin/auth "$admin_gateway")"
date="$(python3 -c 'import datetime; print((datetime.date.today() + datetime.timedelta(days=10)).isoformat())')"
sync_projection

# --- 2.8 venue publication -------------------------------------------------
expect 409 "published venue cannot be resubmitted" -X POST "$gateway/api/v1/tenant/venues/$venue/submit" -H "$owner"
expect 403 "venue staff cannot submit" -X POST "$gateway/api/v1/tenant/venues/$draft_venue/submit" -H "$staff"
expect 200 "owner submits draft venue" -X POST "$gateway/api/v1/tenant/venues/$draft_venue/submit" -H "$owner"
check "submitted status" 'd["venue"]["status"]' PENDING_APPROVAL
expect 401 "review queue needs a token" "$admin_gateway/api/v1/admin/venues"
expect 200 "admin sees the review queue" "$admin_gateway/api/v1/admin/venues" -H "$admin"
check "queue contains the venue" "any(v['id'] == '$draft_venue' for v in d['items'])" True
expect 403 "tenant owner cannot review" -X POST "$admin_gateway/api/v1/admin/venues/$draft_venue/publish" -H "$owner" -H "$json_header" -d '{}'
expect 200 "admin publishes the venue" -X POST "$admin_gateway/api/v1/admin/venues/$draft_venue/publish" -H "$admin" -H "$json_header" -d '{"note":"OK"}'
check "published status" 'd["venue"]["status"]' PUBLISHED
expect 409 "second review conflicts" -X POST "$admin_gateway/api/v1/admin/venues/$draft_venue/return" -H "$admin" -H "$json_header" -d '{}'
sync_projection

# --- schedule and pricing for the seeded venue --------------------------------
week='{"version":0,"days":[{"day_of_week":0,"opens":"06:00","closes":"22:00"},{"day_of_week":1,"opens":"06:00","closes":"22:00"},{"day_of_week":2,"opens":"06:00","closes":"22:00"},{"day_of_week":3,"opens":"06:00","closes":"22:00"},{"day_of_week":4,"opens":"06:00","closes":"22:00"},{"day_of_week":5,"opens":"06:00","closes":"22:00"},{"day_of_week":6,"opens":"06:00","closes":"22:00"}]}'
expect 200 "owner saves hours" -X PUT "$gateway/api/v1/tenant/venues/$venue/operating-hours" -H "$owner" -H "$json_header" -d "$week"
expect 200 "owner saves prices" -X PUT "$gateway/api/v1/tenant/venues/$venue/pricing-rules" -H "$owner" -H "$json_header" \
  -d '{"version":0,"rules":[{"court_id":null,"day_type":"WEEKDAY","start":"06:00","end":"22:00","price_per_hour_vnd":100000,"priority":0},{"court_id":null,"day_type":"WEEKEND","start":"06:00","end":"22:00","price_per_hour_vnd":100000,"priority":0}]}'

# --- 3.3 search and 3.4 availability ------------------------------------------
expect 200 "text search" "$gateway/api/v1/venue-search?q=smash"
check "text search finds the newly published venue" "any(v['id'] == '$draft_venue' for v in d['items'])" True
expect 200 "search by date and budget" "$gateway/api/v1/venue-search?date=$date&start=17:00&end=21:00&duration=60&max_price=200000"
check "priced venue found" "[v['id'] for v in d['items']] == ['$venue'] and d['items'][0]['min_price_vnd'] == 100000" True
expect 200 "budget below the price" "$gateway/api/v1/venue-search?date=$date&duration=60&max_price=50000"
check "nothing under budget" 'len(d["items"])' 0
expect 200 "availability" "$gateway/api/v1/venues/$venue/availability?date=$date&duration=60"
check "slot 17:00 on the court is free" "any(s['court_id'] == '$court' and s['start'] == '17:00' for s in d['slots'])" True
expect 404 "draft venues are hidden" "$gateway/api/v1/venues/20000000-0000-4000-8000-000000000099/availability?date=$date"

# --- 4.x holds ----------------------------------------------------------------
hold="{\"court_id\":\"$court\",\"date\":\"$date\",\"start\":\"17:00\",\"end\":\"18:00\"}"
expect 401 "hold needs a signed-in customer" -X POST "$gateway/api/v1/bookings" -H "$json_header" -H 'Idempotency-Key: e2e-hold-0001' -d "$hold"
expect 201 "customer holds a slot" -X POST "$gateway/api/v1/bookings" -H "$customer" -H "$json_header" -H 'Idempotency-Key: e2e-hold-0001' -d "$hold"
booking_id="$(json 'd["booking"]["id"]')"
check "hold status" 'd["booking"]["status"]' PENDING_PAYMENT
check "server price snapshot" 'd["booking"]["total_vnd"]' 100000
check "hold expiry is set" 'd["booking"]["hold_expires_at"] is not None' True
expect 201 "retry replays the hold" -X POST "$gateway/api/v1/bookings" -H "$customer" -H "$json_header" -H 'Idempotency-Key: e2e-hold-0001' -d "$hold"
check "same booking" 'd["booking"]["id"]' "$booking_id"
expect 409 "another customer cannot take the slot" -X POST "$gateway/api/v1/bookings" -H "$owner" -H "$json_header" -H 'Idempotency-Key: e2e-hold-0002' \
  -d "{\"court_id\":\"$court\",\"date\":\"$date\",\"start\":\"17:30\",\"end\":\"18:30\"}"
check "slot unavailable reason" 'd["error"]["code"]' BOOKING_SLOT_UNAVAILABLE
expect 409 "staff cannot block over a hold" -X POST "$gateway/api/v1/tenant/courts/$court/blocks" -H "$staff" -H "$json_header" -H 'Idempotency-Key: e2e-block-0009' \
  -d "{\"date\":\"$date\",\"start\":\"17:00\",\"end\":\"17:30\",\"reason\":\"OTHER\"}"
expect 422 "hold outside hours" -X POST "$gateway/api/v1/bookings" -H "$customer" -H "$json_header" -H 'Idempotency-Key: e2e-hold-0003' \
  -d "{\"court_id\":\"$court\",\"date\":\"$date\",\"start\":\"22:00\",\"end\":\"23:00\"}"
expect 200 "held slot leaves availability" "$gateway/api/v1/venues/$venue/availability?date=$date&duration=60"
check "17:00 no longer offered" "any(s['court_id'] == '$court' and s['start'] == '17:00' for s in d['slots'])" False

expect 200 "customer history" "$gateway/api/v1/bookings" -H "$customer"
check "history contains the hold" "d['items'][0]['id']" "$booking_id"
expect 200 "customer reads the booking" "$gateway/api/v1/bookings/$booking_id" -H "$customer"
expect 404 "other users cannot read it" "$gateway/api/v1/bookings/$booking_id" -H "$owner"

# --- 4.7 expiry through Cron --------------------------------------------------
psql "$db_url" -q -v ON_ERROR_STOP=1 -c "UPDATE booking.bookings SET hold_expires_at = NOW() - interval '1 second' WHERE id = '$booking_id'"
start_cron 1s
for _ in {1..50}; do
  status="$(psql "$db_url" -Atc "SELECT status FROM booking.bookings WHERE id = '$booking_id'")"
  [[ "$status" == EXPIRED ]] && break
  sleep 0.2
done
expect 200 "booking after Cron" "$gateway/api/v1/bookings/$booking_id" -H "$customer"
check "Cron expired the hold" 'd["booking"]["status"]' EXPIRED
expect 200 "slot is offered again" "$gateway/api/v1/venues/$venue/availability?date=$date&duration=60"
check "17:00 offered again" "any(s['court_id'] == '$court' and s['start'] == '17:00' for s in d['slots'])" True
transitions="$(psql "$db_url" -Atc "SELECT string_agg(COALESCE(from_status,'-') || '>' || to_status || ':' || actor_type, ',' ORDER BY created_at) FROM booking.booking_transitions WHERE booking_id = '$booking_id'")"
[[ "$transitions" == "->PENDING_PAYMENT:CUSTOMER,PENDING_PAYMENT>EXPIRED:SYSTEM" ]] || { echo "FAIL transitions: $transitions"; failures=$((failures + 1)); }

finish "Venue review, search, availability, hold and expiry"
