# Phase 1 – MVP: chức năng cơ bản cho flow đặt sân

Mục tiêu: một khách hàng hoàn thành trọn vẹn flow **tìm sân → giữ chỗ → thanh toán →
xác nhận → check-in → hoàn tất**, hoặc **huỷ và nhận hoàn tiền**. Staff phải đặt được
sân cho khách vãng lai trên cùng một nguồn lịch trống. Không được có đặt trùng.

Nguồn yêu cầu: `docs/01-product-requirements.md`, `docs/07-delivery-plan.md`,
`docs/analysis/03-customer-booking.md`, `docs/analysis/05-cancellation-refund-payout.md`,
`docs/design/04-booking-state-machine.md`. Danh sách này không thêm nghiệp vụ nào
ngoài các tài liệu đó.

Trạng thái (theo source code ngày 2026-11-18):
✅ đã có · 🟡 có một phần · ⬜ chưa làm.

## Flow tổng quát

```text
Khách: tìm sân ─► xem slot trống + giá ─► giữ chỗ 15 phút (PENDING_PAYMENT)
      ─► chuyển khoản vào tài khoản của sân ─► gửi ảnh bằng chứng (PAYMENT_REVIEW, giữ sân tới giờ chơi)
      ─► owner/staff duyệt ─► CONFIRMED ─► check-in (CHECKED_IN) ─► COMPLETED
                          └► từ chối ─► PAYMENT_FAILED (trả slot)
      └► hết 15 phút chưa gửi bằng chứng, hoặc tới giờ chơi chưa ai duyệt ─► EXPIRED (trả slot)
      CONFIRMED ─► huỷ theo chính sách ─► CANCELLED + ghi hoàn tiền
Staff: lịch ngày ─► tạo booking walk-in (cùng luật chống trùng) ─► check-in
```

## 1. Tài khoản và phân quyền (Identity)

| # | Chức năng | Trạng thái |
|---|-----------|-----------|
| 1.1 | Đăng ký, đăng nhập bằng email/mật khẩu; access token + refresh token xoay vòng; logout | ✅ |
| 1.2 | Vai trò customer, owner, staff, admin; kiểm membership tenant/venue | ✅ |
| 1.3 | Authorization snapshot trong JWT, Gateway xác thực, Catalog tự kiểm quyền | ✅ |
| 1.4 | Owner đăng ký tổ chức, admin duyệt | ✅ |
| 1.5 | Owner gán staff cho tổ chức hoặc venue | ✅ |
| 1.6 | Booking (và Payment, nếu tách service) kiểm quyền từ snapshot giống Catalog | ✅ Booking và Payment kiểm quyền khách/owner/staff từ snapshot; Cron/Payment gọi nhau bằng context ký riêng |

## 2. Thiết lập venue (Owner)

| # | Chức năng | Trạng thái |
|---|-----------|-----------|
| 2.1 | CRUD venue (có timezone, mặc định `Asia/Ho_Chi_Minh`) và archive | ✅ |
| 2.2 | CRUD sân (court), bước slot mặc định 30 phút | ✅ |
| 2.3 | Upload và xem ảnh venue | ✅ |
| 2.4 | **Giờ mở cửa theo tuần** và ngày ngoại lệ (nghỉ lễ, đổi giờ) — Catalog | ✅ [venue-schedule-pricing.md](venue-schedule-pricing.md) |
| 2.5 | **Bảng giá**: ngày thường, cuối tuần, giờ cao điểm; server tự tính giá — Catalog | ✅ |
| 2.6 | **Khoá sân** (bảo trì, thuê riêng) và chặn trùng với booking — Booking | ✅ timeline chung `court_occupancies`; booking (4.x) sẽ dùng lại |
| 2.7 | Chính sách huỷ: MVP dùng `DEFAULT_V1` cố định (mục 6), FE chỉ hiển thị | ✅ hiển thị; áp dụng khi làm 6.x |
| 2.8 | Venue chỉ public sau khi admin duyệt | ✅ owner gửi duyệt, admin duyệt/trả lại — [booking-hold.md](booking-hold.md) |

## 3. Tìm sân (Khách)

| # | Chức năng | Trạng thái |
|---|-----------|-----------|
| 3.1 | Danh sách và chi tiết venue public: địa chỉ, ảnh, sân | ✅ |
| 3.2 | Chi tiết hiển thị thêm giờ mở cửa, chính sách huỷ | ✅ trang `/venues/:id` có giờ mở cửa, chính sách huỷ, lưới slot |
| 3.3 | Tìm theo vị trí, ngày, giờ, giá | ✅ theo chữ + ngày giờ + giá (không có toạ độ) |
| 3.4 | **API slot trống**: theo venue, ngày, giờ bắt đầu/kết thúc; trả về sân trống + giá do server tính. Trừ giờ đóng cửa, slot trong quá khứ, khoá sân, booking đang hoạt động | ✅ |

## 4. Đặt sân: giữ chỗ và booking (service Booking)

| # | Chức năng | Trạng thái |
|---|-----------|-----------|
| 4.1 | Schema và migration `booking`; config `BOOKING_*`; gRPC contract `booking/v1`; route ở User Gateway | ✅ service Booking + contract `booking/v1` + route Gateway |
| 4.2 | **Tạo hold** 15 phút (`BOOKING_HOLD_TTL`) → `PENDING_PAYMENT`; bắt buộc `Idempotency-Key`; lưu snapshot giá | ✅ |
| 4.3 | **Chống trùng ở PostgreSQL**: exclusion constraint trên khoảng `[start, end)` của các booking đang hoạt động và khoá sân. Trùng thì trả `BOOKING_SLOT_UNAVAILABLE` | ✅ chung `court_occupancies` với khoá sân; trả `BOOKING_SLOT_UNAVAILABLE` |
| 4.4 | Kiểm tra trước khi giữ: slot nằm trong giờ mở cửa, không ở quá khứ, khớp bước slot của venue | ✅ (Catalog `QuotePrice` kiểm giờ mở cửa/bước slot; Booking chặn quá khứ) |
| 4.5 | State machine phía server, mỗi lần chuyển trạng thái ghi actor, thời gian, trạng thái trước/sau, lý do | ✅ state machine + `booking_transitions` |
| 4.6 | Khách xem chi tiết và lịch sử booking của mình | ✅ |
| 4.7 | **Hold hết hạn**: Cron chuyển `EXPIRED` dựa trên dữ liệu DB (không chỉ dựa TTL Redis), có distributed lock, job idempotent | ✅ service Cron + hết hạn lười dưới khoá sân |

## 5. Thanh toán (chuyển khoản thủ công trước, cổng online sau)

Đã chốt 2026-11-18: MVP làm chuyển khoản thủ công trước. Khách chuyển thẳng vào
tài khoản của sân; owner/staff của tenant đối chiếu sao kê và duyệt. Chi tiết:
`docs/tasks/manual-payment.md`.

| # | Chức năng | Trạng thái |
|---|-----------|-----------|
| 5.1 | Tài khoản nhận tiền theo venue: ngân hàng, số tài khoản, tên người nhận, ảnh QR. Chỉ owner sửa (quyền cho staff làm sau); lưu mọi phiên bản | ✅ |
| 5.2 | Khách bắt đầu thanh toán cho booking `PENDING_PAYMENT` còn hạn: thấy tài khoản (bản chụp lúc bắt đầu), số tiền, nội dung chuyển khoản, QR; hold 15 phút | ✅ |
| 5.3 | Khách gửi ảnh bằng chứng → `PAYMENT_REVIEW`, giữ sân tới khi duyệt hoặc tới giờ chơi; hold đã hết hạn thì không gửi được | ✅ |
| 5.4 | Owner/staff duyệt → `CONFIRMED` + outbox `booking.confirmed.v1` trong cùng transaction; duyệt lặp chỉ xác nhận một lần; Booking tạm lỗi thì Cron gửi lại | ✅ |
| 5.5 | Từ chối (bắt buộc ghi lý do) → `PAYMENT_FAILED` và trả slot | ✅ |
| 5.6 | Tính hoa hồng nền tảng và phần venue được nhận. Admin cấu hình theo nền tảng / tổ chức / venue (tỉ lệ, phí cố định, tối thiểu, tối đa); chốt lúc giữ sân. Chi tiết: `docs/tasks/commission.md` | ✅ Tính và lưu; thu khi làm payout (9.3) |
| 5.7 | Cổng thanh toán online/mock: màn hình giả lập, callback có chữ ký, idempotent | ⬜ Sau chuyển khoản thủ công |

## 6. Huỷ sân và hoàn tiền

| # | Chức năng | Trạng thái |
|---|-----------|-----------|
| 6.1 | Khách huỷ booking `CONFIRMED` | ⬜ |
| 6.2 | Mức hoàn: trước giờ chơi hơn 24h hoàn 100%; từ 6h đến 24h hoàn 50%; dưới 6h không hoàn; venue huỷ thì hoàn 100% | ⬜ |
| 6.3 | Lưu trên booking: quy tắc đã áp dụng, số tiền hoàn, phí huỷ | ⬜ |
| 6.4 | Ghi refund mock và outbox event trong cùng transaction với `CANCELLED` | ⬜ |
| 6.5 | Staff/owner huỷ trong phạm vi quyền được cấp | ⬜ |

## 7. Vận hành tại sân (Staff)

| # | Chức năng | Trạng thái |
|---|-----------|-----------|
| 7.1 | **Lịch ngày** theo venue được gán: booking + khoá sân | ⬜ |
| 7.2 | **Đặt walk-in / qua điện thoại**: dùng chung nguồn lịch trống và luật chống trùng | ⬜ |
| 7.3 | **Check-in**: `CONFIRMED` → `CHECKED_IN` | ⬜ |
| 7.4 | Hoàn tất: `CHECKED_IN` → `COMPLETED` khi hết giờ chơi | ⬜ |
| 7.5 | Lịch sử audit của booking và payment | ⬜ |

## 8. Sự kiện và thông báo

| # | Chức năng | Trạng thái |
|---|-----------|-----------|
| 8.1 | Outbox → Kafka publisher; consumer idempotent | 🟡 Identity outbox/relay + Catalog consumer; Booking outbox/relay (`booking.confirmed.v1`); chưa có consumer cho booking.events |
| 8.2 | Báo khách và venue khi booking được xác nhận, huỷ hoặc hết hạn (MVP có thể chỉ ghi log hoặc thông báo trong app) | ⬜ |
| 8.3 | Xem được event lỗi và retry thủ công | ⬜ |
| 8.4 | Realtime lịch trống qua Socket (cắt được nếu thiếu thời gian) | ⬜ |

## 9. Admin

| # | Chức năng | Trạng thái |
|---|-----------|-----------|
| 9.1 | Duyệt tổ chức / venue | ✅ / 🟡 |
| 9.2 | Xem booking, payment, refund | ⬜ |
| 9.3 | Payout mock: gom booking đã hoàn tất theo venue và kỳ, trừ hoa hồng và refund, duyệt rồi đánh dấu `PAID` (cắt được) | ⬜ |

## 10. Màn hình FE tối thiểu

- **User portal:** tìm venue, chi tiết venue, chọn ngày/giờ và slot trống, checkout
  (đồng hồ đếm ngược 15 phút, trang chuyển khoản + gửi bằng chứng), kết quả thanh toán, lịch sử
  booking, huỷ booking (hiển thị số tiền được hoàn trước khi xác nhận).
- **Tenant portal:** giờ mở cửa, bảng giá, khoá sân, tài khoản nhận tiền, duyệt chuyển khoản; lịch ngày; tạo walk-in; check-in; huỷ.
- **Admin portal:** duyệt venue; danh sách booking và payment.

## Không được cắt (theo delivery plan)

Phân quyền tenant, chống đặt trùng, callback thanh toán idempotent, hold hết hạn,
integration test cho các luồng quan trọng, CI, observability cơ bản.

## Thứ tự làm đề xuất

1. 2.4–2.6: giờ mở cửa, bảng giá, khoá sân. Phải có trước thì mới tính được slot và giá.
2. 3.4: API slot trống.
3. 4.1–4.5: service Booking, hold, chống trùng, state machine. Kèm test hai request
   đồng thời cùng sân, cùng giờ chỉ một request thành công.
4. 5.1–5.5 và 4.7: chuyển khoản thủ công + duyệt bằng chứng (xong), Cron cho hold hết hạn; cổng online (5.7) sau.
5. 6.x: huỷ và hoàn tiền.
6. 7.x: lịch ngày, walk-in, check-in.
7. 8.1–8.2: outbox, Kafka, thông báo.
8. Màn hình FE cho từng bước, song song với backend.

## Tiêu chí hoàn thành MVP (README)

1. Hai khách đặt cùng sân, cùng giờ: chỉ một người thành công.
2. Duyệt thanh toán (hoặc callback sau này) gửi lặp chỉ xác nhận booking một lần.
3. Hold chưa thanh toán tự hết hạn và trả sân.
4. Booking online và walk-in dùng chung lịch trống, không thể trùng nhau.

## Câu hỏi mở

- ~~Giá và giờ mở cửa thuộc service nào?~~ Đã chốt: Catalog sở hữu giờ mở cửa và giá,
  Booking sở hữu khoá sân (theo `docs/design/06-microservice-migration.md`).
- ~~Payment là module bên trong Booking hay service riêng?~~ Đã chốt: **service riêng**
  (chuyển khoản thủ công đã làm ở mục 5).
- ~~Ai duyệt chuyển khoản?~~ Đã chốt: owner/staff của tenant (người thấy sao kê), không phải admin nền tảng.
- Khi nào chuyển `CHECKED_IN` → `COMPLETED`: Cron tự chuyển lúc hết giờ hay staff bấm tay?
