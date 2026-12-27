# Thông Báo Chủ Động: Plan Triển Khai

**Trạng thái**: Chưa làm. Viết ngày 2026-12-27 theo code của nhánh `feat/ai-allowance`.

Đọc [notices.md](notices.md) trước. Mâu thuẫn thì theo đặc tả.

## 1. Trước Khi Bắt Đầu

- **Làm sau** [soát khoản trả đều](regular-payments-plan.md), vì dùng `RegularPayments`.
- **Luật của repo:** xem mục 1 của [receipt-scan-plan.md](receipt-scan-plan.md). Không cần thư viện mới.
- Công thức nằm ở `analytics/`. Package mới `internal/notice` chỉ quyết định báo gì, lưu và trả ra. `notice` không import `ai`.

## 2. Hợp Đồng API

| Method | Đường dẫn | Việc |
|---|---|---|
| GET | `/notices` | `{ "items": [...], "unread": 3 }`, mới nhất trước, tối đa 100 |
| POST | `/notices/read` | Body `{"through": "<id>"}`. Đánh dấu đã đọc tới thông báo đó |
| PATCH | `/me` | Thêm trường `muted_notices`: mảng con của `limit`, `short`, `regular`, `week` |

```json
{ "id": "...", "kind": "limit_soon", "created_at": "...", "read": false,
  "data": { "category_id": "...", "name": "Ăn uống", "icon": "...", "color": "...", "on": "2026-12-20", "limit": "6000000" } }
```

Server chỉ trả dữ liệu, app tự ghép câu từ i18n, nên đổi ngôn ngữ là đổi hết (FR-NTC-12).

| `kind` | Nhóm tắt | `data` | Khóa chống trùng |
|---|---|---|---|
| `limit_soon` | `limit` | danh mục, `on`, `limit` | `limit_soon:{category_id}:{tháng}` |
| `limit_over` | `limit` | danh mục, `over`, `limit` | `limit_over:{category_id}:{tháng}` |
| `short` | `short` | ví, `rule_name`, `on`, `missing` | `short:{rule_id}:{on}` |
| `price` | `regular` | `name`, danh mục, `amount`, `previous_amount` | `price:{key}:{amount}` |
| `regular` | `regular` | `count`, `name` và danh mục khi chỉ có một | `regular:{key}` |
| `week` | `week` | `from`, `to`, `spent`, `previous`, `top` | `week:{from}` |

`through` dùng id chứ không dùng "tất cả", để thông báo vừa tới lúc đang xem không bị coi là đã đọc. Id là uuidv7 nên so sánh được theo thời gian.

## 3. Server

### 3.1. Migration

Lấy số trống tiếp theo trong `apps/server/migrations`.

```sql
-- Things the server noticed. Clients write the sentence from kind and data.
CREATE TABLE notices (
    id         UUID PRIMARY KEY DEFAULT uuidv7(),
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('limit_soon', 'limit_over', 'short', 'price', 'regular', 'week')),
    data       JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at    TIMESTAMPTZ
);
CREATE INDEX notices_user_idx ON notices (user_id, id DESC);

-- What was already told. Kept longer than the notice, so nothing is repeated.
CREATE TABLE notice_keys (
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key        TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, key)
);

ALTER TABLE users
    ADD COLUMN muted_notices TEXT[] NOT NULL DEFAULT '{}'
        CHECK (muted_notices <@ ARRAY['limit', 'short', 'regular', 'week']),
    ADD COLUMN notices_checked_on DATE;
```

Tách `notice_keys` vì một thông báo gộp nhiều khoản trả đều phải giữ nhiều khóa, và khóa của `regular`, `price` phải còn sau khi thông báo bị xóa.

Kéo theo: `account.Wipe` xóa hai bảng và đặt lại `notices_checked_on`; `App.prune` xóa `notices` quá 60 ngày, `notice_keys` của `limit`, `short`, `week` quá 60 ngày; `docs/database/schema.sql` và ERD. Không đưa vào `undo/tables.go`, thông báo không hoàn tác.

### 3.2. Phần tính trong `internal/analytics`

```go
// LimitForecast says when a category will pass its limit at the usual pace.
type LimitForecast struct {
	Status
	Forecast money.Amount   // at the end of the month
	PassesOn *calendar.Date // nil when it stays within
}

// Shortfall is a planned payment its wallet cannot cover.
type Shortfall struct { RuleID uuid.UUID; RuleName string; WalletID uuid.UUID; WalletName, WalletIcon, WalletColor string; On calendar.Date; Missing money.Amount }

// Week is the everyday spending of one week. Previous is nil when nothing was spent before.
type Week struct { From, To calendar.Date; Spent money.Amount; Previous *money.Amount; Top []CategoryTotal }

func (s *Service) ForecastLimits(ctx context.Context, a actor.Actor) ([]LimitForecast, error)
func (s *Service) Shortfalls(ctx context.Context, a actor.Actor, days int) ([]Shortfall, error)
func (s *Service) SummarizeWeek(ctx context.Context, a actor.Actor, monday calendar.Date) (Week, error)
```

- `ForecastLimits` dùng `outlook.recent` cho mức chi từng danh mục và `outlook.rules` cho khoản định kỳ. `pace.over` làm tròn, nên tính `n` ngày một lần bằng `MulDiv(n, days)`, không cộng dồn số một ngày.
- Khoản định kỳ tới hạn hôm nay mà chưa ghi thì tính là hôm nay, như `outlook.upcoming`.
- `Shortfalls`: mỗi ví chỉ trả khoản **đầu tiên** bị thiếu. `Missing` là số cần thêm để trả được đúng khoản đó.
- Mỗi hàm có phần tính thuần để test không cần database.

### 3.3. Package `internal/notice`

| Tệp | Việc |
|---|---|
| `notice.go` | Kiểu dữ liệu, `Service`, `List`, `MarkRead` |
| `check.go` | Hàm thuần `choose(findings, muted, told) []draft`: ưu tiên, tối đa 3, gộp khoản trả đều |
| `worker.go` | `RunWorker(ctx, interval)` và `RunDue(ctx)`, theo mẫu `recurring/worker.go` |
| `handler.go` | Ba route ở mục 2, trừ `PATCH /me` |

`notice` nhận `analytics` qua một interface nhỏ gồm bốn hàm nó cần, để test bằng dữ liệu giả.

**`RunDue`:**

1. Lấy từng lô 100 tài khoản thỏa: giờ địa phương từ 7 giờ; `notices_checked_on` khác ngày địa phương hôm nay; có phiên với `last_used_at` trong 14 ngày.
2. Tạo `actor.Actor` từ múi giờ, ngôn ngữ, tiền tệ của tài khoản. Tách phần này khỏi `account.Authenticate` để dùng chung.
3. Tính, bỏ loại đã tắt và khóa đã có, chọn theo BR-NTC-04.
4. Một transaction: khóa dòng `users` bằng `FOR NO KEY UPDATE`, xem lại `notices_checked_on`, ghi `notice_keys` bằng `ON CONFLICT DO NOTHING`, ghi `notices`, rồi đặt `notices_checked_on`. Khóa nào đã có thì không ghi thông báo tương ứng.
5. Có thông báo mới thì `Publish(userID, "notices")`. App và web đang mở sẽ tự tải lại, vì cả hai đã tải lại khi có sự kiện `changed`.

Lỗi một tài khoản thì ghi log và đi tiếp, không đặt `notices_checked_on`, lần quét sau thử lại.

**Thứ tự với khoản định kỳ.** Chạy sau `recurring` trong cùng lần quét buổi sáng, để khoản hôm nay đã được ghi. Đơn giản nhất: một worker gọi `Recurring.RunDue` rồi `Notices.RunDue`, dùng chung `RECURRING_INTERVAL_SECONDS` (mặc định 300 giây).

**Tuần:** chỉ xét từ thứ Hai tới hết thứ Tư, khóa `week:{from}` lo phần không trùng.

**Loại đang tắt:** không ghi khóa. Bật lại thì chuyện nào **còn đúng** vẫn được báo như chuyện mới, chuyện đã qua thì không.

## 4. Web Và Mobile

| Tệp | Việc |
|---|---|
| Web `src/features/notices/NoticeBell.tsx`, `noticeText.ts` (mới) | Chuông, bảng mở ra, dùng `useDismiss` có sẵn. `noticeText` là hàm thuần ghép câu |
| Web `src/features/overview/OverviewPage.tsx` | Đặt chuông vào `PageHeader` |
| Web `src/features/settings/SettingsPage.tsx` | Mục Thông báo với bốn công tắc |
| Mobile `lib/features/notices/` (mới) | Màn Thông báo, màn công tắc, hàm ghép câu |
| Mobile `lib/features/overview/overview_page.dart` | Chuông giữa nút ẩn số tiền và ảnh đại diện |
| Mobile `lib/features/settings/settings_page.dart` | Dòng Thông báo trong nhóm Ứng dụng |
| Form chuyển tiền, cả hai app | Nhận sẵn ví nhận và số tiền |

- Mở màn thì gọi `POST /notices/read` với id mới nhất đang thấy, giữ bản danh sách cũ để chấm còn tới khi rời màn (FR-NTC-06).
- Chuông có nhãn cho trình đọc màn hình: "Thông báo, có tin chưa đọc". Chấm không phải dấu hiệu duy nhất.
- `kind` lạ thì bỏ qua dòng đó, để app cũ không vỡ khi server có loại mới.
- Ngày mai thì viết "Mai", hôm nay viết "Hôm nay", còn lại viết `20/12`. Tính theo **ngày tạo** thông báo; xem vào ngày khác thì luôn viết ngày cụ thể.
- Header điện thoại màn 360 px: chuông không được đẩy chữ tháng xuống dòng.

## 5. Chuỗi Hiển Thị

| Khóa | Tiếng Việt | Tiếng Anh |
|---|---|---|
| `notices.title`, `notices.unread` | Thông báo; Thông báo, có tin chưa đọc | Notifications; Notifications, some unread |
| `notices.today`, `notices.earlier` | Hôm nay, Trước đó | Today, Earlier |
| `notices.none` | Chưa có thông báo | No notifications yet |
| `notices.limitSoon`, `notices.limitSoonText` | {name} sắp vượt hạn mức; Khoảng {date} là hết {limit} | {name} is heading over its limit; {limit} runs out around {date} |
| `notices.limitOver`, `notices.limitOverText` | {name} đã vượt hạn mức; Vượt {over} | {name} is over its limit; {over} over |
| `notices.short`, `notices.shortText` | {wallet} sắp thiếu tiền; {when} trả {name}, còn thiếu {missing} | {wallet} will run short; {name} is due {when}, {missing} missing |
| `notices.priceUp`, `notices.priceDown`, `notices.priceText` | {name} tăng giá; {name} giảm giá; {amount}, trước là {before} | {name} costs more; {name} costs less; {amount}, was {before} |
| `notices.regular`, `notices.regularMany`, `notices.regularText` | {name} trả đều mỗi {period}; Tìm thấy {count} khoản trả đều; Thêm định kỳ để khỏi ghi tay | {name} repeats every {period}; {count} regular payments found; Make it recurring to stop typing it |
| `notices.week` | Tuần {from} đến {to} | Week {from} to {to} |
| `notices.weekLess`, `notices.weekMore`, `notices.weekSame` | Ít hơn tuần trước {amount}; Nhiều hơn tuần trước {amount}; Bằng tuần trước | {amount} less than last week; {amount} more than last week; Same as last week |
| `notices.kindLimit`, `notices.kindShort`, `notices.kindRegular`, `notices.kindWeek` | Hạn mức danh mục; Sắp thiếu tiền trả định kỳ; Khoản trả đều; Tổng kết tuần | Category limits; Not enough for a recurring payment; Regular payments; Weekly summary |

Dòng "Nhiều hơn tuần trước" dùng màu chữ thường, không dùng đỏ.

## 6. Test

**Hàm thuần**

- Ví dụ hạn mức: ngày vượt 20/12, cuối tháng 8,970,000đ. Thêm khoản định kỳ 25/12 cùng danh mục. Mua một món lớn đầu tháng không làm ngày vượt nhảy quá mức.
- Ranh giới: đúng 50%, đúng 105%, vừa bằng hạn mức, ngày cuối tháng, 13 và 14 ngày dữ liệu.
- Ví dụ MoMo thiếu 80,000đ. Lương về cùng ngày thì không báo. Ngày thứ 7 báo, ngày thứ 8 không. Hai khoản liên tiếp: chỉ khoản đầu bị thiếu. Ví âm sẵn. Khoản không chọn ví.
- Tuần: ví dụ 760,000đ, tuần không chi, tuần trước không chi, dưới ba danh mục, khoản định kỳ bị loại, tuần vắt qua hai năm.
- `choose`: ưu tiên, tối đa 3, gộp khoản trả đều, loại đã tắt, khóa đã báo.

**Qua API và database**

- `RunDue` hai lần, và hai lần **đồng thời**: đúng một bộ thông báo.
- 6 giờ 59 không chạy, 7 giờ chạy, theo múi giờ khác nhau. Không mở app 14 ngày thì bỏ qua.
- Một tài khoản lỗi, tài khoản sau vẫn có thông báo.
- Đọc tới một id: thông báo mới hơn vẫn chưa đọc. Id của người khác không đánh dấu gì.
- Tạo giao dịch, danh mục sau khi có thông báo: hoàn tác vẫn như cũ.
- Xóa thông báo quá 60 ngày rồi chạy lại: khoản trả đều cũ không báo lại.
- `muted_notices` có giá trị lạ: `VALIDATION_FAILED muted_notices UNSUPPORTED`.
- `TestNothingDependsOnAI` vẫn qua. Chạy đủ khi AI tắt.

**Web và mobile:** từng loại thông báo ở hai ngôn ngữ, có và không có tin chưa đọc, trống, bật tắt công tắc, bấm vào thứ đã xóa.

## 7. Thứ Tự

1. Ba hàm trong `analytics` và test.
2. Migration, `notice`, worker, route.
3. Mobile, rồi web.
4. Chạy trên dữ liệu demo vài ngày giả lập, xem có báo thừa không, rồi mới lên prod.
5. Cập nhật `docs/api.md`, `docs/srs.md`, `docs/architecture.md`, trạng thái ở đặc tả.
