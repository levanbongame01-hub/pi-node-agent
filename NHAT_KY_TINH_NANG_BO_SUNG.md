# Nhật ký tính năng bổ sung

## 2026-12-31 — Xác nhận CI đa nền tảng cho lõi Raft (lát cắt đầu tiên)
- GitHub Actions run 52994934304 đã hoàn tất với cả 4 job SUCCESS: Ubuntu cross-platform tests, Windows cross-platform tests, Linux race detector và Docker image build.
- Xác nhận job Windows đã PASS; không còn trạng thái pending của lượt chạy này.
- Phạm vi xác nhận là mã và bài kiểm thử hiện có. Chưa có kiểm thử tích hợp multi-node/partition/recovery, chưa hoàn thiện dynamic membership/joint consensus, SWIM, notification fencing và kết nối readiness cho Agent dự bị.
- Không xem đây là xác nhận production-ready.

## 2026-12-31 — Kiểm thử tích hợp Raft ba Agent và quorum
- Bổ sung bài test ba Agent libp2p độc lập, mỗi Agent có Raft storage riêng và danh tính Ed25519 riêng.
- Xác minh đúng một leader được bầu, ba node cùng nhận diện leader và priority order commit được replicate.
- Xác minh còn 2/3 voter vẫn commit được; còn 1/3 voter không được giữ quyền VerifyLeadership.
- Kiểm thử đang chờ CI run 52996760471; Race detector đã PASS, Ubuntu/Windows/Docker còn chạy. Chưa đánh dấu kiểm thử tích hợp đạt trước khi CI hoàn tất.

- Lượt CI đầu tiên phát hiện assertion kiểm tra leader quá sớm, ngay sau self-election và trước khi follower nhận heartbeat; đã đổi sang chờ trạng thái leader hội tụ trong thời hạn 10 giây. CI xác nhận lại đang chờ trong run 52996994329.

## 2026-12-31 — CI xanh cho kiểm thử ba Agent; thêm kiểm thử phục hồi Raft sau restart
- CI run 52996994329 đã PASS 4/4 job trên Ubuntu, Windows, Linux Race Detector và Docker build.
- Kiểm thử ba Agent xác nhận đúng một leader, leader convergence, priority order replication, commit khi còn 2/3 voter và không còn VerifyLeadership khi chỉ còn 1/3 voter.
- Bổ sung kiểm thử dừng rồi mở lại một follower với cùng durable data directory, yêu cầu khôi phục committed priority order và catch-up trước khi tiếp tục kiểm tra quorum.
- CI xác nhận thay đổi restart test: run 52998433285 đang queued tại thời điểm ghi; chưa được tính là đạt.
