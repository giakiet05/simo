# 0004: Triển khai lên k3s bằng GitOps

- **Trạng thái**: Đã chốt
- **Ngày**: 2026-12-26

## Bối cảnh

Các dự án khác đã chuyển từ Coolify sang cụm k3s do ArgoCD quản lý, cấu hình nằm ở repo `giakiet05/k3s-infra`. `ci-templates` đã có sẵn chế độ `deploy: gitops`. Cụm có một PostgreSQL 17 dùng chung, còn schema của Simo cần `uuidv7()` của PostgreSQL 18.

## Phương án

1. Tiếp tục dùng Coolify.
2. GitOps: gắn tag `v*` thì CI ghi tag image vào `k3s-infra`, ArgoCD tự triển khai.
3. CI gọi thẳng `kubectl`.

Về database: (a) nâng PostgreSQL dùng chung lên 18, (b) chạy một PostgreSQL 18 riêng, (c) dùng PostgreSQL 17 chung và tự tạo `uuidv7()` trong migration.

## Quyết định

Phương án 2 và (c). GitHub không cần quyền vào cụm, và `kubectl` từ ngoài sẽ bị ArgoCD hoàn nguyên. `uuidv7()` là thứ duy nhất Simo cần từ bản 18, viết lại chỉ vài dòng SQL. Vậy không phải nâng cấp hay trông thêm một PostgreSQL. Test chạy trên bản 17 như prod.

Namespace là `simo`, thay thẳng app cũ. Database cũ đổi tên thành `simo_old` và giữ lại tới khi chuyển xong dữ liệu. Simo có user riêng, không dùng quyền quản trị.

## Hệ quả

- Mỗi bản phát hành là một commit trong `k3s-infra`, quay lại bản cũ bằng `git revert`. Migration database không tự lùi theo.
- CI báo xong khi đã đẩy commit, chưa chắc pod đã chạy. Xem kết quả trong ArgoCD.
- Bản mới lên thì server dừng vài giây, vì chỉ được chạy một bản cùng lúc.
- `simo.giakiet.io.vn` cho web và API của web, `simo-api.giakiet.io.vn` cho app điện thoại. Từ 2026-12-27 cả hai mở công khai qua proxy của Cloudflare, tường lửa của máy chỉ nhận IP của Cloudflare. Trước đó chỉ thiết bị trong Tailscale vào được.
- CronJob sao lưu nằm ở `homeserver`, khác máy với database.
- Chung PostgreSQL nên sự cố hay lần nâng cấp của nó ảnh hưởng cả Simo.
- `web` và `server` chạy trên máy arm64 của database. Đặt ở `homeserver` thì mỗi truy vấn mất khoảng 100 ms đường truyền. Vì vậy CI build image cho cả amd64 và arm64.
