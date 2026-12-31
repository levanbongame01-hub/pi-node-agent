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

## 2026-12-31 — API ghép nối và xác thực WebApp phía Agent
- API tạo mã ghép nối LAN 8 chữ số, hiệu lực 5 phút, một lần; khóa sau 5 lần nhập sai.
- WebApp gửi Watch ID và FCM Token cùng lúc; Agent cấp credential 256-bit độc lập, lưu hash trong RAM và chỉ trả credential một lần.
- Mọi lần cập nhật liên kết cần Bearer credential; credential được xoay vòng khi cập nhật thành công.
- FCM Token không được trả trong API status, không nằm trong snapshot P2P và không được ghi log.
- API giới hạn mỗi body 16 KiB, exact CORS Origin allowlist, rate limit theo IP, không cache dữ liệu nhạy cảm.
- API không cho phép plaintext bind ra LAN/WAN. HTTPS yêu cầu certificate có SAN phù hợp và được thiết bị điện thoại tin cậy; chưa coi tự ký certificate là giải pháp hoàn tất.
- Phạm vi hiện tại mới gồm pairing, linkage update và linkage status; group-scoped P2P và các endpoint đọc trạng thái Agent/network sẽ triển khai tiếp.


## 2026-12-31 — P2P riêng theo Watch ID và API trạng thái WebApp
- P2P chỉ khởi động sau khi Agent ghép nối Watch ID + FCM Token thành công.
- Mỗi Watch ID có DHT rendezvous, mDNS namespace và GossipSub topic riêng được tạo từ hash domain-separated; bản tin trạng thái không đi qua topic của nhóm Watch ID khác.
- API WebApp đọc trạng thái Agent cục bộ, danh sách Agent phân trang và metadata mạng; yêu cầu credential hợp lệ.
- Mỗi trang và mỗi response API tối đa 16 KiB; danh sách Agent trả tối đa 32 phần tử/trang.
- Mã ghép nối được hiển thị trong Docker logs cục bộ; endpoint tạo lại mã bị giới hạn loopback để thiết bị khác trong LAN không thể tự chiếm quyền tạo mã.

## 2026-12-31 — HMAC xác thực trạng thái P2P theo nhóm Watch ID
- Dùng khóa HMAC-SHA-256 dẫn xuất cục bộ từ NetworkID + FCM Token để xác thực mọi bản tin trạng thái.
- Không gửi FCM Token gốc qua P2P; Agent sai token dù biết namespace cũng không thể tạo bản tin được chấp nhận.
- Token rotation làm đổi khóa nhóm; cần WebApp cập nhật cùng token tới toàn bộ Agent trong nhóm.
- Kiểm thử từ chối MAC sai và xác nhận payload không chứa FCM Token.

## 2026-12-31 — Bảo vệ endpoint chẩn đoán và xoay khóa nhóm
- /identity và /p2p/status yêu cầu Bearer credential; /healthz chỉ tiết lộ tiến trình còn hoạt động.
- FCM Token rotation làm đổi khóa HMAC P2P; Agent tái khởi động group với token mới và tự thử lại nếu khởi động tạm thời thất bại.

## 2026-12-31 — Gia cố API và listener HTTPS
- Rate limiter có trần bộ nhớ; pair/update được tuần tự hóa để tránh race khi đổi khóa nhóm.
- Không còn hàm thay linkage không xác thực được export ra khỏi package.
- HTTPS tối thiểu TLS 1.2; HTTP chỉ loopback, wildcard/plaintext bị chặn.


## 2026-12-31 — Phân tách signaling Watch ID và thông báo FCM
- Watch ID chỉ dùng tạo namespace signaling/khám phá P2P.
- Bản tin Agent-Agent được ký Ed25519 bằng khóa riêng của Agent; public key publisher được lấy từ danh tính libp2p đã xác thực.
- FCM Token không tham gia xác thực, namespace, discovery hoặc khởi động lại P2P; token chỉ dành cho luồng push notification trực tiếp đến WebApp.

## 2026-12-31 — Sửa lỗi chữ ký hàm khởi tạo P2P
- CI phát hiện `StartInGroup` trả về `(*Network, error)` ở các nhánh xử lý nhưng chữ ký hàm chưa khai báo kiểu trả về.
- Cập nhật chữ ký hàm thành `(*Network, error)` để khớp với luồng khởi tạo và xử lý lỗi hiện có.
- Chờ CI chạy lại để xác nhận test, vet, build và Docker build.

## 2026-12-31 — Bộ kiểm thử GitHub trước thử nghiệm thực tế
- CI chạy kiểm thử đa nền tảng Ubuntu/Windows, race detector Linux, vet, build và Docker build độc lập.
- Bổ sung test xác nhận trần 8 inbound + 8 outbound, chữ ký Ed25519 chống sửa nội dung, API preflight PNA, rate limit, LAN-only pairing và kiểm tra JSON nghiêm ngặt.
- Bổ sung `go.sum`, cập nhật danh sách dependency gián tiếp trong `go.mod`, chuẩn hóa LF bằng `.gitattributes` để kiểm tra dependency nhất quán trên Windows/Linux.
- Ghi chú thay thế: các mục lịch sử mô tả HMAC phụ thuộc FCM Token đã bị quyết định mới hơn thay thế; xác thực Agent-Agent hiện dùng chữ ký Ed25519 của Agent. FCM Token không thuộc signaling, namespace, xác thực hoặc bản tin P2P.
- Lượt CI Linux đã qua test, race detector, vet, build và Docker build; lượt CI có `.gitattributes` đang xác nhận lại Windows.


## 2026-12-31 — Mỗi cặp Agent chỉ giữ một kết nối P2P vật lý
- Loại bỏ kết nối trùng khi hai Agent đồng thời chủ động kết nối nhau.
- Mỗi cặp vẫn truyền và nhận dữ liệu đồng thời trên kết nối duy nhất còn lại.
- Quy tắc chống trùng áp dụng cho mọi Agent, không phân biệt đại diện chính, dự bị hay thành viên.
- Giới hạn tổng thể vẫn là tối đa 8 incoming và 8 outgoing; phân bổ slot dự phòng 3+3 cho đại diện chính/dự bị sẽ triển khai cùng cơ chế vai trò sau khi có bầu chọn an toàn.


## 2026-12-31 — Chọn kết nối trùng theo quy tắc đối xứng
- Hai đầu của cùng cặp Agent ưu tiên cùng một kết nối vật lý: PeerID nhỏ ưu tiên outbound, PeerID lớn ưu tiên inbound.
- Nếu nhiều kết nối cùng hướng ưu tiên, chọn theo khóa cặp multiaddress đã chuẩn hóa (sắp xếp local/remote), không dùng connection ID chỉ có ý nghĩa cục bộ.
- Bài kiểm thử thiết lập một kết nối hợp lệ, gọi Connect đồng thời từ hai phía và xác nhận mỗi đầu chỉ giữ đúng một kết nối vật lý.
- Chờ CI xác nhận cuối cùng trước khi coi hạng mục này đạt.

## 2026-12-31 — Chốt hợp đồng thiết kế Raft cho quyền đại diện
- Ghi rõ quyết định dùng thư viện Raft đã được duy trì, không tự viết thuật toán đồng thuận; không sử dụng Witness.
- Raft leader là đại diện duy nhất có quyền gửi thông báo thành viên lên WebApp; Agent dự bị chỉ là ứng viên ưu tiên tiếp theo, không có quyền tự phát thông báo khi chưa được Raft bầu.
- Quorum tính trên voter configuration đã commit: floor(N/2)+1. Cụm 2 Agent cần đủ cả 2 phiếu; khi một Agent sập hoặc mạng bị phân vùng, Agent còn lại không tự tiếp quản. Đây là lựa chọn ưu tiên an toàn đã được người dùng chấp thuận.
- SWIM chỉ phát hiện/nghi ngờ mất kết nối, không tự loại voter hoặc thay đổi mẫu số quorum.
- Yêu cầu lưu bền vững term, vote, log, membership configuration và snapshot; phục hồi toàn cụm phải dựa trên quorum và trạng thái đã lưu.
- WebApp priority order chỉ là thứ tự ưu tiên ứng viên, phải được commit qua Raft; không phải quyền cấp vai trò.
- Tạo docs/RAFT_LEADERSHIP_DESIGN.md làm hợp đồng triển khai. Đây là tài liệu thiết kế, chưa phải mã Raft tích hợp; các bước thư viện, transport libp2p, FSM, persistence và kiểm thử vẫn đang chờ triển khai.

## 2026-12-31 — Lõi Raft bền vững và transport libp2p (lát cắt đầu tiên)
- Tích hợp HashiCorp Raft v1.7.3, raft-boltdb/v2 v2.3.0 và snapshot file để lưu term/vote/log/configuration/snapshot qua khởi động lại.
- Raft RPC dùng libp2p stream theo Watch-ID namespace; không mở listener TCP riêng. PeerID từ xa phải nằm trong voter allowlist.
- Bootstrap yêu cầu tối thiểu 2 voter, định dạng cấu hình AgentID=PeerID; mọi voter phải dùng cùng danh sách, có Agent cục bộ và PeerID phải khớp danh tính libp2p thực tế.
- Khi khởi động lại, danh sách voter cấu hình phải khớp voter configuration đã commit. Dynamic membership chưa được hỗ trợ và mọi cấu hình có non-voter hiện bị từ chối để tránh tự ý thay đổi quorum.
- Bỏ lựa chọn đại diện cục bộ theo AgentID nhỏ nhất. Chỉ Raft leader được nhận diện; Agent cục bộ chỉ báo quyền đại diện khi VerifyLeader xác minh quorum thành công. Không chạy Raft thì không có đại diện.
- API P2P status bổ sung leader AgentID, term và trạng thái xác minh quorum cục bộ.
- Cấu hình chạy: RAFT_DATA_DIR phải trỏ đến thư mục persistent được mount vào container; RAFT_INITIAL_VOTERS phải khai báo đồng nhất trên các voter, kể cả khi restart.
- Unit test cho voter list, FSM priority order và snapshot/restore đã được thêm. Chưa có kết quả CI thành công được xác nhận.
- Chưa hoàn tất: multi-node integration test, partition/quorum/recovery test, voter joint consensus, API cập nhật priority, đại diện dự bị, SWIM và fencing thông báo ở WebApp. Không dùng như bản production-ready trước khi hoàn tất các mục này.

## 2026-12-31 — Commit thứ tự ưu tiên và xác định Agent dự bị
- Raft FSM lưu thứ tự ưu tiên ứng viên sau khi lệnh được commit; không đọc thứ tự từ cấu hình cục bộ chưa đồng thuận.
- Backup candidate là voter đầu tiên trong priority order đã commit, bỏ qua leader hiện tại. Không có leader hoặc chưa có priority order thì không công bố backup.
- Backup candidate không có quyền gửi thông báo WebApp, không tự promote và không thay thế Raft quorum.
- API POST /api/v1/raft/priority yêu cầu Bearer credential, chỉ cho phép Raft leader đã xác minh quorum commit, và bắt buộc danh sách chứa đủ mọi voter đúng một lần.
- API status/network hiển thị leader AgentID, backup candidate, priority order, Raft term và cờ xác minh quorum trên Agent đang trả lời.
- Bổ sung test cho API cập nhật priority có xác thực. CI của commit mới đang chạy; chưa xác nhận đạt.
- Chưa có cơ chế duy trì kết nối signaling/WebApp và 3 incoming + 3 outgoing slot dành riêng cho đại diện/dự bị; đây là phần tích hợp tiếp theo.

## 2026-12-31 — Xác minh CI từng phần cho lõi Raft
- CI run 52994934304: Ubuntu tests/vet/build PASS, Linux race detector PASS, Docker image build PASS.
- Windows cross-platform test đang chạy; chưa kết luận toàn bộ CI pass.
- Đã sửa BootstrapCluster theo đúng API thư viện (trả error trực tiếp), bổ sung context import cho test API. Không coi các lượt CI lỗi trước đó là thành công.
