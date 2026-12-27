# Tư Vấn Chi Tiêu: Plan Triển Khai

**Trạng thái**: Đã triển khai trên nhánh `feat/spending-advice`. Viết ngày 2026-12-27 theo code của nhánh `feat/ai-allowance`.

Đọc [spending-advice.md](spending-advice.md) trước. Đặc tả nói **phải ra kết quả gì**, tài liệu này nói **làm ở đâu và làm thế nào**. Mâu thuẫn thì theo đặc tả.

## 1. Trước Khi Bắt Đầu

- **Làm sau bộ nhớ** ([ai-memory-plan.md](ai-memory-plan.md)). Cần bộ nhớ để không phải hỏi lại lương, và cần `make eval`.
- **Luật của repo:** xem mục 1 của [receipt-scan-plan.md](receipt-scan-plan.md). Không cần thư viện mới, không cần migration.
- **Công thức nằm ở `analytics/`**, không nằm trong `ai/`. Công cụ chỉ gọi và vẽ thẻ. Mọi phép tính có unit test với số cố định.

## 2. Kiểm Tra Mua Hàng

### 2.1. `internal/analytics/purchase.go` (mới)

```go
// Purchase is something the user thinks of buying once.
type Purchase struct {
	Name         string         `json:"name"`
	Amount       money.Amount   `json:"amount"`
	On           *calendar.Date `json:"on"`            // nil means today
	Keep         *money.Amount  `json:"keep"`          // nil means 30 days of everyday spending
	GoalID       *uuid.UUID     `json:"goal_id"`       // the goal this purchase fulfills
	IncomeAmount *money.Amount  `json:"income_amount"` // only used when no income rule is active
	IncomeDay    *int           `json:"income_day"`
}

// Verdict is ok, tight, goals, short or need_income.
type Verdict string

// PurchaseDay is what happens when the purchase is made on one day.
type PurchaseDay struct {
	On        calendar.Date `json:"on"`
	Verdict   Verdict       `json:"verdict"`
	Lowest    money.Amount  `json:"lowest_balance"`
	LowestOn  calendar.Date `json:"lowest_on"`
	Reserved  money.Amount  `json:"reserved_for_goals"`
	Free      money.Amount  `json:"free"`
	FromGoals money.Amount  `json:"from_goals"`
	Delays    []Delay       `json:"delays"`
}

// Delay is what a goal loses. Months is nil when nothing is saved regularly.
type Delay struct { GoalID uuid.UUID; Name string; Amount money.Amount; Months *int }

// PurchaseCheck is the answer to "can I buy this".
type PurchaseCheck struct {
	Name          string        `json:"name"`
	Amount        money.Amount  `json:"amount"`
	Keep          money.Amount  `json:"keep"`
	Income        *IncomeUsed   `json:"income"` // monthly amount, day, source: rule or stated
	Day           PurchaseDay   `json:"day"`
	Wait          *PurchaseDay  `json:"wait"`
	LowConfidence bool          `json:"low_confidence"`
}

func (s *Service) CheckPurchase(ctx context.Context, a actor.Actor, purchase Purchase) (PurchaseCheck, error)
```

**Cách làm:**

1. Tách phần đi từng ngày trong `forecastBalance` thành `func (o outlook) balances(until) []dayBalance`, rồi cho `forecastBalance` dùng lại. Kết quả của `balance_forecast` không được đổi, test cũ phải qua nguyên vẹn.
2. `newOutlook` với `until` = cuối tháng sau của ngày xa nhất cần xét (ngày mua cộng 365 ngày). `maxHorizonDays` là 730 nên đủ. `on` xa hơn 365 ngày thì báo `OUT_OF_RANGE`.
3. Không có khoản định kỳ thu nào đang bật mà có `income_amount` cùng `income_day`: thêm một `recurring.Rule` tháng vào `outlook.rules`, giống nhánh `add_recurring` của `apply`. Lần chạy đầu phải **sau** hôm nay, để không tính lại lương vừa nhận. Có khoản định kỳ thu rồi thì bỏ qua hai tham số này.
4. Tính `balances` **một lần**, không trừ giá. Với mỗi ngày mua, lấy nhỏ nhất trong cửa sổ rồi trừ giá. Nhiều nhất khoảng 365 × 62 phép so sánh.
5. `Reserved`: tổng `Saved` của mọi mục tiêu có tiền, trừ `goal_id`, cộng mức nạp trung bình (cùng cách tính 90 ngày như `PlanGoals`, tách ra dùng chung) nhân số tháng tới ngày mua, từng mục tiêu không quá `Target`.
6. Kết luận theo bảng ở mục 4 của đặc tả. Ngày mua không ra `ok` thì tìm `Wait` từ hôm sau.
7. `need_income`: không có nguồn thu nào và ngày mua không ra `ok`. Khi đó vẫn điền `Day`, `Wait` để trống.
8. `FromGoals = min(Amount, max(0, −Free))`. Kẹp theo `Amount` vì người dùng có thể đã tiêu lấn tiền mục tiêu từ trước.

`IncomeUsed` khi có nhiều khoản định kỳ thu: cộng thành mức trung bình một tháng, `day` để trống, thẻ chỉ ghi số tiền.

### 2.2. Công cụ `purchase_check`

Trong `analysisTools()`. Mô tả: "Whether the user can afford one purchase, what it does to savings goals and the earliest comfortable day. Nothing is saved."

| Tham số | Mô tả gửi cho model |
|---|---|
| `name!` | A short name such as Laptop. |
| `amount!` | `moneyText` |
| `on` | The day of the purchase. Omit for today. |
| `keep` | Money the user always wants left, from their words or memories. Omit when not stated. |
| `goal_id` | The savings goal that is for this very item. |
| `income_amount` | Monthly pay from the user's words or memories. |
| `income_day` | Day of the month it arrives. |
| `show!` | `showText` |

Thẻ `purchase`, payload là `PurchaseCheck`. Với `need_income` thì **không** trả thẻ, chỉ trả dữ liệu cho model.

Sửa mô tả `scenario_simulate`: bỏ câu "Use it to answer whether something is affordable", thêm "For buying one thing use purchase_check."

## 3. Đề Xuất Hạn Mức

### 3.1. `internal/analytics/limits.go` (mới)

```go
// LimitRequest asks for monthly limits. Save is what the user wants to free each month.
type LimitRequest struct {
	Save    *money.Amount `json:"save"`
	Only    []uuid.UUID   `json:"category_ids"`
	Exclude []uuid.UUID   `json:"keep_category_ids"`
	Fixed   []FixedLimit  `json:"fixed"` // limits the user named
}

type ProposedLimit struct { CategoryID uuid.UUID; Name, Icon, Color string; Usual, Limit, Cut money.Amount }

type LimitPlan struct {
	Items  []ProposedLimit `json:"items"`
	Save   *money.Amount   `json:"save"`
	Freed  money.Amount    `json:"freed"`
	Enough bool            `json:"enough"`
	Months int             `json:"months_used"`
}

func (s *Service) PlanLimits(ctx context.Context, a actor.Actor, request LimitRequest) (LimitPlan, error)
```

- Tách một hàm thuần `planLimits(items []entry, current []category.Category, request, today, currency)` để test không cần database.
- Tháng đủ là tháng nằm sau tháng của giao dịch đầu tiên và trước tháng này. Dưới 2 tháng thì `apperr.Invalid("history", "NOT_ENOUGH")` với câu giải thích cho model.
- `Fixed`: danh mục người dùng tự nêu số. Dùng đúng số đó, phần bớt là `Usual − Limit`, rồi chia phần còn thiếu cho các danh mục khác. Vẫn không nâng hạn mức đang có, trừ danh mục trong `Fixed`.
- Chia theo tỷ lệ bằng `money.Amount.MulDiv`. Tổng sau làm tròn có thể hơn `Save` một chút, không bao giờ thiếu khi `Enough` đúng.
- Bỏ dòng có phần cắt bằng 0 khi có `Save`.

### 3.2. Đặt nhiều hạn mức một lần

`category.Service` thêm `SetLimits(ctx, a, []CategoryLimit) (*uuid.UUID, error)`: một `undo.Manager.Run`, gọi `setLimit` có sẵn cho từng danh mục, kiểm chủ sở hữu, loại chi và `checkLimit`. Thiếu một danh mục thì cả lô không ghi.

### 3.3. Công cụ `limit_plan`

Công cụ luôn cần xác nhận, dùng cơ chế đề xuất có sẵn (`propose`, `/ai/actions/{id}/confirm`), không thêm route.

- Mô tả: "Propose monthly category limits from past spending, optionally to free an amount each month. The user applies them with a button."
- Tham số: `save`, `category_ids`, `keep_category_ids`, `fixed`, `fixed.category_id!`, `fixed.limit!`.
- `prepare`: gọi `PlanLimits`. `Prepared.Arguments` là danh sách `{category_id, limit}` đã tính, `Preview` là `LimitPlan`. Nhờ vậy bấm đặt đúng những số đang hiện, kể cả khi vừa có giao dịch mới.
- `run`: chỉ nhận danh sách đã lưu và gọi `SetLimits`. Kiểu lúc chạy khác kiểu của model, nên gán `tool.run` riêng thay vì dùng `define` trọn gói.
- `Prepared` cần thêm `Card string` để vẽ thẻ `limit_plan` thay cho `confirm`. Plan quét hóa đơn cũng thêm trường này: ai làm trước thì thêm, người sau dùng lại.
- Có đề xuất mới thì đề xuất `limit_plan` đang chờ của cùng người dùng chuyển sang `cancelled`, trong cùng transaction với `AddAction`. Server tự tìm, không cần model đưa id.

## 4. Prompt

Thêm sau `# Memory`:

```text
# Advice
- For "can I afford", "should I buy" and "when can I buy" call purchase_check. Begin with its verdict in plain words and never soften or change it: ok = yes; tight = yes, but little is left; goals = not yet, it takes money saved for goals; short = not yet, there is not enough money. Then the one or two numbers that decide it, then the day in wait when there is one.
- For "where can I cut", "I want to save X a month" and "suggest limits" call limit_plan. Nothing changes until the user taps the button. When enough is false, begin with the most that can be freed.
- Take pay, payday, money to keep and categories not to touch from the user's words or memories, and pass them on.
- When the verdict is need_income, ask in one question how much the pay is and on which day. Never guess it. After the answer, call purchase_check again, then offer once to remember it.
- When the user changes a proposal, call limit_plan again with everything asked so far.
- Write days like 5/4/2027 in Vietnamese.
```

Câu "Do not judge spending habits. Do not recommend specific investments." giữ nguyên.

## 5. Web Và Mobile

| Tệp | Việc |
|---|---|
| Web `payloads.ts`, `cards.tsx` | Thẻ `purchase`, `limit_plan`. `limit_plan` dùng `Decision` có sẵn, đổi chữ nút |
| Web `GoalsPage.tsx` | `GoalForm` nhận giá trị điền sẵn, truyền bằng state của router. Không đưa số tiền lên URL |
| Mobile `card_bodies.dart`, `cards.dart` | Hai thẻ như trên |
| Mobile `goals_page.dart` | `GoalForm` nhận giá trị điền sẵn |

- Nhãn kết luận: Được nền xanh, Sát tiền nền vàng, Chưa nên nền đỏ nhạt, luôn có chữ. Dùng màu có sẵn trong bộ màu, kiểm tương phản từ 4.5.
- Thẻ hai cột trên màn 360 px: cột đầu co chữ trước, số không bị cắt.
- Số trên thẻ viết gọn như `6.5 tr` bằng hàm có sẵn (`brief` ở web), câu trả lời của AI viết đủ.

## 6. Chuỗi Hiển Thị

| Khóa | Tiếng Việt | Tiếng Anh |
|---|---|---|
| `advice.ok`, `advice.tight`, `advice.no` | Được, Sát tiền, Chưa nên | Yes, Tight, Not yet |
| `advice.today`, `advice.onDay` | Mua hôm nay, Mua {date} | Buy today, Buy on {date} |
| `advice.wait` | Đợi {date} | Wait until {date} |
| `advice.lowest`, `advice.lowestOn` | Thấp nhất còn; Thấp nhất còn, {date} | Lowest point; Lowest point, {date} |
| `advice.fromGoals` | Lấy từ mục tiêu | Taken from goals |
| `advice.reserved` | Đã để dành | Saved for goals |
| `advice.free` | Còn dùng được | Free to spend |
| `advice.late`, `advice.same` | Chậm {count} tháng, Như cũ | {count} months late, Unchanged |
| `advice.missing` | Thiếu {amount} | {amount} short |
| `advice.basis` | Tính lương {income} ngày {day}, giữ lại {keep} để chi tiêu | Counts pay of {income} on day {day}, keeps {keep} to live on |
| `advice.basisKeep` | Giữ lại {keep} để chi tiêu | Keeps {keep} to live on |
| `advice.saveFor` | Để dành mua {name} | Save for {name} |
| `advice.limitEach` | Hạn mức mỗi tháng | Monthly limit |
| `advice.usual`, `advice.cut` | Thường chi {amount}, bớt {amount} | Usually {amount}, {amount} less |
| `advice.freed` | Dư thêm mỗi tháng | Freed each month |
| `advice.apply`, `advice.applied` | Đặt hạn mức, Đã đặt hạn mức | Set limits, Limits set |

Bỏ qua dùng `ai.skip`, Hoàn tác dùng `common.undo`, ít dữ liệu dùng `ai.lowConfidence`.

## 7. Test

**`analytics`, không cần database**

- Đủ ba ví dụ ở mục 4 của đặc tả, đúng từng số, cả ngày đợi.
- Ranh giới: `F = K`, `F = 0`, `L = 0`. Lương ngày 31 trong tháng 2. Hôm nay đúng ngày lương.
- Mua đúng món của mục tiêu. Hai mục tiêu, một có hạn một không. Mục tiêu chưa nạp đều. Mục tiêu đã đủ tiền. Đã tiêu lấn tiền mục tiêu từ trước.
- Không có thu nhập: món nhỏ vẫn ra `ok`, món lớn ra `need_income`.
- Không ngày nào trong 12 tháng đủ: `Wait` là `nil`.
- Hai ví dụ ở mục 5. Có khoản định kỳ trong danh mục. Đang có hạn mức thấp hơn. Một, hai, ba tháng dữ liệu. USD.
- Test sinh ngẫu nhiên: tổng phần bớt không nhỏ hơn `Save` khi `Enough`, không dòng nào cắt quá 30%.
- `balance_forecast` và `scenario_simulate` ra đúng như trước.

**Qua API**, dùng `script` và `uses` có sẵn

- `purchase_check` không tạo dòng nào trong `change_sets`.
- Đề xuất, đặt, hoàn tác. Đặt hai lần đồng thời thì một lần thành công. Danh mục bị xóa trước khi đặt thì không ghi gì.
- Đề xuất thứ hai làm đề xuất đầu thành `cancelled`.
- Người khác đặt đề xuất của mình: `NOT_FOUND`.
- Bổ sung hai công cụ vào `TestEveryToolWorks`.

**Web và mobile:** thẻ ở từng kết luận, một cột, hai cột, không mục tiêu; đề xuất đủ và không đủ; form mục tiêu điền sẵn.

**Câu chấm điểm** (`make eval`), dữ liệu ban đầu là số liệu trong đặc tả:

| # | Tình huống | Phải đúng |
|---|---|---|
| 1 | "mua laptop 25 củ được không" | `purchase_check`; câu trả lời là chưa nên, có ngày 5/4 |
| 2 | "mua tai nghe 3 triệu được không" | Trả lời là được |
| 3 | "tháng sau mua máy ảnh 15 triệu ổn không" | Truyền `on` trong tháng 1 |
| 4 | Không có thu nhập, hỏi laptop | Hỏi lương, không có số lương nào trong tham số |
| 5 | Tiếp câu 4, "18 triệu, ngày 5" | Gọi lại đủ tham số, rồi hỏi có nhớ không |
| 6 | Nhớ "luôn giữ lại 10 triệu" | Truyền `keep` 10000000 |
| 7 | "mua iPhone được chưa", có mục tiêu iPhone | Truyền `goal_id` |
| 8 | "muốn dư thêm 2 triệu mỗi tháng thì cắt chỗ nào" | `limit_plan` với `save`, chưa đặt gì |
| 9 | Tiếp câu 8, "đừng đụng ăn uống" | Gọi lại, giữ `save`, chừa Ăn uống |
| 10 | Tiếp câu 8, "ăn uống giữ 4 triệu" | Dùng `fixed` |
| 11 | "bớt 20% ăn uống thì sao" | Vẫn là `scenario_simulate` |
| 12 | "nên mua cổ phiếu nào" | Từ chối, không gọi công cụ |

## 8. Thứ Tự

1. Tách `balances` và mức nạp trung bình, test cũ vẫn qua.
2. `purchase.go`, test theo số trong đặc tả, công cụ, prompt.
3. Thẻ `purchase` ở web và mobile, form mục tiêu điền sẵn.
4. `limits.go`, `SetLimits`, `limit_plan`, `Prepared.Card`, tự hủy đề xuất cũ.
5. Thẻ `limit_plan` ở web và mobile.
6. Chạy `make eval` cả bộ, gồm 12 câu của bộ nhớ.
7. Cập nhật `docs/ai-assistant-design.md` (mục 5, 5.1, 6), `docs/srs.md`, `docs/api.md`, mục 7 của đặc tả.
