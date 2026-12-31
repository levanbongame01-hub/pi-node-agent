package raftlead

import (
	"context"
	"crypto/rand"
	"fmt"
	"testing"
	"time"

	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
)

type integrationAgent struct {
	id      string
	host    host.Host
	node    *Node
	dataDir string
}

func startIntegrationHost(t *testing.T, id string) host.Host {
	t.Helper()
	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatalf("generate identity for %s: %v", id, err)
	}
	h, err := libp2p.New(
		libp2p.Identity(key),
		libp2p.ListenAddrStrings("/ip4/127.0.0.1/tcp/0"),
	)
	if err != nil {
		t.Fatalf("start libp2p host %s: %v", id, err)
	}
	return h
}

func waitFor(t *testing.T, timeout time.Duration, condition func() bool, message string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal(message)
}

func TestThreeNodeRaftElectionCommitAndQuorumLoss(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	agents := []*integrationAgent{
		{id: "agent-a"},
		{id: "agent-b"},
		{id: "agent-c"},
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

	voterParts := make([]string, 0, len(agents))
	for _, agent := range agents {
		voterParts = append(voterParts, fmt.Sprintf("%s=%s", agent.id, agent.host.ID()))
	}
	voterConfig := ""
	for i, part := range voterParts {
		if i > 0 {
			voterConfig += ","
		}
		voterConfig += part
	}

	// Establish a fully connected transport graph before starting Raft.
	for i, source := range agents {
		for j, target := range agents {
			if i == j {
				continue
			}
			connectCtx, connectCancel := context.WithTimeout(ctx, 5*time.Second)
			err := source.host.Connect(connectCtx, peer.AddrInfo{
				ID:    target.host.ID(),
				Addrs: target.host.Addrs(),
			})
			connectCancel()
			if err != nil {
				t.Fatalf("connect %s to %s: %v", source.id, target.id, err)
			}
		}
	}

	for _, agent := range agents {
		agent.dataDir = t.TempDir()
		node, err := Open(ctx, agent.host, agent.id, agent.dataDir, voterConfig, "raft-integration-test")
		if err != nil {
			t.Fatalf("open Raft node %s: %v", agent.id, err)
		}
		agent.node = node
	}

	var leader *integrationAgent
	waitFor(t, 15*time.Second, func() bool {
		leaders := 0
		leader = nil
		for _, agent := range agents {
			if agent.node.IsLeader() {
				leaders++
				leader = agent
			}
		}
		return leaders == 1
	}, "three-node cluster did not elect exactly one leader")

	// Followers learn the elected leader through the first AppendEntries
	// heartbeat; do not assert this at the exact instant the leader self-elects.
	electedLeaderID := leader.id
	waitFor(t, 10*time.Second, func() bool {
		for _, agent := range agents {
			leaderID, _ := agent.node.Leader()
			if leaderID != electedLeaderID {
				return false
			}
		}
		return true
	}, "all three nodes did not converge on the same elected leader")

	order := []string{"agent-c", "agent-b", "agent-a"}
	if err := leader.node.SetPriorityOrder(ctx, order); err != nil {
		t.Fatalf("commit initial priority order: %v", err)
	}
	waitFor(t, 5*time.Second, func() bool {
		for _, agent := range agents {
			got := agent.node.PriorityOrder()
			if len(got) != len(order) || got[0] != order[0] {
				return false
			}
		}
		return true
	}, "committed priority order did not replicate to all three nodes")

	followers := make([]*integrationAgent, 0, 2)
	for _, agent := range agents {
		if agent != leader {
			followers = append(followers, agent)
		}
	}

	// Stop one follower, commit with the remaining 2/3 quorum, then restart
	// the stopped follower from the exact same durable data directory.
	if err := followers[0].node.Close(); err != nil {
		t.Fatalf("stop first follower: %v", err)
	}
	followers[0].node = nil
	order = []string{"agent-a", "agent-b", "agent-c"}
	if err := leader.node.SetPriorityOrder(ctx, order); err != nil {
		t.Fatalf("leader should commit with two of three voters: %v", err)
	}

	restarted, err := Open(ctx, followers[0].host, followers[0].id, followers[0].dataDir, voterConfig, "raft-integration-test")
	if err != nil {
		t.Fatalf("restart follower from durable Raft state: %v", err)
	}
	followers[0].node = restarted
	waitFor(t, 10*time.Second, func() bool {
		got := restarted.PriorityOrder()
		return len(got) == len(order) && got[0] == order[0] && got[1] == order[1] && got[2] == order[2]
	}, "restarted follower did not restore and catch up committed priority order")

	// With only one of the three configured voters left, local leadership
	// state alone must not authorize a commit or representative action.
	if err := followers[1].node.Close(); err != nil {
		t.Fatalf("stop second follower: %v", err)
	}
	followers[1].node = nil
	if err := followers[0].node.Close(); err != nil {
		t.Fatalf("stop restarted follower: %v", err)
	}
	followers[0].node = nil
	waitFor(t, 10*time.Second, func() bool {
		return leader.node.VerifyLeadership() != nil
	}, "leader incorrectly retained quorum authorization after both followers stopped")
}
