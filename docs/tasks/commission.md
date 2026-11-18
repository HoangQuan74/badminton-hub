# Hoa hồng nền tảng (MVP 5.6)

Phạm vi: mục 5.6 trong [`mvp-phase1.md`](mvp-phase1.md), làm ngày 2026-11-18.
User yêu cầu "làm dạng có thể custom": admin nền tảng tự đặt mức phí, không
hard-code.

## Quyết định

| # | Quyết định |
|---|-----------|
| C1 | **Quy tắc hoa hồng thuộc Booking** (`booking.commission_rules`), không phải Identity. Booking là nơi tính và lưu `platform_fee_vnd` / `venue_receivable_vnd`, nên tra quy tắc ngay trong schema của mình, không cần đồng bộ dữ liệu từ Identity qua event. Cột `organizations.commission_rate_bps` trong bản thiết kế cũ không được dùng |
| C2 | **Ba cấp, cấp cụ thể nhất thắng:** `VENUE` > `ORGANIZATION` > `PLATFORM`. Luôn có đúng một quy tắc `PLATFORM` (migration tạo sẵn 5% theo ví dụ ở `docs/02-business-model.md`; admin đổi được, không xoá được) |
| C3 | **Mỗi quy tắc gồm:** tỉ lệ `rate_bps` (0–10000, 500 = 5%), phí cố định mỗi lượt, phí tối thiểu, phí tối đa (để trống = không giới hạn) |
| C4 | **Chốt lúc giữ sân:** khi tạo hold, Booking tính phí cùng lúc với chụp giá và lưu `commission_snapshot` (rule, phiên bản, các tham số). Đổi quy tắc chỉ áp dụng cho lượt đặt mới. Booking tạo trước khi có tính năng này: phí 0, sân nhận đủ |
| C5 | **Chỉ admin nền tảng sửa**, qua Admin Gateway. Admin Gateway tự xác thực access token (`ADMIN_GATEWAY_JWT_SECRET`) và ký context cho Booking; Booking kiểm `is_admin` trong snapshot. Owner/staff của venue chỉ xem quy tắc đang áp dụng (không thấy ghi chú nội bộ hay ID quy tắc). Khách không thấy phí |
| C6 | Chuyển khoản thủ công: tiền vào thẳng tài khoản sân, nên hoa hồng là **khoản sân nợ nền tảng**, thu khi làm payout (9.3) từ `platform_fee_vnd` đã lưu. Walk-in (khi làm) không tính phí |

## Công thức

```text
fee = round_half_up(amount × rate_bps / 10000) + fixed_fee_vnd
fee = min(fee, max_fee_vnd)       nếu có phí tối đa
fee = max(fee, min_fee_vnd)
fee = min(fee, amount)            không bao giờ quá số tiền
venue_receivable = amount − fee
```

Ví dụ 200.000đ: 5% → 10.000đ; 8% tối đa 12.000đ → 12.000đ; 0% + 7.000đ → 7.000đ.
Code: `be/services/booking/internal/model/commission.go` (`CommissionRule.Fee`);
FE có bản sao chỉ để hiển thị ví dụ (`fe/src/features/commission/commission.utils.ts`).

## Dữ liệu

Migration Booking `000004_commission_rules`:

- `booking.commission_rules`: `scope`, `organization_id` hoặc `venue_id`, tham
  số phí, `note`, `version` (khoá lạc quan), `created_by`/`updated_by`. Unique
  index một phần: một quy tắc cho mỗi target.
- `booking.commission_rule_changes`: mọi lần tạo/sửa/xoá kèm bản đầy đủ của quy
  tắc và người làm, để đối soát khi có tranh chấp.
- `booking.bookings.commission_snapshot` (JSONB, NULL cho booking cũ); cột
  `platform_fee_vnd`, `venue_receivable_vnd` đã có từ trước, nay được điền.
  Migration điền `venue_receivable_vnd = total` cho booking cũ.
- `booking.confirmed.v1` có thêm `platform_fee_vnd`, `venue_receivable_vnd`
  (thêm trường, cùng version).

## API

```text
Admin Gateway (admin nền tảng; Booking gRPC BookingCommissionService)
GET    /api/v1/admin/commission-rules
PUT    /api/v1/admin/commission-rules               tạo (version 0) hoặc thay quy tắc của một target
DELETE /api/v1/admin/commission-rules/{id}?version= xoá quy tắc riêng; PLATFORM → 400
POST   /api/v1/admin/commission-rules/preview       quy tắc áp dụng + phí cho một số tiền

User Gateway (owner/staff của venue)
GET    /api/v1/tenant/venues/{venue_id}/commission  quy tắc đang áp dụng
```

Lỗi: `VERSION_CONFLICT` (409, sửa bản cũ hoặc tạo trùng target),
`COMMISSION_RULE_NOT_FOUND` (404), `INVALID_REQUEST` (400),
`DEPENDENCY_UNAVAILABLE` (503). Chi tiết: `contracts/openapi/admin.yaml` (tag
Commission), `contracts/openapi/user-gateway.yaml`.

## Cấu hình

| Biến | Ý nghĩa |
|------|---------|
| `BOOKING_ADMIN_CONTEXT_SECRET` | Booking xác minh context Admin Gateway ký |
| `ADMIN_GATEWAY_BOOKING_CONTEXT_SECRET` | Cùng giá trị; để trống thì route hoa hồng không bật |
| `ADMIN_GATEWAY_JWT_SECRET` | Bằng `IDENTITY_JWT_SECRET`; bắt buộc khi bật route hoa hồng |
| `ADMIN_GATEWAY_BOOKING_GRPC_TARGET` | Địa chỉ Booking (mặc định `127.0.0.1:9095`) |

## Đã giao

| Phần | Nội dung |
|------|---------|
| Booking | Migration, domain `commission`, repository, gRPC `BookingCommissionService`, tính phí trong `CreateHold`, `Booking` proto có `platform_fee_vnd`/`venue_receivable_vnd` |
| Admin Gateway | Xác thực token admin tại chỗ, ký context cho Booking, 4 route; lỗi theo reason của Booking |
| User Gateway | Route xem phí cho owner/staff |
| FE | Admin: mục "Hoa hồng nền tảng" (sửa mức mặc định, thêm/sửa/xoá quy tắc theo tổ chức hoặc venue, ví dụ trực tiếp, tính thử). Tenant: khối "Phí nền tảng" trong tab "Tài khoản nhận tiền" |
| Test | Unit (công thức, kiểm quyền, kiểm dữ liệu, gRPC), integration Postgres (ưu tiên quy tắc, version, tạo đồng thời, snapshot trên hold), test hai Gateway, e2e `be/tests/e2e/booking/commission.sh`; `manual_payment.sh` kiểm phí trong `booking.confirmed.v1` |

## Chưa làm

- Hẹn ngày hiệu lực cho quy tắc (hiện có hiệu lực ngay cho hold mới).
- Quyền chi tiết cho admin (hiện mọi admin nền tảng đều sửa được).
- Thu hoa hồng: payout (9.3) cộng `platform_fee_vnd` của booking đã hoàn tất.
- Hoàn tiền (mục 6) điều chỉnh phí khi huỷ.
