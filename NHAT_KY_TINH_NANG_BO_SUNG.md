# Nhật ký tính năng bổ sung

## 2026-12-31 — P2P GossipSub đa chặng
- Trạng thái hiện tại của từng Agent tiếp tục được phát qua GossipSub.
- Khi bản tin đi qua Agent trung gian, Agent nhận kiểm tra danh tính publisher gốc đã được xác thực bởi libp2p, không nhầm với peer chuyển tiếp.
- Dữ liệu trạng thái vẫn là snapshot hiện tại trong RAM; không bổ sung lưu lịch sử hoặc phát lại dữ liệu lịch sử.
- Giới hạn kết nối vẫn là tối đa 8 incoming và 8 outgoing.
- Có kiểm thử riêng cho trường hợp bản tin được chuyển tiếp qua peer trung gian.

- Kiểm thử tích hợp topology ba Agent A–B–C xác nhận bản tin trạng thái đi qua Agent trung gian đến Agent ở chặng kế tiếp.
