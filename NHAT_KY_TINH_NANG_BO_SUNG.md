# Nhật ký tính năng bổ sung

## 2026-12-31 — P2P GossipSub đa chặng
- Trạng thái hiện tại của từng Agent tiếp tục được phát qua GossipSub.
- Khi bản tin đi qua Agent trung gian, Agent nhận kiểm tra danh tính publisher gốc đã được xác thực bởi libp2p, không nhầm với peer chuyển tiếp.
- Dữ liệu trạng thái vẫn là snapshot hiện tại trong RAM; không bổ sung lưu lịch sử hoặc phát lại dữ liệu lịch sử.
- Giới hạn kết nối vẫn là tối đa 8 incoming và 8 outgoing.
- Có kiểm thử riêng cho trường hợp bản tin được chuyển tiếp qua peer trung gian.

- Kiểm thử tích hợp topology ba Agent A–B–C xác nhận bản tin trạng thái đi qua Agent trung gian đến Agent ở chặng kế tiếp.


## 2026-12-31 — Giới hạn gói P2P 16 KiB và cache trạng thái gần nhất
- Mỗi thông điệp trạng thái Agent ↔ Agent tối đa 16 KiB; GossipSub áp giới hạn ở tầng giao thức và Agent kiểm tra cả chiều gửi/nhận.
- Cache RAM giữ một trạng thái mới nhất cho mỗi Agent, không lưu phiên bản lịch sử.
- Trạng thái quá 45 giây được giữ lại nhưng đánh dấu stale.
- Đường truyền Agent đại diện ↔ WebApp cũng đã thống nhất mục tiêu 16 KiB/thông điệp, nhưng chưa có WebApp transport trong mã nguồn hiện tại nên chưa thể áp dụng hoặc kiểm thử ở đầu kết nối đó.

## 2026-12-31 — Chỉ chọn Agent đại diện còn fresh
- Chỉ Agent có trạng thái fresh (cập nhật trong vòng 45 giây) mới đủ điều kiện làm đại diện.
- Agent stale bị loại khỏi cuộc chọn; nếu không còn Agent fresh thì không có đại diện.
- Bổ sung kiểm thử cho cả trường hợp có Agent stale xen kẽ và trường hợp toàn bộ Agent stale.

 
## 2026-12-31 — Liên kết chung Watch ID + FCM Token
- WebApp sẽ cung cấp Watch ID và FCM Token cùng lúc ở bước ghép nối ban đầu.
- Agent có lõi quản lý liên kết dùng chung và mã ghép nối 8 chữ số một lần, TTL 5 phút, tối đa 5 lần thử sai.
- NetworkID được băm từ Watch ID và giữ ổn định khi chỉ thay FCM Token.
- FCM Token không xuất hiện trong snapshot chẩn đoán hoặc thông điệp GossipSub trạng thái công khai.
- Kênh WebApp, kích hoạt discovery theo nhóm và đồng bộ thay đổi token toàn mạng chưa nằm trong phần triển khai này.


## 2026-12-31 — NAT traversal cho Agent
- Kích hoạt libp2p hole punching cho kết nối trực tiếp xuyên NAT.
- Hỗ trợ relay dự phòng Circuit Relay v2 thông qua danh sách relay công khai được cấu hình rõ ràng bằng `P2P_RELAY_MULTIADDRS`.
- AutoRelay chỉ được kích hoạt khi có relay candidate hợp lệ; không hard-code địa chỉ máy chủ bên ngoài.
- Kết nối trực tiếp được ưu tiên; relay là phương án dự phòng và có thể được thay thế sau khi hole punching thành công.
- Chưa coi WebApp remote API là hoàn thiện: API, TLS, xác thực Watch-ID group và kiểm thử end-to-end qua NAT còn là các hạng mục tiếp theo.
