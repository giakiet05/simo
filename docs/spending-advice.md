# Tư Vấn Chi Tiêu: Đặc Tả

- **Mã tài liệu**: SRS-SIMO-005
- **Ngày**: 2026-12-27
- **Trạng thái**: Đã triển khai trên nhánh `feat/spending-advice`
- **Plan triển khai**: [spending-advice-plan.md](spending-advice-plan.md)
- **Bản vẽ**: mục "Tư vấn chi tiêu" trong [design/canvas/index.html](design/canvas/index.html)

## 1. Mục Đích

Trợ lý AI trả lời dứt khoát hai câu hỏi, bằng số của chính người dùng:

1. **Mua món này được không?** Được, sát tiền, hay chưa nên. Chưa nên thì ngày nào mua được.
2. **Cắt ở đâu để dư thêm?** Đề xuất hạn mức từng danh mục, bấm một cái là đặt.

Hiện AI đã trả lời được câu 1 bằng `scenario_simulate`, nhưng chỉ đưa số trước và sau. Người dùng phải tự kết luận, và tiền để dành cho mục tiêu bị tính như tiền tiêu được.

## 2. Phạm Vi

**Có:** một món mua một lần, hôm nay hoặc ngày cụ thể; đề xuất hạn mức; hỏi lương khi chưa biết.

**Chưa có ở bản này:**

- Trả góp, vay mua. Vẫn dùng `scenario_simulate`.
- Khuyên nên mua hãng nào, so giá.
- Khuyên đầu tư: cổ phiếu, coin, vàng.
- Tự nhắc khi người dùng không hỏi.

## 3. Luật Nghiệp Vụ

| Mã | Luật |
|---|---|
| BR-ADV-01 | Kết luận do server tính theo mục 4. AI đọc lại, không tự đổi hay nói nhẹ đi. |
| BR-ADV-02 | Chỉ tính tiền trong các ví được tính vào Tổng tài sản. |
| BR-ADV-03 | Tiền đã nạp vào mục tiêu vẫn nằm trong ví, nhưng coi là **đã để dành**, không phải tiền tiêu được. |
| BR-ADV-04 | Mua đúng món của một mục tiêu thì tiền của mục tiêu đó được dùng. |
| BR-ADV-05 | Tiền cần giữ lại mặc định bằng 30 ngày chi tiêu thường ngày. Người dùng nói số khác, hoặc AI đã nhớ số khác, thì dùng số đó. |
| BR-ADV-06 | Thu nhập lấy từ khoản định kỳ. Không có thì lấy điều người dùng nói hoặc AI đã nhớ. Vẫn không có, mà thiếu nó thì chưa kết luận được là "được", thì hỏi. Không bao giờ đoán lương. |
| BR-ADV-07 | Thẻ luôn ghi đã tính lương bao nhiêu và giữ lại bao nhiêu. |
| BR-ADV-08 | Dưới 14 ngày dữ liệu thì nói rõ là chưa chắc. |
| BR-ADV-09 | Hỏi mua hàng không ghi gì vào dữ liệu. |
| BR-ADV-10 | Đề xuất hạn mức chỉ có hiệu lực khi bấm "Đặt hạn mức". Tất cả đặt chung một lần, hoàn tác chung một lần. |
| BR-ADV-11 | Đề xuất hạn mức cần ít nhất 2 tháng đủ dữ liệu. Chưa có thì nói chưa đủ. |
| BR-ADV-12 | Không đề xuất cắt khoản định kỳ, danh mục người dùng bảo chừa ra, hay danh mục chưa phân loại. Không bao giờ nâng hạn mức đang có. |
| BR-ADV-13 | Không cắt quá 30% một danh mục, và không xuống dưới tháng chi ít nhất trong 3 tháng gần đây. |
| BR-ADV-14 | Cắt hết mức vẫn chưa đủ số người dùng muốn thì nói dư thêm được tối đa bao nhiêu. |

## 4. Cách Tính "Mua Được Không"

**Số dùng trong ví dụ.** Hôm nay 27/12/2026. Trong ví có 38 triệu. Chi thường ngày 250,000đ. Lương 18 triệu ngày 5, tiền nhà 4.5 triệu ngày 1. Mục tiêu iPhone đã để dành 12 trên 22 triệu, mỗi tháng nạp 2 triệu.

Với ngày mua `d` và giá `P`:

| Ký hiệu | Là gì | Mua laptop 25 triệu hôm nay |
|---|---|---|
| `L` | Số dư dự báo **thấp nhất** từ ngày `d` đến hết tháng sau của `d`, đã trừ `P` | 6.5 triệu, ngày 4/1 |
| `R` | Tiền đã để dành cho mục tiêu tính tới `d`: đang có, cộng mức nạp trung bình mỗi tháng, không quá đích | 12 triệu |
| `K` | Tiền cần giữ lại (BR-ADV-05) | 7.5 triệu |
| `F = L − R` | Tiền còn dùng được | −5.5 triệu |

Lấy điểm thấp nhất chứ không lấy số cuối tháng, vì có thể cuối tháng vẫn dư nhưng hết tiền ngay trước ngày lương.

| Điều kiện | Kết luận | Trên thẻ |
|---|---|---|
| `F ≥ K` | Được | Được |
| `0 ≤ F < K` | Được nhưng sát | Sát tiền |
| `F < 0` và `L ≥ 0` | Phải lấy tiền mục tiêu | Chưa nên |
| `L < 0` | Không đủ tiền | Chưa nên |

**Mục tiêu bị chậm.** Phần lấy từ mục tiêu là số nhỏ hơn giữa `P` và `−F`. Lấy lần lượt từ mục tiêu không có hạn, rồi hạn xa nhất trước. Số tháng chậm = phần lấy ÷ mức nạp trung bình, làm tròn lên. Ví dụ: 5.5 ÷ 2 thành 3 tháng. Mục tiêu chưa nạp đều thì hiện số tiền thiếu thay cho số tháng.

**Đợi tới khi nào.** Ngày sớm nhất trong 12 tháng tới có kết luận "Được". Ví dụ ra 5/4/2027: thấp nhất còn 30.5 triệu, để dành 20 triệu, còn dùng được 10.5 triệu. Không có ngày nào thì nói vậy, không hiện cột "Đợi".

**Các ví dụ khác**, cùng số liệu trên:

| Món | `L` | `F` | Kết luận | Đợi tới |
|---|---|---|---|---|
| Tai nghe 3 triệu | 28.5 triệu | 16.5 triệu | Được | |
| Máy ảnh 15 triệu | 16.5 triệu | 4.5 triệu | Sát tiền | 5/1/2027 |
| Laptop 25 triệu | 6.5 triệu | −5.5 triệu | Chưa nên | 5/4/2027 |

## 5. Cách Đề Xuất Hạn Mức

Tính cho từng danh mục chi, trên 3 tháng đủ gần nhất, không tính khoản định kỳ:

1. `U` là mức chi thường, lấy tháng ở giữa khi xếp theo số tiền. Có 2 tháng thì lấy trung bình.
2. Phần cắt được `C` là số nhỏ hơn giữa `U − tháng thấp nhất` và 30% của `U`, làm tròn xuống tới 10,000đ.
3. Người dùng muốn dư thêm `S`: chia `S` cho các danh mục theo tỷ lệ `C`, làm tròn lên tới 10,000đ, không quá `C`.
4. Hạn mức = `U` − phần cắt + khoản định kỳ của danh mục đó. Đang có hạn mức thấp hơn thì bỏ danh mục này khỏi bảng.
5. Tổng `C` nhỏ hơn `S` thì cắt hết `C` và báo số tối đa.

Tiền tệ khác VND thì làm tròn tới 1 đơn vị.

**Ví dụ muốn dư thêm 2 triệu:**

| Danh mục | Thường chi | Tháng thấp nhất | Cắt được tối đa | Bớt | Hạn mức |
|---|---|---|---|---|---|
| Ăn uống | 4,200,000đ | 3,300,000đ | 900,000đ | 830,000đ | 3,370,000đ |
| Mua sắm | 2,600,000đ | 1,400,000đ | 780,000đ | 720,000đ | 1,880,000đ |
| Giải trí | 1,200,000đ | 700,000đ | 360,000đ | 330,000đ | 870,000đ |
| Đi lại | 800,000đ | 650,000đ | 150,000đ | 140,000đ | 660,000đ |
| | | | **2,190,000đ** | **2,020,000đ** | |

Chừa Ăn uống ra thì tối đa còn 1,290,000đ, chưa đủ 2 triệu.

Người dùng chỉ hỏi "đặt hạn mức bao nhiêu là hợp lý" mà không nói muốn dư bao nhiêu thì hạn mức bằng `U` cộng khoản định kỳ, làm tròn lên tới 10,000đ, không có cột bớt.

## 6. Yêu Cầu Chức Năng

| Mã | Yêu cầu | Màn hình |
|---|---|---|
| FR-ADV-01 | Hỏi mua món gì thì AI trả lời kết luận trước, rồi một hai con số quyết định, rồi ngày mua được nếu có. | TuVanMua |
| FR-ADV-02 | Thẻ có tên món, giá, nhãn Được, Sát tiền hoặc Chưa nên. Nhãn luôn có chữ, không chỉ màu. | TuVanMua, TuVanDuoc |
| FR-ADV-03 | Kết luận chưa phải "Được" mà có ngày đợi thì thẻ có hai cột "Mua hôm nay" và "Đợi {ngày}", ngược lại một cột. | TuVanMua, TuVanDuoc |
| FR-ADV-04 | Ba dòng trên thẻ. "Chưa nên": Thấp nhất còn, Lấy từ mục tiêu, từng mục tiêu bị chậm. "Được" và "Sát tiền": Thấp nhất còn, Đã để dành, Còn dùng được. Không có mục tiêu nào thì chỉ còn dòng Thấp nhất còn. | TuVanMua, TuVanDuoc |
| FR-ADV-05 | Chân thẻ ghi lương đã tính và số tiền giữ lại. | TuVanMua |
| FR-ADV-06 | Kết luận "Chưa nên" thì có nút "Để dành mua {món}", mở màn tạo mục tiêu đã điền sẵn tên, giá, ngày đợi. Người dùng tự lưu. | TuVanMua |
| FR-ADV-07 | Chưa biết lương thì hỏi một câu: bao nhiêu, ngày mấy. Tính xong, AI hỏi có nhớ cho lần sau không. | TuVanLuong |
| FR-ADV-08 | Hỏi cắt ở đâu thì ra thẻ đề xuất: từng danh mục với mức thường chi, hạn mức mới, phần bớt, và tổng dư thêm. | TuVanCat |
| FR-ADV-09 | Bấm "Đặt hạn mức" để đặt cả bảng, hiện "Đã đặt hạn mức" kèm Hoàn tác. | TuVanCat |
| FR-ADV-10 | Đổi đề xuất bằng lời, như "đừng đụng ăn uống" hay "ăn uống giữ 4 triệu". AI ra bảng mới, bảng cũ thành "Đã bỏ qua". | TuVanGiu |
| FR-ADV-11 | Không đủ thì nói số tối đa ngay câu đầu. | TuVanGiu |
| FR-ADV-12 | Web dùng cùng các thẻ trên. | WebTuVan |

## 7. Kết Quả Thử Model

Thử `gpt-6-luna` ngày 27/12/2026, bộ công cụ rút gọn, số liệu giả, mỗi câu một lần:

| Câu | Kết quả |
|---|---|
| "mua laptop 25 củ được không", có nhớ lương và tiền giữ lại | Gọi đúng công cụ, điền đủ lương, ngày lương, số giữ lại |
| Như trên, không nhớ gì | Gọi đúng, không bịa lương |
| Công cụ báo cần thu nhập | Hỏi lương và ngày nhận, đúng một câu |
| Công cụ báo phải lấy tiền mục tiêu | Mở đầu "Chưa nên mua hôm nay", đúng số. Ghi ngày kiểu 2027-01-04, cần dặn cách viết ngày |
| "muốn dư thêm 2 triệu mỗi tháng thì cắt chỗ nào", có nhớ không cắt ăn uống | Gọi đúng, chừa Ăn uống ra |

## 8. Nghiệm Thu

1. Tạo tài khoản với số liệu ở mục 4 và 5: thẻ ra đúng từng con số trong ví dụ.
2. Hỏi mua hàng 10 lần: không có thay đổi nào trong dữ liệu.
3. Bấm "Đặt hạn mức" rồi Hoàn tác: mọi hạn mức về như trước.
4. Hỏi mua đúng món của mục tiêu iPhone: tiền của mục tiêu đó được tính là dùng được.
5. Bộ câu hỏi chấm điểm trong plan đạt từ 11 trên 12 câu, không câu nào nói ngược kết luận của server.
