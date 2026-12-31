# Nhật ký công việc GPT

## 2026-12-31 — Hoàn tất ma trận CI cho lát cắt Raft đầu tiên
- Kiểm tra lại GitHub Actions run 52994934304 trên commit code 799a6a5b2bda8b1e4fa75050ac77d4d3fab20802.
- Cả bốn job đều hoàn tất thành công: Cross-platform tests (ubuntu-latest), Cross-platform tests (windows-latest), Race detector (Linux) và Docker image build.
- Xác nhận Windows test đã hoàn tất PASS; cập nhật kết luận trước đó còn pending thành kết quả CI đầy đủ.
- Kết quả này chỉ xác nhận các bước test/vet/build/race/Docker hiện có trong workflow. Chưa chứng minh vận hành thực tế multi-node, partition, quorum, restart/recovery hoặc production readiness.
- Việc tiếp theo: bổ sung kiểm thử tích hợp nhiều Agent cho Raft/libp2p, đặc biệt leader election, cụm 2 voter mất quorum, partition và phục hồi sau restart; sau đó mới mở rộng membership/joint consensus và notification fencing.

## 2026-12-31 — Thêm kiểm thử tích hợp Raft qua ba Agent libp2p
- Thêm `internal/raftlead/node_integration_test.go` trên `main`, khởi tạo ba libp2p host độc lập với danh tính Ed25519 và kết nối transport mesh.
- Bài test kiểm tra bầu đúng một Raft Leader, các node đồng thuận về leader, commit và replicate priority order.
- Kiểm tra giữ quorum khi một trong ba voter dừng; sau khi hai voter dừng, node còn lại phải mất VerifyLeadership và không còn quyền đại diện.
- Đây là kiểm thử tự động trên host loopback trong CI, chưa phải thử nghiệm NAT/Internet thực tế.
- CI run 52996760471 cho commit 7e7dda44866ec4e3bb128fe8cbd222fd040e3da6 đang chạy; Race detector đã PASS, các job Ubuntu, Windows và Docker chưa hoàn tất tại thời điểm ghi nhật ký.
- Chưa ghi nhận bài test tích hợp này PASS cho đến khi toàn bộ job kết thúc thành công.

- Lượt CI đầu tiên phát hiện bài test đọc Leader ngay sau thời điểm node tự nhận vai trò leader, trước khi heartbeat AppendEntries kịp truyền thông tin đến follower; Windows test fail ở assertion hội tụ tức thời. Đây là lỗi timing của bài test, chưa phải bằng chứng một node không thể học leader.
- Sửa bài test để chờ tối đa 10 giây cho cả ba node hội tụ cùng Leader ID trước khi kiểm tra commit/quorum; commit sửa test 2553385437a7d8beadd8c5c757a52969208f8bf2.
- CI run mới 52996994329 đang queued để xác nhận lại. Không ghi nhận kiểm thử tích hợp là PASS cho đến khi run mới hoàn tất.

## 2026-12-31 — Xác nhận kiểm thử ba Agent và bổ sung kiểm thử khôi phục sau restart
- CI run 52996994329 hoàn tất SUCCESS cả 4 job: Ubuntu, Windows, Linux Race Detector và Docker image build. Bài test ba Agent hiện xác minh election/leader convergence, commit + replication, giữ quorum với 2/3 voter và mất quyền xác minh khi chỉ còn 1/3.
- Mở rộng `internal/raftlead/node_integration_test.go`: một follower được dừng, leader commit khi còn 2/3 quorum, sau đó follower khởi động lại bằng chính thư mục dữ liệu Raft cũ; bài test chờ follower khôi phục/catch-up đúng priority order đã commit.
- Sau khi follower phục hồi, dừng hai follower để xác minh leader còn lại không thể VerifyLeadership khi mất quorum.
- Thay đổi restart test nằm trong commit `463592e1f556cbe19a50943add167e3a2104de89`.
- **Kết quả xác nhận:** GitHub Actions run 52998433285 hoàn tất SUCCESS cả 4 job: Ubuntu, Windows, Linux Race Detector và Docker image build. Kiểm thử restart một follower với cùng durable data directory và khôi phục/catch-up committed priority order đã PASS CI.
- Giới hạn: đây là restart một Agent trong cluster ba Agent trên loopback với cùng thư mục lưu trữ; chưa kiểm thử toàn cụm restart, mất/khôi phục ổ đĩa, partition thực tế hoặc NAT/Internet.
- Bước tiếp theo: bổ sung kiểm thử network partition ba Agent, chứng minh phía có đa số voter vẫn có thể bầu/commit, phía thiểu số không thể xác minh quyền leader/commit; sau khi nối mạng lại phải hội tụ về một leader và trạng thái commit nhất quán.


## 2027-01-01 — Bổ sung kiểm thử partition 2/1 và thiết kế phục hồi thành viên
- Thêm `internal/raftlead/partition_integration_test.go` trên `main`, commit `aa280b868ac636f5359e9b9e9edf836db8bd407b`.
- Bài test tạo ba Agent libp2p, ban đầu kết nối nhóm đa số 2 Agent và cô lập Agent thứ ba; kiểm tra nhóm 2/3 bầu được Leader và commit, Agent thiểu số không VerifyLeadership/không tự thành Leader; sau khi nối lại phải hội tụ cùng Leader và nhận lại trạng thái đã commit.
- GitHub Actions run 53009348629 đã được tạo cho commit trên; trạng thái ban đầu QUEUED. Chưa ghi nhận test PASS cho đến khi đủ bốn job hoàn tất.
- Thêm `docs/CLUSTER_MEMBERSHIP_RECOVERY_DESIGN.md` (commit `72658bc2063a047d6882c2e438b1c69e6b1f1fc3`) mô tả heartbeat 48 giờ, ngưỡng hơn 50% thành viên inactive để kích hoạt workflow tái cấu trúc, quorum danh nghĩa tách biệt quorum Raft, quy tắc dự bị ID nhỏ nhất, WebApp lease/fencing, Recovery Epoch và xử lý Agent cũ quay lại.
- Cập nhật `docs/RAFT_LEADERSHIP_DESIGN.md` (commit `00ec90e9ed97f0f617ddf1ffefb5a2eeff09eabb`) để phản ánh thứ tự quyền đại diện/dự bị mới và liên kết thiết kế phục hồi.
- Giới hạn an toàn được ghi rõ: nếu quorum voter Raft hiện hành không còn, heartbeat 48 giờ không đủ chứng minh các Agent vắng mặt đã bị xóa vĩnh viễn thay vì đang bị phân vùng. Vì vậy không tự giảm quorum; cần Recovery Authority và cơ chế fencing epoch được thiết kế trước khi cho phép phục hồi không có quorum.
- Chưa triển khai dynamic membership, heartbeat roster runtime, backup readiness/lease, Recovery Authority hoặc WebApp fencing; chưa xem hệ thống production-ready.


## 2027-01-01 — Điều chỉnh kiểm thử partition sau kết quả CI đầu tiên
- CI run 53009348629 trên commit `aa280b868ac636f5359e9b9e9edf836db8bd407b` thất bại ở bước hội tụ sau khi heal partition trên cả Ubuntu, Windows và race detector; Docker build PASS.
- Nguyên nhân trực tiếp của kịch bản test: chỉ tạo lại đường kết nối B-C, trong khi Raft transport dùng kết nối trực tiếp từng peer, không có multi-hop forwarding. Do đó đường A-C vẫn chưa được phục hồi và bài test chưa tạo lại full mesh cần thiết.
- Cập nhật `partition_integration_test.go` để kết nối cả B-C và A-C sau khi heal; bổ sung kiểm tra Agent thiểu số không thể commit entry trong lúc bị cô lập.
- Commit sửa test: `5d1bb7256b2e3af5128bc447c3da3c311b40c087`. CI run 53009830647 đang chạy; chưa xác nhận PASS.


## 2027-01-01 — CI PASS kiểm thử partition 2/1 và healing
- Sau khi sửa test để khôi phục cả hai đường trực tiếp B-C và A-C, GitHub Actions run `53009830647` cho commit `5d1bb7256b2e3af5128bc447c3da3c311b40c087` hoàn tất SUCCESS cả 4/4 job: Ubuntu cross-platform tests, Windows cross-platform tests, Linux race detector và Docker image build.
- Bài test xác nhận nhóm đa số 2/3 bầu được một Leader và commit; Agent thiểu số 1/3 không VerifyLeadership, không trở thành Leader và không commit được; sau khi khôi phục full direct peer mesh, cả ba Agent hội tụ về cùng Leader và cùng committed priority order.
- Đây là kiểm thử libp2p loopback có mô phỏng partition ban đầu và healing; chưa phải kiểm thử NAT/Internet hoặc phân vùng mạng thực tế.
- Cập nhật `docs/RAFT_LEADERSHIP_DESIGN.md` (commit `e9797c8d371afb98abed0932f7f308f057111f79`) và `docs/CLUSTER_MEMBERSHIP_RECOVERY_DESIGN.md` (commit `53ab0652af8c79ed8fce3c0ed9ea24bdd7bbb477`) để ghi nhận kết quả CI PASS.
- Cả hai nhật ký trên main được cập nhật ngay sau khi có kết quả PASS.
- Phần tiếp theo: thiết kế và kiểm thử dynamic voter membership/joint consensus, sau đó heartbeat activity roster 48 giờ, backup readiness/selection và WebApp lease/fencing. Chưa triển khai tự động tái cấu trúc thành viên ở runtime.
