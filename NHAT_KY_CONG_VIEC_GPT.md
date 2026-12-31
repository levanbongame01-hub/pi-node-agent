# Nhật ký công việc GPT

## 2026-12-31 — Hoàn thiện xác thực bản tin lan truyền P2P
- Kiểm tra mã nguồn nhánh `main` của `pi-node-agent`.
- Phát hiện lỗi: luồng nhận GossipSub so sánh PeerID của Agent phát bản tin với `ReceivedFrom`, vốn là peer chuyển tiếp gần nhất. Vì vậy bản tin qua nhiều chặng có thể bị loại.
- Sửa xác thực bằng PeerID của publisher gốc (`GetFrom()`), vẫn giữ ràng buộc AgentID với PeerID đã xác thực để ngăn thay thế danh tính đã ghi nhận.
- Bổ sung kiểm thử xác nhận bản tin được chuyển tiếp vẫn hợp lệ khi publisher gốc khớp, và bị từ chối khi publisher không khớp.
- Cập nhật README mô tả chính xác cơ chế xác thực lan truyền.
- Chờ GitHub Actions xác nhận test, vet, build và Docker build sau commit.
