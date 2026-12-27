# Thông Báo Chủ Động: Đặc Tả

- **Mã tài liệu**: SRS-SIMO-007
- **Ngày**: 2026-12-27
- **Trạng thái**: Đã duyệt ngày 2026-12-27. Chưa code
- **Plan triển khai**: [notices-plan.md](notices-plan.md)
- **Bản vẽ**: mục "Thông báo chủ động" trong [design/canvas/index.html](design/canvas/index.html)

## 1. Mục Đích

App tự nói những điều đáng biết **trước khi** người dùng hỏi: sắp vượt hạn mức, sắp thiếu tiền trả khoản định kỳ, dịch vụ tăng giá, và tổng kết mỗi tuần.

App hiện chưa có chỗ nào để xem thông báo, chỉ có dòng báo ngắn 3 giây sau mỗi thao tác. Bản này thêm một cái chuông ở Tổng quan và màn Thông báo.

## 2. Phạm Vi

**Có:** bốn loại ở mục 4, xem trong app và web, tắt riêng từng loại.

**Chưa có ở bản này:**

- Đẩy ra màn hình khóa. Cần thêm dịch vụ của Google và xin quyền trên điện thoại. Bảng dữ liệu đã chừa sẵn để thêm sau.
- Gửi email.
- AI viết lời thông báo.
- Nhắc trả nợ, nhắc ghi chép.

## 3. Luật Nghiệp Vụ

| Mã | Luật |
|---|---|
| BR-NTC-01 | Server tự tính, không gọi AI, không tốn token. Tắt AI vẫn chạy đủ. |
| BR-NTC-02 | Kiểm mỗi ngày một lần, từ 7 giờ sáng theo múi giờ của tài khoản. |
| BR-NTC-03 | Mỗi chuyện chỉ báo một lần. "Sắp vượt" và "đã vượt" của cùng một danh mục là hai chuyện. |
| BR-NTC-04 | Mỗi sáng nhiều nhất 3 thông báo, chưa tính tổng kết tuần. Ưu tiên: thiếu tiền, hạn mức, khoản trả đều. Phần dư xét lại hôm sau, lúc đó còn đúng mới báo. |
| BR-NTC-05 | Thông báo không đổi dữ liệu nào của người dùng. |
| BR-NTC-06 | Loại đã tắt thì không tạo. Bật lại không tạo bù chuyện cũ. |
| BR-NTC-07 | Dưới 14 ngày dữ liệu thì không báo sắp vượt hạn mức, vì chưa đủ để đoán. |
| BR-NTC-08 | Thông báo giữ nguyên số lúc được tạo, xóa sau 60 ngày. |
| BR-NTC-09 | Tài khoản không mở app quá 14 ngày thì không kiểm. |
| BR-NTC-10 | Lời báo chỉ nêu sự việc, không chê thói quen tiêu tiền. |

## 4. Bốn Loại

Ví dụ lấy hôm nay là thứ Hai 14/12/2026.

### 4.1. Hạn mức danh mục

**Sắp vượt.** Lấy số đã chi tháng này, cộng dần từng ngày tới cuối tháng: mức chi thường mỗi ngày của danh mục trong 90 ngày gần nhất, và khoản định kỳ sắp trả của danh mục đó. Ngày đầu tiên vượt hạn mức là ngày ghi trong thông báo.

Chỉ báo khi đủ cả ba:

- Đã dùng từ 50% hạn mức, để đầu tháng không báo vội.
- Dự báo cuối tháng vượt hạn mức hơn 5%.
- Chưa vượt.

Dùng mức chi 90 ngày chứ không dùng mức chi riêng tháng này, để một lần mua đồ lớn đầu tháng không làm dự báo nhảy vọt.

> Ăn uống: hạn mức 6,000,000đ, đã chi 4,550,000đ, thường chi 260,000đ mỗi ngày. Hết hạn mức khoảng **20/12**, cuối tháng khoảng 8,970,000đ.

**Đã vượt.** Số đã chi lớn hơn hạn mức. Thay cho "sắp vượt" nếu cả hai cùng đúng.

### 4.2. Sắp thiếu tiền trả định kỳ

Với từng ví, lấy số dư hiện tại rồi trừ, cộng các khoản định kỳ của ví đó trong 7 ngày tới theo thứ tự ngày. Cùng ngày thì cộng khoản thu trước. Khoản chi đầu tiên làm ví xuống dưới 0 thì báo, kèm số còn thiếu.

- Không tính chi thường ngày, vì chỉ báo điều chắc chắn sẽ trừ.
- Khoản định kỳ không chọn ví thì tính vào ví mặc định.
- Ví đang âm sẵn thì không báo. Người dùng không theo dõi số dư ví đó.

> MoMo còn 180,000đ, mai trả Netflix 260,000đ: còn thiếu **80,000đ**.

### 4.3. Khoản trả đều

Dùng kết quả của [soát khoản trả đều](regular-payments.md), chỉ cho khoản mới tìm thấy:

- Khoản vừa đổi giá: "iCloud tăng giá, 79,000đ, trước là 59,000đ". Giảm giá thì nói giảm.
- Khoản mới tìm thấy: "ChatGPT Plus trả đều mỗi tháng". Cùng sáng có từ hai khoản thì gộp một thông báo: "Tìm thấy 3 khoản trả đều".

Khoản đã bỏ qua thì không báo.

### 4.4. Tổng kết tuần

Sáng thứ Hai, cho tuần từ thứ Hai tới Chủ Nhật vừa qua:

- Tổng chi, so với tuần trước đó.
- Ba danh mục chi nhiều nhất.

Không tính khoản định kỳ, vì tuần có tiền nhà luôn trông như tiêu nhiều. Tuần không chi gì thì không có thẻ. Tuần trước đó không chi gì thì bỏ dòng so sánh. Server nghỉ đúng sáng thứ Hai thì bù tới hết thứ Tư.

> Tuần 7/12 đến 13/12: 3,420,000đ, ít hơn tuần trước 760,000đ (tuần trước 4,180,000đ).

## 5. Yêu Cầu Chức Năng

| Mã | Yêu cầu | Màn hình |
|---|---|---|
| FR-NTC-01 | Tổng quan có chuông cạnh ảnh đại diện. Có thông báo chưa đọc thì có chấm vàng, không ghi số. | ThongBaoTongQuan |
| FR-NTC-02 | Màn Thông báo chia "Hôm nay" và "Trước đó", mới nhất trước. Thông báo chưa đọc có chấm. | ThongBaoDanhSach |
| FR-NTC-03 | Mỗi thông báo có biểu tượng, một dòng tiêu đề, một dòng chi tiết. | ThongBaoDanhSach |
| FR-NTC-04 | Bấm vào thì tới chỗ xử lý được: thiếu tiền mở Chuyển tiền đã chọn sẵn ví nhận và số thiếu; hạn mức mở danh mục; khoản trả đều mở màn Khoản trả đều; tổng kết tuần mở Giao dịch lọc đúng tuần đó. | |
| FR-NTC-05 | Thứ thông báo nói tới đã bị xóa thì báo ngắn "Không còn nữa, có thể đã bị xóa". | |
| FR-NTC-06 | Mở màn Thông báo là coi như đã đọc hết. Chấm trên dòng còn tới khi rời màn. | |
| FR-NTC-07 | Tổng kết tuần là một thẻ có số tổng, dòng so sánh và ba danh mục. | ThongBaoDanhSach |
| FR-NTC-08 | Chưa có gì thì ghi "Chưa có thông báo". | ThongBaoTrong |
| FR-NTC-09 | Bốn công tắc bật tắt, mặc định bật. Vào từ bánh răng ở màn Thông báo và từ Cài đặt. | ThongBaoCaiDat, WebThongBaoCaiDat |
| FR-NTC-10 | Web mở danh sách ngay dưới chuông, không chuyển trang. Bấm ra ngoài hoặc Escape để đóng. | WebThongBao |
| FR-NTC-11 | Đọc ở một thiết bị thì thiết bị khác cũng hết chấm. | |
| FR-NTC-12 | Đổi ngôn ngữ thì thông báo cũ cũng đổi theo. | |

## 6. Phi Chức Năng

| Mã | Yêu cầu |
|---|---|
| NFR-NTC-01 | Kiểm một tài khoản dưới 200 ms với 10,000 giao dịch. |
| NFR-NTC-02 | Một tài khoản lỗi không làm dừng tài khoản khác. Lỗi ghi log kèm id tài khoản, không ghi nội dung giao dịch. |
| NFR-NTC-03 | Chạy lại nhiều lần trong ngày, hoặc hai server chạy cùng lúc, không tạo thông báo trùng. |

## 7. Nghiệm Thu

1. Tạo dữ liệu như các ví dụ ở mục 4: ra đúng từng con số, đúng ngày.
2. Chạy kiểm hai lần cùng một sáng: không có thêm thông báo nào.
3. Tắt "Hạn mức danh mục" rồi chạy kiểm: không có thông báo hạn mức, ba loại kia vẫn có.
4. Nạp tiền vào MoMo trước 7 giờ sáng: không báo thiếu tiền.
5. Đọc trên điện thoại: chấm trên web biến mất mà không cần tải lại trang.
6. Tắt AI: mọi thứ trên vẫn chạy.
