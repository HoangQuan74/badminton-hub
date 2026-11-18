# Giờ mở cửa, bảng giá, khoá sân, chính sách huỷ (MVP 2.4–2.7)

Phạm vi: task 2.4–2.7 trong [`mvp-phase1.md`](mvp-phase1.md), gồm backend, Gateway và
tenant portal (FE). Đây là nền cho 3.4 (slot trống) và 4.x (giữ chỗ): chưa có giờ mở cửa
và giá thì không tính được slot, chưa có khoá sân thì chưa có timeline chống trùng.

## 1. Hiện trạng (kiểm tra source ngày 2026-11-18)

| Thành phần | Có gì | Thiếu gì |
|------------|-------|----------|
| Identity | `identity.venues` có `timezone` (mặc định `Asia/Ho_Chi_Minh`), trạng thái venue | Không có |
| Catalog | `catalog.courts` với `slot_interval_minutes` (15–180, chia hết cho 15); kiểm quyền bằng snapshot qua `access.RequireVenue` | Bảng giờ mở cửa, ngày ngoại lệ, bảng giá; logic tính giá; proto `schedule`/`pricing` |
| Booking | Chỉ có README, chưa có code | Toàn bộ service, `court_blocks`, exclusion constraint |
| User Gateway | Route `/api/v1/tenant/venues/:venue_id/courts`…; ký request context gửi Catalog (`catalog_context.go`) | Route giờ mở cửa, giá, khoá sân; client gRPC tới Booking |
| FE tenant | `TenantDashboardPage` quản lý court; `VenueManager` | Màn hình cấu hình lịch, giá, khoá sân |

Lệch giữa docs và code:

- `docs/05-api-and-events.md` ghi `/api/v1/owner/...`, code dùng `/api/v1/tenant/...`.
  Plan này **theo code**; cập nhật lại docs.
- `docs/04-data-model.md` chưa có bảng ngày ngoại lệ, và vẫn ghi `venues.cancellation_policy_id`.
  Cập nhật docs theo quyết định bên dưới.

## 2. Quyết định sở hữu dữ liệu (đã có trong docs, plan tuân theo)

Theo `docs/design/06-microservice-migration.md` (bảng Service ownership):

- **Catalog** sở hữu giờ mở cửa, ngày ngoại lệ và bảng giá, và là nơi duy nhất tính giá
  (`QuotePrice`). Booking gọi Catalog để lấy báo giá rồi tự lưu snapshot. Nếu Catalog lỗi,
  request giữ chỗ phải lỗi rõ ràng; client không bao giờ được tự chọn giá.
- **Booking** sở hữu `court_blocks`, vì khoá sân nằm chung timeline với booking online và
  walk-in. Chỉ một exclusion constraint chặn mọi chiếm dụng sân.
- **Identity** sở hữu venue và timezone. Catalog không gọi Identity (giữ nguyên quyết định
  của đợt refactor).

## 3. Quyết định cần chốt (kèm đề xuất)

| # | Câu hỏi | Đề xuất | Lý do |
|---|---------|---------|-------|
| D1 | Khoá sân (2.6) làm ở đâu khi Booking chưa có? | **Dựng service Booking ngay**, lát cắt đầu tiên chỉ có khoá sân | Đặt tạm khoá sân ở Catalog thì sau này phải chuyển dữ liệu và hai service cùng giữ một timeline, trái với docs. Phần dựng service (module, config, migration, gRPC, authcontext) đằng nào 4.x cũng cần |
| D2 | Catalog lấy timezone ở đâu để đổi giờ địa phương sang UTC? | **Đã chốt: đồng bộ bằng event.** Identity ghi outbox `identity.venue.upserted.v1` trong cùng transaction với venue; relay trong process Identity publish lên topic `identity.events`; Catalog consume vào bản chiếu `venue_schedules` (last-write-wins theo `version`). Không chặn đổi timezone | Catalog không gọi Identity; Gateway không phải gửi timezone. Đổi timezone thì giờ mở cửa (lưu giờ địa phương) tự hiểu theo timezone mới; khoá sân và booking đã lưu UTC giữ nguyên. Chi tiết ở mục 7a |
| D3 | Ai được sửa giờ mở cửa và giá? Ai được khoá sân? | Giờ mở cửa và giá: **chỉ owner** (`requireOwner=true`, giống court). Khoá sân: **owner + staff của venue** | Giá là quyết định kinh doanh; khoá sân là thao tác vận hành hằng ngày |
| D4 | Chính sách huỷ (2.7) | MVP **không cho venue cấu hình**. Booking dùng chính sách mặc định `DEFAULT_V1` (24h/6h; 100/50/0; venue huỷ 100%) và lưu mã chính sách cùng bảng tính vào booking. FE chỉ **hiển thị** chính sách | Docs MVP dùng chính sách mặc định. Cấu hình theo venue sinh thêm schema và UI mà chưa có nhu cầu. Lưu mã chính sách giúp sau này thêm chính sách mới không ảnh hưởng booking cũ |
| D5 | Lưu bảng giá kiểu nào? | `PUT` **thay cả bộ quy tắc** của venue trong một transaction, có `version` để khoá lạc quan. Không làm `POST` từng quy tắc như docs cũ | Kiểm tra trùng/hở trên cả bộ cùng lúc; tránh trạng thái nửa vời; hai owner sửa cùng lúc thì nhận 409 |
| D6 | Giờ qua nửa đêm (ví dụ 18:00–02:00)? | MVP **không hỗ trợ**; giờ đóng cửa tối đa 24:00 | Đơn giản hoá tính slot, tính giá và khoá sân. Có thể thêm sau mà không vỡ schema (phút trong ngày, tối đa 1440) |

## 4. Mô hình dữ liệu

### Catalog (migration `000006_venue_schedule_pricing`)

```sql
CREATE TABLE catalog.venue_schedules (            -- 1 dòng mỗi venue: bản chiếu từ event Identity + version lịch/giá
    venue_id UUID PRIMARY KEY,
    organization_id UUID NOT NULL,
    timezone TEXT NOT NULL,                        -- do consumer ghi, không do API ghi
    venue_status TEXT NOT NULL,
    venue_version BIGINT NOT NULL,                 -- version của event Identity cuối cùng đã nhận
    hours_version INTEGER NOT NULL DEFAULT 0,
    pricing_version INTEGER NOT NULL DEFAULT 0,
    schedule_updated_by UUID,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE catalog.operating_hours (
    venue_id UUID NOT NULL REFERENCES catalog.venue_schedules(venue_id),
    day_of_week SMALLINT NOT NULL CHECK (day_of_week BETWEEN 0 AND 6),  -- 0 = Chủ nhật
    opens_minute SMALLINT NOT NULL CHECK (opens_minute BETWEEN 0 AND 1425 AND opens_minute % 15 = 0),
    closes_minute SMALLINT NOT NULL CHECK (closes_minute BETWEEN 15 AND 1440 AND closes_minute % 15 = 0),
    CHECK (opens_minute < closes_minute),
    PRIMARY KEY (venue_id, day_of_week)            -- ngày không có dòng = đóng cửa
);

CREATE TABLE catalog.operating_hour_exceptions (
    id UUID PRIMARY KEY,
    venue_id UUID NOT NULL REFERENCES catalog.venue_schedules(venue_id),
    local_date DATE NOT NULL,
    is_closed BOOLEAN NOT NULL,
    opens_minute SMALLINT, closes_minute SMALLINT, -- bắt buộc khi is_closed = false (CHECK)
    reason TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (venue_id, local_date)
);

CREATE TABLE catalog.pricing_rules (
    id UUID PRIMARY KEY,
    venue_id UUID NOT NULL REFERENCES catalog.venue_schedules(venue_id),
    organization_id UUID NOT NULL,
    court_id UUID,                                 -- NULL = áp dụng mọi sân
    day_type TEXT NOT NULL CHECK (day_type IN ('WEEKDAY', 'WEEKEND')),
    start_minute SMALLINT NOT NULL, end_minute SMALLINT NOT NULL,  -- bội số 15, start < end
    price_per_hour_vnd BIGINT NOT NULL CHECK (price_per_hour_vnd > 0),
    priority SMALLINT NOT NULL DEFAULT 0,          -- giờ cao điểm = priority cao hơn
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX pricing_rules_venue_idx ON catalog.pricing_rules (venue_id);
```

- Mọi câu ghi đều có `organization_id`/`venue_id` lấy từ snapshot scope, không lấy từ body.
- `effective_from`/`effective_to` trong docs được hoãn: booking lưu snapshot giá nên đổi giá
  không ảnh hưởng booking cũ. Có thể thêm cột nullable sau mà không vỡ API.
- Migration chỉ thêm bảng mới nên chạy được khi hệ thống đang chạy; `down` xoá các bảng mới.

### Identity (migration `000006_venue_outbox`)

```sql
ALTER TABLE identity.venues ADD COLUMN version BIGINT NOT NULL DEFAULT 1;  -- tăng mỗi lần ghi venue

CREATE TABLE identity.outbox_events (
    id UUID PRIMARY KEY,
    event_type TEXT NOT NULL,                      -- identity.venue.upserted.v1
    aggregate_id UUID NOT NULL,
    organization_id UUID,
    payload JSONB NOT NULL,                        -- envelope v1 đầy đủ
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ,
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error TEXT
);
CREATE INDEX outbox_events_unpublished_idx ON identity.outbox_events (occurred_at) WHERE published_at IS NULL;
-- backfill: INSERT một event cho mỗi venue đang có
```

### Booking (migration `000001_create_booking`)

Một bảng timeline chung có exclusion constraint. Khoá sân bây giờ và booking sau này đều
chiếm sân qua bảng này:

```sql
CREATE EXTENSION IF NOT EXISTS btree_gist;        -- devops: cần quyền tạo extension
CREATE SCHEMA IF NOT EXISTS booking;

CREATE TABLE booking.court_occupancies (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL,
    venue_id UUID NOT NULL,
    court_id UUID NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('BLOCK', 'BOOKING')),
    period TSTZRANGE NOT NULL CHECK (NOT isempty(period) AND lower_inc(period) AND NOT upper_inc(period)),
    active BOOLEAN NOT NULL DEFAULT TRUE,
    EXCLUDE USING gist (court_id WITH =, period WITH &&) WHERE (active)
);

CREATE TABLE booking.court_blocks (
    id UUID PRIMARY KEY REFERENCES booking.court_occupancies(id),
    reason TEXT NOT NULL CHECK (reason IN ('MAINTENANCE', 'PRIVATE_USE', 'OTHER')),
    note TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    released_by UUID, released_at TIMESTAMPTZ
);
CREATE INDEX court_occupancies_venue_period_idx ON booking.court_occupancies USING gist (venue_id, period);
```

- Huỷ khoá sân: đặt `active = false` và ghi `released_*`, không xoá cứng, để giữ audit.
- Trùng giờ thì lỗi `23P01` (exclusion violation), map sang `COURT_TIME_UNAVAILABLE` (409).
  Đây là đúng constraint mà booking (4.3) sẽ dùng lại.

## 5. Quy tắc tính giá (Catalog `domain/pricing`)

`QuotePrice(court_id, local_date, start_minute, end_minute)`:

1. Lấy timezone, giờ mở cửa và ngày ngoại lệ. Khoảng giờ phải nằm trong giờ mở cửa của
   ngày đó và khớp `slot_interval_minutes` của sân. Nếu không: `OUTSIDE_OPERATING_HOURS` /
   `INVALID_SLOT_ALIGNMENT`.
2. `day_type` = WEEKEND nếu là thứ 7 hoặc Chủ nhật, ngược lại WEEKDAY. Ngày lễ: hoãn sau MVP
   (có thể thêm `HOLIDAY` vào ngày ngoại lệ).
3. Chia khoảng giờ thành các đoạn 15 phút. Với mỗi đoạn, chọn quy tắc khớp theo thứ tự:
   quy tắc riêng của sân trước quy tắc chung, rồi `priority` cao hơn.
   Giá đoạn = `price_per_hour_vnd * 15 / 60`.
4. Có đoạn không khớp quy tắc nào thì lỗi `PRICE_NOT_CONFIGURED` (không bao giờ tính 0đ).
5. Trả về tổng tiền (`int64` VND) và từng dòng chi tiết (rule_id, khoảng giờ, đơn giá, thành
   tiền) để Booking lưu nguyên vào `pricing_snapshot`.

Kiểm tra khi `PUT` bảng giá: hai quy tắc cùng phạm vi sân, cùng `day_type`, cùng `priority`
mà giao nhau thì lỗi `PRICING_RULE_CONFLICT`. Khoảng giờ mở cửa chưa có giá **vẫn lưu được**
nhưng response trả danh sách `uncovered` để FE cảnh báo. Venue chỉ đặt được khi đã phủ giá
đủ (kiểm ở 3.4/4.2).

## 6. API

### Gateway HTTP (theo prefix hiện có `/api/v1/tenant`)

| Method + path | Mục đích | Quyền | Lỗi chính |
|---------------|----------|-------|-----------|
| `GET /api/v1/tenant/venues/:venue_id/operating-hours` | Giờ tuần + ngoại lệ + `version` | staff venue | 403, 404 |
| `PUT /api/v1/tenant/venues/:venue_id/operating-hours` | Thay giờ tuần `{version, days:[{day_of_week, opens, closes}]}` (dạng `"HH:MM"`) | owner | 400 `INVALID_OPERATING_HOURS`, 409 `VERSION_CONFLICT` |
| `POST /api/v1/tenant/venues/:venue_id/operating-hour-exceptions` | Thêm ngày ngoại lệ | owner | 409 `EXCEPTION_DATE_EXISTS` |
| `DELETE /api/v1/tenant/operating-hour-exceptions/:id` | Xoá ngày ngoại lệ | owner | 404 |
| `GET /api/v1/tenant/venues/:venue_id/pricing-rules` | Bộ quy tắc + `version` + `uncovered` | staff venue | |
| `PUT /api/v1/tenant/venues/:venue_id/pricing-rules` | Thay cả bộ quy tắc | owner | 400 `PRICING_RULE_CONFLICT`, 409 `VERSION_CONFLICT` |
| `POST /api/v1/tenant/venues/:venue_id/price-quotes` | Xem thử giá `{court_id, date, start, end}` | staff venue | 422 `PRICE_NOT_CONFIGURED`, `OUTSIDE_OPERATING_HOURS` |
| `GET /api/v1/tenant/venues/:venue_id/court-blocks?date=YYYY-MM-DD` | Khoá sân trong ngày | staff venue | |
| `POST /api/v1/tenant/courts/:court_id/blocks` | Tạo khoá sân `{date, start, end, reason, note}` (giờ địa phương của venue); bắt buộc header `Idempotency-Key` | owner + staff venue | 409 `COURT_TIME_UNAVAILABLE` (trả kèm các khoảng bị trùng) |
| `DELETE /api/v1/tenant/court-blocks/:block_id` | Gỡ khoá | owner + staff venue | 404, 409 nếu đã gỡ |
| `GET /api/v1/venues/:venue_id/operating-hours` | Public: giờ mở cửa + chính sách huỷ `DEFAULT_V1` | public | |

- FE gửi giờ địa phương của venue dạng `"HH:MM"`/`date`, không gửi UTC. Server đổi theo timezone
  của venue, tránh lệch khi máy người dùng ở múi giờ khác. Response trả cả local và UTC.
- Thời điểm trong quá khứ không khoá được. Mỗi lần khoá tối đa trong một ngày (theo D6).

### gRPC nội bộ

- `contracts/proto/catalog/v2/schedule.proto` — `CatalogScheduleService`: `GetVenueSchedule`,
  `ReplaceOperatingHours`, `CreateScheduleException`, `DeleteScheduleException`,
  `GetPricingRules`, `ReplacePricingRules`, `QuotePrice`.
- `contracts/proto/booking/v1/block.proto` — `BookingBlockService`: `ListCourtBlocks`,
  `CreateCourtBlock`, `ReleaseCourtBlock`.
- Booking → Catalog: `GetCourtPlacement(court_id)` trả `venue_id`, `organization_id`, `status`,
  `slot_interval`, `timezone`. Booking **tự xác minh** sân thuộc venue nào, không tin ID do
  Gateway hay client gửi. Lời gọi này dùng chung `authcontext` đã ký (audience `catalog`, caller
  `booking`); Catalog cần chấp nhận thêm caller Booking. Đằng nào 4.2 cũng cần client này.

## 7. Luồng phức tạp

**Tạo khoá sân**

```text
FE ─POST /tenant/courts/:id/blocks (Idempotency-Key)─► Gateway
Gateway: xác minh JWT ─► Booking.CreateCourtBlock(court_id, date, start, end, reason) + context đã ký
Booking: Catalog.GetCourtPlacement(court_id) ─► kiểm scope venue trong snapshot (owner/staff)
       ─► đổi giờ local sang UTC theo timezone ─► chặn khoảng giờ trong quá khứ
       ─► TX: INSERT court_occupancies(kind=BLOCK) + court_blocks + bản ghi idempotency
       ─► 23P01 thì COURT_TIME_UNAVAILABLE và query các khoảng trùng để trả về
```

Request lặp cùng `Idempotency-Key` trả lại kết quả cũ. Cùng key nhưng body khác thì lỗi 422
`IDEMPOTENCY_KEY_REUSED`. Catalog không trả lời kịp (deadline) thì trả 503, không khoá mù.

**Lưu giờ mở cửa**: Gateway gọi Catalog `ReplaceOperatingHours(venue_id, version, days)`.
Catalog đọc timezone từ bản chiếu `venue_schedules`. Chưa có bản chiếu thì trả 409
`VENUE_NOT_SYNCED` (thử lại được). Có rồi thì kiểm `version`
(`UPDATE ... WHERE hours_version = $v`) và thay các dòng trong cùng một transaction.

## 7a. Đồng bộ venue từ Identity sang Catalog (D2)

```text
Identity venue_service Create/Update/Archive
  └─ TX: ghi identity.venues + INSERT identity.outbox_events(identity.venue.upserted.v1)
Relay (goroutine trong process Identity, poll mỗi ~1s)
  └─ SELECT ... WHERE published_at IS NULL ORDER BY occurred_at FOR UPDATE SKIP LOCKED LIMIT n
  └─ publish topic identity.events (key = venue_id) ─► UPDATE published_at
Catalog consumer (group "catalog")
  └─ UPSERT catalog.venue_schedules (timezone, organization_id, venue_status, venue_version)
     WHERE venue_schedules.venue_version < event.version  (last-write-wins, idempotent)
```

- Payload (envelope v1): `venue_id`, `organization_id`, `timezone`, `status`, `version`.
  `version` là `identity.venues.version`, cột mới, tăng mỗi lần ghi.
- Đảm bảo at-least-once: relay publish trước rồi mới đánh dấu đã publish. Event lặp không
  làm sai dữ liệu nhờ so `version`.
- Backfill: migration outbox của Identity chèn sẵn một event cho mỗi venue đang có.
- Lệch docs cũ: `06-microservice-migration.md` giao việc publish outbox cho process Consumer.
  Consumer đọc schema của Identity thì phá ranh giới schema, nên relay đặt trong service sở hữu
  dữ liệu. Docs được cập nhật theo.
- Kafka/Identity lỗi thì event chỉ đến trễ: API ghi lịch/giá của venue mới tạo trả
  `VENUE_NOT_SYNCED` cho tới khi bản chiếu có. Venue cũ dùng timezone cuối cùng đã nhận.
- Theo dõi: metric số event chưa publish và tuổi của event cũ nhất; lag của consumer.

## 8. FE – tenant portal

### Màn hình

Thêm route `/tenant/venues/:venueId/settings` với 4 tab. Mở từ nút "Cấu hình" trên danh sách
venue. Không nhồi thêm vào `TenantDashboardPage`: file đó đã dài, nên tách feature mới
`fe/src/features/schedule/`.

| Tab | Component chính | Trạng thái / chi tiết |
|-----|-----------------|----------------------|
| Giờ mở cửa | `WeeklyHoursEditor`: 7 dòng, mỗi dòng công tắc Mở/Đóng + 2 ô giờ bước 15 phút; nút "Áp dụng cho các ngày khác" | Tải / lỗi kèm nút thử lại / chưa cấu hình (gợi ý mẫu 06:00–22:00) / 409 thì báo "dữ liệu đã đổi" và nút tải lại; staff chỉ xem |
| Ngày ngoại lệ | `ScheduleExceptionList` + form chọn ngày, Đóng cả ngày hoặc giờ riêng, lý do | Rỗng / ngày trùng / chặn ngày quá khứ |
| Bảng giá | `PricingRulesEditor`: bảng các dòng (sân: tất cả/từng sân, ngày thường/cuối tuần, từ–đến, giá/giờ, ưu tiên); `PricingCoverageWarning` hiện khung giờ chưa có giá; `PriceQuotePreview` để thử giá | Lỗi quy tắc xung đột chỉ rõ dòng; format VND bằng `Intl.NumberFormat('vi-VN', {style:'currency', currency:'VND'})`; cảnh báo khi rời trang mà chưa lưu |
| Khoá sân | `CourtBlockBoard`: chọn ngày, danh sách theo từng sân; form tạo khoá (sân, từ–đến, lý do, ghi chú); nút gỡ khoá | 409 thì hiện các khoảng bị trùng; mỗi lần mở form sinh một `Idempotency-Key` mới (`crypto.randomUUID()`) và giữ nguyên khi bấm thử lại |

Ở trang venue public (`user` portal): hiển thị giờ mở cửa và chính sách huỷ `DEFAULT_V1`
(chỉ đọc).

### Dữ liệu và state

- `schedule.api.ts`, `pricing.api.ts`, `court-block.api.ts`, kiểu viết như `catalog.api.ts`.
- React Query keys: `['venue-hours', venueId]`, `['venue-pricing', venueId]`,
  `['court-blocks', venueId, date]`. Sau mỗi mutation thì invalidate key tương ứng. Lưu
  `version` lấy từ GET và gửi lại khi PUT.
- Form dùng `react-hook-form` + `zod` (đã có trong dependencies): kiểm `opens < closes`, bội số
  15 phút, giá > 0, ở phía client để trải nghiệm tốt; server vẫn kiểm lại.
- Tab và ngày đang xem lưu trên URL (`?tab=pricing&date=...`) để tải lại trang không mất.
- Ẩn nút sửa dựa trên quyền (owner hay staff), nhưng 403 từ server vẫn hiển thị rõ.
- Chống bấm hai lần: khoá `fieldset` khi đang gửi (theo mẫu `VenueManager`).
- i18n: thêm key vi/en trong `fe/src/lib/i18n.ts` cho nhãn, mã lỗi mới và tên thứ trong tuần.

## 9. Kiểm thử

| Mức | Nội dung |
|-----|---------|
| Unit (Catalog `test/`) | Bảng test tính giá: biên ngày thường/cuối tuần; giờ cao điểm đè giá thường; quy tắc riêng sân đè quy tắc chung; khoảng giờ cắt ngang ranh giới quy tắc (16:30–18:30 với cao điểm từ 17:00); khoảng chưa có giá; ngày ngoại lệ đóng cửa hoặc đổi giờ; sai bước slot. Kiểm tra dữ liệu giờ mở cửa |
| Unit (Booking) | Đổi giờ local sang UTC (gồm venue khác timezone); chặn quá khứ; quyền owner/staff/người ngoài/admin; idempotency |
| Integration (Postgres thật) | Hai request khoá **đồng thời** cùng sân, cùng giờ: đúng một request thành công; khoảng chạm biên `[10:00,11:00)` và `[11:00,12:00)` không bị tính là trùng; gỡ khoá xong khoá lại được; xung đột version khi PUT |
| Gateway | Map lỗi sang HTTP; không có context đã ký thì từ chối; header actor giả không cấp quyền |
| E2E | Mở rộng `be/tests/e2e/catalog/authorization.sh` hoặc thêm `be/tests/e2e/booking/blocks.sh` |
| FE | Chưa có test runner: chạy `lint`, `typecheck`, `build`, và kiểm tay theo checklist trạng thái ở mục 8 |

## 10. Thứ tự làm và ước lượng (ngày công, 1 người)

| Bước | Việc | Tốt | Thường | Xấu | Ẩn số |
|------|------|-----|--------|-----|-------|
| 0 | Chốt D1–D6; viết proto + OpenAPI; cập nhật `04-data-model`, `05-api-and-events`, `06-microservice-migration` | 0.5 | 1 | 1.5 | |
| 1 | Catalog: migration + sqlc + domain `schedule` (giờ mở cửa, ngoại lệ) + gRPC + test | 1.5 | 2 | 3 | |
| 2 | Catalog: domain `pricing` + `QuotePrice` + `GetCourtPlacement` + test | 2 | 3 | 4 | Quy tắc ưu tiên khi chồng nhau |
| 3 | Dựng Booking: module, config `BOOKING_*`, app, migration, sqlc, compose, Makefile (build/generate/migrate), Dockerfile | 1.5 | 2.5 | 4 | Quyền `btree_gist`; cấu hình tin cậy caller Booking ↔ Catalog |
| 4 | Booking: khoá sân + idempotency + test đồng thời | 1.5 | 2 | 3 | |
| 5 | Gateway: route, client Booking, test handler | 1 | 1.5 | 2.5 | |
| 5a | Identity outbox + relay; Catalog consumer + bản chiếu venue (D2) | 2.5 | 4 | 5.5 | Vận hành Kafka ở môi trường thật; backfill venue đang có |
| 6 | FE: route settings + 4 tab + i18n + hiển thị public | 3 | 4 | 6 | Chưa có design; trải nghiệm editor bảng giá |
| 7 | E2E, chạy test toàn bộ, tài liệu vận hành | 0.5 | 1 | 1.5 | |
| | **Tổng** | **14** | **21** | **31** | |

FE (bước 6) làm song song từ sau bước 0 bằng dữ liệu giả theo OpenAPI. Tiến độ thực tế cần
khoảng **3–4 tuần** cho một người.

## 11. Rủi ro

| Rủi ro | Giảm thiểu |
|--------|-----------|
| Môi trường deploy không cho `CREATE EXTENSION btree_gist` | Devops tạo extension trước bằng quyền superuser; migration dùng `IF NOT EXISTS`; ghi vào `devops/README.md` |
| Lệch timezone giữa Identity và Catalog (event đến trễ hoặc mất) | Outbox ghi cùng transaction nên không mất event; at-least-once cộng `version` để chống lặp/sai thứ tự; cảnh báo theo tuổi outbox và lag consumer; test venue có timezone khác `Asia/Ho_Chi_Minh` |
| Thêm một service làm tăng chi phí vận hành | Booking dùng lại nền tảng `be/platform`; không chạy Kafka/Redis cho tới 4.x |
| Bảng giá có khoảng hở làm khách không đặt được | Cảnh báo `uncovered` ở FE; 3.4 chỉ trả slot đã có giá |
| Owner đổi giờ mở cửa khi đã có khoá sân hoặc booking ngoài giờ mới | MVP: cho phép đổi, các khoá/booking cũ vẫn giữ. 3.4/4.2 kiểm giờ mở cửa tại thời điểm giữ chỗ. Ghi lại để BA quyết sau |

## 12. Kết quả triển khai (2026-11-18)

Đã làm xong bước 0–8, chưa commit, chưa deploy.

| Phần | Đã giao |
|------|---------|
| Identity | Migration `000006_venue_outbox`: cột `venues.version`, bảng `outbox_events`, **trigger** ghi event cho mọi lần ghi venue (kể cả seed/backfill), backfill venue cũ. Relay `internal/domain/outbox` + Kafka publisher kết nối lazy; thiếu `IDENTITY_KAFKA_BROKERS` thì event nằm chờ |
| Catalog | Migration `000006`; domain `schedule` (giờ mở cửa, ngoại lệ, bản chiếu venue) và `pricing` (`ValidateRules`, `PriceRange`, `Uncovered`, `QuotePrice`, `GetCourtPlacement`); gRPC `CatalogScheduleService`; consumer `identity.events`; lỗi kèm `ErrorInfo` domain `badminton.catalog.schedule` |
| Booking | Service mới: migration `000001` (`court_occupancies` + exclusion constraint, `court_blocks`, `idempotency_keys`), domain `block`, client Catalog, gRPC `BookingBlockService`, Dockerfile, compose |
| Platform | `authcontext.UnaryServerInterceptor(codecs...)` nhận nhiều caller; `service.Booking` |
| Gateway | 11 route trong `handler/schedule.go`, đổi `HH:MM` ↔ phút, bộ dịch lỗi chỉ nhận reason trong allowlist (`exception/schedule.go`) |
| FE | `features/schedule`: trang `/venues/:venueId/settings` 4 tab, giờ mở cửa + chính sách huỷ trên thẻ venue public, i18n vi/en |

Khác so với thiết kế ban đầu:

- Outbox được ghi bằng **trigger DB** thay vì code trong `venue_service`, vì `identity.venues` còn được ghi bởi seed và script backfill.
- Thêm `pg_advisory_xact_lock` theo sân trước khi chèn occupancy: test đồng thời cho thấy hai insert xung đột có thể deadlock (`40P01`) với exclusion constraint. Constraint vẫn là ranh giới đúng/sai.
- `QuotePriceRequest` thêm `venue_id` để tenant preview kiểm sân thuộc venue.
- RPC tenant của Catalog nay chỉ nhận context có issuer `user-gateway`; `GetCourtPlacement` và báo giá cho service chỉ nhận issuer `booking`.

Kiểm chứng:

- `make -C be test`, `vet`, `build` pass; integration test chạy trên PostgreSQL 17 thật (`TEST_IDENTITY/CATALOG/BOOKING_DATABASE_URL`), gồm test đồng thời (8 request khoá cùng giờ → đúng 1 thành công; 5 request cùng idempotency key → 1 khoá).
- `be/tests/e2e/booking/court_blocks.sh`: 19/19 kiểm tra pass với 4 process thật.
- Migration của cả ba service chạy được up → down → up.
- FE: `npm run lint`, `typecheck`, `build` pass.

Chưa kiểm chứng / còn lại:

- Chưa chạy với Kafka thật và Docker Compose (Docker daemon tắt khi làm). E2E thay đoạn Kafka bằng SQL cùng luật last-write-wins; consumer có unit test riêng.
- Chưa kiểm tay giao diện trên trình duyệt.
- Môi trường deploy (`devops/environments/app`) chưa có Kafka, Catalog và Booking trong compose; cần quyết định hạ tầng trước khi bật.
- Cổng coverage 100% của `be/platform` vốn đã fail (75.2% trước thay đổi, do `kafka`/`database` chưa có test); phần `authcontext` đã sửa đạt 100%.
- Chưa có metric cho tuổi outbox và lag consumer (mới có log).
