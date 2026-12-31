package p2p

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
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

	a, err := Start(ctx, "agent-a", keyA)
	if err != nil { t.Fatalf("start agent A: %v", err) }
	defer a.Close()
	b, err := Start(ctx, "agent-b", keyB)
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
	origin, err := peer.Decode("12D3KooWJ5f8Y6FQ8v6xJgV7p9Yp8z7V7q7m2f3k5d6s8a9b1c2d")
	if err != nil {
		t.Fatalf("decode origin peer ID: %v", err)
	}
	forwarder, err := peer.Decode("12D3KooWJ7f8Y6FQ8v6xJgV7p9Yp8z7V7q7m2f3k5d6s8a9b1c2d")
	if err != nil {
		t.Fatalf("decode forwarder peer ID: %v", err)
	}
	status := Status{AgentID: "agent-origin", PeerID: origin.String()}
	if !validStatusOrigin(status, origin) {
		t.Fatal("valid relayed status was rejected because its original publisher is not the forwarding peer")
	}
	if validStatusOrigin(status, forwarder) {
		t.Fatal("status was accepted when the authenticated publisher did not match the claimed Agent PeerID")
	}
}
