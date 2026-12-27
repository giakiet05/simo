# API Simo

- **Trạng thái**: Đã làm, khớp với code
- **Ngày**: 2026-12-25
- **Liên quan**: [srs.md](srs.md), [database](database/README.md), [architecture.md](architecture.md)

Đường dẫn gốc: `/api/v1`. Mobile và web dùng chung một API.

---

## 1. Quy Ước Chung

### 1.1. Dữ liệu

| Loại | Dạng | Ví dụ |
|---|---|---|
| Tên trường | `snake_case` | `wallet_id` |
| Tiền | Chuỗi thập phân, không dấu phân cách | `"45000"`, `"12.5"` |
| Ngày | `YYYY-MM-DD`, theo lịch của người dùng | `"2026-12-25"` |
| Tháng | `YYYY-MM` | `"2026-12"` |
| Thời điểm | ISO 8601, UTC | `"2026-12-25T05:04:00Z"` |
| `id` | UUID, app nên tự tạo UUIDv7 | |

Tiền gửi dạng chuỗi để web và mobile không bị sai số.

### 1.2. Trả lời

Thành công:

```json
{ "success": true, "data": {}, "meta": { "request_id": "...", "undo_id": "..." } }
```

`undo_id` chỉ có ở thao tác hoàn tác được. Danh sách có phân trang thêm `meta.next_cursor`, `null` là hết.

Lỗi:

```json
{
  "success": false,
  "error": {
    "code": "VALIDATION_FAILED",
    "message": "Invalid input.",
    "details": [{ "field": "amount", "code": "OUT_OF_RANGE" }],
    "request_id": "..."
  }
}
```

App hiện chữ theo `code`, không hiện `message`.

| HTTP | `code` | Khi nào |
|---|---|---|
| 400 | `MALFORMED_REQUEST` | JSON hoặc tham số sai dạng, có trường lạ |
| 401 | `UNAUTHENTICATED` | Chưa đăng nhập hoặc hết phiên |
| 403 | `ORIGIN_REJECTED` | Web gửi từ tên miền khác |
| 403 | `NOT_INVITED` | Email không nằm trong danh sách được đăng nhập (`ALLOWED_EMAILS`) |
| 404 | `NOT_FOUND` | Không có, hoặc thuộc về người khác |
| 409 | `ID_CONFLICT` | `id` đã dùng cho nội dung khác |
| 409 | `NAME_TAKEN` | Danh mục trùng tên |
| 409 | `UNDO_STALE` | Dữ liệu đã đổi tiếp, không hoàn tác được |
| 409 | `WALLET_WOULD_BE_NEGATIVE` | Chuyển tiền làm ví âm mà chưa xác nhận |
| 409 | `ACTION_NOT_PENDING` | Thao tác AI đã xử lý rồi |
| 422 | `VALIDATION_FAILED` | Sai luật nghiệp vụ, xem `details` |
| 429 | `RATE_LIMITED` | Gọi quá nhiều, kèm `Retry-After`, hoặc hết lượng token AI của ngày |
| 429 | `AI_BUSY` | Quá nhiều lượt AI đang chạy, hoặc chính người này còn một lượt chưa xong |
| 503 | `AI_UNAVAILABLE` | AI đang tắt hoặc lỗi |
| 500 | `INTERNAL` | Lỗi server |

Mã trong `details`:

| `code` | Nghĩa |
|---|---|
| `REQUIRED`, `INVALID`, `TOO_LONG`, `OUT_OF_RANGE`, `UNSUPPORTED`, `NOT_ALLOWED` | Thiếu, sai dạng, quá dài, ngoài khoảng, giá trị không hỗ trợ, trường không được gửi |
| `NOT_FOUND`, `ARCHIVED`, `WRONG_KIND` | Ví hoặc danh mục không có, đã ẩn, khác loại thu hay chi |
| `BEFORE_FROM`, `IN_THE_PAST` | Ngày cuối trước ngày đầu, ngày đã qua |
| `SAME_WALLET`, `NO_WALLET`, `DEFAULT_REQUIRED` | Chuyển vào chính ví đó, chưa có ví nào, luôn phải có một ví mặc định |
| `NO_DIFFERENCE`, `BALANCE_CHANGED` | Điều chỉnh không lệch gì, số dư vừa đổi ở nơi khác |
| `EXPENSE_ONLY`, `EXCEEDS_SAVED` | Chỉ danh mục chi có hạn mức, rút quá số đã để dành |

### 1.3. Ghi dữ liệu

- **Tạo:** gửi kèm `id`. Gửi lại cùng `id` và cùng nội dung thì nhận lại bản đã tạo với mã 200. Lần đầu là 201.
- **Sửa:** `PATCH`, chỉ gửi trường cần đổi. Gửi `null` để xóa giá trị của trường tùy chọn.
- **Xóa:** trả 200 kèm `undo_id`.

### 1.4. Xác thực

| App | Cách gửi phiên |
|---|---|
| Web | Cookie `__Host-simo_session`, trình duyệt tự gửi |
| Mobile | `Authorization: Bearer <token>` |

Mọi đường dẫn đều cần đăng nhập, trừ `POST /auth/google` và `/healthz`, `/readyz`.

---

## 2. Tài Khoản Và Cài Đặt

| Lệnh | Đường dẫn | Việc | Yêu cầu |
|---|---|---|---|
| POST | `/auth/google` | Đăng nhập, lần đầu thì tạo tài khoản và danh mục mặc định | FR-ACC-01, FR-CAT-06 |
| POST | `/auth/logout` | Hủy phiên hiện tại | FR-ACC-03 |
| GET | `/me` | Hồ sơ, cài đặt, đã xong bước nào của lần đầu mở app | FR-ACC-02, FR-ACC-04 |
| PATCH | `/me` | Đổi `language`, `theme`, `currency`, `timezone`, `muted_notices` | FR-SET-02, FR-SET-03, FR-SET-04, FR-NTC-09 |
| GET | `/notices` | Danh sách thông báo chủ động (tối đa 100, mới nhất trước) kèm `unread` | FR-NTC-01, FR-NTC-02, FR-NTC-12 |
| POST | `/notices/read` | Đánh dấu đã đọc tới một id. Body `{"through": "<uuid>"}` | FR-NTC-06, FR-NTC-11 |
| POST | `/me/wipe` | Xóa toàn bộ dữ liệu, giữ tài khoản. Body `{"confirm": "DELETE"}` | FR-SET-07 |

```json
// POST /auth/google
{ "id_token": "...", "platform": "mobile" }

// data: token chỉ trả cho mobile, web nhận qua cookie
{ "token": "...", "user": { "id": "...", "display_name": "Kiệt", "language": "vi", "theme": "light", "currency": "VND", "timezone": "Asia/Ho_Chi_Minh" }, "is_new": true }
```

- `platform` là `mobile` hoặc `web`.
- `GET /me` có thêm `utc_offset_minutes` (độ lệch giờ hiện tại của `timezone`, cho app không có bảng múi giờ) và `onboarding` với `has_wallet`, `has_transaction`. `can_wipe` cho biết server có cho xóa toàn bộ dữ liệu không, chỉ bật ở máy phát triển.
- Ở máy phát triển, `DEV_LOGIN=true` cho phép gửi `id_token` là `dev:<email>`. Server từ chối khởi động với cờ này khi `APP_ENV` không phải `development`.

---

## 3. Tổng Quan Và Thống Kê

| Lệnh | Đường dẫn | Việc | Yêu cầu |
|---|---|---|---|
| GET | `/overview?month=2026-12` | Mọi thứ màn Tổng quan cần, trong một lần gọi | FR-HOM-01, FR-HOM-02, FR-HOM-05, FR-HOM-06, FR-HOM-07 |
| GET | `/stats/cash-flow` | Thu, chi, dòng tiền của mọi tháng, ít nhất 6 tháng | FR-STA-01, FR-STA-02 |
| GET | `/stats/categories?month=2026-12&kind=expense` | Cơ cấu theo danh mục | FR-STA-03 |

```json
// GET /overview, data
{
  "month": "2026-12",
  "income": "35000000",
  "expense": "18640000",
  "categories": [
    { "category_id": "...", "name": "Mua sắm", "icon": "bag", "color": "#D22F74", "total": "4320000", "count": 2, "share": 23.2, "limit": "4000000", "left": "-320000" }
  ],
  "expense_by_month": [{ "month": "2026-11", "income": "35000000", "expense": "20150000", "net": "14850000" }],
  "recent_transactions": [],
  "wallets": [{ "id": "...", "name": "Tiền mặt", "balance": "3775000" }],
  "total_assets": "494710000",
  "quick_entries": []
}
```

- `expense_by_month` có mọi tháng từ tháng đầu có dữ liệu tới tháng này, ít nhất 6 tháng.
- `limit` là mức **của tháng đang xem**, `null` nếu tháng đó không đặt. Khi đó `left` cũng là `null`.
- `total_assets` là tổng các ví được tính. Tiền để dành cho mục tiêu vẫn nằm trong ví nên không cộng thêm. `GET /wallets` trả cùng số này.
- Dòng có `category_id` là `null` là các khoản chưa phân loại.

---

## 4. Giao Dịch

| Lệnh | Đường dẫn | Việc | Yêu cầu |
|---|---|---|---|
| GET | `/transactions` | Danh sách, lọc và tìm | FR-TXN-05, FR-TXN-06, FR-TXN-07 |
| POST | `/transactions` | Thêm | FR-TXN-01, FR-TXN-02, FR-TXN-04 |
| GET | `/transactions/{id}` | Chi tiết | FR-TXN-08 |
| PATCH | `/transactions/{id}` | Sửa | FR-TXN-08 |
| DELETE | `/transactions/{id}` | Xóa | FR-TXN-08, FR-TXN-10 |
| POST | `/transactions/bulk-update` | Đổi danh mục, ví hoặc ngày cho nhiều khoản. Có chuyển tiền trong đó thì chỉ đổi được ngày (`ids NOT_ALLOWED`) | FR-TXN-09 |
| POST | `/transactions/bulk-delete` | Xóa nhiều khoản, kể cả chuyển tiền | FR-TXN-09 |

```json
// POST /transactions
{
  "id": "0199...",
  "kind": "expense",
  "amount": "65000",
  "formula": "45000+20000",
  "wallet_id": "...",
  "category_id": "...",
  "occurred_on": "2026-12-25",
  "note": "Cơm gà xối mỡ"
}
```

Tham số của `GET /transactions`:

| Tham số | Ý nghĩa |
|---|---|
| `month`, hoặc `from` và `to` | Khoảng thời gian, tính cả hai đầu |
| `kind` | `income`, `expense` hoặc `transfer` |
| `wallet_id`, `category_id` | Lặp lại để chọn nhiều. `category_id=none` là chưa phân loại |
| `min_amount`, `max_amount` | Khoảng tiền |
| `q` | Tìm linh hoạt trong nội dung, danh mục, ví, loại, số tiền và thời gian; mọi ý trong câu đều phải khớp. Cách hoạt động: `database/README.md` mục 4.6 |
| `cursor`, `limit` | Phân trang, `limit` mặc định 50, tối đa 200 |

Danh sách gồm cả chuyển tiền: `kind` là `transfer`, `wallet_id` là ví đi, `to_wallet_id`, `to_wallet_name`, `to_wallet_icon`, `to_wallet_color` là ví đến, không có danh mục. Lọc theo ví thì khớp cả ví đi lẫn ví đến. Chuyển tiền được đếm trong `count` nhưng không cộng vào `income`, `expense`. Xem, sửa, xóa một lần chuyển qua `/transfers/{id}`; hai lệnh `bulk` chỉ nhận thu chi.

Trả về mới nhất trước. `summary` tính trên **toàn bộ** kết quả lọc, `months` và `years` có tổng của các tháng và năm xuất hiện trong trang, cũng tính trên toàn bộ kết quả lọc:

```json
{
  "items": [],
  "months": [{ "month": "2026-12", "income": "35000000", "expense": "18640000" }],
  "years": [{ "year": 2026, "income": "420000000", "expense": "271320000" }],
  "summary": { "count": 42, "income": "35000000", "expense": "18640000" }
}
```

```json
// POST /transactions/bulk-update, tối đa 500 khoản, thành công cả hoặc không gì cả
{ "ids": ["...", "..."], "set": { "category_id": "..." } }
```

---

## 5. Ví

| Lệnh | Đường dẫn | Việc | Yêu cầu |
|---|---|---|---|
| GET | `/wallets` | Các ví, số dư, tổng tài sản | FR-WAL-03, FR-WAL-08 |
| POST | `/wallets` | Thêm | FR-WAL-01, FR-WAL-02 |
| GET | `/wallets/{id}?month=2026-12` | Chi tiết, tiền vào và ra trong tháng | FR-WAL-04 |
| PATCH | `/wallets/{id}` | Sửa, gồm đặt mặc định và thứ tự | FR-WAL-01, FR-WAL-02 |
| DELETE | `/wallets/{id}` | Ẩn ví, giữ lịch sử | FR-WAL-01 |
| GET | `/wallets/{id}/movements` | Lịch sử ví. Lọc `month`, `source`, có phân trang | FR-WAL-04 |
| POST | `/transfers` | Chuyển tiền | FR-WAL-05 |
| GET, PATCH, DELETE | `/transfers/{id}` | Xem, sửa, xóa lần chuyển | FR-WAL-07 |
| POST | `/wallet-adjustments` | Điều chỉnh số dư | FR-WAL-06 |
| GET | `/wallet-adjustments/{id}` | Xem lần điều chỉnh | FR-WAL-07 |
| PATCH | `/wallet-adjustments/{id}` | Sửa ngày, ghi chú hoặc số chênh lệch | FR-WAL-07 |
| DELETE | `/wallet-adjustments/{id}` | Xóa lần điều chỉnh | FR-WAL-07 |

```json
// POST /wallets
{ "id": "...", "name": "Techcombank", "icon": "bank", "color": "#0B6F67", "initial_balance": "3000000", "is_default": false, "exclude_from_total": false }

// POST /transfers
{ "id": "...", "from_wallet_id": "...", "to_wallet_id": "...", "amount": "2000000", "occurred_on": "2026-12-25", "note": "", "allow_negative": false }

// POST /wallet-adjustments
{ "id": "...", "wallet_id": "...", "actual_balance": "290320000", "expected_balance": "290570000", "occurred_on": "2026-12-25", "note": "" }
```

- Thêm hoặc sửa lần chuyển làm ví âm thì nhận `WALLET_WOULD_BE_NEGATIVE`. Người dùng đồng ý thì gửi lại với `allow_negative: true`.
- Điều chỉnh: server tự tính chênh lệch từ số dư mới nhất. `expected_balance` là số trong app mà người dùng đang thấy. Nếu số dư vừa đổi ở thiết bị khác, server trả `VALIDATION_FAILED` với `BALANCE_CHANGED` để app hiện lại số đúng.
- `source` trong lịch sử ví: `income`, `expense`, `transfer_out`, `transfer_in`, `adjustment`, `debt_gave`, `debt_received`.

---

## 6. Danh Mục, Hạn Mức

| Lệnh | Đường dẫn | Việc | Yêu cầu |
|---|---|---|---|
| GET | `/categories?month=2026-12` | Danh mục kèm đã chi và hạn mức của tháng | FR-CAT-01, FR-CAT-03 |
| POST | `/categories` | Thêm, có thể kèm `limit` | FR-CAT-01, FR-CAT-02 |
| GET | `/categories/{id}?month=2026-12` | Chi tiết. Lịch sử lấy từ `/transactions?category_id=` | FR-CAT-03 |
| PATCH | `/categories/{id}` | Sửa tên, biểu tượng, màu. Không đổi được loại | FR-CAT-01 |
| DELETE | `/categories/{id}` | Xóa, giao dịch thành chưa phân loại | FR-CAT-01 |
| PUT | `/categories/{id}/limit` | Đặt hoặc bỏ hạn mức | FR-CAT-02 |
| PUT | `/categories/order` | Xếp lại thứ tự của mọi danh mục cùng loại | FR-CAT-05 |

```json
// PUT /categories/order, ids là đủ các danh mục cùng loại theo thứ tự mới
{ "kind": "expense", "ids": ["...", "..."] }

// PUT /categories/{id}/limit. null là bỏ
{ "amount": "5000000" }

// data
{ "amount": "5000000", "effective_month": "2026-12" }
```

Hai lệnh `PUT` này luôn áp dụng từ **tháng hiện tại** theo múi giờ của người dùng. Không có tham số tháng, nên không sửa được tháng đã qua.

---

## 7. Định Kỳ

| Lệnh | Đường dẫn | Việc | Yêu cầu |
|---|---|---|---|
| GET | `/recurring-rules` | Danh sách, tổng sắp chi và sắp thu trong 30 ngày | FR-REC-06 |
| POST | `/recurring-rules` | Thêm | FR-REC-01, FR-REC-02 |
| GET | `/recurring-rules/{id}` | Chi tiết | FR-REC-01 |
| PATCH | `/recurring-rules/{id}` | Sửa, bật, tắt | FR-REC-01, FR-REC-03 |
| DELETE | `/recurring-rules/{id}` | Xóa, giữ giao dịch đã tạo | FR-REC-01 |
| POST | `/recurring-rules/preview` | Tính lần chạy tới khi đang nhập, không lưu | FR-REC-02, FR-REC-06 |
| POST | `/recurring-rules/{id}/run` | Chạy ngay. Body `{"transaction_id": "..."}` | FR-REC-05 |
| GET | `/regular-payments` | Khoản chi trả đều mới tìm thấy và đang có định kỳ, kèm tổng mỗi năm | FR-REG-01, FR-REG-02, FR-REG-08 |
| POST | `/regular-payments/ignore` | Bỏ qua một khoản gợi ý. Body `{"key": "..."}`, trả `meta.undo_id` | FR-REG-05 |

```json
// POST /recurring-rules
{
  "id": "...", "kind": "expense", "name": "Tiền xe buýt", "amount": "7000",
  "category_id": "...", "wallet_id": "...",
  "frequency": "day", "every": 1, "weekdays": [1, 2, 3, 4, 5], "month_day": null,
  "start_on": "2026-12-28"
}
```

- `GET /recurring-rules` trả `{ items, days, upcoming_expense, upcoming_income }`, `days` là 30.
- `weekdays` dùng với `day` và `week`, 1 là thứ Hai. `month_day` dùng với `month` và `year`.
- `start_on` là ngày chạy đầu tiên. Server dời tới ngày hợp lệ gần nhất.
- Bật lại một khoản đã tắt thì tính từ hôm nay, không chạy bù thời gian tắt.
- Chạy ngay không làm đổi lịch.

---

## 8. Sổ Nợ

| Lệnh | Đường dẫn | Việc | Yêu cầu |
|---|---|---|---|
| GET | `/debt-people` | Danh sách, tổng "Cần thu" và "Cần trả" | FR-DEB-04 |
| POST | `/debt-people` | Thêm người | FR-DEB-01 |
| GET | `/debt-people/{id}` | Số dư và lịch sử | FR-DEB-03 |
| PATCH | `/debt-people/{id}` | Đổi tên | FR-DEB-01 |
| DELETE | `/debt-people/{id}` | Ẩn người và lịch sử, số dư ví không đổi | FR-DEB-01 |
| POST | `/debt-people/{id}/entries` | Đưa hoặc nhận | FR-DEB-02 |
| GET | `/debt-entries/{id}` | Xem một lần | FR-DEB-05 |
| PATCH | `/debt-entries/{id}` | Sửa một lần | FR-DEB-05 |
| DELETE | `/debt-entries/{id}` | Xóa một lần | FR-DEB-05 |

```json
// POST /debt-people/{id}/entries. wallet_id null là không qua ví
{ "id": "...", "direction": "gave", "amount": "500000", "wallet_id": "...", "occurred_on": "2026-12-25", "note": "" }

// GET /debt-people, data. balance dương là họ nợ mình
{ "owed_to_me": "5000000", "owed_by_me": "17000000", "items": [{ "id": "...", "name": "Anh Nam", "balance": "2000000" }] }
```

---

## 9. Mục Tiêu

| Lệnh | Đường dẫn | Việc | Yêu cầu |
|---|---|---|---|
| GET | `/goals` | Danh sách và tiến độ | FR-GOL-03 |
| POST | `/goals` | Thêm | FR-GOL-01 |
| GET | `/goals/{id}` | Tiến độ, cần mỗi tháng, lịch sử | FR-GOL-03, FR-GOL-04 |
| PATCH | `/goals/{id}` | Sửa | FR-GOL-01 |
| DELETE | `/goals/{id}` | Xóa cả lịch sử, số dư ví không đổi | FR-GOL-01 |
| POST | `/goals/{id}/entries` | Nạp hoặc rút, số dư ví không đổi | FR-GOL-02 |
| DELETE | `/goal-entries/{id}` | Xóa một lần nạp hoặc rút | FR-GOL-04 |

```json
// POST /goals/{id}/entries. data là mục tiêu sau khi nạp hoặc rút
{ "id": "...", "direction": "deposit", "amount": "3400000", "occurred_on": "2026-12-25", "note": "" }

// GET /goals/{id}, data
{ "id": "...", "name": "iPhone 17 Pro Max", "target_amount": "35000000", "saved": "25000000", "missing": "10000000", "target_date": "2027-03-31", "monthly_needed": "3340000", "completed_on": null, "entries": [] }
```

---

## 10. Ghi Nhanh

| Lệnh | Đường dẫn | Việc | Yêu cầu |
|---|---|---|---|
| GET | `/quick-entries` | Danh sách | FR-SET-05 |
| POST | `/quick-entries` | Thêm | FR-SET-05 |
| PATCH | `/quick-entries/{id}` | Sửa | FR-SET-05 |
| DELETE | `/quick-entries/{id}` | Xóa | FR-SET-05 |
| PUT | `/quick-entries/pins` | Chọn và xếp tối đa 3 khoản. Body `{"ids": []}` | FR-SET-05 |
| POST | `/quick-entries/{id}/record` | Ghi thành giao dịch hôm nay. Body `{"transaction_id": "..."}` | FR-HOM-04 |

---

## 11. Hoàn Tác, Xuất Tệp, Cập Nhật Trực Tiếp

| Lệnh | Đường dẫn | Việc | Yêu cầu |
|---|---|---|---|
| POST | `/undo/{undo_id}` | Hoàn tác một thao tác | FR-TXN-10, FR-HOM-04 |
| GET | `/exports?format=xlsx&from=&to=` | Tải tệp. `format`: `xlsx`, `pdf`, `csv` | FR-SET-06 |
| GET | `/events` | SSE báo dữ liệu đã đổi | FR-ACC-05 |

- Hoàn tác lần thứ hai cho cùng `undo_id` trả 200 và không làm gì thêm.
- Xuất tệp trả thẳng nội dung tệp, không bọc JSON. Bỏ `from` và `to` là xuất tất cả.
- Sự kiện chỉ báo phần nào đổi, không kèm dữ liệu. App nhận được thì tải lại phần đó. Nối lại sau khi đứt thì tải lại tất cả.

```text
event: changed
data: {"resources": ["transactions", "wallets", "overview"]}
```

---

## 12. Trợ Lý AI

Danh sách công cụ và luật xác nhận: [ai-assistant-design.md](ai-assistant-design.md).

| Lệnh | Đường dẫn | Việc | Yêu cầu |
|---|---|---|---|
| GET | `/ai/messages?cursor=&q=` | Lịch sử chat, tìm theo chữ, hạn mức còn lại | FR-AI-11, FR-AI-14 |
| POST | `/ai/messages` | Gửi tin (có thể kèm ảnh hóa đơn), trả lời dạng SSE | FR-AI-02, FR-AI-03, FR-AI-05, FR-AI-06, FR-AI-07, FR-AI-08, FR-AI-09, FR-AI-10, FR-AI-15, FR-AI-17 |
| POST | `/ai/messages/{id}/stop` | Dừng lượt đang chạy, giữ những gì đã làm | FR-AI-13 |
| POST | `/ai/actions/{id}/confirm` | Đồng ý thao tác đang chờ (có thể kèm `arguments` đã sửa cho thẻ `receipt`) | FR-AI-04, FR-AI-15, FR-AI-17 |
| POST | `/ai/actions/{id}/cancel` | Bỏ thao tác đang chờ | FR-AI-04, FR-AI-15, FR-AI-17 |
| DELETE | `/ai/messages` | Xóa toàn bộ đoạn chat. Đang trả lời dở thì báo `AI_BUSY` | FR-AI-12 |
| GET | `/ai/memories` | Danh sách điều AI nhớ (`{ "items": [...], "limit": 50 }`), mới sửa nhất trước | FR-AI-16 |
| POST | `/ai/memories` | Thêm điều AI nhớ (`{ "id"?, "content" }`), có `undo_id` | FR-AI-16 |
| PATCH | `/ai/memories/{id}` | Sửa một điều AI nhớ (`{ "content" }`), có `undo_id` | FR-AI-16 |
| DELETE | `/ai/memories/{id}` | Xóa một điều AI nhớ, có `undo_id` | FR-AI-16 |

```json
// POST /ai/messages. Giọng nói được chuyển thành chữ trên máy trước khi gửi.
// image (base64 JPEG/PNG, tối đa 4 MB và 5 triệu điểm ảnh) là tùy chọn; có ảnh thì content được để trống.
{ "id": "...", "content": "Cơm gà 45k momo, gửi xe 20k tiền mặt", "image": "<base64>" }
```

Sự kiện trong stream:

| `event` | `data` |
|---|---|
| `started` | `message_id` của câu trả lời, dùng để dừng |
| `tool_started` | `tool`, app tự hiện chữ như "Đang xem giao dịch" |
| `text_delta` | `text` |
| `card` | `type`, `payload`, và `action_id`, `undo_id`, `status` nếu có |
| `confirm_required` | `action_id`, `type`, `payload` |
| `done` | `status` |
| `error` | `code`: `AI_UNAVAILABLE`, `AI_TIMEOUT` hoặc `INTERNAL`. Thẻ đã nhận trước đó vẫn đúng |

- `status` của thẻ thao tác: `pending`, `done`, `cancelled`, `failed`, `undone`. Danh sách loại thẻ: [ai-assistant-design.md](ai-assistant-design.md), mục 5.1.
- Trang đầu của `GET /ai/messages` có thêm `remembered_from`: id câu hỏi cũ nhất sẽ gửi kèm câu tiếp theo, `null` khi AI còn nhớ hết. Tìm bằng `q` thì không có trường này.
- Cùng trang đó có `allowance`: `left_percent` là phần trăm hạn mức còn lại hôm nay, bằng 0 thì gửi tin bị từ chối, và `resets_at` là lúc đặt lại, 0 giờ theo múi giờ của tài khoản. App không biết số token, nên đổi hạn mức không cần đổi app.
- Dòng `: keep-alive` cứ 15 giây một lần, app bỏ qua.
- Đứt kết nối không làm dừng lượt đang chạy. App tải lại `/ai/messages` để lấy kết quả. Muốn dừng thì gọi `/stop`.
- Gửi lại cùng `id` không chạy lần hai, chỉ trả lại câu trả lời đã có.
- Hoàn tác thao tác của AI dùng `/undo/{undo_id}` như mọi thao tác khác.
- AI tắt hoặc lỗi thì các đường dẫn này trả `AI_UNAVAILABLE`, phần còn lại của API vẫn chạy.

---

## 13. Yêu Cầu Chỉ Nằm Ở App

Các yêu cầu sau không cần API riêng: FR-HOM-03 (ẩn số tiền), FR-TXN-03 (nút thêm), FR-CAT-04 (chọn biểu tượng và màu), FR-STA-04 (đi tới chi tiết), FR-SET-01, FR-SET-08, FR-AI-01, FR-SYS-01, FR-SYS-02, FR-SYS-03, FR-SYS-04.

Hai yêu cầu chạy ở server mà không có API: FR-REC-04 (tự tạo giao dịch định kỳ) và FR-ACC-06 (chuyển dữ liệu app cũ).
