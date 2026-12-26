# Simo Online

Ứng dụng quản lý chi tiêu cá nhân trên điện thoại và web, bản client-server viết lại từ Simo.

## Chạy trên máy

Cần Docker. Lệnh này dựng PostgreSQL, server và web:

```bash
make up
```

Mở http://localhost:3100, nhập email bất kỳ ở "Đăng nhập thử". Dữ liệu còn lại sau `make down`.

Trợ lý AI tắt cho tới khi điền `AI_API_KEY` và `AI_MODEL` trong `deploy/.env`.

## Phát triển

| Việc | Lệnh |
|---|---|
| Server | Chép `apps/server/.env.example` thành `.env`, rồi `make -C apps/server run` |
| Web | Chép `apps/web/.env.example` thành `.env.local`, rồi `npm install` và `npm run dev` trong `apps/web` |
| App điện thoại | `flutter run --dart-define=DEV_LOGIN=true` trong `apps/mobile` |
| Kiểm tra tất cả | `make lint test` |
| Build APK | `make apk API_URL=https://...` |

App điện thoại mặc định gọi `http://10.0.2.2:8080`, địa chỉ máy tính nhìn từ emulator Android. Với điện thoại thật, đặt `SERVER_BIND=0.0.0.0:8080` trong `deploy/.env` và thêm `--dart-define=API_URL=http://<IP máy tính>:8080`.

## Cấu trúc thư mục

```text
apps/
  server/     Backend Go: nghiệp vụ, API, phân tích, module AI
  web/        Ứng dụng web
  mobile/     Ứng dụng điện thoại
packages/     Phần dùng chung giữa các app
deploy/       Compose, cấu hình và sao lưu
docs/         Yêu cầu, thiết kế và quyết định kiến trúc
```

Tài liệu bắt đầu từ [docs/README.md](docs/README.md).
