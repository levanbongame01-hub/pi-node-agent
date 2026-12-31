package p2p

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"testing"
	"time"

	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	libcrypto "github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
)

func TestConnectionCapsEnforceEightInboundAndOutbound(t *testing.T) {
	t.Run("inbound", func(t *testing.T) {
		target := newTCPTestHost(t)
		remotes := make([]interface{ Close() error }, 0, 10)
		for i := 0; i < 10; i++ {
			remote := newTCPTestHost(t)
			remotes = append(remotes, remote)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err := remote.Connect(ctx, peer.AddrInfo{ID: target.ID(), Addrs: target.Addrs()})
			cancel()
			if err != nil { t.Fatalf("connect inbound peer %d: %v", i, err) }
		}
		defer target.Close()
		defer func() { for _, remote := range remotes { _ = remote.Close() } }()
		n := &Network{host: target}
		n.enforceConnectionCaps()
		waitForDirectionCount(t, target, network.DirInbound, maxInbound)
	})

	t.Run("outbound", func(t *testing.T) {
		source := newTCPTestHost(t)
		remotes := make([]interface{ Close() error }, 0, 10)
		for i := 0; i < 10; i++ {
			remote := newTCPTestHost(t)
			remotes = append(remotes, remote)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err := source.Connect(ctx, peer.AddrInfo{ID: remote.ID(), Addrs: remote.Addrs()})
			cancel()
			if err != nil { t.Fatalf("connect outbound peer %d: %v", i, err) }
		}
		defer source.Close()
		defer func() { for _, remote := range remotes { _ = remote.Close() } }()
		n := &Network{host: source}
		n.enforceConnectionCaps()
		waitForDirectionCount(t, source, network.DirOutbound, maxOutbound)
	})
}

func newTCPTestHost(t *testing.T) host.Host {
	t.Helper()
	h, err := libp2p.New(libp2p.ListenAddrStrings("/ip4/127.0.0.1/tcp/0"))
	if err != nil { t.Fatalf("create libp2p test host: %v", err) }
	return h
}

func waitForDirectionCount(t *testing.T, h host.Host, direction network.Direction, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		count := 0
		for _, conn := range h.Network().Conns() {
			if conn.Stat().Direction == direction { count++ }
		}
		if count == want { return }
		time.Sleep(20 * time.Millisecond)
	}
	count := 0
	for _, conn := range h.Network().Conns() {
		if conn.Stat().Direction == direction { count++ }
	}
	t.Fatalf("connection count for direction %v = %d, want %d", direction, count, want)
}

func TestAuthenticatedStatusRejectsPayloadTampering(t *testing.T) {
	_, raw, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	signer, err := libcrypto.UnmarshalEd25519PrivateKey(raw)
	if err != nil { t.Fatal(err) }
	wire, err := encodeStatus(Status{AgentID: "agent-signed", PeerID: "peer-signed", State: "online", UpdatedAt: time.Now().UTC()}, signer)
	if err != nil { t.Fatal(err) }
	var envelope signedStatus
	if err := json.Unmarshal(wire, &envelope); err != nil { t.Fatal(err) }
	envelope.Status.State = "tampered"
	tampered, err := json.Marshal(envelope)
	if err != nil { t.Fatal(err) }
	if _, err := decodeAuthenticatedStatus(tampered, signer.GetPublic()); err == nil {
		t.Fatal("modified status payload passed Ed25519 signature verification")
	}
}
