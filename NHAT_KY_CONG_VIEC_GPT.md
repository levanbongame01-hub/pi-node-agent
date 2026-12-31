# NHẬT KÝ CÔNG VIỆC GPT

## 2026-12-31 — Khởi tạo dự án đa nền tảng

- Xác nhận yêu cầu nền tảng: Agent phải chạy trên Windows và Linux.
- Chọn Go làm ngôn ngữ triển khai chính, dùng một codebase chung và tách adapter theo hệ điều hành khi cần.
- Kế thừa định hướng CI đa nền tảng từ `Pi_Tracker_Agent/.github/workflows/go-agent-ci.yml`: kiểm thử trên Ubuntu và Windows.
- Kế thừa đặc tả định danh PTA-HWID-1 làm cơ sở thiết kế; không bê nguyên `identity.go` cũ.
- Nguyên tắc an toàn: không dùng container ID/hostname/MAC/IP làm hardware anchor thay thế; không tự chuyển anchor; không tạo danh tính mới khi không tái tạo được Public Key đã đăng ký.
- Phạm vi bước đầu: dựng bộ khung Go có thể build/test trên Windows và Linux, CI và tài liệu kiến trúc.
- Việc chưa thể kết luận: khả năng truy cập SMBIOS/serial phần cứng host từ môi trường SoloHost/Docker. Cần kiểm chứng khả năng cấp dữ liệu/phần cứng cho container trước khi triển khai bộ đọc anchor thật. Trong lúc chưa rõ, identity phải ở trạng thái chưa sẵn sàng, không giả lập.
