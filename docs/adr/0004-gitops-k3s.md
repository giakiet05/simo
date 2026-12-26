# 0004: Triển khai lên k3s bằng GitOps

- **Trạng thái**: Đã chốt
- **Ngày**: 2026-12-26

## Bối cảnh

Các dự án khác đã chuyển từ Coolify sang cụm k3s do ArgoCD quản lý, cấu hình nằm ở repo `giakiet05/k3s-infra`. `ci-templates` đã có sẵn chế độ `deploy: gitops`. Cụm có một PostgreSQL 17 dùng chung, còn schema của Simo Online cần `uuidv7()` của PostgreSQL 18.

## Phương án

1. Tiếp tục dùng Coolify.
2. GitOps: gắn tag `v*` thì CI ghi tag image vào `k3s-infra`, ArgoCD tự triển khai.
3. CI gọi thẳng `kubectl`.

Về database: (a) nâng PostgreSQL dùng chung lên 18, (b) chạy một PostgreSQL 18 riêng.

## Quyết định

Phương án 2 và (b). GitHub không cần quyền vào cụm, và `kubectl` từ ngoài sẽ bị ArgoCD hoàn nguyên. Nâng database dùng chung ảnh hưởng dự án khác, còn một PostgreSQL riêng chỉ tốn thêm khoảng 128 MB bộ nhớ.

Namespace là `simo-online`, tách khỏi `simo` của app cũ để hai bản chạy song song tới khi chuyển xong dữ liệu.

## Hệ quả

- Mỗi bản phát hành là một commit trong `k3s-infra`, quay lại bản cũ bằng `git revert`. Migration database không tự lùi theo.
- CI báo xong khi đã đẩy commit, chưa chắc pod đã chạy. Xem kết quả trong ArgoCD.
- Bản mới lên thì server dừng vài giây, vì chỉ được chạy một bản cùng lúc.
- Tên miền `*.giakiet.io.vn` trỏ vào địa chỉ Tailscale, nên chỉ thiết bị trong Tailscale vào được.
- Tự lo sao lưu database, gồm cả việc chép ra máy khác.
