# 0003: Dùng pgx và SQL viết tay, không dùng GORM

- **Trạng thái**: Đã chốt
- **Ngày**: 2026-12-25

## Bối cảnh

Luật tiền nằm một phần trong database: khóa ngoại kèm `user_id`, view tính số dư, ràng buộc chống tạo trùng. Hoàn tác lưu ảnh chụp trước và sau của từng dòng. Thống kê và dự báo cần câu truy vấn dài.

## Phương án

1. **pgx, SQL viết tay.** Thấy đúng câu lệnh chạy, dùng được mọi tính năng của PostgreSQL. Phải tự viết câu thêm, sửa.
2. **GORM.** Viết thao tác đơn giản nhanh hơn. View, khóa ngoại nhiều cột, `LATERAL`, khóa dòng vẫn phải viết SQL thô, và dễ sinh truy vấn thừa mà không thấy.
3. **sqlc.** An toàn kiểu, nhưng thêm bước sinh mã và khó với bộ lọc động của màn Giao dịch.

## Quyết định

Chọn phương án 1. Vài hàm đọc dòng vào struct nằm ở `internal/postgres`, không có lớp repository riêng cho từng bảng.

## Hệ quả

- Service giữ SQL của mình, nên test chạy với PostgreSQL thật thay vì giả lập database.
- Đổi sang database khác sẽ phải viết lại truy vấn. Chấp nhận, vì không có kế hoạch đổi.
