package p2p

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	libcrypto "github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"
)

func TestTwoAgentsExchangeOwnStatusAndRejectIdentitySpoof(t *testing.T) {
	// Use ephemeral listener ports so two hosts can run in one CI worker.
	if err := os.Setenv("P2P_PORT", "0"); err != nil { t.Fatal(err) }
	defer os.Unsetenv("P2P_PORT")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, keyA, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	_, keyB, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }

	a, err := StartInGroup(ctx, "agent-a", keyA, "watch-group-test")
	if err != nil { t.Fatalf("start agent A: %v", err) }
	defer a.Close()
	b, err := StartInGroup(ctx, "agent-b", keyB, "watch-group-test")
	if err != nil { t.Fatalf("start agent B: %v", err) }
	defer b.Close()

	connectCtx, connectCancel := context.WithTimeout(ctx, 10*time.Second)
	defer connectCancel()
	if err := a.host.Connect(connectCtx, peer.AddrInfo{ID:b.host.ID(), Addrs:b.host.Addrs()}); err != nil {
		t.Fatalf("connect agents: %v", err)
	}

	// Allow GossipSub to establish its mesh before publishing the state.
	time.Sleep(2*time.Second)
	a.publishState("degraded")

	waitUntil := time.Now().Add(12*time.Second)
	for time.Now().Before(waitUntil) {
		for _, s := range b.Snapshot() {
			if s.AgentID == "agent-a" && s.PeerID == a.PeerID() && s.State == "degraded" {
				goto received
			}
		}
		time.Sleep(100*time.Millisecond)
	}
	t.Fatal("agent B did not receive agent A's own status")

received:
	// Verify the same live-status path in the reverse direction.
	b.publishState("port-closed")
	reverseDeadline := time.Now().Add(12*time.Second)
	for time.Now().Before(reverseDeadline) {
		for _, s := range a.Snapshot() {
			if s.AgentID == "agent-b" && s.PeerID == b.PeerID() && s.State == "port-closed" {
				goto reverseReceived
			}
		}
		time.Sleep(100*time.Millisecond)
	}
	t.Fatal("agent A did not receive agent B's own status")

reverseReceived:
	// A connected peer must not be able to overwrite agent-b with agent-a's PeerID.
	forged, _ := json.Marshal(Status{
		AgentID: "agent-b",
		PeerID: a.PeerID(),
		State: "spoofed",
		UpdatedAt: time.Now().UTC().Add(time.Second),
	})
	publishCtx, publishCancel := context.WithTimeout(ctx, 3*time.Second)
	defer publishCancel()
	if err := a.topic.Publish(publishCtx, forged); err != nil {
		t.Fatalf("publish spoof test message: %v", err)
	}
	time.Sleep(500*time.Millisecond)

	for _, s := range b.Snapshot() {
		if s.AgentID == "agent-b" {
			if s.PeerID != b.PeerID() { t.Fatalf("agent-b peer identity changed: got %s want %s", s.PeerID, b.PeerID()) }
			if s.State == "spoofed" { t.Fatal("agent-b status was overwritten by another peer") }
			return
		}
	}
	t.Fatal("agent B's own status disappeared")
}

func TestRelayedStatusValidatesOriginalPublisherNotForwarder(t *testing.T) {
	// The helper compares authenticated peer IDs; these opaque values are
	// sufficient here because peer.ID is a string type.
	origin := peer.ID("peer-origin")
	forwarder := peer.ID("peer-forwarder")
	status := Status{AgentID: "agent-origin", PeerID: origin.String()}
	if !validStatusOrigin(status, origin) {
		t.Fatal("valid relayed status was rejected because its original publisher is not the forwarding peer")
	}
	if validStatusOrigin(status, forwarder) {
		t.Fatal("status was accepted when the authenticated publisher did not match the claimed Agent PeerID")
	}
}

func TestThreeAgentsRelayStatusAcrossTwoHopPath(t *testing.T) {
	if err := os.Setenv("P2P_PORT", "0"); err != nil { t.Fatal(err) }
	if err := os.Setenv("P2P_DISABLE_PEER_DISCOVERY", "1"); err != nil { t.Fatal(err) }
	defer os.Unsetenv("P2P_PORT")
	defer os.Unsetenv("P2P_DISABLE_PEER_DISCOVERY")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, keyA, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	_, keyB, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	_, keyC, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }

	a, err := StartInGroup(ctx, "agent-chain-a", keyA, "watch-chain-test")
	if err != nil { t.Fatalf("start A: %v", err) }
	defer a.Close()
	b, err := StartInGroup(ctx, "agent-chain-b", keyB, "watch-chain-test")
	if err != nil { t.Fatalf("start B: %v", err) }
	defer b.Close()
	c, err := StartInGroup(ctx, "agent-chain-c", keyC, "watch-chain-test")
	if err != nil { t.Fatalf("start C: %v", err) }
	defer c.Close()

	connectCtx, connectCancel := context.WithTimeout(ctx, 10*time.Second)
	defer connectCancel()
	if err := a.host.Connect(connectCtx, peer.AddrInfo{ID:b.host.ID(), Addrs:b.host.Addrs()}); err != nil {
		t.Fatalf("connect A to B: %v", err)
	}
	if err := b.host.Connect(connectCtx, peer.AddrInfo{ID:c.host.ID(), Addrs:c.host.Addrs()}); err != nil {
		t.Fatalf("connect B to C: %v", err)
	}
	if a.host.Network().Connectedness(c.host.ID()) == network.Connected {
		t.Fatal("A and C unexpectedly have a direct connection; test requires a two-hop path")
	}

	// Allow the two adjacent GossipSub peers to establish their mesh.
	time.Sleep(3*time.Second)
	a.UpdateLocalStatus(nil)

	deadline := time.Now().Add(15*time.Second)
	for time.Now().Before(deadline) {
		for _, status := range c.Snapshot() {
			if status.AgentID == "agent-chain-a" && status.PeerID == a.PeerID() {
				return
			}
		}
		time.Sleep(100*time.Millisecond)
	}
	t.Fatal("Agent C did not receive Agent A's status through Agent B")
}


func TestEncodeStatusEnforcesSixteenKiBLimit(t *testing.T) {
	under := Status{AgentID: "agent-a", PeerID: "peer-a", State: strings.Repeat("a", MaxMessageBytes/2)}
	if _, err := encodeStatus(under, mustLibp2pPrivateKey(t)); err != nil {
		t.Fatalf("expected a payload below 16 KiB to be accepted: %v", err)
	}
	over := Status{AgentID: "agent-a", PeerID: "peer-a", State: strings.Repeat("a", MaxMessageBytes)}
	if _, err := encodeStatus(over, mustLibp2pPrivateKey(t)); err == nil {
		t.Fatal("expected a payload exceeding 16 KiB to be rejected")
	}
}

func TestSnapshotRetainsLastKnownStatusAndMarksItStale(t *testing.T) {
	old := time.Now().Add(-statusFreshnessWindow - time.Second)
	n := &Network{
		agentID: "local-agent",
		states: map[string]Status{
			"remote-agent": {
				AgentID: "remote-agent", PeerID: "remote-peer",
				State: "online", UpdatedAt: old,
			},
		},
	}
	snapshot := n.Snapshot()
	if len(snapshot) != 1 {
		t.Fatalf("expected stale last-known status to remain cached, got %d entries", len(snapshot))
	}
	if snapshot[0].AgentID != "remote-agent" || snapshot[0].Freshness != "stale" {
		t.Fatalf("expected remote status marked stale, got %+v", snapshot[0])
	}
	if n.states["remote-agent"].Freshness != "" {
		t.Fatal("derived freshness must not be written back into the cached source status")
	}
}

func TestRepresentativeIgnoresStaleAgents(t *testing.T) {
	now := time.Now().UTC()
	n := &Network{
		agentID: "agent-stale",
		states: map[string]Status{
			"agent-stale": {AgentID: "agent-stale", PeerID: "peer-stale", UpdatedAt: now.Add(-statusFreshnessWindow - time.Second)},
			"agent-z":     {AgentID: "agent-z", PeerID: "peer-z", UpdatedAt: now},
			"agent-b":     {AgentID: "agent-b", PeerID: "peer-b", UpdatedAt: now},
		},
	}
	if got := n.Representative(); got != "agent-b" {
		t.Fatalf("expected the smallest fresh AgentID to be representative, got %q", got)
	}
}

func TestRepresentativeIsEmptyWhenAllAgentsAreStale(t *testing.T) {
	old := time.Now().UTC().Add(-statusFreshnessWindow - time.Second)
	n := &Network{
		agentID: "agent-stale",
		states: map[string]Status{
			"agent-stale": {AgentID: "agent-stale", PeerID: "peer-stale", UpdatedAt: old},
		},
	}
	if got := n.Representative(); got != "" {
		t.Fatalf("expected no representative when all known Agents are stale, got %q", got)
	}
	if n.IsRepresentative() {
		t.Fatal("a stale Agent must not identify itself as representative")
	}
}

func TestConfiguredRelayPeersRejectsInvalidAddress(t *testing.T) {
	if err := os.Setenv("P2P_RELAY_MULTIADDRS", "/ip4/127.0.0.1/tcp/not-a-port/p2p/invalid"); err != nil { t.Fatal(err) }
	defer os.Unsetenv("P2P_RELAY_MULTIADDRS")
	if _, err := configuredRelayPeers(); err == nil {
		t.Fatal("expected invalid relay multiaddress to be rejected")
	}
}

func TestConfiguredRelayPeersAllowsEmptyConfiguration(t *testing.T) {
	if err := os.Unsetenv("P2P_RELAY_MULTIADDRS"); err != nil { t.Fatal(err) }
	peers, err := configuredRelayPeers()
	if err != nil || len(peers) != 0 {
		t.Fatalf("expected no relay candidates without configuration, got %d, err=%v", len(peers), err)
	}
}


func TestGroupNamespaceIsDeterministicAndSeparated(t *testing.T) {
	if groupNamespace("watch-one") != groupNamespace("watch-one") {
		t.Fatal("same NetworkID produced a different group namespace")
	}
	if groupNamespace("watch-one") == groupNamespace("watch-two") {
		t.Fatal("different Watch-ID NetworkIDs produced the same group namespace")
	}
	if groupNamespace("") == "" { t.Fatal("group namespace must not be empty") }
}

func TestGossipStatusDoesNotCrossWatchIDGroups(t *testing.T) {
	if err := os.Setenv("P2P_PORT", "0"); err != nil { t.Fatal(err) }
	if err := os.Setenv("P2P_DISABLE_PEER_DISCOVERY", "1"); err != nil { t.Fatal(err) }
	defer os.Unsetenv("P2P_PORT")
	defer os.Unsetenv("P2P_DISABLE_PEER_DISCOVERY")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, keyA, err := ed25519.GenerateKey(rand.Reader); if err != nil { t.Fatal(err) }
	_, keyB, err := ed25519.GenerateKey(rand.Reader); if err != nil { t.Fatal(err) }
	_, keyC, err := ed25519.GenerateKey(rand.Reader); if err != nil { t.Fatal(err) }

	a, err := StartInGroup(ctx, "agent-group-a", keyA, "watch-group-one"); if err != nil { t.Fatal(err) }; defer a.Close()
	b, err := StartInGroup(ctx, "agent-group-b", keyB, "watch-group-one"); if err != nil { t.Fatal(err) }; defer b.Close()
	c, err := StartInGroup(ctx, "agent-group-c", keyC, "watch-group-two"); if err != nil { t.Fatal(err) }; defer c.Close()

	connectCtx, connectCancel := context.WithTimeout(ctx, 10*time.Second); defer connectCancel()
	for _, target := range []*Network{b, c} {
		if err := a.host.Connect(connectCtx, peer.AddrInfo{ID: target.host.ID(), Addrs: target.host.Addrs()}); err != nil {
			t.Fatalf("connect peers: %v", err)
		}
	}
	time.Sleep(3*time.Second)
	a.publishState("group-one-only")

	deadline := time.Now().Add(12*time.Second)
	for time.Now().Before(deadline) {
		received := false
		for _, s := range b.Snapshot() { if s.AgentID == "agent-group-a" && s.State == "group-one-only" { received = true } }
		if received { break }
		time.Sleep(100*time.Millisecond)
	}
	found := false
	for _, s := range b.Snapshot() { if s.AgentID == "agent-group-a" && s.State == "group-one-only" { found = true } }
	if !found { t.Fatal("same Watch-ID group did not receive live status") }

	for _, s := range c.Snapshot() {
		if s.AgentID == "agent-group-a" && s.State == "group-one-only" {
			t.Fatal("status crossed into a different Watch-ID group")
		}
	}
}


func TestAuthenticatedStatusUsesAgentEd25519IdentityNotFCM(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	signer, err := libcrypto.UnmarshalEd25519PrivateKey(priv)
	if err != nil { t.Fatal(err) }
	verifier, err := libcrypto.UnmarshalEd25519PublicKey(pub)
	if err != nil { t.Fatal(err) }
	status := Status{AgentID:"agent-auth", PeerID:"peer-auth", State:"online", UpdatedAt:time.Now().UTC()}
	wire, err := encodeStatus(status, signer)
	if err != nil { t.Fatal(err) }
	if _, err := decodeAuthenticatedStatus(wire, verifier); err != nil { t.Fatalf("valid Agent signature rejected: %v", err) }
	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	otherVerifier, err := libcrypto.UnmarshalEd25519PublicKey(otherPub)
	if err != nil { t.Fatal(err) }
	if _, err := decodeAuthenticatedStatus(wire, otherVerifier); err == nil { t.Fatal("signature verified with another Agent's public key") }
	if strings.Contains(string(wire), "fcm") || strings.Contains(string(wire), "token") { t.Fatal("FCM-related data appeared in P2P status") }
}
func mustLibp2pPrivateKey(t *testing.T) libcrypto.PrivKey {
	t.Helper()
	_, raw, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	key, err := libcrypto.UnmarshalEd25519PrivateKey(raw)
	if err != nil { t.Fatal(err) }
	return key
}
