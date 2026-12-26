# 0002: Server là modular monolith

- **Trạng thái**: Đã chốt
- **Ngày**: 2026-12-25

## Bối cảnh

Server có nhiều nhóm nghiệp vụ và một module AI. Yêu cầu là AI hỏng thì phần còn lại vẫn chạy. Dự án do một người làm.

## Phương án

1. Một chương trình, chia module theo nghiệp vụ, AI là một module.
2. Như trên nhưng AI chạy ở container riêng.
3. Mỗi nghiệp vụ một service.

## Quyết định

Phương án 1, agent viết bằng Go và chạy chung server. Chưa tách container khi chưa có nhu cầu. Giữ ranh giới để sau này chuyển sang phương án 2 được. Phương án 3 quá nặng so với quy mô.

## Hệ quả

- Triển khai và gỡ lỗi đơn giản, một transaction bao được nhiều module.
- Lỗi AI thông thường được cách ly, nhưng tràn bộ nhớ vẫn làm sập cả server.
- Ranh giới module phải giữ bằng kỷ luật import và kiểm tra trong CI.

Cách chia module ở [architecture.md](../architecture.md), mục 5.
