# Soát Khoản Trả Đều: Đặc Tả

- **Mã tài liệu**: SRS-SIMO-006
- **Ngày**: 2026-12-27
- **Trạng thái**: Đã duyệt ngày 2026-12-27. Chưa code
- **Plan triển khai**: [regular-payments-plan.md](regular-payments-plan.md)
- **Bản vẽ**: mục "Soát khoản trả đều" trong [design/canvas/index.html](design/canvas/index.html)

## 1. Mục Đích

App tự tìm những khoản đang trừ tiền đều đặn, như ChatGPT, iCloud, gửi xe tháng, rồi cho biết **mỗi năm tốn bao nhiêu**. Bấm một cái là thành khoản định kỳ, từ đó khỏi ghi tay và các dự báo tính đúng hơn.

Server đã có phần tìm (`recurring_detect` của Trợ lý AI), nhưng chỉ thấy được khi hỏi AI và còn sót vài trường hợp ở mục 4.

## 2. Phạm Vi

**Có:** khoản **chi** lặp theo tuần hoặc theo tháng; tổng mỗi năm; báo đổi giá; thêm định kỳ; bỏ qua.

**Chưa có ở bản này:**

- Khoản trả theo năm, như tên miền. Phải có trên một năm dữ liệu mới thấy.
- Khoản đều ngày nhưng số tiền thay đổi nhiều, như tiền điện. Đặt định kỳ sẽ tự ghi sai số.
- Khuyên nên hủy dịch vụ nào, hủy giùm.
- Theo dõi giá của khoản đã đặt định kỳ. App tự ghi khoản đó theo số người dùng đã đặt.

## 3. Luật Nghiệp Vụ

| Mã | Luật |
|---|---|
| BR-REG-01 | Tính bằng công thức ở mục 4, không dùng AI. Tắt AI vẫn chạy đủ. |
| BR-REG-02 | Chỉ tìm trong giao dịch chi ghi tay. Khoản do định kỳ tự ghi, chuyển tiền, sổ nợ và tiền nạp mục tiêu không tính. |
| BR-REG-03 | Đã có khoản định kỳ cùng tên, kể cả đang tắt, thì không hiện là mới. |
| BR-REG-04 | Vừa xóa khoản định kỳ thì không hiện lại chính nó, trừ khi sau đó người dùng ghi tay thêm. |
| BR-REG-05 | Tìm thấy không tự tạo gì. Chỉ khi người dùng bấm Lưu trong màn thêm mới thành khoản định kỳ. |
| BR-REG-06 | Lần tự ghi đầu tiên luôn sau hôm nay, để không ghi trùng lần vừa trả. |
| BR-REG-07 | Bỏ qua là không hiện lại nữa, có Hoàn tác. Người dùng vẫn tự thêm định kỳ được. |
| BR-REG-08 | Tổng mỗi năm gồm khoản mới tìm thấy và khoản định kỳ **chi** đang bật. Khoản đang tắt không tính. |

## 4. Cách Tìm

Xét 180 ngày gần nhất, gộp theo nội dung.

| Bước | Luật | Đang có trong code |
|---|---|---|
| Gộp tên | Bỏ dấu, chữ hoa, và phần tháng: "Netflix T12", "netflix tháng 11", "Netflix 12/2026" là một | Chưa bỏ phần tháng |
| Số lần | Từ 3 lần | Có |
| Nhịp tuần | Cách nhau 6 đến 8 ngày | Có |
| Nhịp tháng | Cách nhau 25 đến 35 ngày. Cho phép **quên ghi một tháng**: một lần cách 53 đến 66 ngày | Đang là 28 đến 31, quên một tháng là mất |
| Số tiền | Mỗi lần lệch không quá 10% so với số ở giữa. Hoặc **đổi giá một lần**: tách được thành trước và sau, mỗi bên lệch không quá 10%, giá sau không quá gấp đôi và không dưới một nửa giá trước | Chưa có phần đổi giá |
| Còn đang trả | Lần cuối cách hôm nay không quá 45 ngày với khoản tháng, 14 ngày với khoản tuần | Chưa có, dịch vụ đã hủy vẫn hiện |

Bên trước của một lần đổi giá cần ít nhất 2 lần. **Trước là 59,000đ** chỉ hiện khi mọi lần trước cùng đúng một số tiền và lần mới khác đi.

**Tính ra mỗi năm:**

- Khoản mới tìm thấy: số tiền lần cuối × 12 nếu theo tháng, × 52 nếu theo tuần.
- Khoản định kỳ: số tiền × số lần chạy trong 365 ngày tới, tính cả hôm nay.

**Ví dụ**, hôm nay 14/12/2026:

| Ghi tay | Kết quả |
|---|---|
| ChatGPT Plus 499,000đ, ngày 3 mỗi tháng, 4 lần | Có, 5,988,000đ mỗi năm |
| Gửi xe tháng 150,000đ, ngày 5, 3 lần | Có, 1,800,000đ |
| iCloud 59, 59, 59 rồi 79 nghìn, ngày 8 | Có, 948,000đ, trước là 59,000đ |
| Gửi xe tháng, có tháng 8, 9, 11, 12, quên tháng 10 | Có |
| Netflix lần cuối tháng 9 | Không, coi như đã ngừng |
| Tiền điện 450, 620, 380 nghìn | Không, số tiền đổi nhiều |
| Gym mới 2 lần | Chưa |

Khoản định kỳ đang bật: tiền thuê 84,000,000đ, gym 9,600,000đ, cà phê sáng trừ thứ Hai 7,800,000đ, Internet 3,960,000đ, Netflix 3,120,000đ. Tổng 108,480,000đ, cộng 8,736,000đ mới tìm thấy là **117,216,000đ** mỗi năm.

## 5. Yêu Cầu Chức Năng

| Mã | Yêu cầu | Màn hình |
|---|---|---|
| FR-REG-01 | Đầu màn Định kỳ có dòng "Khoản trả đều" kèm tổng mỗi năm và số khoản mới. Không có khoản mới thì bỏ nhãn số. Chưa có khoản chi nào để tính thì ẩn cả dòng. | TraDeuDinhKy |
| FR-REG-02 | Màn Khoản trả đều có tổng mỗi năm ở trên, "Mới tìm thấy", rồi "Đang có định kỳ". Cả hai xếp tốn nhiều nhất trước. | TraDeuDanhSach |
| FR-REG-03 | Mỗi khoản mới có tên, số tiền mỗi kỳ, số tiền mỗi năm, giá trước nếu vừa đổi, nút Bỏ qua và Thêm định kỳ. | TraDeuDanhSach |
| FR-REG-04 | Thêm định kỳ mở form có sẵn, điền trước tên, số tiền, danh mục, ví, lịch lặp và lần tới. Có dòng nhắc từ ngày nào app tự ghi. Lưu xong quay lại danh sách. | TraDeuThem |
| FR-REG-05 | Bỏ qua thì dòng đó biến mất, báo ngắn kèm Hoàn tác. | TraDeuDanhSach |
| FR-REG-06 | Bấm khoản đang có định kỳ thì mở để sửa. | TraDeuDanhSach |
| FR-REG-07 | Không có khoản mới thì không hiện mục "Mới tìm thấy". | TraDeuKhong |
| FR-REG-08 | Web hiện khoản mới và tổng mỗi năm ngay trong trang Định kỳ, không có trang riêng. | WebTraDeu |
| FR-REG-09 | Hỏi AI "có khoản nào trả đều không" ra cùng kết quả, cùng bỏ những khoản đã bỏ qua. AI vẫn trả lời cả khoản thu lặp lại như hiện nay. | |

## 6. Nghiệm Thu

1. Tạo dữ liệu như ví dụ ở mục 4: ra đúng từng dòng và đúng tổng 117,216,000đ.
2. Thêm định kỳ từ một khoản mới: khoản đó chuyển xuống "Đang có định kỳ", tổng không đổi, hôm nay không có giao dịch mới nào.
3. Bỏ qua rồi Hoàn tác: khoản đó hiện lại. Bỏ qua rồi mở lại app: vẫn không hiện.
4. Xóa khoản định kỳ Netflix: Netflix không nhảy lên "Mới tìm thấy".
5. Tắt AI: mọi thứ trên vẫn chạy.
