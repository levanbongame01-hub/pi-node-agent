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

## 2026-12-31 — CI xanh cho kiểm thử ba Agent; xác nhận phục hồi Raft sau restart
- CI run 52996994329 đã PASS 4/4 job trên Ubuntu, Windows, Linux Race Detector và Docker build.
- Kiểm thử ba Agent xác nhận đúng một leader, leader convergence, priority order replication, commit khi còn 2/3 voter và không còn VerifyLeadership khi chỉ còn 1/3 voter.
- Bổ sung kiểm thử dừng rồi mở lại một follower với cùng durable data directory, yêu cầu khôi phục committed priority order và catch-up trước khi tiếp tục kiểm tra quorum.
- **CI run 52998433285 đã PASS 4/4 job:** Ubuntu, Windows, Linux Race Detector và Docker image build. Bài kiểm thử restart follower và phục hồi/catch-up committed state được xác nhận đạt.
- Phạm vi chỉ là restart một follower trong cluster ba Agent loopback. Chưa xác nhận full-cluster restart, storage-loss recovery, network partition, NAT/Internet hoặc production readiness.
- Bước tiếp theo: kiểm thử partition ba Agent và hội tụ sau khi heal partition.


## 2027-01-01 — Thiết kế heartbeat và phục hồi cụm; thêm test phân vùng
- Đã thống nhất tiêu chí hoạt động: có heartbeat hợp lệ trong 48 giờ gần nhất; quá 48 giờ không heartbeat thì inactive trong activity roster.
- Nếu hơn 50% thành viên của cấu hình membership đã commit inactive, tự động kích hoạt workflow tái cấu trúc. Quorum danh nghĩa = floor(số thành viên active / 2) + 1, chỉ phục vụ đánh giá hoạt động; không thay quorum Raft.
- Đại diện dự bị được chọn theo Agent ID nhỏ nhất trong các Agent active, đủ điều kiện, loại trừ đại diện chính. Đại diện chính và dự bị cùng duy trì P2P/WebApp/Signaling; dự bị chỉ phát thông báo khi đại diện chính offline và không đủ quorum để bầu Leader mới, theo WebApp lease/fencing độc quyền.
- Agent cũ quay lại sau Recovery Epoch mới phải xác minh, đồng bộ và gia nhập lại; số lượng Agent cũ quay lại không tự đảo ngược epoch hoặc quyền voter đã commit.
- Thêm test partition 2/1 và healing ở commit `aa280b868ac636f5359e9b9e9edf836db8bd407b`; CI run 53009348629 đang QUEUED tại thời điểm ghi nhận, chưa xác nhận PASS.
- Tài liệu chi tiết: `docs/CLUSTER_MEMBERSHIP_RECOVERY_DESIGN.md`; cập nhật `docs/RAFT_LEADERSHIP_DESIGN.md`.
- Chưa cho phép tự hạ quorum Raft khi mất quorum. Việc tự động hóa tái cấu trúc chỉ commit được khi còn quorum hiện hành; trường hợp mất quorum cần Recovery Authority và fencing thế hệ cụm được thiết kế/kiểm thử riêng.


## 2027-01-01 — Sửa kịch bản kiểm thử nối lại mạng phân vùng
- CI run 53009348629 thất bại ở assertion hội tụ sau khi nối mạng; Docker build PASS, Ubuntu/Windows/race test đều tái hiện lỗi.
- Phát hiện test chỉ nối B-C sau partition nhưng transport Raft yêu cầu kết nối trực tiếp đến từng voter, vì vậy thiếu đường A-C. Đây là thiếu sót của kịch bản heal, chưa kết luận lỗi thuật toán Raft.
- Sửa test để khôi phục cả B-C và A-C, đồng thời kiểm tra node thiểu số không thể commit khi cô lập.
- Commit sửa: `5d1bb7256b2e3af5128bc447c3da3c311b40c087`; CI run 53009830647 đang chạy, chưa có kết quả cuối.


## 2027-01-01 — Xác nhận CI xanh cho partition 2/1 và phục hồi kết nối
- GitHub Actions run `53009830647` đã PASS 4/4 job trên Ubuntu, Windows, Linux Race Detector và Docker build.
- Kiểm thử xác nhận nhóm 2/3 giữ quyền bầu/commit, nhóm 1/3 không có quyền Leader/commit, sau khi khôi phục đầy đủ kết nối trực tiếp thì cả ba Agent hội tụ về một Leader và cùng trạng thái đã commit.
- Lượt CI trước `53009348629` fail do test chỉ nối B-C và chưa khôi phục đường trực tiếp A-C; đã sửa kịch bản và lượt CI mới PASS.
- Đây là mô phỏng loopback, chưa xác nhận NAT/Internet hoặc môi trường mạng thực tế.
- Cập nhật hai tài liệu thiết kế trên main. Các cơ chế dynamic membership, heartbeat 48 giờ runtime, Recovery Authority, backup selection runtime và WebApp fencing vẫn chưa được triển khai.
