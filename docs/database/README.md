# Thiết Kế Cơ Sở Dữ Liệu

- **Trạng thái**: Đã làm, khớp với code
- **Ngày**: 2026-12-25
- **Hệ quản trị**: PostgreSQL 17 trở lên. Bản 17 chưa có `uuidv7()`, migration đầu tiên tự tạo
- **Schema đầy đủ**: [schema.sql](schema.sql), gồm 19 bảng và 5 view. Migration nằm ở `apps/server/migrations/`.

---

## 1. Quyết Định Chính

| Quyết định | Lý do |
|---|---|
| **Không lưu số dư.** Số dư ví, số nợ và tiến độ mục tiêu tính từ lịch sử qua view | App cũ lưu sẵn số dư nên phải tính lại khi lệch. Với 10,000 giao dịch, truy vấn chỉ mất vài mili giây |
| **Mỗi loại khoản tiền một bảng**: giao dịch, chuyển tiền, điều chỉnh, sổ nợ, mục tiêu | Thu chi chỉ lấy từ `transactions`, nên không thể tính nhầm vay nợ vào chi tiêu |
| **Hai view là luật chung**: `wallet_movements` cho số dư, `activity_entries` cho danh sách giao dịch gồm cả chuyển tiền | Tổng quan, Thống kê, xuất tệp và AI đọc cùng một chỗ, luôn ra cùng con số |
| **Hạn mức lưu theo tháng bắt đầu áp dụng** | Tháng cũ tự giữ mức cũ, không cần chép dữ liệu mỗi tháng |
| **Khóa ngoại kèm `user_id`** | Database tự chặn việc trỏ sang ví hay danh mục của người khác |
| **Tiền là `NUMERIC(14,2)`** | Không sai số như số thực |
| **`id` là UUIDv7, app được tự tạo** | Gửi lại do mạng lỗi thì trùng `id`, không tạo hai khoản |

---

## 2. ERD Tổng Thể

Bảng nào cũng thuộc về một người dùng. Để dễ nhìn, sơ đồ chỉ vẽ đường nối từ `users` tới các bảng gốc.

```mermaid
erDiagram
    users ||--o{ sessions : "đăng nhập"
    users ||--o{ wallets : "có"
    users ||--o{ categories : "có"
    users ||--o{ debt_people : "ghi"
    users ||--o{ goals : "đặt"
    users ||--o{ change_sets : "hoàn tác"
    users ||--o{ ignored_payments : "bỏ qua gợi ý"
    users ||--o{ notices : "thông báo"
    users ||--o{ notice_keys : "đã báo"
    users ||--o{ ai_messages : "chat"
    users ||--o| ai_deleted_usage : "token đã dùng"
    users ||--o{ ai_memories : "bộ nhớ AI"

    categories ||--o{ category_limits : "hạn mức theo tháng"
    categories |o--o{ transactions : "phân loại"
    categories |o--o{ recurring_rules : "phân loại"
    categories |o--o{ quick_entries : "phân loại"

    wallets ||--o{ transactions : "thu, chi"
    wallets ||--o{ wallet_transfers : "ví đi"
    wallets ||--o{ wallet_transfers : "ví đến"
    wallets ||--o{ wallet_adjustments : "điều chỉnh"
    wallets |o--o{ debt_entries : "qua ví"
    wallets |o--o{ recurring_rules : "dùng ví"
    wallets |o--o{ quick_entries : "dùng ví"

    recurring_rules |o--o{ transactions : "tự tạo"
    debt_people ||--o{ debt_entries : "đưa, nhận"
    goals ||--o{ goal_entries : "nạp, rút"

    ai_messages ||--o{ ai_actions : "đề xuất"
    change_sets |o--o{ ai_actions : "hoàn tác"
```

---

## 3. ERD Chi Tiết

Sơ đồ không vẽ `created_at`, `updated_at`, và cột `kind` luôn bằng `expense` ở `category_limits`, `quick_entries` (chỉ để database chặn danh mục thu).

### 3.1. Ví và thu chi

```mermaid
erDiagram
    wallets {
        uuid id PK
        uuid user_id FK
        text name
        text icon
        text color
        numeric initial_balance
        boolean is_default "mỗi người tối đa 1"
        boolean exclude_from_total
        int sort_order
        timestamptz archived_at "đã xóa"
    }
    categories {
        uuid id PK
        uuid user_id FK
        text kind "income, expense"
        text name "không trùng trong cùng loại"
        text icon
        text color
        int sort_order
    }
    transactions {
        uuid id PK
        uuid user_id FK
        text kind "income, expense"
        numeric amount "luôn dương"
        text formula "45000+20000"
        text note
        uuid wallet_id FK
        uuid category_id FK "trống: chưa phân loại"
        date occurred_on
        uuid recurring_rule_id FK
        date scheduled_for "chống tạo trùng"
    }
    wallet_transfers {
        uuid id PK
        uuid user_id FK
        uuid from_wallet_id FK
        uuid to_wallet_id FK
        numeric amount
        text note
        date occurred_on
    }
    wallet_adjustments {
        uuid id PK
        uuid user_id FK
        uuid wallet_id FK
        numeric actual_balance "số người dùng đếm"
        numeric delta "chênh lệch"
        text note
        date occurred_on
    }
    wallets ||--o{ transactions : ""
    categories |o--o{ transactions : ""
    wallets ||--o{ wallet_transfers : "from, to"
    wallets ||--o{ wallet_adjustments : ""
```

### 3.2. Hạn mức, định kỳ, Ghi nhanh

```mermaid
erDiagram
    category_limits {
        uuid category_id PK, FK
        date effective_month PK "ngày 1 của tháng"
        uuid user_id FK
        numeric amount "trống: bỏ hạn mức"
    }
    recurring_rules {
        uuid id PK
        uuid user_id FK
        text kind "income, expense"
        text name
        numeric amount
        uuid category_id FK
        uuid wallet_id FK "trống khi chưa có ví nào"
        text frequency "day, week, month, year"
        smallint every "cách nhau"
        smallint_array weekdays "1 là thứ Hai"
        smallint month_day
        date next_run_on
        boolean is_active
    }
    ignored_payments {
        uuid user_id PK, FK
        text key PK "tên đã chuẩn hóa"
    }
    notices {
        uuid id PK
        uuid user_id FK
        text kind "limit_soon, limit_over, short, price, regular, week"
        jsonb data
        timestamptz created_at
        timestamptz read_at
    }
    notice_keys {
        uuid user_id PK, FK
        text key PK
        timestamptz created_at
    }
    quick_entries {
        uuid id PK
        uuid user_id FK
        text name
        numeric amount
        uuid category_id FK
        uuid wallet_id FK
        smallint pin_position "1 đến 3, trống: không ghim"
    }
    categories ||--o{ category_limits : ""
    categories |o--o{ recurring_rules : ""
    categories |o--o{ quick_entries : ""
```

### 3.3. Sổ nợ và mục tiêu

```mermaid
erDiagram
    debt_people {
        uuid id PK
        uuid user_id FK
        text name "được trùng"
        timestamptz archived_at "đã xóa"
    }
    debt_entries {
        uuid id PK
        uuid user_id FK
        uuid person_id FK
        text direction "gave, received"
        numeric amount
        uuid wallet_id FK "trống: không qua ví"
        text note
        date occurred_on
    }
    goals {
        uuid id PK
        uuid user_id FK
        text name
        text icon
        text color
        numeric target_amount
        date target_date
        text note
    }
    goal_entries {
        uuid id PK
        uuid user_id FK
        uuid goal_id FK
        text direction "deposit, withdraw"
        numeric amount
        text note
        date occurred_on
    }
    debt_people ||--o{ debt_entries : ""
    goals ||--o{ goal_entries : ""
```

### 3.4. Tài khoản, hoàn tác và AI

```mermaid
erDiagram
    users {
        uuid id PK
        text google_sub UK
        text email
        text display_name
        text avatar_url
        text timezone
        text language
        text theme
        char currency
    }
    sessions {
        uuid id PK
        uuid user_id FK
        bytea token_hash UK "chỉ lưu mã băm"
        text platform "mobile, web"
        timestamptz last_used_at
        timestamptz expires_at
    }
    change_sets {
        uuid id PK
        uuid user_id FK
        text source "app, ai"
        text operation "transaction.delete"
        jsonb changes "trước và sau"
        timestamptz undone_at
    }
    ai_deleted_usage {
        uuid user_id PK, FK
        int tokens "đã dùng trong ngày xóa chat"
        timestamptz deleted_at
    }
    ai_messages {
        uuid id PK
        uuid user_id FK
        text role "user, assistant"
        uuid reply_to FK
        text content
        jsonb cards
        jsonb tool_summary
        text status
        int tokens "tính vào hạn mức ngày"
    }
    ai_actions {
        uuid id PK
        uuid user_id FK
        uuid message_id FK
        text tool
        jsonb arguments
        text status "pending, done, cancelled, failed, undone"
        uuid change_set_id FK
    }
    ai_memories {
        uuid id PK
        uuid user_id FK
        text content "tối đa 200 ký tự, tối đa 50 dòng mỗi tài khoản"
    }
    users ||--o{ sessions : ""
    users ||--o{ change_sets : ""
    users ||--o| ai_deleted_usage : ""
    users ||--o{ ai_messages : ""
    users ||--o{ ai_memories : ""
    ai_messages ||--o{ ai_actions : ""
    change_sets |o--o{ ai_actions : ""
```

---

## 4. Cách Hoạt Động

### 4.1. Hạn mức theo tháng

Mỗi lần đổi, ghi một dòng cho **tháng hiện tại**. Đổi nhiều lần trong tháng thì ghi đè chính dòng đó. Mức của tháng M là dòng gần nhất có `effective_month <= M`.

Ví dụ hạn mức Ăn uống:

| Việc | Dòng trong `category_limits` |
|---|---|
| Tháng 10 đặt 7 triệu | `2026-10-01`, 7,000,000 |
| Ngày 30/11 đổi thành 5 triệu | `2026-11-01`, 5,000,000 |

| Xem tháng | Hạn mức |
|---|---|
| 9 | Không có |
| 10 | 7,000,000 |
| 11 | 5,000,000 |
| 12 trở đi | 5,000,000 |

```sql
SELECT DISTINCT ON (category_id) category_id, amount
FROM category_limits
WHERE user_id = $1 AND effective_month <= $2
ORDER BY category_id, effective_month DESC;
```

### 4.2. Số dư ví

`wallet_movements` gộp mọi thứ làm đổi số dư, mỗi tác động một dòng. Màn Chi tiết ví đọc thẳng view này để hiện lịch sử.

| Khoản | Tác động lên ví |
|---|---|
| Thu, chi | `+`, `-` |
| Chuyển tiền | `-` ở ví đi, `+` ở ví đến |
| Điều chỉnh | `delta` |
| Sổ nợ | "Đưa" là `-`, "Nhận" là `+` |
| Mục tiêu | Không có, tiền để dành vẫn nằm trong ví |

### 4.3. Xóa

| Xóa | Kết quả |
|---|---|
| Giao dịch, chuyển tiền, điều chỉnh, từng lần nợ, từng lần nạp | Xóa hẳn dòng đó, số liệu tự tính lại |
| Danh mục | Xóa hẳn, giao dịch thành "Chưa phân loại" |
| Ví | Đặt `archived_at`, giữ lịch sử. Khoản định kỳ và Ghi nhanh dùng ví này chuyển về ví mặc định |
| Người trong sổ nợ | Đặt `archived_at`, giữ lịch sử để số dư ví không đổi |
| Mục tiêu | Xóa cả lịch sử nạp rút, số dư ví không đổi |
| Tài khoản | Xóa mọi dữ liệu của người dùng |

### 4.4. Hoàn tác

Mỗi thao tác ghi lưu một `change_sets` chứa dữ liệu trước và sau, trong cùng transaction. Hoàn tác là trả về dữ liệu trước. Nếu dòng đã bị sửa tiếp thì từ chối, không ghi đè. Nút trên app và AI dùng chung cơ chế này. Dòng cũ hơn 30 ngày được dọn.

### 4.5. Khoản định kỳ

Server khóa từng khoản tới hạn, tạo giao dịch và dời `next_run_on` trong cùng một transaction. Khóa duy nhất trên `recurring_rule_id` và `scheduled_for` bảo đảm một lần hẹn chỉ tạo được một giao dịch, kể cả khi chạy lại.

### 4.6. Tìm giao dịch

Câu tìm được tách thành từng ý, cụm dài nhất thắng: "cà phê 25k tháng 12" là "ca", "phe", "25k", "thang 12". Giao dịch phải khớp mọi ý, mỗi ý khớp một trong các cách:

- Chữ trong nội dung, danh mục, ví; bỏ dấu, bỏ hoa thường. Từ 1, 2 chữ cái chỉ khớp ở đầu từ.
- Âm: hàm `sound_key` đổi "ph" thành "f", "k" và "q" thành "c", "y" thành "i", nên "cafe", "caphe" và "cà phê" là một. `soundKey` trong Go phải giống hệt.
- Loại giao dịch, số tiền (đúng bằng "25k", hoặc bắt đầu bằng "25"), thời gian. Cụm thời gian gõ dở ở cuối câu cũng được hiểu: "hôm" là hôm nay, hôm qua, hôm kia; "tuần", "tháng" là kỳ này và kỳ trước.

Nếu không ra gì, tìm lại lần hai và chấp nhận sai 1 chữ cái với từ 4 chữ trở lên, 2 chữ cái với từ 8 chữ trở lên (`levenshtein` của `fuzzystrmatch`).

### 4.7. Trần số tiền

`undo.CheckTotals` cộng mọi khoản của tài khoản, không kể chiều, trước mỗi lần ghi, hoàn tác, chạy định kỳ và nhập dữ liệu cũ. Không số dư hay tổng nào lớn hơn con số này, nên chặn một chỗ là không phép cộng nào vượt kiểu dữ liệu. Khoản định kỳ tính 731 lần vì dự báo nhìn xa nhất 730 ngày.

---

## 5. Database Chặn Gì, Server Kiểm Gì

| Database chặn | Server kiểm |
|---|---|
| Trỏ sang dữ liệu của người khác | Luôn còn đúng một ví mặc định |
| Giao dịch chi dùng danh mục thu, hạn mức cho danh mục thu | Không rút mục tiêu quá số đang có |
| Số tiền âm, bằng 0 hoặc quá 999,999,999; số dư, đích mục tiêu quá 999,999,999,999 | Tổng tiền của tài khoản không quá 99,999,999,999,999, không dùng ví đã ẩn cho khoản mới |
| Hai ví mặc định, danh mục trùng tên, chuyển tiền cùng một ví | Cảnh báo khi chuyển làm ví âm |
| Một lần định kỳ tạo hai giao dịch | Chỉ đổi hạn mức từ tháng hiện tại |

---

## 6. Đã Kiểm

Schema đã chạy trên PostgreSQL 18 với dữ liệu mẫu ngày 25/12/2026:

- Số dư ví, tổng thu chi, số nợ và tiến độ mục tiêu khớp số tính tay.
- Hạn mức đúng ở năm mốc: trước khi đặt, tháng 10, 11, 12 và sau khi bỏ.
- Tám trường hợp sai đều bị chặn: ví của người khác, sai loại danh mục, hạn mức cho danh mục thu, định kỳ trùng, hai ví mặc định, tên trùng, chuyển cùng ví, thứ không hợp lệ.
- Xóa danh mục giữ giao dịch, xóa mục tiêu xóa cả lịch sử nạp rút, xóa tài khoản không còn sót.
- 10,000 giao dịch trên máy cá nhân: tính số dư khoảng 3 ms, tổng chi một tháng dưới 1 ms.

### 6.1. Thử tải

100 người dùng, mỗi người 10,000 giao dịch (tổng 1 triệu). Container giới hạn 2 CPU và 2 GB RAM, 20 kết nối, 4 lượt đọc kèm 1 lượt ghi. Một lượt đọc gồm số dư các ví, chi theo danh mục, thu chi 6 tháng và 50 giao dịch gần nhất.

| Tải | Đọc, P95 | Ghi, P95 |
|---|---|---|
| 50 lượt mỗi giây | 11 ms | 7 ms |
| 100 lượt mỗi giây | 11 ms | 6 ms |
| Tối đa, khoảng 228 lượt mỗi giây | 194 ms | 92 ms |

`transactions_wallet_idx` chứa sẵn `kind` và `amount` để tính số dư không phải đọc bảng. Khi chưa có, mức tối đa chỉ khoảng 69 lượt mỗi giây.

Phép đo này chỉ tính database. API, mạng và AI phải đo riêng khi có mã nguồn.

---

## 7. Chuyển Dữ Liệu Từ App Cũ

| App cũ | Bản mới |
|---|---|
| `monthly_budgets` | Bỏ |
| `category_monthly_budgets` | `category_limits`, chỉ ghi dòng ở tháng có thay đổi |
| `wallets.type` | Bỏ |
| Phí của lần chuyển tiền | Thành một khoản chi thường của ví đi |
| Giao dịch không có ví (ví đã xóa) | Gom vào một ví ẩn tên "Ví đã xóa" |
| Giao dịch thuộc danh mục vay nợ `sys_loan_*` | Bỏ khỏi `transactions`, chuyển thành lần đưa hoặc nhận trong sổ nợ, không ghi hai lần |
| `loan_contacts` tách vay và cho vay | Gộp thành một người, số dư tính từ lịch sử |
| `saving_goal_logs` | `goal_entries`. App cũ cũng không trừ ví khi nạp, nên số dư giữ nguyên |
| Khoản trả nợ mà người nợ đã bị xóa | Vào người ẩn tên "Vay nợ cũ", chỉ để số dư ví đúng |

Công cụ là `import-legacy`, nằm sẵn trong image server. Mặc định chỉ chạy thử: ghi, so số dư từng ví với app cũ, rồi hủy. Lệch một ví là dừng. Database cũ mở ở chế độ chỉ đọc.

```bash
LEGACY_DATABASE_URL=... DATABASE_URL=... go run ./cmd/import-legacy -email ban@example.com
```

Thêm `-commit` để ghi thật. Tài khoản đã có ví ở bản mới thì bị bỏ qua, nên chạy lại không nhân đôi dữ liệu. App cũ phải đồng bộ xong lên server cũ trước khi chuyển.
