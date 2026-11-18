# Thanh toán chuyển khoản thủ công (MVP mục 5)

Phạm vi: mục 5 trong [`mvp-phase1.md`](mvp-phase1.md), làm ngày 2026-11-18. Cổng
thanh toán online (màn hình giả lập, callback có chữ ký) để sau.

## Quyết định đã chốt với user

| # | Quyết định |
|---|-----------|
| M1 | **Chuyển khoản thủ công trước.** Khách chuyển thẳng vào tài khoản của sân, rồi upload ảnh làm bằng chứng |
| M2 | **Owner/staff của tenant duyệt**, không phải admin nền tảng: tiền vào tài khoản của sân nên chỉ sân xem được sao kê. Owner, tenant staff và venue staff của venue đều duyệt được |
| M3 | **Hold 15 phút** (`BOOKING_HOLD_TTL`, trước là 5 phút) để chuyển khoản và gửi ảnh. Gửi ảnh xong, booking sang `PAYMENT_REVIEW` và **giữ sân tới khi duyệt hoặc tới giờ chơi**; tới giờ chơi chưa ai duyệt thì hết hạn |
| M4 | **Tài khoản nhận tiền theo venue, chỉ owner sửa.** Quyền sửa cho staff sẽ thêm khi làm phần permission |
| M5 | **Payment báo Booking bằng gRPC đồng bộ, idempotent** (`SubmitPayment`, `ApplyPaymentDecision`), không qua Kafka. Payment lưu quyết định trước; Booking tạm lỗi thì quyết định ở trạng thái chờ và Cron gửi lại. Đây là ngoại lệ có chủ đích so với quy ước "việc bất đồng bộ giữa service đi qua Kafka": duyệt là lệnh cần kết quả ngay |

## Luồng

```text
Owner ─PUT /tenant/venues/:id/payment-account (+ /qr)─► Payment: venue_payment_accounts (+ lịch sử)
Khách ─POST /bookings─► Booking: PENDING_PAYMENT, hold 15 phút
Khách ─POST /bookings/:id/payment─► Payment
        Booking.GetPayableBooking (số tiền, hạn, đúng khách) + tài khoản venue
        → payment AWAITING_TRANSFER: bản chụp tài khoản + mã nội dung chuyển khoản BHxxxxxxxx
Khách ─POST /bookings/:id/payment/evidence (ảnh)─► Payment
        Booking.SubmitPayment: PENDING_PAYMENT → PAYMENT_REVIEW, hold_expires_at = starts_at
        → lưu ảnh + payment PENDING_REVIEW (một transaction)
Staff ─GET /tenant/venues/:id/payments?status=PENDING_REVIEW, GET .../evidence─► Payment
Staff ─POST /tenant/payments/:id/approve|reject─► Payment
        lưu quyết định (SUCCEEDED | FAILED, booking_sync = PENDING)
        Booking.ApplyPaymentDecision: → CONFIRMED (+ outbox booking.confirmed.v1) | → PAYMENT_FAILED (trả sân)
        ok → booking_sync DONE · Booking từ chối → payment EXPIRED · Booking không trả lời → Cron gửi lại
Cron  ─mỗi 30s─► Payment.SyncBookingDecisions (quyết định còn chờ) và Booking.ExpireHolds
```

## Trạng thái

Booking: `PENDING_PAYMENT → PAYMENT_REVIEW → CONFIRMED | PAYMENT_FAILED | EXPIRED`
(`docs/design/04-booking-state-machine.md`).

Payment: `AWAITING_TRANSFER → PENDING_REVIEW → SUCCEEDED | FAILED`; `EXPIRED` khi
hold hết hạn trước lúc gửi ảnh, hoặc khi Booking từ chối quyết định vì đã quá giờ
chơi. Một booking có tối đa một payment đang mở (unique index một phần).

## Đúng đắn và bảo mật

- **Số tiền** luôn lấy từ Booking; client không gửi số tiền.
- **Tài khoản bị đổi giữa chừng:** payment lưu bản chụp tài khoản (`payee`) lúc
  bắt đầu, nên khách và người duyệt thấy đúng tài khoản khách đã chuyển. Mọi
  phiên bản tài khoản nằm trong `venue_payment_account_changes` (ai đổi, lúc nào).
- **Hold hết hạn đúng lúc khách gửi ảnh:** gọi Booking trước. Booking khoá dòng
  booking và quyết định; nếu đã hết hạn thì payment chuyển `EXPIRED`, ảnh không
  được lưu.
- **Lưu ảnh lỗi sau khi Booking đã chuyển trạng thái:** khách gửi lại;
  `SubmitPayment` lặp lại không đổi gì.
- **Hai người duyệt cùng lúc:** `UPDATE ... WHERE status = 'PENDING_REVIEW'`; người
  sau nhận `PAYMENT_NOT_REVIEWABLE`, hoặc 200 nếu cùng quyết định.
- **Booking tạm lỗi khi duyệt:** quyết định đã lưu (`booking_synced = false`), FE
  báo "đang cập nhật", Cron gửi lại tới khi Booking xác nhận.
- **Ảnh:** chỉ nhận JPEG/PNG/WebP, tối đa 5 MiB, nhận dạng theo nội dung chứ không
  theo đuôi file; trả về với `nosniff` và `Cache-Control: private, no-store`. Ảnh
  của khách chỉ khách đó và owner/staff của venue xem được; người khác nhận 404.
- **Lưu ảnh trong PostgreSQL** (`payment.files`, sau port repository): ảnh nhỏ,
  ghi cùng transaction với trạng thái nên không có file mồ côi, và chạy được
  e2e không cần MinIO. Khi lượng ảnh lớn thì chuyển sang object storage sau
  cùng port đó.

## API (User Gateway)

Chi tiết: `contracts/openapi/user-gateway.yaml` (tag Payment).

```text
POST /api/v1/bookings/{booking_id}/payment             khách; lấy hoặc tạo payment đang mở
GET  /api/v1/bookings/{booking_id}/payment             khách
GET  /api/v1/bookings/{booking_id}/payment/qr          khách; ảnh QR trong bản chụp tài khoản
POST /api/v1/bookings/{booking_id}/payment/evidence    khách; multipart "file"
GET  /api/v1/bookings/{booking_id}/payment/evidence    khách
GET  /api/v1/tenant/venues/{venue_id}/payment-account  owner/staff của venue
PUT  /api/v1/tenant/venues/{venue_id}/payment-account  owner; version 0 để tạo
PUT  /api/v1/tenant/venues/{venue_id}/payment-account/qr   owner; multipart "file"
GET  /api/v1/tenant/venues/{venue_id}/payment-account/qr   owner/staff
GET  /api/v1/tenant/venues/{venue_id}/payments?status=     owner/staff
GET  /api/v1/tenant/payments/{payment_id}/evidence     owner/staff
POST /api/v1/tenant/payments/{payment_id}/approve      owner/staff
POST /api/v1/tenant/payments/{payment_id}/reject       owner/staff; bắt buộc note
```

Mã lỗi: `PAYMENT_ACCOUNT_NOT_CONFIGURED`, `BOOKING_NOT_PAYABLE`,
`EVIDENCE_ALREADY_SUBMITTED`, `PAYMENT_NOT_REVIEWABLE` (409), `IMAGE_INVALID` (400),
`VERSION_CONFLICT` (409), `DEPENDENCY_UNAVAILABLE` (503).

## Đã giao

| Phần | Nội dung |
|------|---------|
| Booking | Migration `000003_payment_review` (trạng thái `PAYMENT_REVIEW`, `booking.outbox_events`); RPC `SubmitPayment`, `ApplyPaymentDecision`; `GetPayableBooking` trả kèm booking; outbox relay (`BOOKING_KAFKA_*`); hold mặc định 15 phút |
| Payment | Migration `000002_manual_transfer` (`files`, `venue_payment_accounts`, lịch sử, cột mới của `payment_intents`); domain, repository sqlc, client Booking, gRPC server, config `PAYMENT_CRON_CONTEXT_SECRET` |
| Cron | Job `sync_payment_decisions` (`CRON_PAYMENT_*`) |
| User Gateway | Các route ở trên; giới hạn gRPC 6 MiB cho ảnh |
| FE | Khách: khối "Thanh toán chuyển khoản" trên `/bookings/:id` (tài khoản, nút sao chép, QR, chọn ảnh có xem trước, trạng thái chờ duyệt/đã duyệt/từ chối, tự cập nhật khi đang chờ duyệt). Tenant: tab "Tài khoản nhận tiền" (owner sửa, staff xem) và "Duyệt chuyển khoản" (lọc trạng thái, xem ảnh, duyệt, từ chối kèm lý do) trong `/venues/:id/settings` |
| Test | Unit + integration (PostgreSQL thật) cho Booking và Payment; test Gateway; e2e `be/tests/e2e/booking/manual_payment.sh` |

## Chưa làm

- Thu hoa hồng nền tảng: phí đã tính và lưu trên booking (5.6, `commission.md`); thu khi làm payout.
- Cổng online/mock có callback ký (5.7) và các event `payment.*`.
- Quyền staff sửa tài khoản nhận tiền (chờ phần permission).
- Báo khách/sân khi có quyết định (mục 8); hiện khách thấy khi mở trang booking.
- Admin xem danh sách payment (9.2).
