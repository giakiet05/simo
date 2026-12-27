# Kiến Trúc Simo

- **Trạng thái**: Đã làm, khớp với code
- **Ngày**: 2026-12-25
- **Liên quan**: [srs.md](srs.md), [api.md](api.md), [database](database/README.md), [ai-assistant-design.md](ai-assistant-design.md)

---

## 1. Tổng Quan

Simo là monorepo có ba app: **mobile**, **web** và **server**. Server giữ toàn bộ dữ liệu và luật nghiệp vụ. Mobile và web chỉ hiển thị và gửi yêu cầu.

```mermaid
flowchart LR
    User[Người dùng] --> Mobile[App mobile: Flutter]
    User --> Web[App web: React]
    Mobile -->|HTTPS, SSE| Server[Server: Go]
    Web -->|HTTPS, SSE| Server
    Server --> DB[(PostgreSQL)]
    Mobile --> Google[Đăng nhập Google]
    Web --> Google
    Server -->|Kiểm tra token| Google
    Server --> LLM[Nhà cung cấp AI]
```

Điều quyết định thiết kế:

- Một người dùng chính, dữ liệu nhỏ, nhưng phải chịu được 100 người dùng cùng lúc. Ưu tiên đơn giản, chưa cần microservice, cache hay hàng đợi.
- Số liệu phải đúng và giống nhau ở mọi nơi.
- AI hỏng thì phần còn lại vẫn dùng được.

---

## 2. Công Nghệ

Giữ công nghệ của app cũ, bỏ những gì chỉ phục vụ offline.

| Phần | Dùng | Bỏ so với app cũ |
|---|---|---|
| Server | Go, Gin, `pgx`, `slog` | `net/http` ServeMux, API đồng bộ, JWT |
| Database | PostgreSQL 17 trở lên | |
| Web | React 19, TypeScript, Vite, TanStack Query, Tailwind 4 | IndexedDB, dữ liệu cục bộ |
| Mobile | Flutter, Riverpod, `http`, `speech_to_text`, `google_sign_in` | `sqflite`, quảng cáo, `.env` đóng trong app, gọi AI trực tiếp |
| Triển khai | k3s, ArgoCD, GHCR, `giakiet05/ci-templates`; Docker Compose trên máy phát triển | |

### 2.1. Thư viện

| Việc | Thư viện | Vì sao cần |
|---|---|---|
| Truy cập database | `pgx` | [ADR 0003](adr/0003-pgx-plain-sql.md) |
| Xuất Excel | `excelize` | Thư viện chuẩn của Go không ghi được `.xlsx` |
| Xuất PDF | `codeberg.org/go-pdf/fpdf` | Nhúng được font tiếng Việt, không cần chương trình ngoài |
| Test server | `testify` | |
| Chuyển trang, biểu tượng nét, đăng nhập trên web | `react-router`, `lucide-react`, `@react-oauth/google` | |
| Phông chữ web | `@fontsource/be-vietnam-pro` | Không tải phông từ bên thứ ba |
| Test web | `vitest` | |
| Lưu phiên trên mobile | `flutter_secure_storage` | App cũ lưu token dạng chữ thường |
| Bản đọc tạm, chia sẻ tệp xuất trên mobile | `shared_preferences`, `share_plus` | |

Biểu đồ, bàn phím số và công thức tự viết, không dùng thư viện. Gọi AI bằng HTTP thường, không có SDK hay framework agent.

---|---|---|
| Xuất Excel ở server | `excelize` | Thư viện chuẩn của Go không ghi được `.xlsx` |
| Xuất PDF ở server | Chọn sau khi thử font tiếng Việt | Thư viện chuẩn không có |
| Chuyển trang trên web | `react-router` | Mỗi màn cần một đường dẫn riêng |
| Lưu phiên đăng nhập trên mobile | `flutter_secure_storage` | App cũ lưu token dạng chữ thường |

---

## 3. Cấu Trúc Monorepo

```text
apps/
  server/
    cmd/server/        Chạy API
    cmd/import-legacy/ Chuyển dữ liệu app cũ, chạy một lần
    internal/          Các module, xem mục 5
    migrations/        SQL theo thứ tự
  web/
    src/api/           Gọi API, cập nhật trực tiếp, stream
    src/features/      Mỗi tính năng một thư mục
    src/ui/            Thành phần dùng chung
    src/lib/           Định dạng tiền và ngày, công thức, chữ
    nginx/             Cấu hình phục vụ web và chuyển /api
  mobile/
    lib/core/          Gọi API, phiên, bản đọc tạm, định dạng
    lib/features/      Mỗi tính năng một thư mục
    lib/ui/            Thành phần dùng chung
packages/shared/       Biểu tượng, bảng màu, chữ hai ngôn ngữ, phông chữ
deploy/                Compose, biến môi trường mẫu, sao lưu
docs/                  Tài liệu
```

Web và mobile chia thư mục theo cùng tên tính năng: `overview`, `transactions`, `wallets`, `categories`, `stats`, `goals`, `recurring`, `debts`, `assistant`, `settings`.

---

## 4. Trách Nhiệm Từng App

| | Server | Web, mobile |
|---|---|---|
| Tính số dư, tổng, dự báo | Có | Không, chỉ hiện số server trả |
| Kiểm tra dữ liệu | Quyết định cuối cùng | Báo lỗi sớm cho người dùng |
| Bàn phím máy tính trong ô số tiền | Nhận kết quả và phép tính | Tính trên máy |
| Lưu dữ liệu | PostgreSQL | Bản đọc tạm để xem khi mất mạng |
| Khóa AI | Có | Không |

**Khi mất mạng:** app hiện bản đọc tạm kèm giờ tải cuối, khóa mọi nút ghi. Không có hàng chờ ghi, nên không có xung đột đồng bộ.

---

## 5. Bên Trong Server

Server là **modular monolith**: một chương trình, chia thư mục theo nghiệp vụ như `apps/server` của thesis. Mỗi module có `service.go` giữ luật và SQL, `handler.go` nối vào HTTP.

```text
internal/
  app/          Khởi tạo và nối các module
  httpserver/   Gin router, middleware, định dạng trả lời, mã lỗi
  postgres/     Kết nối, transaction, migration
  account/      Đăng nhập, phiên, cài đặt
  wallet/       Ví, chuyển tiền, điều chỉnh số dư
  category/     Danh mục, thứ tự, hạn mức
  transaction/  Giao dịch, Ghi nhanh
  recurring/    Khoản định kỳ và bộ chạy theo lịch
  debt/         Sổ nợ
  goal/         Mục tiêu
  analytics/    Tổng quan, thống kê, dự báo. Chỉ đọc
  export/       Xuất tệp
  legacy/       Chuyển dữ liệu app cũ, chỉ `cmd/import-legacy` dùng
  undo/         Lưu thay đổi và hoàn tác
  events/       Báo thay đổi qua SSE
  ai/           Trợ lý AI
```

```mermaid
flowchart TD
    HTTP[HTTP handler] --> Core
    HTTP --> AI[ai]
    AI -->|gọi service| Core
    subgraph Core [Nghiệp vụ]
        W[wallet] ~~~ C[category] ~~~ T[transaction] ~~~ R[recurring] ~~~ D[debt] ~~~ G[goal] ~~~ A[analytics]
    end
    Core --> Undo[undo]
    Core --> Events[events]
    Core --> PG[(PostgreSQL)]
    AI --> PG
```

Quy tắc phụ thuộc:

- `ai` gọi service của module khác, không đọc hay ghi bảng của chúng. Mọi thay đổi dữ liệu tiền đi qua đúng service mà app dùng, và service không cần biết ai đang gọi.
- Không module nào được import `ai`, trừ `app` là nơi nối các module. Một test trong `internal/app` kiểm luật này nên CI chặn được.
- Tắt AI thì server vẫn khởi động và chạy đủ các tính năng khác.
- Module nghiệp vụ gọi nhau qua interface do bên gọi khai báo.
- `analytics` đọc qua các view, không ghi.
- Chỉ handler được dùng `gin.Context`. Service nhận `context.Context` và kiểu dữ liệu thường, để `ai` và bộ chạy định kỳ gọi được cùng hàm.

### 5.1. Cách ly AI

Nằm chung một chương trình thì cách ly được phần lớn lỗi, không phải tất cả:

| Sự cố | Cùng chương trình | Tách container riêng |
|---|---|---|
| Nhà cung cấp AI chết hoặc chậm | Không ảnh hưởng, có giới hạn thời gian | Không ảnh hưởng |
| Panic trong yêu cầu AI | Bắt lại được, chỉ hỏng yêu cầu đó. Goroutine riêng phải tự bắt | Không ảnh hưởng |
| AI dùng hết kết nối database | Giới hạn số lượt AI chạy cùng lúc | Giới hạn riêng |
| AI làm tràn bộ nhớ | **Sập cả server** | Chỉ sập phần AI |
| Độ phức tạp | Một container | Thêm container, cấu hình, triển khai |

Đã chốt: chạy chung một chương trình, agent viết bằng Go. Server có công tắc tắt AI, giới hạn thời gian 60 giây và số lượt chạy cùng lúc. Vì `ai` không bị module nào phụ thuộc, sau này tách ra được.

### 5.2. Chịu tải

Mục tiêu là 100 người dùng cùng lúc trên một bản server. Kết quả đo phần database: [database](database/README.md), mục 6.1.

- Kết nối database dùng chung một pool khoảng 20 kết nối.
- `ai` không giữ kết nối hay transaction trong lúc chờ model trả lời.
- Số lượt AI chạy cùng lúc có giới hạn cấu hình được. Quá giới hạn thì chờ ngắn, sau đó báo bận.
- Mỗi người dùng có giới hạn số yêu cầu và số tin AI mỗi phút.

---

## 6. Luồng Chính

### 6.1. Ghi một giao dịch

```mermaid
sequenceDiagram
    participant M as Mobile
    participant S as Server
    participant D as PostgreSQL
    participant W as Web đang mở
    M->>S: POST /transactions (id do app tạo)
    S->>S: Kiểm tra dữ liệu
    S->>D: Một transaction: ghi giao dịch và change_set
    D-->>S: Xong
    S-->>M: Giao dịch và undo_id
    S-->>W: SSE: transactions đã đổi
    W->>S: Tải lại phần liên quan
```

Mạng lỗi thì app gửi lại cùng `id`. Server thấy đã có và trả lại giao dịch cũ.

### 6.2. Khoản định kỳ

Server kiểm tra mỗi 5 phút. Khoản nào tới ngày theo múi giờ của người dùng thì tạo giao dịch và dời lịch trong cùng một transaction. Server tắt vài ngày rồi bật lại thì chạy bù đủ các lần.

### 6.3. Trợ lý AI

```mermaid
sequenceDiagram
    participant U as App
    participant A as Module AI
    participant L as Nhà cung cấp AI
    participant N as Nghiệp vụ
    U->>A: Gửi tin
    loop Tối đa 8 vòng
        A->>L: Bối cảnh và danh sách công cụ
        L-->>A: Chọn công cụ
        alt Xem, tính, ghi
            A->>N: Gọi service
            N-->>A: Kết quả thật
        else Xóa, điều chỉnh, sửa hàng loạt
            A-->>U: Thẻ xác nhận, chưa làm gì
        end
    end
    A-->>U: Câu trả lời và thẻ, dạng stream
```

---

## 7. Đăng Nhập Và Bảo Mật

- App lấy token từ Google, server kiểm tra rồi tạo **phiên** với mã ngẫu nhiên. Database chỉ lưu mã băm.
- Web nhận phiên qua cookie `HttpOnly`, `Secure`, `SameSite=Lax`, và server kiểm tra `Origin` khi ghi. Mobile gửi phiên qua `Authorization: Bearer`.
- Khác app cũ dùng JWT: đăng xuất là phiên hết hiệu lực ngay.
- Web và API chung một tên miền: Traefik (trên k3s) hoặc nginx của web (với Compose) chuyển `/api` sang server. Không cần CORS.
- `user_id` luôn lấy từ phiên, không bao giờ từ nội dung yêu cầu hay từ AI. Database chặn thêm một lớp bằng khóa ngoại.
- Khóa bí mật nằm trong biến môi trường của server.

---

## 8. Triển Khai

```mermaid
flowchart LR
    Net[Internet] --> CDN[Cloudflare] --> Proxy[Traefik]
    Proxy -->|simo.giakiet.io.vn| Web[web: nginx và tệp tĩnh]
    Proxy -->|simo.giakiet.io.vn/api và simo-api.giakiet.io.vn| Server[server]
    Server --> PG[(PostgreSQL chung)]
    Backup[Sao lưu hằng ngày] --> PG
```

- Hai container `web` và `server` trong namespace `simo`, dùng database `simo` trên PostgreSQL 17 chung của cụm. `uuidv7()` chỉ có từ bản 18 nên migration đầu tiên tự tạo khi thiếu. Chỉ chạy **một** bản `server`, vì SSE và bộ chạy định kỳ giả định như vậy.
- Migration chạy khi server khởi động, trước khi nhận yêu cầu.
- CI theo [ci-templates](https://github.com/giakiet05/ci-templates): PR thì lint, test, build. Vào `main` thì build, quét lỗ hổng, đẩy lên GHCR. Gắn tag `v*` thì CI ghi tag mới vào `giakiet05/k3s-infra`, ArgoCD triển khai, và workflow `mobile` build APK. Lý do ở [ADR 0004](adr/0004-gitops-k3s.md), các bước ở [deploy.md](deploy.md).
- CronJob sao lưu 2:30 mỗi đêm, giữ 30 ngày, nằm ở `homeserver`, khác máy với database. `deploy/restore.sh` khôi phục vào database trống, nên thử định kỳ.

| Tệp trong `deploy/` | Dùng khi |
|---|---|
| `compose.yaml` | Danh sách image cho CI, và phần gốc của `make up` |
| `compose.build.yaml` | Cách build image, cho CI và máy phát triển |
| `compose.local.yaml` | Chạy cả hệ thống trên một máy, có PostgreSQL và đăng nhập giả |

---

## 9. Kiểm Thử

| Tầng | Cách kiểm |
|---|---|
| Công thức, luật nghiệp vụ | Unit test với số cố định |
| Truy vấn, ràng buộc, quyền dữ liệu | Integration test với PostgreSQL thật trong Docker, hai tài khoản |
| API | Test handler theo [api.md](api.md) |
| Web, mobile | Test logic và thành phần, dùng API giả |
| AI | Theo [ai-assistant-design.md](ai-assistant-design.md), mục 9 |
| Không có AI | Chạy server với AI tắt: các API khác vẫn đúng, API AI trả `AI_UNAVAILABLE` |

---

## 10. Quyết Định Kiến Trúc

| ADR | Trạng thái |
|---|---|
| [0001: Chuyển sang client-server](adr/0001-client-server.md) | Đã chốt |
| [0002: Server là modular monolith](adr/0002-modular-monolith.md) | Đã chốt |
| [0003: Dùng pgx và SQL viết tay](adr/0003-pgx-plain-sql.md) | Đã chốt |
| [0004: Triển khai lên k3s bằng GitOps](adr/0004-gitops-k3s.md) | Đã chốt |
