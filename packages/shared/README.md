# Dùng chung cho web và mobile

| Tệp | Nội dung |
|---|---|
| `icons.json` | Bộ biểu tượng hai tông, 27 màu (9 màu, 3 độ đậm) và 30 biểu tượng cho mỗi form danh mục, ví, mục tiêu |
| `i18n/vi.json`, `i18n/en.json` | Toàn bộ chữ trên giao diện. Hai tệp phải có cùng danh sách khóa |
| `fonts/` | Be Vietnam Pro, giấy phép OFL trong `fonts/LICENSE` |

- **Web** đọc JSON qua đường dẫn `@shared` khi build.
- **Mobile** dùng thư mục này như một gói Flutter (`simo_shared`), vì Flutter chỉ nhận tệp nằm trong gói.

Mỗi biểu tượng là danh sách nét vẽ trên khung 24x24. `tone` là `main` (màu gốc), `light` (45% màu gốc trên nền trắng) hoặc `badge` (màu nền ô, 15%). `stroke` dày 2.2, đầu tròn.
