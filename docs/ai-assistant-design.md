# Thiết Kế Trợ Lý AI (AI Assistant Module)

- **Trạng thái**: Đã làm, khớp với code
- **Ngày**: 2026-12-25
- **Phạm vi**: Module Trợ lý AI của Simo
- **Yêu cầu**: [srs.md](srs.md), mục 5.11
- **Giao diện**: [design/canvas](design/canvas/index.html), hàng "Trợ lý AI"
- "Bản hiện tại" trong tài liệu này là app Simo cũ, repo `simo`

---

## 1. Mục Tiêu

Trợ lý AI làm được ba việc:

1. **Làm hộ**: ghi, sửa, xóa, chuyển tiền bằng câu nói thường.
2. **Xem hộ**: mọi thứ xem được trên app thì hỏi AI cũng ra, kèm thẻ trực quan.
3. **Phân tích và tính toán**: so sánh, giải thích, dự báo, thử giả định. Đây là phần các màn hình không làm thay được.

Bốn nguyên tắc:

- **AI không tự cộng trừ.** Mọi con số trong câu trả lời phải lấy từ kết quả công cụ. Model chọn công cụ và diễn giải, server tính.
- **AI không đoán đối tượng.** Không tìm thấy, hoặc khớp nhiều mục, thì hỏi lại.
- **Một bộ luật nghiệp vụ.** Nút bấm trên app và AI gọi cùng một hàm, nên ra cùng một kết quả.
- **Module rời.** Bỏ thư mục `ai/` ra thì phần còn lại của Simo vẫn build và chạy bình thường.

---

## 2. Kiến Trúc Module

```mermaid
graph TD
    App[App điện thoại] --> API
    Web[Web] --> API
    API[HTTP API]
    API --> Domain[Nghiệp vụ: ví, giao dịch, danh mục, sổ nợ, mục tiêu, định kỳ]
    API --> Agent
    subgraph AI [Module AI]
        Agent[Vòng lặp AI] --> Tools[Công cụ]
        Agent --> LLM[LLM client]
        Agent --> Conv[Lịch sử chat]
        Tools --> Analytics[Phân tích]
    end
    Tools --> Domain
    Analytics --> DB[(PostgreSQL)]
    Domain --> DB
    LLM --> Provider[Nhà cung cấp AI]
```

Mũi tên chỉ đi một chiều: module AI gọi nghiệp vụ, nghiệp vụ không biết AI tồn tại.

```text
apps/server/internal/
  <module>/           # Domain modules, each with a service shared by REST handlers and AI tools
  analytics/          # Deterministic statistics and forecasts, no LLM dependency
  ai/
    agent/            # Conversation loop, limits, streaming events
    llm/              # Provider interface and adapters
    tools/            # Thin wrappers over service and analytics
    conversation/     # Message history, context window, pending actions
```

`analytics/` nằm ngoài `ai/` để màn Thống kê dùng chung công thức. AI và màn hình luôn báo cùng một con số.

### 2.1. Hợp đồng chính

```go
// Client hides the model provider from the agent loop.
type Client interface {
	Complete(ctx context.Context, request Request, onText func(string)) (Response, error)
}

// Result separates what the model reads from what the client draws.
type Result struct {
	Data   any        // always sent back to the model
	Card   *Card      // optional visual card for the client
	UndoID *uuid.UUID // set when the change can be reverted
}
```

- `Data` là bắt buộc. Bản hiện tại chỉ gửi kết quả tra cứu ra giao diện, model không nhận được, nên không thể trả lời bằng số thật.
- Người dùng lấy từ phiên đăng nhập, không bao giờ từ tham số do model sinh ra.

### 2.2. API

Đường dẫn và sự kiện trong stream nằm ở [api.md](api.md), mục 12. Hoàn tác thao tác của AI dùng chung `POST /undo/{undo_id}` với phần còn lại của app.

### 2.3. Dữ liệu

| Bảng | Nội dung |
|---|---|
| `ai_messages` | Tin nhắn, vai trò, thẻ kết quả, thời gian |
| `ai_actions` | Thao tác AI đề xuất hoặc đã làm: công cụ, tham số, trạng thái, liên kết tới `change_sets` để hoàn tác |
| `ai_deleted_usage` | Token đã dùng trong ngày của đoạn chat đã xóa |
| `ai_memories` | Các điều người dùng bảo AI nhớ giữa các đoạn chat (tối đa 50 điều, mỗi điều tối đa 200 ký tự) |

Cột và ràng buộc đầy đủ: [database](database/README.md).

---

## 3. Hội Thoại

- **Một đoạn chat duy nhất**, chia theo ngày, tìm lại được. Web và điện thoại thấy cùng một lịch sử.
- **Bối cảnh gửi cho model** gồm 10 lượt hỏi đáp gần nhất, kèm tóm tắt kết quả công cụ của các lượt đó. Nhờ vậy câu nối tiếp như "còn tháng trước thì sao?" vẫn hiểu.
- **Vạch "AI nhớ từ đây"** nằm trên lượt cũ nhất trong 10 lượt đó. Chưa quá 10 lượt thì không có vạch.
- **Xóa đoạn chat** xóa hẳn mọi tin nhắn và thao tác đang chờ, sau khi hỏi xác nhận. Giao dịch đã ghi và bộ nhớ vẫn còn. Lượng token đã dùng trong ngày được giữ lại, để xóa chat không làm mới hạn mức.
- **Dữ liệu nền** gửi kèm mỗi lượt: ngày giờ, danh sách ví, danh mục, người trong sổ nợ, mục tiêu và bộ nhớ của AI (xếp theo `created_at` để giữ prompt cache). Số liệu chi tiết lấy qua công cụ, không nhồi sẵn vào prompt.
- **Giọng nói** được chuyển thành chữ trên máy rồi gửi như tin thường.

---

## 4. Công Cụ Xem

Mỗi loại dữ liệu có đúng một công cụ xem. Không truyền `id` thì trả danh sách, có `id` thì trả chi tiết kèm lịch sử.

| Công cụ | Xem được | Thẻ hiển thị |
|---|---|---|
| `overview_view` | Tổng tài sản, thu, chi, dòng tiền, khoản sắp tới | Tổng quan |
| `transaction_view` | Giao dịch và chuyển tiền theo khoảng ngày bất kỳ, loại, ví, danh mục, từ khóa, khoảng tiền; có sắp xếp và phân trang | Danh sách giao dịch |
| `wallet_view` | Các ví và số dư; chi tiết: tiền vào, tiền ra, lịch sử, chuyển tiền | Ví |
| `category_view` | Danh mục, hạn mức, đã chi; chi tiết: lịch sử từng danh mục | Danh mục |
| `limit_view` | Hạn mức các danh mục, phần trăm đã dùng, danh mục vượt hoặc sắp vượt (từ 75%) | Thanh hạn mức |
| `debt_view` | Ai nợ mình, mình nợ ai; chi tiết: các lần đưa và nhận | Sổ nợ |
| `goal_view` | Mục tiêu, đã có, còn thiếu; chi tiết: lịch sử nạp rút | Mục tiêu |
| `recurring_view` | Khoản định kỳ, lần chạy tới, đang bật hay tắt | Định kỳ |
| `quick_view` | Các nút Ghi nhanh | Ghi nhanh |

Danh sách dài thì trả tối đa 50 dòng, luôn kèm **tổng số dòng và tổng tiền của toàn bộ kết quả**, để AI không lấy tổng của một trang làm tổng thật.

---

## 5. Công Cụ Làm

Mức độ:

- **Làm ngay**: thực hiện luôn, kèm nút Hoàn tác.
- **Hỏi trước**: hiện thẻ xác nhận, bấm Đồng ý mới chạy.

| Nhóm | Công cụ | Mức |
|---|---|---|
| Giao dịch | `transaction_create` (một hoặc nhiều khoản), `transaction_update` | Làm ngay |
| | `transaction_delete`, `receipt_create` (quét hóa đơn, sửa được trước khi lưu) | Hỏi trước |
| Ví | `wallet_create`, `wallet_update`, `transfer_create`, `transfer_update` | Làm ngay |
| | `wallet_adjust`, `wallet_adjustment_delete`, `wallet_delete`, `transfer_delete` | Hỏi trước |
| Danh mục | `category_create`, `category_update` (gồm hạn mức) | Làm ngay |
| | `category_delete`, `limit_plan` (đề xuất nhiều hạn mức một lần, bấm Đặt hạn mức mới áp dụng) | Hỏi trước |
| Sổ nợ | `debt_person_create`, `debt_person_update`, `debt_entry_create` (đưa hoặc nhận) | Làm ngay |
| | `debt_person_delete`, `debt_entry_delete` | Hỏi trước |
| Mục tiêu | `goal_create`, `goal_update`, `goal_entry_create` (nạp hoặc rút) | Làm ngay |
| | `goal_delete`, `goal_entry_delete` | Hỏi trước |
| Định kỳ | `recurring_create`, `recurring_update` (gồm bật, tắt, lặp theo thứ), `recurring_run` | Làm ngay |
| | `recurring_delete` | Hỏi trước |
| Ghi nhanh | `quick_save` | Làm ngay |
| | `quick_delete` | Hỏi trước |
| Bộ nhớ | `memory_save`, `memory_delete` | Làm ngay |
| Khác | `undo`, `screen_open`, `export_create` (Excel, PDF, CSV) | Làm ngay |

Quy tắc chung:

- Một lượt đụng tới **hơn 5 bản ghi có sẵn** thì luôn hỏi trước, kể cả chỉ sửa.
- Sửa hoặc xóa phải có `id` lấy từ công cụ xem hoặc dữ liệu nền. Công cụ không nhận tên, nên không có chuyện lấy tạm mục đầu danh sách khi không tìm thấy.
- Xác nhận do server giữ. Model chỉ tạo được đề xuất, chỉ người dùng gọi được `/confirm`.
- Tạo trùng do mất mạng rồi gửi lại được chặn bằng khóa chống lặp (idempotency key) của từng tin nhắn.
- `transaction_update` và `transaction_delete` nhận cả chuyển tiền. Chuyển tiền chỉ đổi được ngày theo cách này, các trường khác dùng `transfer_update`.
- `wallet_adjust` nhận số dư thực tế. Thẻ xác nhận hiện số trong app, số thực tế và phần chênh lệch.
- Hoàn tác chỉ chạy khi bản ghi chưa bị sửa thêm. Nếu đã đổi thì báo rõ, không ghi đè.

Không có công cụ xóa toàn bộ dữ liệu, đăng xuất hay đổi tài khoản. Các việc đó chỉ làm trong Cài đặt.

### 5.1. Thẻ

| Nhóm | `type` |
|---|---|
| Xem | `overview`, `transactions`, `wallet`, `wallets`, `categories`, `limits`, `goals`, `debts`, `debt_person`, `recurring`, `quick_entries` |
| Phân tích | `comparison`, `month_forecast`, `balance_forecast`, `goal_plan`, `scenario`, `purchase`, `anomalies`, `repetitions`, `calculation` |
| Đã làm | Tên công cụ, ví dụ `transaction_create`, `memory_saved`, `memory_deleted` |
| Chờ xác nhận | `confirm` (kèm `operation` và `preview`), `receipt` (thẻ hóa đơn chia nhóm, sửa được trước khi lưu), `limit_plan` (bảng đề xuất hạn mức danh mục, đặt và hoàn tác chung một lần) |
| Khác | `choices` (khớp nhiều mục, bấm để chọn, công cụ `choice_ask`), `screen` (mở màn hình), `export` (tải tệp) |

---

## 6. Phân Tích Và Tính Toán

Các công cụ này chỉ đọc. Công thức nằm trong `analytics/`, viết bằng Go và SQL, có unit test với số cố định.

| Công cụ | Trả lời câu hỏi kiểu |
|---|---|
| `stats_query` | "Trung bình mỗi ngày ăn uống bao nhiêu?", "Thứ mấy tiêu nhiều nhất?" |
| `stats_compare` | "Sao tháng này tốn hơn tháng trước?" |
| `month_forecast` | "Cuối tháng tiêu hết bao nhiêu?", "Cứ đà này có hơn tháng trước không?" |
| `balance_forecast` | "Đến cuối tháng sau còn bao nhiêu tiền?" |
| `spending_anomalies` | "Có khoản nào bất thường không?", "Có ghi trùng không?" |
| `recurring_detect` | "Có khoản nào lặp lại mà chưa đặt định kỳ không?" |
| `goal_plan` | "Mỗi tháng phải để dành bao nhiêu?", "Bao giờ mua được iPhone?" |
| `scenario_simulate` | "Bớt 20% ăn uống thì sao?" |
| `purchase_check` | "Mua laptop 25 củ được không?", "Khi nào mua được?" |
| `limit_plan` | "Muốn dư thêm 2 triệu mỗi tháng thì cắt chỗ nào?", "Đặt hạn mức bao nhiêu là hợp lý?" |
| `calculate` | "Bữa ăn 860k chia 4 người, trừ 60k tiền giảm" |

### 6.1. `stats_query`

Lọc theo khoảng ngày, loại, ví, danh mục, từ khóa. Gom theo ngày, tuần, tháng, thứ, danh mục hoặc ví. Trả tổng, số khoản, trung bình, trung vị, lớn nhất, nhỏ nhất và tỷ trọng.

### 6.2. `stats_compare`

So hai khoảng thời gian, trả chênh lệch tổng và từng danh mục, xếp theo mức đóng góp vào chênh lệch.

Khi tháng này chưa hết, mặc định so **cùng số ngày**: ngày 1 đến 25 tháng này với ngày 1 đến 25 tháng trước. So nửa tháng với cả tháng luôn cho kết luận sai.

### 6.3. `month_forecast`

Tách khoản định kỳ ra khỏi chi tiêu hằng ngày. Nếu không, tiền nhà trả đầu tháng sẽ làm dự báo tăng vọt.

```text
flexible_per_day = (spent - spent_recurring) / days_elapsed
forecast         = spent + upcoming_recurring + flexible_per_day * days_left
change           = forecast - spent of the previous month
```

Ví dụ: hết ngày 10 của tháng 30 ngày, đã chi 10 triệu, trong đó 7 triệu tiền nhà. Còn 1 triệu định kỳ sắp tới, tháng trước chi 20 triệu.

- Chia đều đơn giản: 10 / 10 × 30 = 30 triệu, báo hơn tháng trước 10 triệu là sai.
- Theo công thức trên: 10 + 1 + 0.3 × 20 = **17 triệu**, ít hơn tháng trước 3 triệu.

Thẻ vẽ đường chi cộng dồn từng ngày (`daily`), phần dự báo nét chấm và mức của tháng trước.

### 6.4. `balance_forecast`

Số dư hiện tại cộng thu định kỳ, trừ chi định kỳ, trừ chi linh hoạt trung bình của 90 ngày gần nhất nhân số ngày còn lại. Trả thêm ngày số dư thấp nhất.

### 6.5. `spending_anomalies`

Ngưỡng khởi điểm, chỉnh lại sau khi thử trên dữ liệu thật:

| Loại | Điều kiện |
|---|---|
| Khoản lớn bất thường | Hơn 3 lần trung vị của danh mục trong 90 ngày, danh mục có ít nhất 10 khoản |
| Nghi ghi trùng | Cùng số tiền, ví và nội dung trong vòng 24 giờ |
| Danh mục tăng mạnh | Tăng hơn 30% và hơn 200,000đ so với trung bình 3 tháng trước |

AI gọi đây là "đáng để ý", không kết luận là sai.

### 6.6. `recurring_detect`

Dùng chung công thức của màn Khoản trả đều ([regular-payments.md](regular-payments.md)): gộp theo tên đã bỏ dấu, chữ hoa và phần tháng/ngày, xét 180 ngày gần nhất, từ 3 lần, nhịp tuần (6 đến 8 ngày) hoặc tháng (25 đến 35 ngày, cho phép quên một tháng cách 53 đến 66 ngày), số tiền lệch không quá 10% hoặc đổi giá một lần, và lần cuối chưa quá hạn (45 ngày với tháng, 14 ngày với tuần). Bỏ qua những khoản người dùng đã bấm Bỏ qua. Riêng công cụ của AI vẫn trả cả khoản thu lặp lại. AI đề nghị tạo khoản định kỳ, người dùng đồng ý mới tạo.

### 6.7. `goal_plan`

- Cần mỗi tháng: số còn thiếu chia số tháng còn lại.
- Ngày đạt dự kiến: số còn thiếu chia mức nạp ròng trung bình 3 tháng gần nhất.
- So mức cần nạp với số dư ra trung bình mỗi tháng để biết có khả thi không.

Ví dụ: còn thiếu 10 triệu, hạn sau 3 tháng thì cần khoảng 3.34 triệu mỗi tháng. Nếu thực tế chỉ nạp 2 triệu mỗi tháng thì mất 5 tháng, trễ 2 tháng.

### 6.8. `scenario_simulate`

Áp giả định lên dự báo rồi so trước và sau, **không ghi gì vào dữ liệu**. Nhận các kiểu: tăng giảm chi một danh mục, thêm một khoản mua, thêm hoặc bỏ khoản định kỳ, đổi thu nhập. Trả dòng tiền của tháng có khoản mua, số dư, chi cuối tháng và mục tiêu, trước và sau.

### 6.9. `calculate`

Tính biểu thức số học bằng số thập phân chính xác. Chỉ nhận số và phép tính, không chạy mã.

### 6.10. Quy ước số liệu

- Tiền tính bằng kiểu thập phân của PostgreSQL (`NUMERIC`), không cộng dồn bằng số thực (`float`).
- Chỉ giao dịch thu và chi thật mới tính vào thu chi, theo bảng ở mục 6.11.
- Ngày và tháng tính theo múi giờ của người dùng.
- Kết quả luôn kèm khoảng thời gian đã tính và số khoản đã dùng. Dưới 14 ngày dữ liệu thì công cụ trả cờ `low_confidence` và AI phải nói là chưa đủ dữ liệu để dự báo.
- Ví nhiều loại tiền thì không cộng thẳng: trả riêng từng loại, hoặc quy đổi kèm tỷ giá đã dùng.

### 6.11. Khoản nào tính vào thu chi

Quy tắc này dùng chung cho Tổng quan, Thống kê, hạn mức, xuất tệp và AI.

| Khoản | Đổi số dư ví | Tính vào thu chi |
|---|---|---|
| Thu nhập, chi tiêu | Có | Có |
| Chuyển tiền giữa các ví | Có | Không |
| Cho vay, đi vay, trả nợ, thu nợ | Có | Không |
| Nạp, rút mục tiêu | Không, tiền vẫn nằm trong ví | Không |
| Điều chỉnh số dư | Có | Không |

**Điều chỉnh số dư** dùng khi số dư trong app lệch với thực tế:

- Người dùng nhập số dư thực tế, app tự tính phần chênh lệch.
- Lưu thành một bản ghi riêng trong lịch sử ví, có ngày và ghi chú, sửa và xóa được. Không sửa số dư ban đầu của ví, vì như vậy sẽ mất dấu vết.
- Nếu nhớ ra khoản đã quên ghi thì nên ghi thành chi tiêu bình thường, để thống kê đúng.
- `stats_query` trả tổng điều chỉnh thành một dòng riêng, không cộng vào chi. Nhờ vậy AI nói được: "Tháng này có 370,000đ chênh lệch chưa rõ tiêu vào đâu."

---

## 7. Cách AI Trả Lời

1. **Trả lời thẳng trước**, một câu có con số chính.
2. **Giải thích ngắn**: nguyên nhân lớn nhất, tối đa ba ý.
3. **Gợi ý một bước tiếp theo** nếu có ích, kèm nút làm được ngay.

Nói rõ đâu là số thật, đâu là dự báo. Không phán xét chuyện chi tiêu. Có thể gợi ý cách cân đối chi tiêu dựa trên dữ liệu trong Simo, không khuyên mua bán một mã đầu tư cụ thể.

### 7.1. Ví dụ phân tích nhiều bước

> Sao tháng này tao tốn hơn tháng trước vậy?

1. `stats_compare`: ngày 1 đến 25 tháng này so với cùng kỳ. Mua sắm góp nhiều nhất vào phần tăng.
2. `transaction_view`: các khoản mua sắm lớn nhất trong kỳ.
3. `month_forecast`: dự báo cuối tháng.

Trả lời mẫu, số minh họa:

> Tháng này bạn chi nhiều hơn cùng kỳ 2,100,000đ, chủ yếu do Mua sắm tăng 1,700,000đ. Khoản lớn nhất là tai nghe 1,500,000đ. Dự báo cả tháng khoảng 22.4 triệu, hơn tháng trước 1.7 triệu.

### 7.2. Các tình huống khác

| Người dùng nói | AI làm |
|---|---|
| "Cơm 45k momo, gửi xe 5k" | `transaction_create` hai khoản, kèm Hoàn tác |
| "Mua laptop 25 củ tháng sau được không?" | `scenario_simulate`, rồi nói ảnh hưởng tới số dư và mục tiêu |
| "Xóa khoản cà phê hôm qua" (có hai khoản) | `transaction_view`, hỏi khoản nào, rồi hiện thẻ xác nhận |
| "Tuấn trả tao 500k" (có hai Tuấn) | `debt_view`, hỏi Tuấn nào |
| "Ăn 860k chia 4, tao trả hết" | `calculate`, rồi hỏi tên ba người để ghi sổ nợ |
| "Danh mục nào căng nhất?" | `limit_view`, trả các danh mục vượt hoặc sắp vượt hạn mức |

Giữ nguyên từ bản hiện tại: từ điển tiền ("k", "lít", "củ"), tự chọn ví mặc định và danh mục khi ghi giao dịch, chỉ hỏi lại khi thiếu thông tin cốt lõi.

---

## 8. An Toàn Và Giới Hạn

- **Khóa AI chỉ nằm ở server.** App không chứa khóa.
- **Dữ liệu là dữ liệu, không phải lệnh.** Nội dung giao dịch, thông báo ngân hàng và chữ trong ảnh hóa đơn có thể chứa câu chữ lạ. Trong lượt có ảnh, mọi công cụ ghi ngoài `receipt_create` bị server từ chối. Ảnh không bao giờ được lưu vào database, ổ đĩa hay log và được xóa EXIF trước khi gửi sang model.
- **Giới hạn mỗi lượt**: tối đa 8 vòng gọi công cụ và 60 giây. Chạm giới hạn thì nói rõ đã làm được gì, không báo "đã hoàn tất".
- **Giới hạn mỗi người dùng**: số tin mỗi phút và lượng token mỗi ngày.
- **Lỗi giữa chừng**: các thao tác đã xong vẫn được liệt kê kèm Hoàn tác.
- **Log** ghi tên công cụ, thời gian, token, trạng thái. Không ghi nội dung tin nhắn hay số tiền.
- **Mất mạng hoặc AI lỗi**: các màn hình khác vẫn dùng bình thường.

Khoảng 50 công cụ gửi kèm mỗi lượt sẽ tốn token, nên dựa vào prompt cache của nhà cung cấp: phần đầu giống hệt lần trước chỉ tính một phần mười giá. Thứ tự gửi vì vậy đi từ ít đổi tới hay đổi:

1. Công cụ và lời dặn, giống nhau cho mọi người dùng. Đánh dấu điểm cache.
2. Tiền tệ, ngôn ngữ, danh sách ví, danh mục, người trong sổ nợ, mục tiêu. Đánh dấu điểm cache.
3. Các lượt chat gần đây, giờ hiện tại, câu hỏi.

Không đưa giờ hay dữ liệu hay đổi vào hai phần đầu, không bỏ công cụ ở lượt cuối (dùng `tool_choice: none`). Cache giữ ít nhất 30 phút. Dấu điểm cache chỉ gửi khi gọi thẳng OpenAI, vì server khác có thể từ chối. Nếu đo thấy chọn sai công cụ, tách theo nhóm và chỉ nạp nhóm cần dùng.

---

### 8.1. Cấu hình

| Biến | Mặc định | Ghi chú |
|---|---|---|
| `AI_ENABLED` | `true` | Thiếu khóa hoặc model thì tự tắt |
| `AI_BASE_URL`, `AI_API_KEY`, `AI_MODEL` | | API kiểu Chat Completions |
| `AI_REASONING_EFFORT` | trống | Họ `gpt-5.6` và `gpt-6-luna` từ chối dùng công cụ nếu không đặt `none` |
| `AI_MAX_CONCURRENT` | 8 | Quá thì trả `AI_BUSY` |
| `AI_TURN_TIMEOUT_SECONDS` | 60 | Quá thì trả `AI_TIMEOUT` |
| `AI_MESSAGES_PER_MINUTE`, `AI_DAILY_TOKENS` | 12, 1,000,000 | Theo từng người dùng |

Đo thật với `gpt-6-luna` ngày 26/12/2026: 3 câu, mỗi câu 4 đến 5 giây và khoảng 25 đến 28 nghìn token. Câu đầu đọc 50% từ cache, hai câu sau 75% đến 80%. Log `assistant turn` ghi `cached_tokens` và `stored_tokens` của từng câu.

---

## 9. Kiểm Thử

| Tầng | Cách kiểm |
|---|---|
| `analytics/` | Unit test với dữ liệu cố định, đối chiếu số tính tay. Có tháng 2, tháng chưa hết, chưa có dữ liệu |
| `tools/` | Test không tìm thấy, khớp nhiều mục, dữ liệu của người dùng khác, thao tác cần xác nhận |
| `agent/` | LLM giả trả kịch bản sẵn: nhiều vòng, lỗi công cụ, chạm giới hạn, gửi lại tin |
| Chất lượng AI | Bộ câu hỏi thật kèm công cụ và con số mong đợi. Chạy lại mỗi khi đổi model hoặc prompt |

Bộ câu hỏi chất lượng phải có mục kiểm tra: mọi con số trong câu trả lời đều xuất hiện trong kết quả công cụ.

---

## 10. Thứ Tự Triển Khai

1. **Nghiệp vụ trên server**: đủ thao tác cho mọi loại dữ liệu, REST dùng chung, thu chi tính theo mục 6.11.
2. **Khung AI**: LLM client, vòng lặp, lịch sử, stream, toàn bộ công cụ xem.
3. **Công cụ làm**: xác nhận, hoàn tác, chống lặp.
4. **Phân tích cơ bản**: `stats_query`, `stats_compare`, `month_forecast`, `goal_plan`, `calculate`.
5. **Phân tích nâng cao**: `balance_forecast`, `spending_anomalies`, `recurring_detect`, `scenario_simulate`.

Để sau, chưa thuộc phạm vi này: AI chủ động nhắc hoặc gửi tổng kết tuần, đọc hóa đơn từ ảnh, nhiều đoạn chat, ghi nhớ thói quen lâu dài.
