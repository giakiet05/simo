# Triển Khai Lên k3s

Gắn tag `v*` trên `main` là phát hành: CI đổi tag image trong `giakiet05/k3s-infra`, ArgoCD triển khai. Lý do ở [ADR 0004](adr/0004-gitops-k3s.md).

## Lần đầu

1. **Google Cloud**: thêm `https://simo-online.giakiet.io.vn` vào *Authorized JavaScript origins* của client ID web.
2. **GitHub, repo `simo`**:
   - Secret `GITOPS_TOKEN`: fine-grained token, chỉ repo `k3s-infra`, quyền *Contents: Read and write*.
   - Variable `API_URL` = `https://simo-online.giakiet.io.vn` và `GOOGLE_SERVER_CLIENT_ID` = client ID web, cho APK.
   - Secret `ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`. Thiếu thì APK ký bằng khóa tạm, không cập nhật đè được.
3. **Secret trong cụm**: tạo tệp `simo-online.env` ngoài repo, gồm `POSTGRES_PASSWORD` (chỉ chữ và số, ví dụ từ `openssl rand -hex 24`, vì nó nằm trong địa chỉ database) và `AI_API_KEY` nếu dùng trợ lý.

   ```bash
   kubectl create namespace simo-online
   kubectl -n simo-online create secret generic simo-online-secret --from-env-file=simo-online.env
   ```

   Cần thêm `ghcr-secret` để kéo image, giống namespace `simo`: `kubectl -n simo-online create secret docker-registry ghcr-secret --docker-server=ghcr.io ...` với token chỉ có `read:packages`.
4. **Manifest**: chép `deploy/k3s/apps/simo-online` và `deploy/k3s/argocd-apps/simo-online.yaml` sang đúng chỗ trong `k3s-infra`, rồi đẩy lên. Từ đó `k3s-infra` là bản đúng, xóa `deploy/k3s` ở repo này.
5. **Phát hành**: đẩy `main`, chờ pipeline xanh, gắn tag `v0.1.0`. Trước lúc này pod báo `ImagePullBackOff` là bình thường.

Làm bước 4 trước bước 5: CI báo lỗi nếu `apps/simo-online` chưa có trong `k3s-infra`.

## Những lần sau

```bash
git tag v0.1.1
git push origin v0.1.1
```

Thêm biến môi trường mới thì sửa cả `deploy/compose.yaml` lẫn `apps/simo-online/server.yaml` trong `k3s-infra`.

## Sao lưu

CronJob `postgres-backup` chạy 2:30 mỗi đêm. Chạy thử:

```bash
kubectl -n simo-online create job --from=cronjob/postgres-backup backup-thu
```

Bản sao nằm cùng máy với database, cần chép định kỳ sang máy khác. Khôi phục bằng `deploy/restore.sh` vào database trống.
