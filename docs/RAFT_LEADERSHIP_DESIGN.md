# Raft leadership and representative design

Status: implementation contract; this document is not evidence that Raft is already integrated.

## Decision

Use the HashiCorp Raft implementation (not a hand-written consensus protocol) for the authoritative representative role. SWIM-style failure detection may trigger an election attempt, but suspicion or timeout alone never grants authority. Ed25519 identifies and authenticates Agent messages; libp2p transports them. No Witness service is part of the design.

## Roles

- The Raft leader is the only active representative authorized to publish cluster-member notifications to the WebApp.
- The backup representative is the next eligible candidate according to the committed priority order. It keeps the required signaling/WebApp readiness connections, but has no authority to publish as leader until Raft elects it.
- WebApp priority ordering is a preference input, not a vote and not an authority token. Changes to the order must be committed as replicated Raft state before they take effect.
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
- SWIM suspicion is advisory only. A timeout cannot remove a voter or reduce the quorum denominator by itself.

## Durable recovery

Persist Raft term, vote, log, committed membership configuration, and snapshots on durable local storage. Never store only in RAM. On full-cluster restart, nodes recover from their persisted Raft state and a quorum elects a leader. If fewer than a quorum return, no new leader is authorized. If all durable consensus state is lost (for example, uninstall/data deletion), recovery requires an explicit re-bootstrap procedure; cryptographic identity keys alone do not reconstruct the committed Raft history.

## Notification fencing

- Every notification authorization must be tied to the currently elected Raft term and committed leader identity.
- A former leader must stop publishing when it observes a higher term or loses leadership.
- The WebApp must reject stale terms and duplicate event identifiers. For strong fencing across partitions, the WebApp-facing authorization needs a monotonically increasing committed term/fencing value; a local timeout or SWIM suspicion is not sufficient.
- The detailed WebApp verification contract must be implemented and tested before claiming split-brain notification prevention is complete.

## Implementation sequence

1. Add and pin the maintained Raft library and checksums; implement a durable Raft node/FSM with an injectable transport.
2. Test elections, quorum loss, restart recovery, stale-term rejection, and safe membership changes using isolated multi-node test clusters.
3. Integrate Raft transport with authenticated libp2p streams and the existing Agent identity.
4. Add primary/backup selection using committed WebApp priority order.
5. Connect SWIM failure suspicion, signaling readiness, and WebApp notification fencing.
6. Add cross-platform CI and Docker integration tests before any live-network trial.

## Explicit non-goals

- No Witness node or centralized consensus server.
- No leader selection by lexicographically smallest AgentID.
- No self-promotion by a two-node minority.
- No use of FCM Token for P2P identity, Raft membership, authentication, or signaling.