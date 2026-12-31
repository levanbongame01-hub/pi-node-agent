# NHẬT KÝ CẤU TRÚC DỮ LIỆU CHỨNG CHỈ

## 2026-12-31 — Nguyên tắc định danh nền tảng

- Định danh Agent là Ed25519 Public Key; không tạo Agent ID riêng.
- PTA-HWID-1 là cơ sở canonical hóa hardware anchor và dẫn xuất Ed25519 seed bằng HKDF-SHA-256.
- Metadata công khai chỉ lưu phiên bản dẫn xuất, source_id, Public Key, fingerprint và trạng thái/metadata không nhạy cảm cần thiết.
- Không lưu canonical hardware value, seed, PRK, HKDF block hay private key xuống đĩa.
- Khi khởi động, phải đọc đúng source_id đã ghim và so sánh Public Key tái tạo với Public Key đã đăng ký.
- Thiếu metadata, anchor không đọc được hoặc Public Key lệch đều không được tự động tạo danh tính mới.
- Chưa triển khai cấu trúc certificate/serialization cuối cùng; cần hoàn tất sau khi chốt contract truy cập hardware anchor trong môi trường SoloHost/Docker.
