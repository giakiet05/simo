# 0001: Chuyển từ offline-first sang client-server

- **Trạng thái**: Đã chốt
- **Ngày**: 2026-12-25

## Bối cảnh

App cũ lưu dữ liệu ở cả điện thoại, trình duyệt và server, rồi đồng bộ hai chiều. Mỗi tính năng mới phải viết luật ở nhiều nơi và xử lý xung đột. AI chạy trong app nên dính chặt vào từng màn hình.

## Phương án

1. Giữ offline-first, tiếp tục sửa phần đồng bộ.
2. Client-server, có hàng chờ ghi khi mất mạng.
3. Client-server, mất mạng thì chỉ xem.

## Quyết định

Chọn phương án 3. PostgreSQL ở server là nguồn dữ liệu duy nhất. Monorepo gồm `apps/server`, `apps/web`, `apps/mobile`.

## Hệ quả

- Luật nghiệp vụ viết một lần, app và AI dùng chung.
- Bỏ được phần đồng bộ và xử lý xung đột.
- Không ghi được khi mất mạng, và bắt buộc đăng nhập.
- Server hỏng thì không ghi được gì, nên sao lưu trở thành bắt buộc.
