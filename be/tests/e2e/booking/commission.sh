#!/usr/bin/env bash
# End-to-end check for MVP 5.6 (platform commission): platform admins manage
# PLATFORM / ORGANIZATION / VENUE rules through the Admin Gateway, the venue
# sees its effective rule, and each hold snapshots the fee and receivable.
# Runs Identity, Catalog, Booking, Payment, Cron and both Gateways as real
# processes. See lib.sh.
#
#   E2E_POSTGRES_URL=postgres://postgres@127.0.0.1:5432/postgres be/tests/e2e/booking/commission.sh
set -euo pipefail
E2E_DATABASE="${E2E_DATABASE:-badminton_e2e_commission}"
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

organization=10000000-0000-4000-8000-000000000001
venue=20000000-0000-4000-8000-000000000001
court=30000000-0000-4000-8000-000000000001
json_header='Content-Type: application/json'
admin="Authorization: Bearer $(login admin@badmintonhub.local /api/v1/admin/auth "$admin_gateway")"
owner="Authorization: Bearer $(login owner@badmintonhub.local)"
staff="Authorization: Bearer $(login venue-staff@badmintonhub.local)"
customer="Authorization: Bearer $(login user@badmintonhub.local /api/v1/auth)"
date="$(python3 -c 'import datetime; print((datetime.date.today() + datetime.timedelta(days=10)).isoformat())')"
rules="$admin_gateway/api/v1/admin/commission-rules"
venue_commission="$gateway/api/v1/tenant/venues/$venue/commission"
sync_projection

week='{"version":0,"days":[{"day_of_week":0,"opens":"06:00","closes":"22:00"},{"day_of_week":1,"opens":"06:00","closes":"22:00"},{"day_of_week":2,"opens":"06:00","closes":"22:00"},{"day_of_week":3,"opens":"06:00","closes":"22:00"},{"day_of_week":4,"opens":"06:00","closes":"22:00"},{"day_of_week":5,"opens":"06:00","closes":"22:00"},{"day_of_week":6,"opens":"06:00","closes":"22:00"}]}'
expect 200 "owner saves hours" -X PUT "$gateway/api/v1/tenant/venues/$venue/operating-hours" -H "$owner" -H "$json_header" -d "$week"
expect 200 "owner saves prices" -X PUT "$gateway/api/v1/tenant/venues/$venue/pricing-rules" -H "$owner" -H "$json_header" \
  -d '{"version":0,"rules":[{"court_id":null,"day_type":"WEEKDAY","start":"06:00","end":"22:00","price_per_hour_vnd":200000,"priority":0},{"court_id":null,"day_type":"WEEKEND","start":"06:00","end":"22:00","price_per_hour_vnd":200000,"priority":0}]}'

hold() { # hold KEY START END -> sets booking_id
  expect 201 "customer holds $2-$3" -X POST "$gateway/api/v1/bookings" -H "$customer" -H "$json_header" -H "Idempotency-Key: $1" \
    -d "{\"court_id\":\"$court\",\"date\":\"$date\",\"start\":\"$2\",\"end\":\"$3\"}"
  booking_id="$(json 'd["booking"]["id"]')"
}
fee_of() { psql "$db_url" -Atc "SELECT platform_fee_vnd || '/' || venue_receivable_vnd || '/' || (commission_snapshot->>'scope') FROM booking.bookings WHERE id = '$1'"; }
same() { [[ "$2" == "$3" ]] && printf 'ok   %s\n' "$1" || { echo "FAIL $1: got $2 want $3"; failures=$((failures + 1)); }; }

# --- who may manage rules ---------------------------------------------------
expect 401 "anonymous cannot list rules" "$rules"
expect 403 "tenant owner token is not an admin" "$rules" -H "$owner"
expect 403 "customer token is not an admin" "$rules" -H "$customer"
expect 200 "admin lists rules" "$rules" -H "$admin"
check "only the seeded platform rule" 'len(d["items"])' 1
check "platform starts at 5%" '(d["items"][0]["scope"], d["items"][0]["rate_bps"], d["items"][0]["max_fee_vnd"])' "('PLATFORM', 500, None)"
platform_id="$(json 'd["items"][0]["id"]')"

# --- venue sees the platform default; customers see nothing -----------------
expect 200 "owner sees the venue commission" "$venue_commission" -H "$owner"
check "platform default applies" '(d["commission"]["scope"], d["commission"]["rate_bps"])' "('PLATFORM', 500)"
expect 200 "venue staff sees it too" "$venue_commission" -H "$staff"
expect 403 "customer cannot read venue commission" "$venue_commission" -H "$customer"
expect 403 "owner cannot read another venue" "$gateway/api/v1/tenant/venues/29999999-0000-4000-8000-000000000001/commission" -H "$owner"

hold e2e-commission-0001 08:00 09:00
same "platform 5% of 200,000 snapshotted" "$(fee_of "$booking_id")" "10000/190000/PLATFORM"
expect 200 "customer reads the booking" "$gateway/api/v1/bookings/$booking_id" -H "$customer"
check "customer response has no commission" '"platform_fee_vnd" in d["booking"] or "venue_receivable_vnd" in d["booking"]' False

# --- organization override with a cap ----------------------------------------
expect 200 "admin sets an organization rule" -X PUT "$rules" -H "$admin" -H "$json_header" \
  -d "{\"scope\":\"ORGANIZATION\",\"organization_id\":\"$organization\",\"rate_bps\":800,\"max_fee_vnd\":12000,\"note\":\"launch deal\",\"version\":0}"
org_rule="$(json 'd["rule"]["id"]')"
check "organization rule version 1" 'd["rule"]["version"]' 1
expect 409 "creating the same target again conflicts" -X PUT "$rules" -H "$admin" -H "$json_header" \
  -d "{\"scope\":\"ORGANIZATION\",\"organization_id\":\"$organization\",\"rate_bps\":100,\"version\":0}"
check "conflict code" 'd["error"]["code"]' VERSION_CONFLICT
expect 400 "rate above 100% rejected" -X PUT "$rules" -H "$admin" -H "$json_header" -d '{"scope":"PLATFORM","rate_bps":10001,"version":1}'
expect 400 "cap below minimum rejected" -X PUT "$rules" -H "$admin" -H "$json_header" \
  -d "{\"scope\":\"VENUE\",\"venue_id\":\"$venue\",\"min_fee_vnd\":5000,\"max_fee_vnd\":1000,\"version\":0}"
expect 200 "preview for the venue" -X POST "$rules/preview" -H "$admin" -H "$json_header" \
  -d "{\"organization_id\":\"$organization\",\"venue_id\":\"$venue\",\"amount_vnd\":200000}"
check "8% capped at 12,000" '(d["rule"]["scope"], d["platform_fee_vnd"], d["venue_receivable_vnd"])' "('ORGANIZATION', 12000, 188000)"
expect 200 "owner sees the organization rule" "$venue_commission" -H "$owner"
check "organization rule applies, note hidden" '(d["commission"]["scope"], d["commission"]["max_fee_vnd"], "note" in d["commission"])' "('ORGANIZATION', 12000, False)"

hold e2e-commission-0002 09:00 10:00
same "organization rule snapshotted" "$(fee_of "$booking_id")" "12000/188000/ORGANIZATION"

# --- venue override: flat fee ------------------------------------------------
expect 200 "admin sets a venue rule" -X PUT "$rules" -H "$admin" -H "$json_header" \
  -d "{\"scope\":\"VENUE\",\"venue_id\":\"$venue\",\"rate_bps\":0,\"fixed_fee_vnd\":7000,\"version\":0}"
venue_rule="$(json 'd["rule"]["id"]')"
hold e2e-commission-0003 10:00 11:00
venue_booking="$booking_id"
same "venue flat fee snapshotted" "$(fee_of "$venue_booking")" "7000/193000/VENUE"

# Changing the rule never touches existing bookings.
expect 200 "admin edits the venue rule" -X PUT "$rules" -H "$admin" -H "$json_header" \
  -d "{\"scope\":\"VENUE\",\"venue_id\":\"$venue\",\"rate_bps\":1000,\"version\":1}"
check "venue rule version 2" 'd["rule"]["version"]' 2
expect 409 "stale edit conflicts" -X PUT "$rules" -H "$admin" -H "$json_header" \
  -d "{\"scope\":\"VENUE\",\"venue_id\":\"$venue\",\"rate_bps\":200,\"version\":1}"
same "earlier booking keeps its fee" "$(fee_of "$venue_booking")" "7000/193000/VENUE"

# --- removing overrides -------------------------------------------------------
expect 409 "stale delete conflicts" -X DELETE "$rules/$venue_rule?version=1" -H "$admin"
expect 204 "admin removes the venue rule" -X DELETE "$rules/$venue_rule?version=2" -H "$admin"
expect 404 "second delete" -X DELETE "$rules/$venue_rule?version=2" -H "$admin"
expect 400 "platform rule cannot be deleted" -X DELETE "$rules/$platform_id?version=1" -H "$admin"
expect 200 "owner falls back to the organization rule" "$venue_commission" -H "$owner"
check "organization rule again" 'd["commission"]["scope"]' ORGANIZATION
expect 200 "admin lists rules" "$rules" -H "$admin"
check "platform and organization rules remain" '[item["scope"] for item in d["items"]]' "['PLATFORM', 'ORGANIZATION']"
changes="$(psql "$db_url" -Atc "SELECT string_agg(action, ',' ORDER BY created_at) FROM booking.commission_rule_changes WHERE rule_id IN ('$org_rule', '$venue_rule')")"
same "every change audited" "$changes" "UPSERT,UPSERT,UPSERT,DELETE"

finish "Commission"
