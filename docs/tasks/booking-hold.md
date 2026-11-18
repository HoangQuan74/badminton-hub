# Đặt sân: duyệt venue, tìm sân, giữ chỗ (MVP 1–4) và tách Payment

Phạm vi: các mục còn thiếu từ 1 đến 4 trong [`mvp-phase1.md`](mvp-phase1.md), cộng với dựng
service Payment riêng. Làm ngày 2026-11-18.

## Quyết định đã chốt với user

| # | Quyết định |
|---|-----------|
| P1 | **Payment là service riêng.** Đợt này chỉ dựng khung và contract; logic thanh toán mock và xác nhận booking làm ở mục 5 |
| P2 | **Hold hết hạn qua service Cron riêng.** Cron gọi `Booking.ExpireHolds`; Booking giữ trạng thái và lock job. Ngoài ra Booking tự hết hạn hold quá hạn trên cùng sân khi có người giữ chỗ hoặc khoá sân, và slot trống bỏ qua hold quá hạn, nên kết quả đúng ngay cả khi Cron chậm |
| P3 | **Tìm sân theo chữ + ngày giờ + giá.** Không làm toạ độ/bán kính trong MVP |
| P4 | **Làm cả FE** cho admin duyệt venue, owner gửi duyệt, khách tìm sân, chọn slot, giữ chỗ, lịch sử |

## Luồng chính

```text
Owner  ─POST /tenant/venues/:id/submit─► Identity: DRAFT → PENDING_APPROVAL (venue_reviews)
Admin  ─POST /admin/venues/:id/publish─► Identity: → PUBLISHED ─outbox─► Catalog projection
Khách  ─GET /venue-search?q&date&start&end&duration&max_price─► Gateway
         Identity.SearchPublicVenues (chữ) + Booking.SearchAvailability (slot trống, giá thấp nhất)
Khách  ─GET /venues/:id/availability?date&duration─► Booking.GetAvailability
         Catalog.ListPricedSlots (giờ mở cửa + giá) − occupancy đang hoạt động − slot quá khứ
Khách  ─POST /bookings (Idempotency-Key)─► Booking.CreateHold
         Catalog.GetCourtPlacement (venue PUBLISHED) + Catalog.QuotePrice (giá, giờ, bước slot)
         TX: claim key → lock sân → hết hạn hold quá hạn → occupancy BOOKING → booking PENDING_PAYMENT → transition
Cron   ─mỗi 30s─► Booking.ExpireHolds: job lock + FOR UPDATE SKIP LOCKED → EXPIRED, nhả sân, transition SYSTEM
Payment (mục 5) ─► Booking.GetPayableBooking / SubmitPayment / ApplyPaymentDecision (gRPC, idempotent; xem manual-payment.md)
```

## Đã giao

| Phần | Nội dung |
|------|---------|
| Identity | Migration `000007_venue_reviews`; RPC `SubmitVenue`, `ListVenueReviews`, `ReviewVenue` (admin), `SearchPublicVenues` (escape `%`/`_`) |
| Catalog | RPC `ListPricedSlots` (chỉ caller Booking): slot theo giờ mở cửa, ngoại lệ, bước slot từng sân và giá; venue chưa đồng bộ/chưa publish bị bỏ qua |
| Booking | Migration `000002_bookings` (`bookings` dùng chung `court_occupancies`, `booking_transitions`); domain `booking` gồm state machine, hold, slot trống, tìm kiếm, lịch sử phân trang keyset, `ExpireHolds`, `GetPayableBooking`. Context Cron/Payment ký riêng, chỉ dùng cho RPC dịch vụ |
| Cron | Service mới: job `expire_holds` gọi Booking theo chu kỳ, xả hết backlog từng lô |
| Payment | Service mới (khung): config, migration `payment_intents` + `provider_callbacks`, contract `payment/v1` đăng ký (RPC trả `Unimplemented`). Mục 5 đã thay khung này bằng luồng chuyển khoản thủ công (`docs/tasks/manual-payment.md`) |
| User Gateway | `POST /api/v1/tenant/venues/:id/submit`, `GET /api/v1/venue-search`, `GET /api/v1/venues/:id/availability`, `POST/GET /api/v1/bookings`, `GET /api/v1/bookings/:id` |
| Admin Gateway | `GET /api/v1/admin/venues`, `POST .../:id/publish`, `POST .../:id/return` |
| FE | Trang chủ tìm sân (bộ lọc trên URL), `/venues/:id` (lưới slot theo sân, giữ chỗ), `/bookings/:id` (đếm ngược 5 phút), `/bookings` (tải thêm); nút "Gửi duyệt" ở tenant; hàng chờ duyệt venue ở admin |

Bảo mật và đúng đắn:

- Khách chỉ thấy booking của mình (booking người khác trả 404). Khi trùng giờ, khách chỉ nhận `BOOKING_SLOT_UNAVAILABLE`, không lộ giờ của người khác.
- Giá do Catalog tính và được lưu snapshot (`pricing_snapshot`, `pricing_version`) cùng mã chính sách huỷ `DEFAULT_V1`.
- Context do Cron/Payment ký không thể dùng làm người dùng tenant/khách, và ngược lại.

## Kiểm chứng

- Unit + integration trên PostgreSQL 17 thật: Identity (gửi duyệt/duyệt/tìm kiếm, outbox), Catalog
  (`ListPricedSlots`), Booking (state machine, hold, trùng giờ, 8 request đồng thời → 1 thành công,
  idempotency, hết hạn lười và qua job, slot trống bỏ qua hold quá hạn, phân trang), Cron, Payment,
  Gateway (route, map lỗi).
- `be/tests/e2e/booking/booking_flow.sh`: 27 bước HTTP + kiểm lịch sử chuyển trạng thái, với Identity,
  Catalog, Booking, Cron, User/Admin Gateway là process thật. `court_blocks.sh` vẫn pass sau khi tách `lib.sh`.
- FE: `lint`, `typecheck`, `build` pass.

## Chưa làm / còn lại

- Chưa kiểm giao diện trên trình duyệt (extension Chrome chưa kết nối khi làm).
- Thanh toán (mục 5): Payment mới có khung; hold chưa thanh toán sẽ hết hạn.
- Chưa giới hạn số hold đang chờ của một khách (rủi ro giữ chỗ tràn lan); đề xuất thêm giới hạn khi làm mục 5.
- Booking chưa có outbox/event (`booking.hold_created.v1`…); làm cùng mục 5 và 8.
- Tìm kiếm gọi slot cho tối đa 50 venue mỗi lần; khi số venue lớn cần phân trang hoặc chỉ mục tìm kiếm.
