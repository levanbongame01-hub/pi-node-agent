# Raft leadership and representative design

Status: first implementation slice, three-Agent libp2p election/quorum test, and durable follower-restart integration test are present on main. CI run 52996994329 passed 4/4 jobs for election/replication/quorum; CI run 52998433285 passed 4/4 jobs for follower restart and durable-state catch-up; CI run 53009830647 passed 4/4 jobs for three-Agent 2/1 partition and healing. The three-Agent 2/1 partition-and-healing integration test passed CI run 53009830647 (4/4 jobs). These are loopback integration tests, not production or live-network validation. Dynamic membership, heartbeat roster, backup readiness connections, SWIM integration, WebApp lease/fencing, Recovery Authority, and full-cluster recovery remain incomplete. See docs/CLUSTER_MEMBERSHIP_RECOVERY_DESIGN.md for the current membership/recovery rules and unresolved safety boundaries.

## Decision

Use the HashiCorp Raft implementation (not a hand-written consensus protocol) for the authoritative representative role. SWIM-style failure detection may trigger an election attempt, but suspicion or timeout alone never grants authority. Ed25519 identifies and authenticates Agent messages; libp2p transports them. No Witness service is part of the design.

## Roles

- The current Raft Leader is the primary representative and has first priority for official WebApp notifications.
- The backup is selected deterministically as the eligible active Agent with the smallest Agent ID, excluding the primary. It is not selected by a separate election and does not become Raft Leader merely by being backup.
- The primary and backup both maintain P2P, WebApp, and Signaling readiness connections. The backup may prepare status data but may publish only under the failover rule and a valid WebApp-issued exclusive lease/fencing token.
- If the primary is offline and Raft still has quorum, a newly elected Raft Leader takes priority. If the primary is offline and the voter quorum is insufficient to elect a new Leader, the eligible backup may take over notifications after the WebApp grants a newer exclusive lease. The WebApp rejects stale fencing tokens and duplicate event IDs.
- When the backup is offline, choose the next eligible active Agent by ascending Agent ID. A lower-ID Agent returning later replaces the backup only after authentication, P2P connection, catch-up, and readiness checks.
- All Agents continue peer-to-peer synchronization independently of the representative role.

## Quorum and the two-Agent case

Raft quorum is floor(N/2) + 1 over the committed voter configuration.

- With two voters, quorum is two. Both must be reachable to elect a new leader or commit a new authority change.
- If one of two Agents fails or the network partitions, the surviving Agent MUST NOT self-promote. It may keep P2P connections and local status collection alive, but it must stop sending authoritative cluster notifications once its previously committed leadership authority is no longer valid.
- This is the deliberate safety-over-availability choice already accepted by the project owner. A backup role does not bypass Raft quorum.
- With three voters, quorum is two; with four voters, quorum is three. Only the side containing a majority of the committed voter configuration can elect and commit.

## Bootstrap and membership

- Initial cluster bootstrap requires an explicit, identical initial voter configuration on the participating Agents. A single first Agent may run in an uncommitted local initialization state, but it must not claim a multi-Agent elected leader or authorize WebApp notifications until the initial Raft configuration is safely established.
- Joining Agents begin as non-voters. They must be authenticated, admitted, and caught up before promotion to voter.
- Voter additions/removals use Raft's supported membership-change procedure (joint consensus / the library's safe configuration-change API); never edit the voter list independently on each Agent.
- SWIM suspicion is advisory only. A timeout cannot remove a voter or reduce the quorum denominator by itself. The 48-hour heartbeat activity roster and nominal active-member quorum are separate from the committed Raft voter quorum; they cannot authorize voter removal on their own.

## Durable recovery

Persist Raft term, vote, log, committed membership configuration, and snapshots on durable local storage. Never store only in RAM. On full-cluster restart, nodes recover from their persisted Raft state and a quorum elects a leader. If fewer than a quorum return, no new leader is authorized. If all durable consensus state is lost (for example, uninstall/data deletion), recovery requires an explicit re-bootstrap procedure; cryptographic identity keys alone do not reconstruct the committed Raft history.

## Notification fencing

- Every notification authorization must be tied to the currently elected Raft term and committed leader identity.
- A former leader must stop publishing when it observes a higher term or loses leadership.
- The WebApp must reject stale terms and duplicate event identifiers. For strong fencing across partitions, the WebApp-facing authorization needs a monotonically increasing committed term/fencing value; a local timeout or SWIM suspicion is not sufficient.
- The detailed WebApp verification contract must be implemented and tested before claiming split-brain notification prevention is complete.

## Implementation sequence

1. Add and pin the maintained Raft library and checksums; implement a durable Raft node/FSM with an injectable transport.
2. Exercise leader election, quorum retention/loss, restart recovery, and network partitions with isolated multi-node libp2p test clusters. A 2/1 partition-and-healing test is now present and awaiting CI.
3. Implement a voter-set design distinct from total P2P membership, then safe voter admission/removal using the Raft library's supported configuration-change procedure.
4. Add primary/backup readiness connections, deterministic smallest-ID backup selection, and SWIM failure suspicion without allowing SWIM to change quorum.
5. Implement WebApp exclusive notification leases/fencing for primary and backup failover, with monotonically increasing tokens and duplicate-event rejection.
6. Expand cross-platform CI and Docker integration tests before any live-network trial.

## Implemented first slice on main

The following code is now present:

- HashiCorp Raft v1.7.3 is pinned, with raft-boltdb/v2 v2.3.0 for durable log/stable storage and Raft file snapshots.
- Raft RPCs use a dedicated libp2p stream protocol scoped to the Watch-ID-derived group namespace. They do not open a separate TCP listener.
- The stream handler accepts only PeerIDs in the configured voter allowlist. libp2p authenticates the remote peer identity.
- The local FSM stores the replicated priority order. Changes can only be applied through a Raft log entry.
- The API's representative result now comes from the Raft leader. The local Agent reports itself as authorized only after Raft's VerifyLeader quorum check. If Raft is not configured, there is deliberately no representative; the former lexicographic local choice has been removed.
- The status API exposes the leader AgentID, Raft term, and whether this local Agent has verified quorum authority.
- The authenticated Agent API now accepts `POST /api/v1/raft/priority`. It requires the WebApp Bearer credential and commits a complete ordering of every current voter through Raft; it rejects missing, duplicate, or non-voter IDs. A successful response includes the committed order and the next backup candidate.
- The current code still exposes a backup candidate from the committed priority order as an interim implementation. This is not yet the agreed final policy: the target policy is the eligible active Agent with the smallest Agent ID (excluding the primary), with readiness checks and WebApp lease/fencing. The code and API must be updated in a later implementation step before claiming the final backup policy is implemented.

### Required runtime configuration for this first slice

Set these variables on every Agent in the same Watch-ID group:

- `RAFT_DATA_DIR`: a persistent directory mounted into the container. Each Watch-ID group gets a separate subdirectory. Do not place it only in an ephemeral container layer; losing it destroys that Agent's durable Raft history.
- `RAFT_INITIAL_VOTERS`: the same complete comma-separated voter list on every configured voter, in the form `AgentID=libp2pPeerID,AgentID=libp2pPeerID`. It must contain at least two distinct voters and include the local AgentID paired with its actual PeerID. It remains required on restart and must match the committed voter configuration.

The local AgentID is available from the authenticated `/identity` endpoint. The libp2p PeerID is available from the P2P status/network output after Watch-ID pairing. Do not guess either value. A first bootstrap with fewer than two configured voters is rejected. If the variables are not configured, Raft does not start and the API reports no representative.

### Not yet implemented or verified

- Dynamic voter admission/removal and joint-consensus membership changes. This first slice intentionally rejects a persisted voter configuration that differs from the configured allowlist.
- Automatic backup readiness connection management and primary/backup signaling integration.
- SWIM failure detection integration.
- WebApp notification authorization/fencing and stale-term/duplicate-event rejection at the WebApp boundary.
- Three-Agent majority/minority network partition and healing test passed CI run 53009830647 (Ubuntu, Windows, Linux race detector, Docker build). It verifies the minority cannot verify leadership or commit, and all nodes converge on one leader and the committed state after full direct connectivity is restored.
- Simultaneous bootstrap, full-cluster restart, disk-loss/recovery, and live NAT/Internet validation.
- CI run 52996994329 completed successfully with all four jobs passing: Ubuntu cross-platform tests, Windows cross-platform tests, Linux race detector, and Docker image build. This run validates three-Agent election, leader convergence, priority-order replication, quorum with two of three voters, and loss of leadership verification with one of three voters.
- Commit 463592e1f556cbe19a50943add167e3a2104de89 extends the integration test to restart a follower using its existing durable data directory and verify recovery/catch-up of committed state. CI run 52998433285 completed successfully with all four jobs passing: Ubuntu, Windows, Linux race detector, and Docker image build. This confirms a single follower restart and catch-up in a three-Agent loopback test; it does not validate full-cluster restart or disk-loss recovery.

Do not use this first slice as a production-ready cluster until the remaining items and CI tests are complete.

## Explicit non-goals

- No Witness node or centralized consensus server.
- No leader selection by lexicographically smallest AgentID.
- No self-promotion by a two-node minority.
- No use of FCM Token for P2P identity, Raft membership, authentication, or signaling.

## Membership and recovery design update

The owner has agreed that a valid heartbeat within the previous 48 hours is the activity criterion; no valid heartbeat for more than 48 continuous hours means inactive for the activity roster. If strictly more than 50% of committed members are inactive, the cluster automatically enters the membership-restructure workflow. The nominal active-member quorum is floor(active members / 2) + 1, but it is not a substitute for the committed Raft voter quorum.

Automatic voter reconfiguration is permitted only when the current Raft voter quorum can safely commit the change. If quorum is unavailable, enter Recovery Mode and preserve the last committed configuration; do not lower quorum from local heartbeat observations. A separately defined Recovery Authority and old-epoch fencing procedure are required before a new epoch can be committed without the old quorum. Full details and returning-Agent rules are in docs/CLUSTER_MEMBERSHIP_RECOVERY_DESIGN.md.
