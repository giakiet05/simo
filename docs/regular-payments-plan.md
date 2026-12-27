# Soát Khoản Trả Đều: Plan Triển Khai

**Trạng thái**: Chưa làm. Viết ngày 2026-12-27 theo code của nhánh `feat/ai-allowance`.

Đọc [regular-payments.md](regular-payments.md) trước. Mâu thuẫn thì theo đặc tả.

## 1. Trước Khi Bắt Đầu

- Tạo nhánh từ `dev`. Không phụ thuộc bộ nhớ hay tư vấn chi tiêu, nhưng cùng sửa `analytics/detect.go` với [phần chủ động](notices-plan.md), nên **làm trước** phần đó.
- **Luật của repo:** xem mục 1 của [receipt-scan-plan.md](receipt-scan-plan.md). Không cần thư viện mới.
- Hàm tính nằm trong `analytics/`, là hàm thuần, test không cần database.

## 2. Hợp Đồng API

| Method | Đường dẫn | Việc |
|---|---|---|
| GET | `/regular-payments` | Khoản mới và khoản đang có, kèm tổng |
| POST | `/regular-payments/ignore` | Body `{"key": "chatgpt plus"}`. Trả `meta.undo_id` |

```json
{
  "yearly": "117216000",
  "found": [ {
    "key": "icloud", "name": "iCloud", "amount": "79000", "previous_amount": "59000",
    "frequency": "month", "count": 4, "last_on": "2026-12-08", "next_on": "2027-01-08", "yearly": "948000",
    "category_id": "...", "category_icon": "...", "category_color": "...", "wallet_id": "..."
  } ],
  "tracked": [ { "rule": { "...": "như GET /recurring-rules" }, "yearly": "84000000" } ]
}
```

- `found` và `tracked` xếp theo `yearly` giảm dần, bằng nhau thì theo tên.
- `key` rỗng hoặc quá 200 ký tự: `VALIDATION_FAILED key INVALID`. Khóa không khớp khoản nào vẫn lưu được, không sao.
- Bỏ qua hai lần: lần sau không đổi gì, `undo_id` là `null`.

## 3. Server

### 3.1. Migration

Lấy số trống tiếp theo trong `apps/server/migrations`.

```sql
-- Regular payments the user does not want suggested as recurring rules.
CREATE TABLE ignored_payments (
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key        TEXT NOT NULL CHECK (char_length(key) BETWEEN 1 AND 200),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, key)
);
```

Kéo theo:

- `undo/tables.go`: thêm `"ignored_payments": {resource: "recurring", keys: []column{{"key", "text"}}}`.
- `account.Wipe`: thêm bảng vào danh sách xóa.
- `docs/database/schema.sql` và ERD.

### 3.2. `internal/analytics/detect.go`

| Việc | Chi tiết |
|---|---|
| `paymentKey(note string) string` | `recurring.PlainName`, `fold.String`, tách từ, bỏ từ là số, ngày (`12`, `12/2026`, `5-12`), `t12`, và `thang` khi đứng trước số. Bỏ xong mà trống thì giữ nguyên bản đã bỏ dấu |
| `known` | Dùng `paymentKey(rule.Name)`, không dùng `fold.String` nữa |
| `repetition(items, today)` | Sửa nhịp, thêm đổi giá, thêm còn đang trả. Hằng số đặt tên ở đầu tệp |
| `Repetition` | Thêm `Key`, `NextOn`, `Yearly`, `PreviousAmount *money.Amount` |

- BR-REG-04: giao dịch mới nhất trong nhóm có tiền tố `Định kỳ:` thì bỏ cả nhóm. Kiểm trên `Note` gốc, trước khi gọi `PlainName`.
- Đổi giá: thử từng chỗ tách `k` từ 2 tới `len-1`, hai bên đều phải lệch không quá 10%. Tìm chỗ tách **sau** khi thử cả nhóm chung một giá.
- `NextOn`: `recurring.NewSchedule(frequency, lastOn)` rồi `CatchUp(lastOn, today.AddDays(1))`. Ngày 31 đã được `Schedule` kẹp cho tháng ngắn.
- `Name`: nội dung lần cuối, bỏ đúng những từ mà `paymentKey` bỏ, giữ nguyên dấu và chữ hoa.

`recurring_detect` của AI dùng lại kết quả này, vẫn gồm cả khoản thu. Không đổi tên, tham số hay mô tả công cụ, để giữ prompt cache.

### 3.3. `internal/analytics/regular.go` (mới)

```go
// RegularPayments is everything paid on a steady rhythm, with its cost per year.
type RegularPayments struct {
	Yearly  money.Amount  `json:"yearly"`
	Found   []Repetition  `json:"found"`   // expenses without a rule yet
	Tracked []TrackedRule `json:"tracked"` // active expense rules
}

func (s *Service) RegularPayments(ctx context.Context, a actor.Actor) (RegularPayments, error)
func (s *Service) IgnorePayment(ctx context.Context, a actor.Actor, key string) (*uuid.UUID, error)
```

- Số lần trong năm của khoản định kỳ: `len(rule.Between(rule.NextRunOn, today.AddDays(364)))`, giống `monthlySurplus`. Tách ra dùng chung.
- `analytics.Service` chưa có `undo.Manager`. Truyền thêm vào `NewService` ở `app.go`, `IgnorePayment` dùng `Run` và `TrackKey`.
- Đăng ký route trong `analytics/handler.go`. Route ghi phải trả `meta.undo_id` như các route ghi khác.

## 4. Web Và Mobile

| Tệp | Việc |
|---|---|
| Web `src/features/recurring/RecurringPage.tsx` | Tổng mỗi năm ở ô đầu trang, mục "Khoản trả đều mới tìm thấy" |
| Web `src/api/types.ts` | `RegularPayments` |
| Mobile `lib/features/recurring/regular_page.dart` (mới) | Màn Khoản trả đều |
| Mobile màn Định kỳ trong `lib/features/recurring/` | Dòng "Khoản trả đều" ở đầu danh sách |
| Form khoản định kỳ, cả hai app | Nhận giá trị điền sẵn, dòng nhắc ngày bắt đầu tự ghi. Đang thêm mới nên không có nút xóa và Chạy ngay |

Tạo khoản định kỳ vẫn là `POST /recurring-rules` với `start_on` = `next_on`. Người dùng đổi ngày trong form thì dòng nhắc đổi theo.

## 5. Chuỗi Hiển Thị

| Khóa | Tiếng Việt | Tiếng Anh |
|---|---|---|
| `regular.title` | Khoản trả đều | Regular payments |
| `regular.yearly` | Tổng mỗi năm | Per year in total |
| `regular.perYear`, `regular.perYearAmount` | mỗi năm; {amount} mỗi năm | per year; {amount} per year |
| `regular.new` | {count} mới | {count} new |
| `regular.found`, `regular.foundWeb` | Mới tìm thấy; Khoản trả đều mới tìm thấy | Newly found; Regular payments found |
| `regular.tracked` | Đang có định kỳ | Already recurring |
| `regular.monthly`, `regular.weekly` | {amount} mỗi tháng; {amount} mỗi tuần | {amount} a month; {amount} a week |
| `regular.before` | Trước là {amount} | Was {amount} |
| `regular.add`, `regular.ignore` | Thêm định kỳ; Bỏ qua | Make recurring; Ignore |
| `regular.ignored` | Đã bỏ qua {name} | {name} ignored |
| `regular.from` | Từ {date} app tự ghi, bạn không cần ghi tay nữa | From {date} the app records it for you |

## 6. Test

**`analytics`, không cần database**

- Đủ bảy ví dụ ở mục 4 của đặc tả, và tổng 117,216,000đ.
- Ranh giới: 24, 25, 35, 36, 52, 53, 66, 67 ngày; quên hai tháng; 45 và 46 ngày từ lần cuối; lệch đúng 10%; giá sau gấp đúng 2 lần.
- Đổi giá hai lần thì không nhận. Đổi giá ngay lần thứ hai thì không nhận.
- `paymentKey`: "Netflix T12", "netflix tháng 11", "Netflix 12/2026" cùng khóa; "Tháng 12" không ra khóa rỗng; "iPhone 15" và "iPhone 16" cùng khóa là chấp nhận được.
- `NextOn` khi lần cuối là ngày 31, và khi kỳ này đã trễ.
- `TestDetectRecurring` cũ vẫn qua sau khi thêm `today`.

**Qua API**

- Bỏ qua, hoàn tác, bỏ qua hai lần. Người khác không thấy và không bị ảnh hưởng.
- Thêm định kỳ từ `next_on` rồi chạy `RunDue`: hôm nay không có giao dịch mới.
- Xóa khoản định kỳ đã chạy nhiều lần: không xuất hiện ở `found`. Ghi tay thêm một lần: xuất hiện.
- `Wipe` xóa bảng mới. Chạy được khi AI tắt.

**Web và mobile:** có khoản mới, không có khoản mới, không có gì; đổi giá; form điền sẵn; màn 360 px không cắt số tiền.

## 7. Thứ Tự

1. Sửa phần tìm và test, công cụ AI vẫn chạy.
2. Migration, bỏ qua, hoàn tác, hai route.
3. Mobile, rồi web.
4. Cập nhật `docs/api.md`, `docs/srs.md`, mục 6.6 của `docs/ai-assistant-design.md`, trạng thái ở đặc tả.
