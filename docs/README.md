# Tài liệu Simo Online

| Tài liệu | Nội dung |
|---|---|
| [srs.md](srs.md) | Yêu cầu phần mềm: phạm vi, luật nghiệp vụ, chức năng, chất lượng |
| [architecture.md](architecture.md) | Kiến trúc: ba app, công nghệ, luồng chính, bảo mật, triển khai |
| [database](database/README.md) | ERD và cách lưu dữ liệu, kèm [schema.sql](database/schema.sql) |
| [api.md](api.md) | API cho mobile và web |
| [ai-assistant-design.md](ai-assistant-design.md) | Thiết kế module Trợ lý AI |
| [design/canvas](design/canvas/index.html) | Bản vẽ 82 màn hình điện thoại và web |
| [deploy.md](deploy.md) | Triển khai lên k3s, phát hành, sao lưu |
| [adr](adr/README.md) | Quyết định kiến trúc |

## Xem bản vẽ

Mở `design/canvas/index.html` bằng trình duyệt để xem tất cả, hoặc mở từng tệp `.dc.html`. Nút trong bản vẽ bấm thử được. Cần mạng để tải đúng phông chữ.

- `*.dc.html`: mỗi tệp một màn hình
- `canvas.json`: tên và vị trí các màn hình trên canvas
- `support.js`: thư viện để các màn hình chạy được, không sửa

Đây là bản xuất ngày 25/12/2026. Bản gốc vẫn nằm trên canvas, sửa ở đó thì phải xuất lại.
