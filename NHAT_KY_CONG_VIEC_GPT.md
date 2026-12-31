# Nhật ký công việc GPT

## 2026-12-31 — Hoàn thiện xác thực bản tin lan truyền P2P
- Kiểm tra mã nguồn nhánh `main` của `pi-node-agent`.
- Phát hiện lỗi: luồng nhận GossipSub so sánh PeerID của Agent phát bản tin với `ReceivedFrom`, vốn là peer chuyển tiếp gần nhất. Vì vậy bản tin qua nhiều chặng có thể bị loại.
- Sửa xác thực bằng PeerID của publisher gốc (`GetFrom()`), vẫn giữ ràng buộc AgentID với PeerID đã xác thực để ngăn thay thế danh tính đã ghi nhận.
- Bổ sung kiểm thử xác nhận bản tin được chuyển tiếp vẫn hợp lệ khi publisher gốc khớp, và bị từ chối khi publisher không khớp.
- Cập nhật README mô tả chính xác cơ chế xác thực lan truyền.
- Chờ GitHub Actions xác nhận test, vet, build và Docker build sau commit.

- Bổ sung kiểm thử tích hợp ba Agent theo đường truyền A → B → C, xác nhận C nhận được trạng thái của A mà không có kết nối trực tiếp A–C.
- Tắt discovery tự động trong phạm vi kiểm thử để cố định topology hai chặng; hành vi mặc định của Agent không thay đổi.


## 2026-12-31 — Giới hạn thông điệp P2P và bộ nhớ trạng thái mới nhất
- Đặt giới hạn ứng dụng 16 KiB cho mỗi thông điệp trạng thái GossipSub.
- Cấu hình giới hạn tối đa ngay trong GossipSub, đồng thời kiểm tra kích thước khi mã hóa trước khi gửi và khi nhận.
- Mỗi Agent giữ một snapshot mới nhất cho từng Agent trong RAM; bản cũ bị thay thế khi nhận bản mới hợp lệ, không tạo lịch sử.
- Snapshot quá 45 giây vẫn được giữ để tham khảo nhưng được đánh dấu `stale`; không coi dữ liệu cũ là trạng thái hiện hành.
- Bổ sung kiểm thử giới hạn 16 KiB và kiểm thử giữ snapshot cũ với nhãn stale.
- Ghi rõ WebApp transport chưa được triển khai; giới hạn 16 KiB cho đường Agent đại diện ↔ WebApp sẽ được áp dụng khi có kênh truyền thực tế.

## 2026-12-31 — Loại Agent stale khỏi lựa chọn đại diện
- Sửa hàm chọn Agent đại diện: chỉ xét các Agent có snapshot fresh trong cửa sổ 45 giây.
- Agent stale không còn khả năng được chọn, kể cả khi AgentID của nó đứng trước các Agent khác.
- Nếu tất cả snapshot đều stale hoặc không có Agent fresh, trả về chuỗi rỗng để biểu thị hiện không có đại diện; không tự động chọn Agent cục bộ đã stale.
- Bổ sung kiểm thử chọn Agent fresh có AgentID nhỏ nhất và kiểm thử trường hợp tất cả Agent đều stale.

 
## 2026-12-31 — Nền tảng liên kết Watch ID và FCM Token phía Agent
- Thêm package `internal/linkage` quản lý Watch ID và FCM Token dùng chung, tiếp nhận đồng thời sau khi mã ghép nối hợp lệ.
- Mã ghép nối dùng nguồn ngẫu nhiên mật mã, gồm 8 chữ số, hết hạn sau 5 phút, chỉ dùng một lần và khóa sau 5 lần nhập sai.
- Tạo NetworkID bằng SHA-256 từ Watch ID làm namespace định danh/tìm kiếm; NetworkID không phải bí mật xác thực và không chứng minh quyền thành viên.
- FCM Token chỉ giữ trong RAM, không nằm trong Snapshot và không được đưa vào log hoặc GossipSub công khai.
- Mỗi lần ghép nối/cập nhật hợp lệ tăng phiên bản; thay FCM Token nhưng giữ Watch ID không làm đổi NetworkID.
- Bổ sung kiểm thử mã ghép nối, hết hạn, khóa thử sai, dùng một lần, cập nhật token và ổn định NetworkID.
- Chưa triển khai API WebApp, lưu bền vững, xác thực nhóm peer, DHT/GossipSub theo NetworkID hoặc đồng bộ token qua toàn mạng; các phần này cần hoàn thiện ở bước tích hợp tiếp theo.


## 2026-12-31 — Bật NAT hole punching và relay fallback có cấu hình
- Bật libp2p hole punching để các Agent thử thiết lập kết nối trực tiếp xuyên NAT.
- Bổ sung cấu hình danh sách Circuit Relay v2 công khai qua biến môi trường `P2P_RELAY_MULTIADDRS`; mỗi địa chỉ phải có multiaddress hợp lệ và PeerID.
- Khi có relay candidate, bật AutoRelay với danh sách relay tĩnh để Agent sau NAT có thể quảng bá địa chỉ relay; relay vẫn là đường dự phòng, hole punching có thể nâng cấp kết nối lên đường trực tiếp.
- Không tự đặt địa chỉ relay giả định. Hệ thống triển khai phải cấp và giám sát relay công khai đáng tin cậy.
- Ghi rõ bootstrap peer chỉ là điểm khởi đầu kết nối, không mặc định là relay.
- API WebApp, bảo mật TLS cho ghép nối, xác thực nhóm theo Watch ID và kiểm thử NAT thực tế vẫn chưa hoàn tất; không tuyên bố luồng WebApp từ xa đã sẵn sàng production.

## 2026-12-31 — API liên kết WebApp có xác thực và TLS fail-closed
- Thêm API tạo mã ghép nối 8 chữ số, TTL 5 phút; endpoint ghép nối chỉ nhận kết nối từ IP LAN/private và có giới hạn tần suất.
- Ghép nối nhận Watch ID + FCM Token đồng thời; mã chỉ dùng một lần, trả credential ngẫu nhiên 256-bit một lần cho WebApp.
- Credential chỉ lưu hash SHA-256 trong RAM; API cập nhật yêu cầu Bearer credential và tự xoay credential sau mỗi lần cập nhật hợp lệ, credential cũ mất hiệu lực.
- API trạng thái liên kết chỉ trả NetworkID, version, timestamp; không trả Watch ID hoặc FCM Token. Không ghi token vào log.
- Áp giới hạn body 16 KiB, từ chối JSON có field lạ hoặc dữ liệu nối thêm, giới hạn tần suất theo IP, exact Origin allowlist và Cache-Control no-store.
- Tích hợp API vào tiến trình Agent. Mặc định chỉ bind loopback khi không có TLS; từ chối bind LAN/WAN bằng HTTP. Khi mở LAN phải cấu hình certificate/key có SAN đúng và được trình duyệt điện thoại tin cậy.
- Cập nhật README. Chưa tuyên bố hoàn tất pairing production: việc cấp phát/trust certificate trên điện thoại và Private Network Access cần kiểm thử thực tế; P2P theo Watch ID và API đọc trạng thái Agent/WebApp còn ở bước tiếp theo.


## 2026-12-31 — Cô lập P2P theo Watch ID và hoàn thiện API đọc trạng thái
- Không khởi động P2P khi Agent chưa ghép nối WebApp; mã ghép nối ban đầu được in một lần vào Docker logs tại startup, endpoint tạo lại mã chỉ cho phép loopback.
- Sau khi ghép nối, callback kích hoạt libp2p bằng NetworkID từ Watch ID. DHT rendezvous, mDNS rendezvous và GossipSub topic đều dùng namespace hash riêng theo NetworkID; không tham gia topic/discovery toàn cục.
- Khi Watch ID thay đổi qua API có xác thực, Agent đóng nhóm cũ và khởi động nhóm mới; thay FCM Token nhưng giữ Watch ID không đổi namespace.
- Bổ sung API có xác thực GET /api/v1/status, GET /api/v1/agents (phân trang tối đa 32 Agent/lần), GET /api/v1/network; mọi response bị giới hạn 16 KiB.
- Bổ sung kiểm thử cô lập hai nhóm Watch ID, phân trang, xác thực API và giới hạn response. Cần chờ CI xác nhận toàn bộ test/vet/build/Docker.

## 2026-12-31 — Xác thực mật mã bản tin P2P trong từng nhóm Watch ID
- Dẫn xuất khóa HMAC-SHA-256 riêng từ NetworkID (hash Watch ID) và FCM Token bằng domain separation.
- Mỗi thông điệp trạng thái GossipSub được gắn MAC; Agent nhận chỉ chấp nhận khi MAC hợp lệ và PeerID publisher khớp danh tính Agent.
- FCM Token gốc không được đưa vào thông điệp, topic, rendezvous, API status hoặc log; Network chỉ giữ khóa dẫn xuất trong RAM.
- Bổ sung kiểm thử xác thực cùng token, từ chối token khác và kiểm tra không lộ token trong payload.
- Khi FCM Token thay đổi, khóa nhóm cũng thay đổi; WebApp sau này phải cập nhật đồng bộ token tới tất cả Agent cùng Watch ID để các Agent hội tụ lại.

## 2026-12-31 — Khóa các endpoint chẩn đoán cũ và xử lý xoay khóa nhóm
- Bảo vệ /identity và /p2p/status bằng Bearer credential; chỉ /healthz còn công khai và chỉ trả trạng thái tiến trình tổng quát.
- Theo dõi fingerprint nội bộ của FCM Token để khi token thay đổi, Agent đóng P2P group cũ và mở lại group với khóa HMAC mới, kể cả khi Watch ID không đổi.
- Nếu khởi động P2P group lỗi tạm thời, Agent thử lại định kỳ bằng token hiện hành trong linkage manager; không lưu token riêng vào log hoặc trạng thái công khai.
- README được cập nhật. CI đang chạy xác nhận thay đổi cuối cùng.

## 2026-12-31 — Rà soát cuối lớp API và thu hẹp bề mặt thay đổi liên kết
- Giới hạn bộ nhớ rate limiter theo số lượng khóa IP; khi đạt ngưỡng, từ chối IP mới thay vì tăng bộ nhớ vô hạn.
- Tuần tự hóa thao tác pair/update cùng callback kích hoạt P2P để tránh đua khi thay Watch ID hoặc FCM Token.
- Chuyển hàm thay linkage không xác thực thành hàm nội bộ unexported; đường API công khai chỉ dùng ReplaceAuthorized.
- Cấu hình TLS tối thiểu 1.2, timeout đọc/ghi và giới hạn header 16 KiB; HTTP không TLS chỉ được bind loopback, kể cả khi người vận hành đặt wildcard address thì Agent sẽ từ chối khởi động.


## 2026-12-31 — Tách Watch ID signaling khỏi FCM Token
- Loại FCM Token khỏi API khởi tạo P2P, khóa xác thực, discovery và vòng đời kết nối.
- Watch ID/NetworkID chỉ tạo namespace signaling và nhóm khám phá Agent; không phải bí mật xác thực.
- Thay HMAC phụ thuộc FCM Token bằng chữ ký Ed25519 từ khóa riêng định danh của Agent; bên nhận kiểm tra bằng public key gắn với PeerID publisher đã được libp2p xác thực.
- Thay đổi FCM Token không khởi động lại P2P hoặc ảnh hưởng xác thực Agent-Agent; FCM Token dành riêng cho thông báo đẩy đến WebApp.
- Bổ sung kiểm thử chữ ký hợp lệ, chữ ký sai public key và loại bỏ kiểm thử xác thực phụ thuộc FCM Token.

## 2026-12-31 — Sửa lỗi chữ ký hàm khởi tạo P2P
- CI phát hiện `StartInGroup` trả về `(*Network, error)` ở các nhánh xử lý nhưng chữ ký hàm chưa khai báo kiểu trả về.
- Cập nhật chữ ký hàm thành `(*Network, error)` để khớp với luồng khởi tạo và xử lý lỗi hiện có.
- Chờ CI chạy lại để xác nhận test, vet, build và Docker build.

## 2026-12-31 — Mở rộng kiểm thử tự động trước khi chạy môi trường thật
- Mở rộng GitHub Actions: kiểm thử, vet và build trên Ubuntu + Windows; bổ sung `go test -race ./...` trên Linux; Docker image build chạy thành job riêng.
- Chuẩn hóa `go.mod` và bổ sung `go.sum` để khóa phiên bản/checksum dependency, tránh các job độc lập tự giải quyết dependency khác nhau.
- Bổ sung test giới hạn tối đa 8 kết nối inbound và 8 outbound; kiểm tra bản tin trạng thái bị sửa nội dung sẽ không vượt qua xác minh chữ ký Ed25519.
- Bổ sung test API cho Private Network Access preflight, rate limit và reset cửa sổ, từ chối ghép nối từ IP Internet công cộng, JSON có trường lạ hoặc dữ liệu nối thêm.
- Thêm `.gitattributes` ép LF để Git checkout trên Windows không làm sai khác nội dung `go.mod`/`go.sum` khi chạy kiểm tra tidy.
- Kết quả Linux ở lượt CI mở rộng: test, race detector, vet, build và Docker build đã qua; Windows đang được xác nhận ở lượt chạy mới sau khi chuẩn hóa LF.


## 2026-12-31 — Loại bỏ kết nối vật lý trùng giữa cùng một cặp Agent
- Bổ sung chuẩn hóa kết nối libp2p: mỗi PeerID từ xa chỉ giữ tối đa một kết nối vật lý.
- Khi hai Agent đồng thời chủ động dial nhau, hai đầu áp dụng cùng quy tắc xác định: PeerID nhỏ hơn ưu tiên kết nối outbound; PeerID lớn hơn ưu tiên kết nối inbound. Nếu cùng hướng, giữ kết nối mở sớm hơn; nếu hòa, so sánh connection ID.
- Chạy chuẩn hóa khi có kết nối mới và trong chu kỳ bảo trì định kỳ; kết nối còn lại vẫn hỗ trợ truyền/nhận hai chiều.
- Bổ sung kiểm thử tích hợp hai Agent dial đồng thời và xác nhận mỗi phía chỉ còn một kết nối đến peer kia.
- Các phần bầu chọn Raft, vai trò đại diện chính/dự bị, 3+3 slot tiếp nhận và signaling thường trực chưa được ghi nhận là hoàn tất trong bước này.


## 2026-12-31 — Gia cố kiểm thử và tính đối xứng của chống kết nối P2P trùng
- CI cho thấy hai dial mới đồng thời có thể va chạm ở TLS handshake và tạo dial backoff, nên không phù hợp làm bài test ổn định cho invariant. Bài test được đổi thành thiết lập một kết nối hợp lệ trước, sau đó gửi yêu cầu Connect đồng thời từ cả hai phía và xác nhận không phát sinh kết nối vật lý thứ hai.
- Quy tắc chọn kết nối trùng được gia cố: nếu hướng kết nối ưu tiên bằng nhau, hai đầu so sánh khóa tạo từ cặp multiaddress local/remote đã sắp xếp, để cùng chọn một kết nối vật lý thay vì dựa vào connection ID cục bộ.
- Đang chờ CI đa nền tảng, race detector và Docker build xác nhận lại thay đổi.

## 2026-12-31 — Chốt hợp đồng thiết kế Raft cho quyền đại diện
- Ghi rõ quyết định dùng thư viện Raft đã được duy trì, không tự viết thuật toán đồng thuận; không sử dụng Witness.
- Raft leader là đại diện duy nhất có quyền gửi thông báo thành viên lên WebApp; Agent dự bị chỉ là ứng viên ưu tiên tiếp theo, không có quyền tự phát thông báo khi chưa được Raft bầu.
- Quorum tính trên voter configuration đã commit: floor(N/2)+1. Cụm 2 Agent cần đủ cả 2 phiếu; khi một Agent sập hoặc mạng bị phân vùng, Agent còn lại không tự tiếp quản. Đây là lựa chọn ưu tiên an toàn đã được người dùng chấp thuận.
- SWIM chỉ phát hiện/nghi ngờ mất kết nối, không tự loại voter hoặc thay đổi mẫu số quorum.
- Yêu cầu lưu bền vững term, vote, log, membership configuration và snapshot; phục hồi toàn cụm phải dựa trên quorum và trạng thái đã lưu.
- WebApp priority order chỉ là thứ tự ưu tiên ứng viên, phải được commit qua Raft; không phải quyền cấp vai trò.
- Tạo docs/RAFT_LEADERSHIP_DESIGN.md làm hợp đồng triển khai. Đây là tài liệu thiết kế, chưa phải mã Raft tích hợp; các bước thư viện, transport libp2p, FSM, persistence và kiểm thử vẫn đang chờ triển khai.

## 2026-12-31 — Triển khai lát cắt đầu tiên của Raft trên main
- Thêm HashiCorp Raft v1.7.3 và raft-boltdb/v2 v2.3.0; dùng BoltDB để lưu bền vững Raft log/stable state và FileSnapshotStore cho snapshot.
- Tạo package internal/raftlead: FSM lưu priority order đã commit; bootstrap yêu cầu ít nhất 2 voter; cấu hình voter dùng AgentID=libp2pPeerID; từ chối AgentID/PeerID trùng hoặc thiếu Agent cục bộ.
- Viết transport adapter cho HashiCorp Raft chạy qua libp2p stream, dùng protocol riêng theo Watch-ID namespace, không mở cổng TCP Raft mới.
- Giới hạn cả chiều nhận và chiều dial Raft RPC vào PeerID thuộc voter allowlist; libp2p xác thực PeerID từ kết nối.
- Khi khởi động lại, đối chiếu voter allowlist cấu hình với voter configuration đã lưu; không tự ý chấp nhận thay đổi danh sách voter. Dynamic membership/joint consensus chưa được bật.
- Nối Raft vào P2P Network khi có RAFT_DATA_DIR; yêu cầu RAFT_INITIAL_VOTERS trên mọi Agent. Không cấu hình Raft thì không có đại diện.
- Thay hàm chọn đại diện theo AgentID nhỏ nhất bằng Raft Leader; chỉ báo Agent cục bộ có quyền đại diện sau khi VerifyLeader xác nhận quorum.
- API trạng thái trả leader AgentID, Raft term và cờ quorum authorization cục bộ.
- Thêm unit test cho voter config, FSM priority order và snapshot/restore; thay test đại diện cũ bằng yêu cầu không có Raft thì không được tự nhận đại diện.
- Chưa xác nhận build/test/vet/race/Docker bằng GitHub Actions; lượt truy vấn workflow/status hiện chưa trả về run hoặc check result. Không ghi nhận implementation slice này là đã CI pass.
- Còn thiếu: integration test nhiều Agent, kiểm thử mất quorum/partition/restart, dynamic membership, backup candidate, API commit priority order, SWIM và WebApp fencing. Cần mount RAFT_DATA_DIR vào vùng lưu trữ bền vững của Docker; nếu mất thư mục này, lịch sử Raft cục bộ bị mất.

## 2026-12-31 — Bổ sung vai trò dự bị và API ưu tiên ứng viên qua Raft
- Thêm hàm chọn backup candidate từ priority order đã commit và voter configuration của Raft; ứng viên dự bị không có quyền lãnh đạo hoặc gửi notification.
- Bổ sung kiểm tra priority order phải chứa đầy đủ mọi voter hiện hành, không thiếu, không trùng và không chứa non-voter; chỉ Raft leader đã VerifyLeader mới được commit.
- Bổ sung POST /api/v1/raft/priority có Bearer credential; API chuyển danh sách ưu tiên vào Raft log, chỉ trả thành công sau khi commit, trả 409 nếu không commit được.
- GET /api/v1/network và /p2p/status hiển thị leader, backup candidate, priority order, term và trạng thái quorum cục bộ.
- Bổ sung test API xác thực credential và kiểm tra priority order đi qua hook commit.
- CI cho lượt code này đang được chạy; chưa ghi nhận pass cho Ubuntu, Windows, race detector hoặc Docker. Dynamic membership, signaling readiness, slot dự phòng 3+3 và WebApp notification fencing vẫn chưa hoàn tất.

## 2026-12-31 — Kết quả CI sau khi sửa BootstrapCluster
- CI run 52994934304 trên commit code 799a6a5: Ubuntu go test, go vet, go build đều PASS; Linux go test -race PASS; Docker image build PASS.
- Windows job đã qua bước cài Go, gofmt và go mod tidy; bước go test vẫn đang chạy khi cập nhật nhật ký. Chưa đánh dấu toàn bộ ma trận CI hoàn tất.
- Lỗi đầu tiên do hiểu nhầm BootstrapCluster trả Future đã được sửa: hàm trả error trực tiếp. Lỗi thiếu import context trong test API cũng đã được sửa trước lượt CI này.
