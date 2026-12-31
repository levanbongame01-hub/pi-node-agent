# NHẬT KÝ TÍNH NĂNG BỔ SUNG

## 2026-12-31 — Nền tảng ban đầu

- Khởi tạo cấu trúc Go dùng chung.
- Xác nhận Windows và Linux là hai nền tảng bắt buộc.
- Thêm kiểm tra nền tảng runtime; chỉ nhận Windows/Linux ở bước bootstrap.
- Thêm workflow GitHub Actions chạy test, vet và build trên Ubuntu và Windows.
- CI định dạng rõ từng file Go để tương thích cả runner Windows và Ubuntu.
- Chưa bật tính năng tạo/ghi danh Hardware Identity. Agent hiển thị `NOT_ENROLLED` cho đến khi quy trình đăng ký và kiểm chứng khóa được triển khai.
