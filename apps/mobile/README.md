# App điện thoại Simo

Flutter, không lưu dữ liệu gốc: mọi con số lấy từ server, máy chỉ giữ bản đọc tạm để xem khi mất mạng.

| `--dart-define` | Mặc định | Ý nghĩa |
|---|---|---|
| `API_URL` | `http://10.0.2.2:8080` | Địa chỉ server |
| `GOOGLE_SERVER_CLIENT_ID` | trống | Client ID Google loại web, để server kiểm được token |
| `DEV_LOGIN` | `false` | Hiện ô đăng nhập bằng email, chỉ dùng với server phát triển |

Đăng nhập Google cần một client ID loại Android trong Google Cloud cho gói `com.simolab.simo.online` với SHA-1 của khóa ký.

Ký bản phát hành: tạo `android/key.properties` với `storeFile`, `storePassword`, `keyAlias`, `keyPassword`. Tệp này không được commit.
