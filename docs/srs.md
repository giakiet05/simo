# Yêu Cầu Phần Mềm: Simo

- **Trạng thái**: Đã làm, khớp với code
- **Ngày**: 2026-12-25
- **Mã tài liệu**: SRS-SIMO-001
- **Nguồn**: tính năng của app Simo cũ (repo `simo`, nhánh `main`), [bản vẽ giao diện](design/canvas/index.html), [thiết kế Trợ lý AI](ai-assistant-design.md)

Cột **Nguồn** trong các bảng yêu cầu:

- **Cũ**: giữ nguyên từ app cũ
- **Đổi**: app cũ có, bản mới làm khác
- **Mới**: app cũ chưa có

---

## 1. Phạm Vi

Simo giúp một người ghi và theo dõi tiền của mình: thu chi, ví, hạn mức, mục tiêu, khoản định kỳ và sổ nợ. Người dùng thao tác bằng tay hoặc nói với Trợ lý AI. Điện thoại và web dùng chung một tài khoản và một bộ dữ liệu.

Khác biệt chính so với app cũ:

- **Client-server.** Dữ liệu và luật nghiệp vụ nằm ở server. App không còn cơ sở dữ liệu riêng và không còn đồng bộ hai chiều.
- **Trợ lý AI chạy ở server**, là module rời.
- **Giao diện mới** theo bản vẽ.

### 1.1. Bỏ so với app cũ

| Tính năng | Lý do |
|---|---|
| Ghi dữ liệu khi mất mạng, đồng bộ, trạng thái đồng bộ | Chuyển sang client-server |
| Dùng không cần đăng nhập | Dữ liệu nằm ở server nên phải có tài khoản |
| Sao lưu và khôi phục bằng tệp | Dữ liệu đã nằm ở server, chỉ giữ xuất tệp |
| Ngân sách tổng của tháng | Hạn mức theo danh mục là đủ |
| Phí chuyển tiền | Ghi như một khoản chi thường khi cần |
| Tự chọn màu ngoài bảng | 27 màu có sẵn là đủ, form gọn trong một màn hình |
| Sửa hạn mức của tháng đã qua | Đơn giản hóa, mức mới chỉ áp dụng từ tháng đang sửa, xem BR-13 |
| Loại ví (tiền mặt, ngân hàng, thẻ tín dụng...) | Biểu tượng và tên ví là đủ |
| Tách sổ nợ thành vay và cho vay, ngày hẹn trả | Mỗi người chỉ còn một số dư |
| Quảng cáo | Bản vẽ mới không có chỗ cho quảng cáo |
| Tiếng Trung | Chỉ giữ tiếng Việt và tiếng Anh |
| Tạo dữ liệu mẫu trong Cài đặt | Chỉ phục vụ phát triển, không thuộc app cho người dùng |

### 1.2. Để sau

- Nhãn giao dịch, quy đổi nhiều loại tiền, đọc hóa đơn từ ảnh, đọc thông báo ngân hàng, khóa app bằng vân tay hoặc PIN, widget Android. Các phần này nằm ở nhánh thử nghiệm của app cũ, chưa được duyệt.
- Mở rộng bộ biểu tượng và màu có sẵn.
- Giao diện tối, làm sau khi xong giao diện sáng.
- AI chủ động nhắc, gửi tổng kết, nhiều đoạn chat, ghi nhớ thói quen lâu dài.

---

## 2. Người Dùng Và Giao Diện Ngoài

Chỉ có một vai trò: **người dùng cá nhân**, chỉ thấy dữ liệu của mình. Không có ví chung và không có trang quản trị.

| Giao diện | Vai trò |
|---|---|
| App điện thoại | Ghi nhanh hằng ngày, đủ mọi chức năng |
| Web | Đủ mọi chức năng, thêm sửa hàng loạt |
| Đăng nhập Google | Cách đăng nhập duy nhất |
| Nhà cung cấp AI | Hiểu câu nói và chọn công cụ. Chỉ server gọi tới |
| Nhận giọng nói trên máy | Chuyển lời nói thành chữ |

---

## 3. Khái Niệm

| Khái niệm | Ý nghĩa |
|---|---|
| **Giao dịch** | Một khoản thu hoặc chi: số tiền, ngày, ví, danh mục, nội dung |
| **Ví** | Nơi giữ tiền, có số dư ban đầu và số dư hiện tại |
| **Chuyển tiền** | Tiền đi từ ví này sang ví khác. Hiện chung danh sách với giao dịch nhưng không phải thu hay chi |
| **Điều chỉnh số dư** | Bản ghi bù chênh lệch giữa số dư trong app và thực tế |
| **Danh mục** | Nhóm của giao dịch, thuộc loại thu hoặc chi |
| **Hạn mức** | Mức chi mỗi tháng của một danh mục chi |
| **Khoản định kỳ** | Lịch tự tạo giao dịch |
| **Mục tiêu** | Khoản cần để dành, có lịch sử nạp và rút. Tiền để dành vẫn nằm trong ví |
| **Người trong sổ nợ** | Một người hoặc tổ chức, có một số dư và lịch sử đưa, nhận |
| **Ghi nhanh** | Khoản chi lưu sẵn, chạm một lần là ghi |

---

## 4. Luật Nghiệp Vụ

### 4.1. Khoản nào tính vào thu chi

Áp dụng như nhau cho Tổng quan, Thống kê, hạn mức, xuất tệp và AI.

| Khoản | Đổi số dư ví | Tính vào thu chi |
|---|---|---|
| Thu nhập, chi tiêu | Có | Có |
| Hoàn tiền (trả hàng) | Có (cộng ví) | Có (trừ ngược vào chi tiêu & hạn mức của tháng áp dụng, không cộng thu) |
| Chuyển tiền giữa các ví | Có | Không |
| Đưa, nhận tiền trong sổ nợ | Có, trừ khi chọn "Không qua ví" | Không |
| Điều chỉnh số dư | Có | Không |
| Nạp, rút mục tiêu | Không, tiền vẫn nằm trong ví | Không |

App cũ tính vay nợ vào thu chi, bản mới thì không. Phí chuyển tiền trong dữ liệu cũ được nhập thành khoản chi thường.

### 4.2. Công thức

```text
wallet_balance  = initial_balance + income - expense
                + transfer_in - transfer_out
                + debt_received - debt_given
                + adjustments
total_assets    = sum(wallet_balance), except wallets excluded from total
cash_flow       = income - expense
limit_used      = expense of the category in that month / its limit
debt_balance    = given - received   (> 0: they owe me, < 0: I owe them)
goal_monthly    = (target - saved) / months_left
```

### 4.3. Quy tắc khác

| Mã | Quy tắc |
|---|---|
| BR-01 | Số tiền một khoản phải lớn hơn 0 và không quá 999,999,999 (dưới 1 tỷ). Số dư ban đầu, số dư thực tế của ví và đích của mục tiêu là số tổng nên tối đa 999,999,999,999; hai loại số dư được phép bằng 0. Tổng mọi khoản của một tài khoản không quá 99,999,999,999,999, server từ chối ghi thêm khi chạm mức này. App chặn ngay khi gõ. |
| BR-02 | Ngày và tháng tính theo múi giờ của người dùng. |
| BR-03 | Ví được phép âm. Chuyển nhiều hơn số dư thì hỏi lại trước khi chuyển. |
| BR-04 | Có ví thì luôn có đúng một ví mặc định. Xóa ví mặc định thì ví khác tự lên thay. |
| BR-05 | Hai danh mục cùng loại không được trùng tên, không phân biệt chữ hoa. |
| BR-06 | Xóa danh mục không xóa giao dịch. Các giao dịch đó chuyển thành "Chưa phân loại". "Chưa phân loại" là một danh mục ẩn: xem được từ Tổng quan và Thống kê, không hiện trong Quản lý, không sửa, xóa hay đặt hạn mức được. |
| BR-07 | Chỉ danh mục chi có hạn mức. Hạn mức có thể để trống. Dùng từ 75% là sắp hết, quá 100% là vượt. |
| BR-08 | Mục tiêu đủ tiền thì tự chuyển sang "Đã đủ". Rút xuống dưới mức cần có thì trở lại đang để dành. |
| BR-09 | Không rút khỏi mục tiêu nhiều hơn số đang có. |
| BR-10 | Khoản định kỳ đặt ngày 29, 30, 31 thì chạy vào ngày cuối của tháng thiếu ngày. |
| BR-11 | Khoản định kỳ bị lỡ thì chạy bù đủ các lần, mỗi giao dịch mang đúng ngày đã hẹn, không tạo trùng. |
| BR-12 | Khoản định kỳ và Ghi nhanh luôn gắn với một ví. Không chọn thì lấy ví mặc định lúc lưu, xóa ví thì chuyển sang ví mặc định. |
| BR-13 | Đổi hạn mức thì mức mới áp dụng cho cả tháng đang sửa và các tháng sau. Tháng đã qua giữ mức cũ. Ví dụ: đổi ngày 30/11 thì cả tháng 11 tính theo mức mới, tháng 10 không đổi. |
| BR-14 | Xóa ví là ẩn ví. Lịch sử và thống kê giữ nguyên, ví không còn trong danh sách và tổng tài sản. |
| BR-15 | Xóa người trong sổ nợ là ẩn người đó cùng lịch sử. Số dư ví không đổi vì tiền đã đưa hoặc nhận thật. |
| BR-16 | Xóa mục tiêu thì xóa luôn lịch sử nạp rút. Số dư ví không đổi. |
| BR-17 | Nạp vào mục tiêu chỉ là đánh dấu tiền để dành, tiền chưa rời ví. Vì vậy nạp hay rút không đổi số dư ví, và Tổng tài sản chỉ là tổng các ví được tính, không cộng thêm tiền mục tiêu. |
| BR-18 | Chuyển tiền không đổi tổng tài sản, không cộng vào tổng thu chi. Giao dịch thu chi không đổi thành chuyển tiền và ngược lại. |
| BR-19 | Màu số tiền: dấu cộng hoặc cần thu là xanh, dấu trừ hoặc cần trả là đỏ, tiền không có chiều (số dư, chuyển tiền, điều chỉnh) là màu chữ thường. |
| BR-20 | Số viết giống nhau ở mọi ngôn ngữ: dấu phẩy ngăn hàng nghìn, dấu chấm ngăn phần thập phân, ví dụ 4,530,000đ và 2.5tr. |

---

## 5. Yêu Cầu Chức Năng

Cột **Màn hình** ghi tên tệp trong `design/canvas/`, bỏ đuôi `.dc.html`.

### 5.1. Tài khoản

| Mã | Yêu cầu | Màn hình | Nguồn |
|---|---|---|---|
| FR-ACC-01 | Đăng nhập bằng Google trên điện thoại và web. | DangNhap, WebDangNhap | Cũ |
| FR-ACC-02 | Giữ phiên đăng nhập giữa các lần mở. Hết phiên thì quay về màn đăng nhập. | DangNhap | Cũ |
| FR-ACC-03 | Đăng xuất. | CaiDat, WebCaiDat | Cũ |
| FR-ACC-04 | Lần đầu mở app, hướng dẫn hai bước: tạo ví tiền mặt, ghi khoản chi đầu tiên. | LanDau | Mới |
| FR-ACC-05 | Thay đổi trên một thiết bị tự hiện ở thiết bị khác đang mở, không cần tải lại. | | Đổi |
| FR-ACC-06 | Chuyển dữ liệu từ app cũ sang một lần. Khoản vay nợ cũ vào sổ nợ và ra khỏi thu chi. | | Mới |

### 5.2. Tổng quan

| Mã | Yêu cầu | Màn hình | Nguồn |
|---|---|---|---|
| FR-HOM-01 | Hiện Tổng tài sản, bấm vào mở danh sách ví. | Home3, WebTongQuan | Đổi |
| FR-HOM-02 | Chọn tháng để xem. | Home3, WebTongQuan | Cũ |
| FR-HOM-03 | Ẩn và hiện số tiền trên màn. | Home3 | Cũ |
| FR-HOM-04 | Hàng Ghi nhanh: chạm một lần là lưu, có Hoàn tác. Tiêu đề mở màn sửa Ghi nhanh. | Home3 | Mới |
| FR-HOM-05 | Chi theo danh mục: thanh dày là số đã chi, chung một thang theo danh mục chi nhiều nhất; thanh mảnh là phần trăm hạn mức đã dùng, kèm mức và số vượt. Mọi màn dùng cùng cách hiện này. | Home3, WebTongQuan | Đổi |
| FR-HOM-06 | Biểu đồ chi theo tháng, kéo ngang từ tháng đầu có dữ liệu tới tháng này. Bấm cột không đổi tháng đang xem. | Home3, WebTongQuan | Mới |
| FR-HOM-07 | Hiện giao dịch gần đây. Web hiện thêm các ví. | Home3, WebTongQuan | Đổi |

### 5.3. Giao dịch

| Mã | Yêu cầu | Màn hình | Nguồn |
|---|---|---|---|
| FR-TXN-01 | Thêm khoản thu, chi hoặc hoàn tiền: số tiền, danh mục (hoàn tiền dùng danh mục chi và có thể chọn tháng áp dụng để trừ vào tháng đã mua), ví, ngày, nội dung (tùy chọn). Có nút nhanh Hôm nay, Hôm qua, 2 ngày trước. | Them, WebThem | Cũ |
| FR-TXN-02 | Bàn phím kiểu máy tính, cộng trừ nhân chia ngay trong ô số tiền. Lưu cả phép tính đã nhập. | Them | Cũ |
| FR-TXN-03 | Mở màn thêm bằng nút nổi trên điện thoại, nút "Thêm giao dịch" trên web. Mở từ chi tiết ví hoặc chi tiết danh mục thì chọn sẵn ví hoặc danh mục đó, vẫn đổi được. | Home3, GiaoDich | Cũ |
| FR-TXN-04 | "Lưu và thêm tiếp" để ghi nhiều khoản liền nhau. | Them, WebThem | Mới |
| FR-TXN-05 | Danh sách cuộn liên tục, gom theo năm, tháng và ngày. Năm và tháng kèm tổng thu, chi; ngày không có tổng. Chuyển tiền hiện trong danh sách, không có dấu và không cộng vào tổng. Khi lọc có tổng của kết quả. | GiaoDich, WebGiaoDich | Cũ |
| FR-TXN-06 | Tìm theo nội dung, danh mục, ví, loại, số tiền và thời gian, trộn được nhiều ý trong một câu ("cà phê 25k tháng 12"). Không cần gõ dấu hay đúng khoảng trắng, tìm theo âm ("cafe" ra "cà phê"), hiểu "50k", "1.5tr", "hôm qua", "thứ 7", "12/2026". Không có kết quả nào thì tự chấp nhận gõ sai 1, 2 chữ cái. | GiaoDich, WebGiaoDich | Cũ |
| FR-TXN-07 | Lọc kết hợp theo thời gian, loại (chi tiêu, thu nhập, chuyển tiền), ví, danh mục và khoảng tiền. Thời gian mặc định là tất cả, có thể chọn hôm nay, tuần này, tháng này, tháng trước, một tháng, năm nay, năm trước hoặc khoảng ngày. | BoLoc, WebGiaoDich | Đổi |
| FR-TXN-08 | Chi tiết giao dịch sửa trực tiếp, có Lưu, Xóa và Đóng, nút ngày nhanh kèm Ngày gốc. Chuyển tiền có màn sửa riêng. Đóng khi còn thay đổi thì hỏi lại. | ChiTiet, ChiTietChuyen, WebSuaGiaoDich | Đổi |
| FR-TXN-09 | Chọn nhiều khoản để xóa. Trên web đổi được cả danh mục, ví, ngày hàng loạt. Chuyển tiền sửa từng lần. | GiaoDich, WebGiaoDichChon | Cũ |
| FR-TXN-10 | Hoàn tác sau khi lưu hoặc xóa. | ToastLuu, ToastXoa | Mới |

### 5.4. Ví

| Mã | Yêu cầu | Màn hình | Nguồn |
|---|---|---|---|
| FR-WAL-01 | Thêm, sửa, xóa ví: tên, số dư ban đầu, biểu tượng và màu. Xóa phải xác nhận. | FormVi, SuaVi, WebVi | Đổi |
| FR-WAL-02 | Đặt ví mặc định. Đặt ví không tính vào tổng tài sản. | FormVi, SuaVi | Cũ |
| FR-WAL-03 | Danh sách ví kèm số dư và tổng tài sản. | Vi, WebVi | Cũ |
| FR-WAL-04 | Chi tiết ví: số dư, tiền vào, tiền ra trong tháng, lịch sử có bộ lọc. Lịch sử gồm giao dịch, chuyển tiền, sổ nợ và điều chỉnh. | ViChiTiet, WebVi | Đổi |
| FR-WAL-05 | Chuyển tiền giữa hai ví, có ngày, ghi chú và nút đổi chiều. Là một tab của màn Thêm giao dịch. | ChuyenVi, WebChuyenVi | Đổi |
| FR-WAL-06 | Điều chỉnh số dư: nhập số dư thực tế, app tự tính chênh lệch và lưu thành bản ghi riêng. Không sửa số dư ban đầu. | DieuChinhVi, WebDieuChinhVi | Mới |
| FR-WAL-07 | Sửa và xóa được lần chuyển tiền; sửa và xóa được lần điều chỉnh. Số dư tính lại theo. | ViChiTiet, WebVi | Đổi |
| FR-WAL-08 | Ví âm có màu cảnh báo. | Vi, ViChiTiet | Cũ |

### 5.5. Danh mục và hạn mức

| Mã | Yêu cầu | Màn hình | Nguồn |
|---|---|---|---|
| FR-CAT-01 | Thêm, sửa, xóa danh mục thu và chi: tên, biểu tượng và màu. | FormDanhMuc, SuaDanhMuc, WebDanhMuc | Cũ |
| FR-CAT-02 | Đặt hoặc bỏ hạn mức mỗi tháng cho danh mục chi, áp dụng theo BR-13. | FormDanhMuc, SuaDanhMuc, WebSuaDanhMuc | Đổi |
| FR-CAT-03 | Chi tiết danh mục: đã chi, phần trăm hạn mức và số vượt, lịch sử giao dịch, lọc theo ví. | DanhMucChiTiet, WebDanhMuc | Mới |
| FR-CAT-04 | Chọn biểu tượng và màu ngay trong form: 30 biểu tượng riêng cho danh mục, ví, mục tiêu và 27 màu. Form vừa một màn hình điện thoại, không phải kéo. | FormDanhMuc, FormVi, FormMucTieu | Đổi |
| FR-CAT-05 | Kéo thả xếp thứ tự danh mục. Mọi chỗ chọn danh mục theo thứ tự này. | XepDanhMuc, WebDanhMuc | Mới |
| FR-CAT-06 | Tài khoản mới có sẵn danh mục. Chi: Ăn uống, Đi lại, Mua sắm, Hóa đơn, Giải trí, Nhà ở, Sức khỏe. Thu: Lương, Thưởng. | LanDau, QuanLy | Mới |

### 5.6. Thống kê

| Mã | Yêu cầu | Màn hình | Nguồn |
|---|---|---|---|
| FR-STA-01 | Dòng tiền: thu, chi và đường dòng tiền theo tháng, trên một biểu đồ kéo ngang qua mọi tháng. | TKDong, WebThongKe | Cũ |
| FR-STA-02 | Chọn một tháng trên biểu đồ để xem thu, chi và dòng tiền. | TKDong, WebThongKe | Cũ |
| FR-STA-03 | Cơ cấu thu hoặc chi theo danh mục của từng tháng, kèm biểu đồ tròn, tỷ trọng và hạn mức của tháng đó. Vuốt biểu đồ tròn hoặc bấm mũi tên để đổi tháng. Danh mục dưới 4% gộp thành "Khác" trên biểu đồ tròn. | TKDanhMuc, WebThongKe | Đổi |
| FR-STA-04 | Bấm một danh mục để xem tỷ trọng, sửa hạn mức hoặc đi tới chi tiết của nó. | TKDanhMuc | Mới |

### 5.7. Mục tiêu

| Mã | Yêu cầu | Màn hình | Nguồn |
|---|---|---|---|
| FR-GOL-01 | Thêm, sửa, xóa mục tiêu: tên, số tiền cần có, hạn chót (tùy chọn), biểu tượng và màu, ghi chú. | FormMucTieu, WebMucTieu | Cũ |
| FR-GOL-02 | Nạp và rút tiền, có ngày và ghi chú, không chọn ví. | NapTien, WebNapTien | Cũ |
| FR-GOL-03 | Hiện tiến độ, còn thiếu, hạn và số cần để dành mỗi tháng. | MucTieu, MucTieuChiTiet, WebMucTieu | Cũ |
| FR-GOL-04 | Lịch sử nạp rút, xóa được từng lần. | MucTieuChiTiet, WebMucTieu | Cũ |

### 5.8. Định kỳ

| Mã | Yêu cầu | Màn hình | Nguồn |
|---|---|---|---|
| FR-REC-01 | Thêm, sửa, xóa khoản thu hoặc chi định kỳ: tên, số tiền, danh mục, ví. | TaoDinhKy, WebDinhKyForm | Cũ |
| FR-REC-02 | Lặp theo ngày, tuần, tháng, năm, có khoảng cách giữa các lần. Lặp ngày hoặc tuần thì chọn được từng thứ như báo thức, có sẵn "Mỗi ngày", "T2 đến T6", "Cuối tuần". | TaoDinhKy, TaoDinhKyNgay | Cũ |
| FR-REC-03 | Bật và tắt từng khoản ngay trong danh sách. | DinhKy, WebDinhKy | Cũ |
| FR-REC-04 | Server tự tạo giao dịch khi tới ngày và giờ đã đặt (`run_time`, mặc định `00:00`, chọn được cả giờ và phút), kể cả khi không ai mở app. Nội dung luôn là "Định kỳ:" kèm tên khoản, ví dụ "Định kỳ: Tiền nhà"; "Chạy ngay" cũng vậy. | | Đổi |
| FR-REC-05 | "Chạy ngay" để tạo giao dịch lập tức. | TaoDinhKy, WebDinhKyForm | Cũ |
| FR-REC-06 | Hiện lần chạy tới và tổng sắp chi trong 30 ngày. | DinhKy, WebDinhKy | Đổi |
| FR-REC-07 | Soát khoản chi trả đều, tổng mỗi năm, đổi giá, thêm định kỳ hoặc bỏ qua (chi tiết ở [regular-payments.md](regular-payments.md)). | TraDeuDinhKy, TraDeuDanhSach, WebTraDeu | Mới |

### 5.9. Sổ nợ

| Mã | Yêu cầu | Màn hình | Nguồn |
|---|---|---|---|
| FR-DEB-01 | Thêm người chỉ cần tên. Đổi tên và xóa được. Xóa người thì xóa cả lịch sử, phải xác nhận. | SoNo, ThemNguoi, WebSoNo | Đổi |
| FR-DEB-02 | Ghi "Đưa" hoặc "Nhận": số tiền, ví hoặc "Không qua ví", ngày, nội dung. | GhiNo, WebGhiNo | Đổi |
| FR-DEB-03 | Mỗi người một số dư, tự đổi giữa "Cần thu" và "Cần trả" theo lịch sử. | SoNoChiTiet, WebSoNo | Đổi |
| FR-DEB-04 | Hiện tổng "Cần thu" và tổng "Cần trả". | SoNo, WebSoNo | Cũ |
| FR-DEB-05 | Sửa và xóa được từng lần đưa, nhận. | SoNoChiTiet, WebSoNo | Cũ |

### 5.10. Cài đặt, xuất tệp và Ghi nhanh

| Mã | Yêu cầu | Màn hình | Nguồn |
|---|---|---|---|
| FR-SET-01 | Mở Cài đặt từ ảnh đại diện. | Home3, CaiDat | Đổi |
| FR-SET-02 | Chọn giao diện Sáng, Tối hoặc theo hệ thống. Bản đầu chỉ có Sáng. | CaiDat, WebCaiDat | Cũ |
| FR-SET-03 | Chọn tiếng Việt hoặc tiếng Anh. | CaiDat, WebCaiDat | Đổi |
| FR-SET-04 | Chọn tiền tệ hiển thị. Không quy đổi số đã ghi. | CaiDat, WebCaiDat | Cũ |
| FR-SET-05 | Tạo, sửa và xóa khoản Ghi nhanh. Chọn tối đa 5 khoản hiện ở Tổng quan. Mở từ Quản lý hoặc tiêu đề Ghi nhanh. | SuaGhiNhanh, QuanLy, WebDanhMuc | Mới |
| FR-SET-06 | Xuất dữ liệu ra Excel, PDF hoặc CSV theo khoảng thời gian. | XuatDuLieu, WebCaiDat | Cũ |
| FR-SET-07 | Xóa toàn bộ dữ liệu, phải xác nhận. | CaiDat, WebCaiDat | Cũ |
| FR-SET-08 | Màn Giới thiệu có số phiên bản. | GioiThieu, WebCaiDat | Cũ |

### 5.11. Trợ lý AI

Danh sách công cụ, công thức và API nằm ở [ai-assistant-design.md](ai-assistant-design.md).

| Mã | Yêu cầu | Màn hình | Nguồn |
|---|---|---|---|
| FR-AI-01 | Trợ lý AI là nút chính giữa thanh điều hướng, là màn chat riêng, có gợi ý khi mới mở. | TroLy, TroLyTrong, WebTroLy | Cũ |
| FR-AI-02 | Nhận tin bằng chữ hoặc giọng nói, hiểu cách nói tiền thường ngày như "45k", "2 củ". | TroLy, AINoi | Cũ |
| FR-AI-03 | Thêm và sửa mọi loại dữ liệu. Làm ngay và kèm Hoàn tác. | AIGhi, AISo | Đổi |
| FR-AI-04 | Hỏi xác nhận trước khi xóa, điều chỉnh số dư, hoặc sửa hơn 5 bản ghi. | AIHoi | Mới |
| FR-AI-05 | Khớp nhiều đối tượng hoặc không tìm thấy thì hỏi lại, không tự đoán. | AIHoi | Đổi |
| FR-AI-06 | Xem mọi dữ liệu có trên app. Mỗi loại có thẻ riêng, bấm vào mở màn tương ứng. | AIXem, AIXem2 | Đổi |
| FR-AI-07 | So sánh hai kỳ, dự báo chi cuối tháng và số dư, lập kế hoạch mục tiêu. | AIPhanTich, WebTroLyPhanTich | Mới |
| FR-AI-08 | Thử giả định mà không ghi vào dữ liệu, tính toán số học. | AIThu | Mới |
| FR-AI-09 | Chỉ ra khoản lớn bất thường, nghi ghi trùng và khoản nên đặt định kỳ. | AIDeY | Mới |
| FR-AI-10 | Mọi con số trong câu trả lời lấy từ kết quả tính của server. | | Mới |
| FR-AI-11 | Một đoạn chat duy nhất, chung cho điện thoại và web, tìm lại được. AI nhớ 10 lượt hỏi đáp gần nhất, có vạch "AI nhớ từ đây" ở lượt cũ nhất còn nhớ. | TroLy | Đổi |
| FR-AI-12 | Xóa toàn bộ đoạn chat, có hỏi xác nhận, không hoàn tác được. Dữ liệu AI đã ghi vẫn còn. | TroLy, AIDang | Đổi |
| FR-AI-13 | Hiện việc đang làm, cho dừng giữa chừng. Lưu được một phần thì nói rõ phần nào và cho thử lại. | AIDang | Đổi |
| FR-AI-14 | Vòng tròn trên thanh tiêu đề cho biết hạn mức còn lại hôm nay. Bấm vào xem phần trăm và giờ đặt lại. Hết hạn mức thì ô nhập nói rõ khi nào dùng lại được. | AIHanMuc, AIHanMucIt, AIHanMucHet | Mới |
| FR-AI-15 | Quét ảnh hóa đơn trong ô chat, xem và sửa từng món theo danh mục trước khi lưu một lần. Chi tiết ở [receipt-scan.md](receipt-scan.md). | HoaDonThe, HoaDonDuyet, WebHoaDon | Mới |
| FR-AI-16 | Bộ nhớ của AI: lưu, sửa, quên các điều người dùng dặn qua đoạn chat hoặc trong Cài đặt, áp dụng cho mọi lượt sau. Chi tiết ở [ai-memory.md](ai-memory.md). | NhoCaiDat, NhoDanhSach, NhoSua, NhoTrong, NhoLuu, NhoHoi, WebNho | Mới |
| FR-AI-17 | Tư vấn chi tiêu: kiểm tra mua một món được hay chưa nên kèm ngày mua được và ảnh hưởng mục tiêu; đề xuất hạn mức danh mục để dư thêm và đặt một lần kèm Hoàn tác. Chi tiết ở [spending-advice.md](spending-advice.md). | TuVanMua, TuVanDuoc, TuVanLuong, TuVanCat, TuVanGiu, WebTuVan | Mới |

### 5.12. Trạng thái chung

| Mã | Yêu cầu | Màn hình | Nguồn |
|---|---|---|---|
| FR-SYS-01 | Mất mạng thì báo màu đỏ, vẫn xem được số liệu tải lần cuối kèm giờ, không cho ghi. | MatMang, AIMang | Đổi |
| FR-SYS-02 | Lưu thất bại thì giữ nguyên những gì đã nhập và cho thử lại. | LuuLoi | Mới |
| FR-SYS-03 | Có trạng thái đang tải và trạng thái chưa có dữ liệu. | DangTai, LanDau | Cũ |
| FR-SYS-04 | Thông báo ngắn sau mỗi thao tác: nền đen là xong, nền đỏ là lỗi, tự ẩn sau 3 giây. | ThongBao và các tệp Toast | Đổi |

---

## 6. Yêu Cầu Chất Lượng

Các con số dưới đây là **mục tiêu đề xuất**, chưa đo.

| Mã | Yêu cầu | Cách kiểm |
|---|---|---|
| NFR-01 | Người dùng không đọc hay sửa được dữ liệu của người khác, kể cả qua AI. | Test mỗi API và công cụ AI với hai tài khoản |
| NFR-02 | Tiền lưu và tính bằng kiểu thập phân, không dùng số thực. | Unit test cộng dồn nhiều khoản lẻ |
| NFR-03 | Gửi lại một yêu cầu do mạng lỗi không tạo bản ghi trùng. | Gửi hai lần cùng khóa chống lặp |
| NFR-04 | Thao tác đụng nhiều bản ghi thì thành công cả hoặc không gì cả. | Gây lỗi giữa chừng khi chuyển tiền |
| NFR-05 | API đọc trả lời dưới 300 ms ở mức P95 với 10,000 giao dịch mỗi người, không tính AI. | Đo trên dữ liệu mẫu |
| NFR-06 | AI lỗi hoặc tắt thì các chức năng khác vẫn chạy. | Tắt module AI rồi chạy bộ test chính |
| NFR-07 | Khóa bí mật chỉ nằm ở server, không có trong app, mã nguồn hay log. | Quét mã nguồn, gói cài đặt và log |
| NFR-08 | Log có cấu trúc, không ghi số tiền, nội dung giao dịch hay tin nhắn. | Xem log của các luồng chính |
| NFR-09 | Chữ tương phản ít nhất 4,5:1, vùng chạm ít nhất 44 px, số tiền dài không vỡ bố cục. | Kiểm trên màn 360 px và số 10 chữ số |
| NFR-10 | Dữ liệu server được sao lưu hằng ngày và đã thử khôi phục. | Khôi phục vào môi trường riêng |
| NFR-11 | Luật nghiệp vụ và công thức có unit test với số cố định. | Chạy test trong CI |
| NFR-12 | Phục vụ được 100 người dùng cùng lúc trên một bản server, vẫn đạt NFR-05. | Thử tải API với 100 người dùng, AI giả |

---

## 7. Ràng Buộc

- Backend viết bằng Go, cơ sở dữ liệu PostgreSQL.
- Monorepo: `apps/`, `packages/`, `deploy/`, `docs/`.
- Triển khai bằng Docker.
- Nút bấm và AI gọi chung một lớp nghiệp vụ. Nghiệp vụ không phụ thuộc module AI.
