# Cluster membership, recovery, and representative failover

Status: design record for the next implementation stages. The three-Agent Raft election/quorum and follower-restart tests exist. A new three-Agent 2/1 partition-and-healing integration test has been added and is awaiting CI. None of the recovery, dynamic membership, heartbeat roster, backup WebApp lease, or full-cluster recovery behavior described here is production-implemented yet.

## Goals

- Support a cluster that can grow beyond 1,000 Agents without a hard architectural ceiling.
- Keep P2P data synchronization independent from the representative role.
- Keep one authoritative notification publisher at a time.
- Select a backup deterministically without a separate backup election.
- Detect a large inactive population using the agreed 48-hour heartbeat window.
- Recover safely when a majority of members are inactive, permanently deleted, or return after a long absence.
- Never let a network partition create two independently authoritative cluster histories.

## Member activity and nominal quorum

- An Agent is considered active for the activity roster when it has produced an authenticated, valid heartbeat within the preceding 48 hours.
- An Agent with no valid heartbeat for more than 48 continuous hours is inactive for the activity roster.
- The nominal active-member quorum is floor(active_member_count / 2) + 1.
- If strictly more than 50% of the committed cluster membership has no valid heartbeat in the preceding 48 hours, the cluster automatically enters the membership-restructure workflow.
- Exactly 50% inactive does not meet the trigger; the trigger is strictly greater than 50%.
- The 48-hour rule classifies activity. It does not prove that an Agent was permanently deleted, and it does not erase its cryptographic identity or durable data.

The nominal quorum is for activity assessment, detecting a degraded cluster, and selecting the population to consider for reconfiguration. It MUST NOT replace the committed Raft voter quorum or be calculated independently by isolated network partitions as authority to change membership.

## Safe automatic reconfiguration

When the greater-than-50%-inactive trigger is met:

1. Freeze a membership/activity view with authenticated heartbeat timestamps and the current committed membership epoch.
2. Determine the inactive candidate set using the 48-hour rule.
3. Keep P2P synchronization available for reachable members.
4. If the current Raft voter configuration still has its required quorum, automatically propose and commit the membership change using the Raft library's supported safe configuration-change procedure. Never edit voter lists independently.
5. Preserve removed Agents' public-key identities and prior membership records as historical/re-admission records; removal from the active roster is not cryptographic revocation.
6. Publish the new committed membership epoch and invalidate obsolete notification authority through WebApp fencing.
7. Keep the change idempotent so repeated heartbeat evaluations cannot create repeated membership changes.

### Critical quorum-loss boundary

If the current Raft voter quorum is unavailable, the cluster cannot safely commit a smaller voter configuration using ordinary Raft. The 48-hour activity roster cannot prove that the missing majority is permanently deleted rather than partitioned or disconnected.

In that case:
- Enter Recovery Mode and preserve the last committed configuration and durable logs.
- Do not lower the Raft quorum based only on local heartbeat observations.
- Do not let each reachable partition create its own new epoch.
- Continue P2P only to the extent that it does not claim authoritative membership or notification rights.
- A separately defined Recovery Authority / owner-authorized recovery certificate and an old-epoch fencing procedure are required before a new epoch can be committed without the old quorum.

This is a deliberate safety boundary, not a failure to automate. An automatic trigger and preparation can occur; an unsafe authority transfer cannot. The Recovery Authority format, custody, and exact authorization threshold remain to be specified before implementation.

## Primary and backup representative

- The primary representative is the current Raft Leader.
- The backup is selected deterministically as the eligible active Agent with the smallest Agent ID, excluding the primary.
- Eligibility requires a valid heartbeat within 48 hours, authenticated P2P membership, successful connection to the cluster, sufficient state catch-up for the representative task, and readiness connections to WebApp and Signaling.
- The backup maintains P2P, WebApp, and Signaling connections while the primary is active. It may collect and prepare status notifications but does not publish them while the primary has valid notification authority.
- If the primary is offline and the remaining voter quorum can elect a new Raft Leader, the new Leader has priority.
- If the primary is offline and there is insufficient voter quorum to elect a new Leader, the eligible backup may take over WebApp notifications using a WebApp-issued exclusive lease and monotonically increasing fencing token.
- The WebApp must reject notifications from expired/stale fencing tokens and duplicate event IDs. The old primary cannot regain publishing authority merely by reconnecting; it must obtain a newer valid lease or be confirmed as the current Leader under the committed epoch.
- If the current backup goes offline, select the next eligible active Agent by ascending Agent ID. Do not switch to a newly returned lower-ID Agent until it is authenticated, connected, caught up, and has safely acquired the next lease when publishing authority is needed.
- Backup selection is not a Raft election and does not grant Raft leadership or voter rights.

The WebApp lease is only a notification-publishing fence. It does not replace Raft consensus, does not authorize a minority partition to commit membership changes, and does not make the WebApp a P2P data-plane coordinator.

## Old Agents returning after recovery

- An Agent returning after more than 48 hours is inactive until it sends a valid authenticated heartbeat and completes revalidation.
- If it was never removed and the cluster epoch has not changed, it may catch up using its durable Raft state and the current committed configuration.
- If it was removed or a newer Recovery Epoch was committed, it returns as a non-voter/quarantined member. It must prove its Ed25519 identity, learn the current Cluster ID and Recovery Epoch, receive current membership state, catch up, and pass the normal admission procedure before any voter promotion.
- A returning Agent must never restore an old Leader role, old backup authority, old notification lease, or old voter configuration.
- More than 50% of former members returning does not reverse a committed recovery epoch and does not automatically restore their former voter rights. Re-admission is controlled by the current epoch.
- If no newer epoch was safely committed, the old durable cluster state remains authoritative; the passage of one year alone does not authorize a competing cluster to replace it.

## Deleted Agents and identity

- Missing heartbeats do not prove permanent deletion.
- A permanently deleted Agent cannot restore its local Raft log or private key merely from its old Agent ID.
- Removing an Agent from active membership is distinct from revoking its identity key or revoking any service certificate.
- A replacement installation with a new private key is a new Agent identity and must join through the ordinary admission process.

## Scaling and voter-set separation

- The total P2P membership may exceed 1,000; no fixed total-member ceiling is introduced by this design.
- Total P2P membership and the Raft voter configuration are separate concepts. A large cluster must not require every P2P member to be a Raft voter.
- The voter-set size, deterministic voter selection/rotation, and safe handoff rules are not yet finalized. They must be designed before enabling automatic reconfiguration at large scale.
- Until that work is complete, the current implementation's explicit configured voter set remains authoritative and its current limitations must be stated honestly.

## Required validation before production use

1. Three-Agent 2/1 partition: majority elects/commits; minority cannot verify leadership or commit; healing converges to one leader and identical committed state.
2. Simultaneous startup and bootstrap attempts do not create competing cluster identities.
3. Heartbeat-window tests at 48 hours minus one unit, exactly 48 hours, and more than 48 hours.
4. Strict threshold tests: exactly 50% inactive does not trigger; more than 50% does.
5. Activity-view disagreement during partition cannot cause independent membership changes.
6. Automatic reconfiguration succeeds only with the required committed Raft quorum.
7. Quorum loss enters Recovery Mode and does not reduce the voter denominator automatically.
8. Backup selection is deterministic across Agents and changes only after readiness checks.
9. Primary/backup notification lease handoff rejects stale tokens and duplicate events.
10. Full-cluster restart, storage loss, long-offline Agent return, and Recovery Epoch re-admission tests.
11. Cross-platform CI on Linux and Windows, race detector, and Docker build.

Do not claim production readiness until the required tests and the Recovery Authority / voter-set design are complete.
