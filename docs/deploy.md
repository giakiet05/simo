# Triển Khai Lên k3s

Gắn tag `v*` trên `main` là phát hành: CI đổi tag image trong `giakiet05/k3s-infra`, ArgoCD triển khai. Lý do ở [ADR 0004](adr/0004-gitops-k3s.md).

| Địa chỉ | Dùng cho |
|---|---|
| `https://simo.giakiet.io.vn` | Web, API của web ở `/api` |
| `https://simo-api.giakiet.io.vn` | App điện thoại |

Cả hai mở công khai qua proxy của Cloudflare. Biến `ALLOWED_EMAILS` của server giữ danh sách email được đăng nhập, cách nhau bằng dấu phẩy; để trống là ai có tài khoản Google cũng vào được. Người bị bỏ khỏi danh sách mất quyền ngay, kể cả đang đăng nhập. Manifest nằm ở `apps/simo` của `k3s-infra`.

Tường lửa của Oracle chỉ cho [dải IP của Cloudflare](https://www.cloudflare.com/ips-v4) vào cổng 80 và 443. Đừng mở lại cho mọi IP: các trang nội bộ như ArgoCD sẽ lộ ra, và người lạ giả được địa chỉ trong `CF-Connecting-IP`, thứ server dùng để giới hạn số lần đăng nhập.

## Phát hành

```bash
git tag v0.1.0
git push origin v0.1.0
```

Cần có trong repo `simo`:

- Secret `GITOPS_TOKEN`: fine-grained token, chỉ repo `k3s-infra`, quyền *Contents: Read and write*. Thiếu nó thì sửa tay tag image trong `k3s-infra`.
- Variable `API_URL` = `https://simo-api.giakiet.io.vn` và `GOOGLE_SERVER_CLIENT_ID` = client ID web, cho APK.
- Secret `ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`. Thiếu thì APK ký bằng khóa tạm, không cập nhật đè được.

Thêm biến môi trường mới thì sửa cả `deploy/compose.yaml` lẫn `apps/simo/server.yaml` trong `k3s-infra`.

## Dựng lại từ đầu

1. **Google Cloud**: client ID web có `https://simo.giakiet.io.vn` trong *Authorized JavaScript origins*. Client ID Android cho gói `com.simolab.simo` với SHA-1 của khóa ký.
2. **Database**: trong PostgreSQL chung (`postgres` ở namespace `infra`), tạo user `simo` và database `simo` thuộc user đó. Mật khẩu chỉ gồm chữ và số, ví dụ từ `openssl rand -hex 24`, vì nó nằm trong địa chỉ database.
3. **Secret**: `simo-server-secret` trong namespace `simo`, gồm `POSTGRES_PASSWORD`, và `AI_API_KEY` nếu dùng trợ lý.
4. **Manifest**: ArgoCD tự áp dụng `apps/simo`. Migration chạy khi server khởi động.
5. **Cloudflare**: bản ghi A của `simo` và `simo-api` trỏ vào IP public của máy, bật proxy. SSL/TLS để *Full (strict)*.
6. **Google Auth Platform**: *Audience* phải là *In production*. Đang *Testing* thì chỉ người trong danh sách thử mới đăng nhập được.

## Sao lưu

CronJob `simo-backup` chạy 2:30 mỗi đêm, giữ 30 ngày, ở `homeserver`. Chạy thử:

```bash
kubectl -n simo create job --from=cronjob/simo-backup backup-thu
```

Khôi phục bằng `deploy/restore.sh` vào database trống.

## Chuyển dữ liệu app cũ

Đăng nhập app mới một lần, chưa tạo ví, rồi chạy với tệp sao lưu JSON của app cũ. Không có `-commit` thì chỉ chạy thử:

```bash
cd apps/server
DATABASE_URL=... go run ./cmd/import-legacy -file simo_backup.json -email me@example.com
```
