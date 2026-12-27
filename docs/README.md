# Tài liệu Simo

| Tài liệu | Nội dung |
|---|---|
| [srs.md](srs.md) | Yêu cầu phần mềm: phạm vi, luật nghiệp vụ, chức năng, chất lượng |
| [receipt-scan.md](receipt-scan.md) | Đặc tả quét hóa đơn bằng Trợ lý AI. Chưa làm |
| [receipt-scan-plan.md](receipt-scan-plan.md) | Plan triển khai quét hóa đơn |
| [ai-memory.md](ai-memory.md) | Đặc tả bộ nhớ của AI. Chưa làm |
| [ai-memory-plan.md](ai-memory-plan.md) | Plan triển khai bộ nhớ, kèm bộ câu hỏi chấm điểm AI |
| [spending-advice.md](spending-advice.md) | Đặc tả tư vấn chi tiêu. Chưa làm |
| [spending-advice-plan.md](spending-advice-plan.md) | Plan triển khai tư vấn chi tiêu |
| [architecture.md](architecture.md) | Kiến trúc: ba app, công nghệ, luồng chính, bảo mật, triển khai |
| [database](database/README.md) | ERD và cách lưu dữ liệu, kèm [schema.sql](database/schema.sql) |
| [api.md](api.md) | API cho mobile và web |
| [ai-assistant-design.md](ai-assistant-design.md) | Thiết kế module Trợ lý AI |
| [design/canvas](design/canvas/index.html) | Bản vẽ 112 màn hình điện thoại và web |
| [deploy.md](deploy.md) | Triển khai lên k3s, phát hành, sao lưu |
| [adr](adr/README.md) | Quyết định kiến trúc |

## Xem bản vẽ

Mở `design/canvas/index.html` bằng trình duyệt để xem tất cả, hoặc mở từng tệp `.dc.html`. Nút trong bản vẽ bấm thử được. Cần mạng để tải đúng phông chữ.

- `*.dc.html`: mỗi tệp một màn hình
- `canvas.json`: tên và vị trí các màn hình trên canvas
- `support.js`: thư viện để các màn hình chạy được, không sửa

Đây là bản xuất ngày 25/12/2026, thêm 3 màn hạn mức AI, 12 màn quét hóa đơn, 7 màn bộ nhớ và 6 màn tư vấn chi tiêu ngày 27/12/2026. Bản gốc vẫn nằm trên canvas, sửa ở đó thì phải xuất lại.
