# Pi Node Agent — hardware identity and live P2P status

## Current endpoints
- `GET /healthz` — process health.
- `GET /identity` — hardware fingerprint, Agent identity and Ed25519 public key; requires the WebApp bearer credential.
- `GET /p2p/status` — current in-memory network view and locally selected representative; requires the WebApp bearer credential.
- `GET /healthz` — generic process health only; no identity or status data.

## P2P implementation
- Go libp2p host uses the deterministic Ed25519 identity derived from the hardware identity.
- GossipSub distributes each Agent's latest status; messages are authenticated against the sending libp2p PeerID.
- mDNS discovers peers on the same LAN. `P2P_BOOTSTRAP` accepts comma-separated libp2p multiaddresses for initial connections across networks; DHT discovery is enabled.
- Connection maintenance caps observed inbound and outbound connections at 8 each.
- Status is kept only in RAM. There is no status history, replay store, or disk persistence.
- Each GossipSub status message is limited to 16 KiB. Oversized outgoing snapshots are rejected before publish; incoming messages are bounded by GossipSub and checked by the application.
- Each Agent keeps one latest-known snapshot per Agent identity. Snapshots older than 45 seconds remain in RAM but are marked `stale` in local snapshots; a newer valid update replaces the previous snapshot. No historical versions are retained.
- A newly connected peer learns current live status through ongoing GossipSub updates; it is not sent a historical backlog. Relayed updates are validated against the original publisher, not the intermediate forwarding peer.
- CI includes a three-Agent integration test that connects A-B-C and verifies C receives A's live status without a direct A-C connection. The test disables automatic discovery to enforce the two-hop topology.

## Representative limitation
The representative is currently selected deterministically as the lexicographically smallest AgentID in each Agent's locally observed live view. This is a first implementation, **not a partition-safe consensus election**: during a network partition, two partitions may temporarily select different representatives. A membership/quorum protocol is required before using this role for security-critical or exclusive actions.

## WebApp
The Agent-side linkage and read API is implemented under /api/v1. Pairing, credential rotation, and status/agents/network reads are protected as documented below. /p2p/status remains a local diagnostic endpoint.
- The API is a direct HTTPS endpoint; it is not yet tunneled through the public relay infrastructure. The current libp2p relay/hole-punching support is for Agent-to-Agent P2P only.
- A browser-trusted TLS certificate and phone-side Private Network Access compatibility are required for initial LAN pairing. These have not yet been validated end-to-end on a real phone/browser.
- The WebApp-side implementation and remote WebApp ↔ Agent relay transport are still pending. Do not assume the phone can reach an Agent behind arbitrary NAT through the existing P2P relay alone.

## Build
```sh
docker build -t pi-node-agent:dev .
docker run --rm -p 8080:8080 -p 4001:4001/tcp -p 4001:4001/udp -e P2P_PORT=4001 pi-node-agent:dev
```

Set `P2P_BOOTSTRAP` to comma-separated reachable libp2p multiaddresses to connect nodes across separate LANs. Without bootstrap addresses, mDNS only discovers peers on the local network.

## Hardware identity limitation
DMI UUIDs and serials are identifiers, not secrets. This provides repeatable hardware-based identification, not anti-cloning proof. The container must be given access to stable host DMI values; otherwise startup fails closed.

## Host OS RAM status
- Each Agent publishes only its host OS physical RAM usage percentage as `ram_usage_percent` in its live P2P status.
- Linux reads `MemTotal` and `MemAvailable` from `/proc/meminfo`, ignoring cgroup/container limits.
- A native Windows build uses Windows `GlobalMemoryStatusEx`.
- Limitation: the current Docker image is Linux-based. On Docker Desktop for Windows, `/proc/meminfo` reports the Linux VM visible to the container, not Windows host RAM. Accurate Windows-host RAM requires a host-side reporting mechanism and is not solved by this Docker-only container.
- Sampled every 15 seconds; if unavailable, the field is omitted.

## Pi Node status discovery
- The Agent automatically checks only the local machine: `host.docker.internal`, `gateway.docker.internal`, the container's default gateway, and loopback. It does not scan the LAN and does not use the Docker socket.
- It identifies a Pi Horizon endpoint through the standard host mapping `31401 -> 8000` and verifies the Horizon network passphrase starts with `Pi `.
- The live snapshot includes Horizon availability, sync state (catching up / syncing / synced), core and ingest ledger numbers, and TCP reachability of peer port 31402.
- A reachable peer port means only that TCP accepts a connection; it is not proof of healthy peers or a synced node.
- The status is refreshed every 15 seconds, kept in RAM, and sent with the Agent's live P2P status. No historical status is stored.
- Core HTTP status and peer count are not collected because the standard Pi Node host mapping does not expose the internal Core HTTP API (11626) or its peers endpoint.

 
## WebApp linkage foundation (Agent-side)
- The Agent-side linkage manager accepts the shared Watch ID and FCM token together after a one-time pairing code is presented.
- Pairing codes are cryptographically generated, eight digits, expire after five minutes, are single-use, and lock after five failed attempts.
- The network namespace is a SHA-256 digest of the Watch ID. It is a discovery label only, not proof of membership or an authentication secret.
- FCM token is held in process memory and excluded from snapshots. It must never be logged or published in public GossipSub status messages.
- Linkage version increments on each accepted initial pairing or replacement. Replacing the FCM token while keeping the Watch ID preserves the network namespace.
- This commit adds the Agent-side core only. WebApp transport/API, persistent storage, authenticated peer-group handshake, group-scoped DHT/GossipSub activation, and whole-network secret rotation remain future integration work.



## Agent-WebApp linkage API (first secure implementation)
- Agent creates an eight-digit, five-minute one-time pairing code at startup and prints it once to the local Docker logs for the owner. POST /api/v1/pairing/code can regenerate a code only from loopback/local control, never from another LAN device.
- POST /api/v1/linkage/pair accepts the code, Watch ID, and FCM token together. It is LAN-only, consumes the code once, and returns a cryptographically random 256-bit bearer credential exactly once.
- POST /api/v1/linkage/update requires the bearer credential and rotates it after a successful update. The previous credential is immediately invalidated.
- GET /api/v1/linkage/status requires the bearer credential. Responses expose only the hashed Network ID, version, and timestamp; never the Watch ID or FCM token.
- Credentials are stored as SHA-256 hashes in memory. FCM token remains in memory only and is never included in API responses or application logs.
- API requests are capped at 16 KiB; unknown JSON fields and trailing JSON values are rejected. Per-IP rate limits, exact Origin allowlisting, and Cache-Control: no-store are enforced. CORS is not treated as authentication.
- Set WEBAPP_ALLOWED_ORIGINS to the exact comma-separated HTTPS origins used by the future WebApp. Wildcard origins are ignored.
- For LAN access, configure API_LISTEN_ADDR=0.0.0.0:8080, AGENT_TLS_CERT_FILE, and AGENT_TLS_KEY_FILE. The certificate must have a SAN matching the hostname/IP used by the phone and must be trusted by that phone's browser. Without TLS files, the API binds to loopback only; it refuses plaintext exposure on LAN/WAN.
- A self-signed certificate that the phone browser does not trust is not sufficient. Certificate issuance/trust provisioning and the phone browser's Private Network Access behavior still need end-to-end validation before declaring first-time LAN pairing production-ready.
- Authenticated GET /api/v1/status, GET /api/v1/agents, and GET /api/v1/network provide live status, paginated Agent snapshots (maximum 32 entries/page), and network metadata. Every API response is capped at 16 KiB.
- P2P does not start before successful Watch-ID pairing. After pairing, DHT rendezvous, mDNS discovery, and GossipSub topic names are derived from a second domain-separated hash of the Watch-ID NetworkID. Different Watch-ID groups therefore do not share status topics or discovery namespaces.
- Each P2P status message is signed with the Agent Ed25519 private identity key. Receivers verify the signature with the authenticated libp2p publisher public key. Watch ID determines only the discovery namespace and signaling group; it is not an authentication secret. FCM token is excluded from P2P topics, discovery, authentication, status messages, and connection lifecycle.
- Changing or refreshing the FCM token does not restart P2P, change the discovery namespace, or affect Agent-to-Agent authentication. FCM token is reserved for the separate push-notification delivery path to the WebApp.

## NAT traversal and relay fallback
- libp2p hole punching is enabled for direct NAT-traversed peer connections.
- Optional Circuit Relay v2 fallback candidates are configured with `P2P_RELAY_MULTIADDRS`, a comma-separated list of complete public relay multiaddresses ending in `/p2p/<peer-id>`.
- When relay candidates are configured, libp2p AutoRelay can advertise a relay address for inbound reachability. Direct connections remain preferred; hole punching can upgrade relayed paths to direct paths.
- Relay addresses are deployment configuration, not hard-coded public infrastructure. The system operator must provide and monitor trusted public relay nodes; an empty setting means no relay fallback is available.
- Bootstrap peers remain configured separately with `P2P_BOOTSTRAP`. They provide initial discovery/connectivity and are not automatically assumed to be relay services.
- This is transport-level NAT traversal only. The WebApp API, pairing transport security, and Watch-ID-scoped P2P authorization still require implementation before remote WebApp access is considered production-ready.


## Duplicate P2P connection handling
- Each Agent normalizes libp2p connections to at most one physical connection per remote PeerID.
- If both peers dial each other simultaneously and create duplicate transports, both endpoints apply the same deterministic rule: the lower PeerID prefers its outbound connection and the higher PeerID prefers its inbound connection. A tie keeps the oldest connection, then the lexicographically smaller connection ID.
- Normalization runs when a connection is established and during periodic connection maintenance. Bidirectional data exchange remains available over the retained connection.
- This does not yet implement Raft elections, primary/backup representative roles, reserved 3+3 onboarding slots, or persistent signaling sessions; those remain unfinished implementation steps.
