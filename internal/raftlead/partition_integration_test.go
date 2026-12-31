package raftlead

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
)

// TestThreeNodeRaftPartitionAndHealing starts the cluster with a 2/1 network
// partition. The majority side must elect and commit; the minority must not
// obtain leadership authority. After healing, all nodes must converge and the
// minority must catch up with the committed state.
func TestThreeNodeRaftPartitionAndHealing(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	agents := []*integrationAgent{
		{id: "partition-a"},
		{id: "partition-b"},
		{id: "partition-c"},
	}
	for _, agent := range agents {
		agent.host = startIntegrationHost(t, agent.id)
	}
	defer func() {
		for _, agent := range agents {
			if agent.node != nil {
				_ = agent.node.Close()
			}
			if agent.host != nil {
				_ = agent.host.Close()
			}
		}
	}()

	voterConfig := fmt.Sprintf(
		"%s=%s,%s=%s,%s=%s",
		agents[0].id, agents[0].host.ID(),
		agents[1].id, agents[1].host.ID(),
		agents[2].id, agents[2].host.ID(),
	)

	// Partition: A and B can communicate; C is isolated.
	connectCtx, connectCancel := context.WithTimeout(ctx, 5*time.Second)
	err := agents[0].host.Connect(connectCtx, peer.AddrInfo{
		ID: agents[1].host.ID(), Addrs: agents[1].host.Addrs(),
	})
	connectCancel()
	if err != nil {
		t.Fatalf("connect majority peers A and B: %v", err)
	}

	for _, agent := range agents {
		agent.dataDir = t.TempDir()
		node, openErr := Open(ctx, agent.host, agent.id, agent.dataDir, voterConfig, "raft-partition-test")
		if openErr != nil {
			t.Fatalf("open Raft node %s: %v", agent.id, openErr)
		}
		agent.node = node
	}

	var majorityLeader *integrationAgent
	waitFor(t, 20*time.Second, func() bool {
		leaders := 0
		majorityLeader = nil
		for _, agent := range agents[:2] {
			if agent.node.IsLeader() {
				leaders++
				majorityLeader = agent
			}
		}
		return leaders == 1
	}, "the connected 2/3 majority did not elect exactly one leader")

	// The isolated minority cannot elect itself or verify representative
	// authority because it cannot reach the configured voter quorum.
	if err := agents[2].node.VerifyLeadership(); err == nil {
		t.Fatal("isolated minority unexpectedly verified leadership")
	}
	if agents[2].node.IsLeader() {
		t.Fatal("isolated minority unexpectedly became Raft leader")
	}
	if err := agents[2].node.SetPriorityOrder(ctx, []string{"partition-c", "partition-a", "partition-b"}); err == nil {
		t.Fatal("isolated minority unexpectedly committed a Raft entry")
	}

	committedOrder := []string{"partition-b", "partition-a", "partition-c"}
	if err := majorityLeader.node.SetPriorityOrder(ctx, committedOrder); err != nil {
		t.Fatalf("majority should commit with 2/3 voters: %v", err)
	}
	waitFor(t, 10*time.Second, func() bool {
		for _, agent := range agents[:2] {
			got := agent.node.PriorityOrder()
			if len(got) != len(committedOrder) || got[0] != committedOrder[0] {
				return false
			}
		}
		return true
	}, "committed state did not replicate within the majority partition")

	// Heal the partition. A connection between B and C is sufficient to
	// restore the libp2p path; Raft then reconciles term and log state.
	connectCtx, connectCancel = context.WithTimeout(ctx, 10*time.Second)
	err = agents[1].host.Connect(connectCtx, peer.AddrInfo{
		ID: agents[2].host.ID(), Addrs: agents[2].host.Addrs(),
	})
	connectCancel()
	if err != nil {
		t.Fatalf("heal partition by connecting B and C: %v", err)
	}
	// Raft uses direct peer transports, not multi-hop forwarding. Restore the
	// remaining direct path as well so every configured voter is reachable.
	connectCtx, connectCancel = context.WithTimeout(ctx, 10*time.Second)
	err = agents[0].host.Connect(connectCtx, peer.AddrInfo{
		ID: agents[2].host.ID(), Addrs: agents[2].host.Addrs(),
	})
	connectCancel()
	if err != nil {
		t.Fatalf("heal partition by connecting A and C: %v", err)
	}

	waitFor(t, 25*time.Second, func() bool {
		leaderID := ""
		for _, agent := range agents {
			id, _ := agent.node.Leader()
			if id == "" {
				return false
			}
			if leaderID == "" {
				leaderID = id
			} else if id != leaderID {
				return false
			}
		}
		return true
	}, "all nodes did not converge on one leader after partition healing")

	waitFor(t, 15*time.Second, func() bool {
		for _, agent := range agents {
			got := agent.node.PriorityOrder()
			if len(got) != len(committedOrder) ||
				got[0] != committedOrder[0] ||
				got[1] != committedOrder[1] ||
				got[2] != committedOrder[2] {
				return false
			}
		}
		return true
	}, "isolated minority did not catch up with the committed majority state after healing")
}
