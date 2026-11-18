#!/usr/bin/env bash
# End-to-end check for MVP section 5 (manual bank transfer): the venue owner
# sets the receiving account and QR, the customer starts a payment and uploads
# transfer evidence, venue staff approve or reject it, and Booking confirms or
# frees the court. Runs Identity, Catalog, Booking, Payment, Cron and both
# Gateways as real processes. See lib.sh.
#
#   E2E_POSTGRES_URL=postgres://postgres@127.0.0.1:5432/postgres be/tests/e2e/booking/manual_payment.sh
set -euo pipefail
E2E_DATABASE="${E2E_DATABASE:-badminton_e2e_payment}"
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

venue=20000000-0000-4000-8000-000000000001
court=30000000-0000-4000-8000-000000000001
json_header='Content-Type: application/json'
owner="Authorization: Bearer $(login owner@badmintonhub.local)"
staff="Authorization: Bearer $(login venue-staff@badmintonhub.local)"
customer="Authorization: Bearer $(login user@badmintonhub.local /api/v1/auth)"
other="Authorization: Bearer $(login staff@badmintonhub.local)"
date="$(python3 -c 'import datetime; print((datetime.date.today() + datetime.timedelta(days=10)).isoformat())')"
proof="$run_dir/proof.png"
python3 -c 'import sys; sys.stdout.buffer.write(b"\x89PNG\r\n\x1a\n" + bytes(64))' >"$proof"
printf 'not an image' >"$run_dir/proof.txt"
sync_projection

week='{"version":0,"days":[{"day_of_week":0,"opens":"06:00","closes":"22:00"},{"day_of_week":1,"opens":"06:00","closes":"22:00"},{"day_of_week":2,"opens":"06:00","closes":"22:00"},{"day_of_week":3,"opens":"06:00","closes":"22:00"},{"day_of_week":4,"opens":"06:00","closes":"22:00"},{"day_of_week":5,"opens":"06:00","closes":"22:00"},{"day_of_week":6,"opens":"06:00","closes":"22:00"}]}'
expect 200 "owner saves hours" -X PUT "$gateway/api/v1/tenant/venues/$venue/operating-hours" -H "$owner" -H "$json_header" -d "$week"
expect 200 "owner saves prices" -X PUT "$gateway/api/v1/tenant/venues/$venue/pricing-rules" -H "$owner" -H "$json_header" \
  -d '{"version":0,"rules":[{"court_id":null,"day_type":"WEEKDAY","start":"06:00","end":"22:00","price_per_hour_vnd":100000,"priority":0},{"court_id":null,"day_type":"WEEKEND","start":"06:00","end":"22:00","price_per_hour_vnd":100000,"priority":0}]}'

hold() { # hold KEY START END -> sets booking_id
  expect 201 "customer holds $2-$3" -X POST "$gateway/api/v1/bookings" -H "$customer" -H "$json_header" -H "Idempotency-Key: $1" \
    -d "{\"court_id\":\"$court\",\"date\":\"$date\",\"start\":\"$2\",\"end\":\"$3\"}"
  booking_id="$(json 'd["booking"]["id"]')"
}
upload() { # upload STATUS DESCRIPTION AUTH URL FILE
  expect "$1" "$2" -X "${UPLOAD_METHOD:-POST}" "$4" -H "$3" -F "file=@$5"
}
booking_status() { psql "$db_url" -Atc "SELECT status FROM booking.bookings WHERE id = '$1'"; }

# --- 5.1 receiving account -------------------------------------------------
hold e2e-pay-0001 17:00 18:00
first="$booking_id"
expect 409 "no account yet" -X POST "$gateway/api/v1/bookings/$first/payment" -H "$customer"
check "account missing reason" 'd["error"]["code"]' PAYMENT_ACCOUNT_NOT_CONFIGURED
account='{"bank_name":"Vietcombank","account_number":"0123 456 789","account_name":"SAN CAU LONG DEMO","version":0}'
expect 403 "venue staff cannot set the account" -X PUT "$gateway/api/v1/tenant/venues/$venue/payment-account" -H "$staff" -H "$json_header" -d "$account"
expect 200 "owner sets the account" -X PUT "$gateway/api/v1/tenant/venues/$venue/payment-account" -H "$owner" -H "$json_header" -d "$account"
check "account number normalized" 'd["account"]["account_number"]' 0123456789
expect 409 "stale account version" -X PUT "$gateway/api/v1/tenant/venues/$venue/payment-account" -H "$owner" -H "$json_header" -d "$account"
UPLOAD_METHOD=PUT upload 200 "owner uploads the QR" "$owner" "$gateway/api/v1/tenant/venues/$venue/payment-account/qr" "$proof"
check "account has QR" 'd["account"]["has_qr"]' True
expect 200 "venue staff reads the account" "$gateway/api/v1/tenant/venues/$venue/payment-account" -H "$staff"
check "staff sees version 2" 'd["account"]["version"]' 2

# --- 5.2 customer pays -------------------------------------------------------
expect 200 "customer starts the payment" -X POST "$gateway/api/v1/bookings/$first/payment" -H "$customer"
payment_id="$(json 'd["payment"]["id"]')"
check "awaiting transfer" 'd["payment"]["status"]' AWAITING_TRANSFER
check "amount from the booking" 'd["payment"]["amount_vnd"]' 100000
check "payee snapshot" 'd["payment"]["payee"]["account_number"]' 0123456789
check "transfer reference" 'd["payment"]["transfer_reference"].startswith("BH") and len(d["payment"]["transfer_reference"]) == 10' True
expect 200 "start again returns the same payment" -X POST "$gateway/api/v1/bookings/$first/payment" -H "$customer"
check "same payment" 'd["payment"]["id"]' "$payment_id"
expect 200 "customer sees the QR" "$gateway/api/v1/bookings/$first/payment/qr" -H "$customer"
expect 404 "other users cannot see the payment" "$gateway/api/v1/bookings/$first/payment" -H "$other"

# --- 5.3 evidence keeps the court ---------------------------------------------
upload 400 "text is not evidence" "$customer" "$gateway/api/v1/bookings/$first/payment/evidence" "$run_dir/proof.txt"
upload 200 "customer uploads evidence" "$customer" "$gateway/api/v1/bookings/$first/payment/evidence" "$proof"
check "pending review" 'd["payment"]["status"]' PENDING_REVIEW
[[ "$(booking_status "$first")" == PAYMENT_REVIEW ]] || { echo "FAIL booking not in review"; failures=$((failures + 1)); }
upload 409 "evidence only once" "$customer" "$gateway/api/v1/bookings/$first/payment/evidence" "$proof"
start_cron 1s
sleep 2
[[ "$(booking_status "$first")" == PAYMENT_REVIEW ]] || { echo "FAIL Cron expired a booking in review"; failures=$((failures + 1)); }
expect 200 "booking shows review" "$gateway/api/v1/bookings/$first" -H "$customer"
check "review keeps the court until start" 'd["booking"]["hold_expires_at"] == d["booking"]["starts_at"]' True

# --- 5.4 approval confirms -----------------------------------------------------
expect 200 "staff sees the review queue" "$gateway/api/v1/tenant/venues/$venue/payments?status=PENDING_REVIEW" -H "$staff"
check "queue has the payment" "[p['id'] for p in d['items']] == ['$payment_id']" True
expect 200 "staff opens the evidence" "$gateway/api/v1/tenant/payments/$payment_id/evidence" -H "$staff"
expect 400 "rejection needs a note" -X POST "$gateway/api/v1/tenant/payments/$payment_id/reject" -H "$staff" -H "$json_header" -d '{}'
expect 200 "staff approves" -X POST "$gateway/api/v1/tenant/payments/$payment_id/approve" -H "$staff" -H "$json_header" -d '{"note":"seen on statement"}'
check "payment succeeded" 'd["payment"]["status"]' SUCCEEDED
check "booking synced" 'd["payment"]["booking_synced"]' True
expect 200 "approve again is a no-op" -X POST "$gateway/api/v1/tenant/payments/$payment_id/approve" -H "$owner"
expect 409 "cannot reject after approval" -X POST "$gateway/api/v1/tenant/payments/$payment_id/reject" -H "$owner" -H "$json_header" -d '{"note":"no"}'
check "not reviewable" 'd["error"]["code"]' PAYMENT_NOT_REVIEWABLE
expect 200 "customer sees the confirmation" "$gateway/api/v1/bookings/$first" -H "$customer"
check "booking confirmed" 'd["booking"]["status"]' CONFIRMED
events="$(psql "$db_url" -Atc "SELECT COUNT(*) FROM booking.outbox_events WHERE aggregate_id = '$first' AND event_type = 'booking.confirmed.v1'")"
[[ "$events" == 1 ]] || { echo "FAIL booking.confirmed.v1 events: $events"; failures=$((failures + 1)); }
fees="$(psql "$db_url" -Atc "SELECT payload->'payload'->>'platform_fee_vnd' || '/' || (payload->'payload'->>'venue_receivable_vnd') FROM booking.outbox_events WHERE aggregate_id = '$first'")"
[[ "$fees" == 5000/95000 ]] || { echo "FAIL booking.confirmed.v1 commission: $fees"; failures=$((failures + 1)); }
transitions="$(psql "$db_url" -Atc "SELECT string_agg(COALESCE(from_status,'-') || '>' || to_status || ':' || actor_type, ',' ORDER BY created_at) FROM booking.booking_transitions WHERE booking_id = '$first'")"
[[ "$transitions" == "->PENDING_PAYMENT:CUSTOMER,PENDING_PAYMENT>PAYMENT_REVIEW:CUSTOMER,PAYMENT_REVIEW>CONFIRMED:STAFF" ]] || { echo "FAIL transitions: $transitions"; failures=$((failures + 1)); }

# --- 5.5 rejection frees the court -------------------------------------------
hold e2e-pay-0002 19:00 20:00
second="$booking_id"
expect 200 "second payment" -X POST "$gateway/api/v1/bookings/$second/payment" -H "$customer"
second_payment="$(json 'd["payment"]["id"]')"
upload 200 "second evidence" "$customer" "$gateway/api/v1/bookings/$second/payment/evidence" "$proof"
expect 200 "staff rejects" -X POST "$gateway/api/v1/tenant/payments/$second_payment/reject" -H "$staff" -H "$json_header" -d '{"note":"money not received"}'
check "payment failed" 'd["payment"]["status"]' FAILED
expect 200 "rejected booking" "$gateway/api/v1/bookings/$second" -H "$customer"
check "booking payment failed" 'd["booking"]["status"]' PAYMENT_FAILED
expect 200 "rejected slot is offered again" "$gateway/api/v1/venues/$venue/availability?date=$date&duration=60"
check "19:00 offered again" "any(s['court_id'] == '$court' and s['start'] == '19:00' for s in d['slots'])" True

# --- an expired hold cannot be paid -------------------------------------------
hold e2e-pay-0003 20:00 21:00
third="$booking_id"
expect 200 "third payment" -X POST "$gateway/api/v1/bookings/$third/payment" -H "$customer"
psql "$db_url" -q -v ON_ERROR_STOP=1 -c "UPDATE booking.bookings SET hold_expires_at = NOW() - interval '1 second' WHERE id = '$third'"
upload 409 "evidence after the hold expired" "$customer" "$gateway/api/v1/bookings/$third/payment/evidence" "$proof"
check "not payable" 'd["error"]["code"]' BOOKING_NOT_PAYABLE

finish "Manual bank-transfer payment"
