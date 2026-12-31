package p2p

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"errors"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/discovery/mdns"
	"github.com/libp2p/go-libp2p/p2p/discovery/routing"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	discoveryutil "github.com/libp2p/go-libp2p/p2p/discovery/util"
	pubsub "github.com/libp2p/go-libp2p-pubsub"

	"github.com/levanbongame01-hub/pi-node-agent/internal/pinode"
)

const (
	topicNamePrefix = "pi-node-agent/status/v1"
	rendezvousPrefix = "pi-node-agent-network-v1"
	maxInbound = 8
	maxOutbound = 8
	// MaxMessageBytes is the application-level ceiling for one P2P status message.
	MaxMessageBytes = 16 * 1024
	statusFreshnessWindow = 45 * time.Second
)

type Status struct {
	AgentID string `json:"agent_id"`
	PeerID string `json:"peer_id"`
	State string `json:"state"`
	UpdatedAt time.Time `json:"updated_at"`
	// Freshness is derived locally for snapshots and is never published as source data.
	Freshness string `json:"freshness,omitempty"`
	RAMUsagePercent *float64 `json:"ram_usage_percent,omitempty"`
	PiNode *pinode.Status `json:"pi_node,omitempty"`
}

type discoveryNotifee struct { h host.Host }
func (n *discoveryNotifee) HandlePeerFound(info peer.AddrInfo) {
	if info.ID == n.h.ID() { return }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := n.h.Connect(ctx, info); err != nil { log.Printf("p2p mDNS connect: %v", err) }
}

type Network struct {
	host host.Host
	dht *dht.IpfsDHT
	topic *pubsub.Topic
	sub *pubsub.Subscription
	agentID string
	networkID string
	rendezvous string
	groupAuthKey [sha256.Size]byte
	mu sync.RWMutex
	states map[string]Status
	cancel context.CancelFunc
}


// configuredRelayPeers loads operator-managed public Circuit Relay v2 peers.
// Each entry must be a complete libp2p multiaddress ending in /p2p/<peer-id>.
func configuredRelayPeers() ([]peer.AddrInfo, error) {
	raw := strings.TrimSpace(os.Getenv("P2P_RELAY_MULTIADDRS"))
	if raw == "" { return nil, nil }
	var peers []peer.AddrInfo
	seen := make(map[peer.ID]struct{})
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" { continue }
		info, err := peer.AddrInfoFromString(item)
		if err != nil { return nil, fmt.Errorf("invalid P2P_RELAY_MULTIADDRS entry: %w", err) }
		if _, ok := seen[info.ID]; ok { continue }
		seen[info.ID] = struct{}{}
		peers = append(peers, *info)
	}
	if len(peers) == 0 { return nil, errors.New("P2P_RELAY_MULTIADDRS contains no usable relay peers") }
	return peers, nil
}

func deriveGroupAuthKey(networkID, fcmToken string) [sha256.Size]byte {
	mac := hmac.New(sha256.New, []byte(fcmToken))
	_, _ = mac.Write([]byte("pi-node-agent/group-auth/v1\x00" + networkID))
	var key [sha256.Size]byte
	copy(key[:], mac.Sum(nil))
	return key
}

type signedStatus struct {
	Status Status "json:\"status\""
	MAC string "json:\"mac\""
}

func decodeAuthenticatedStatus(data, key []byte) (Status, error) {
	var envelope signedStatus
	if err := json.Unmarshal(data, &envelope); err != nil { return Status{}, err }
	envelope.Status.Freshness = ""
	payload, err := json.Marshal(envelope.Status)
	if err != nil { return Status{}, err }
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(payload)
	expected := mac.Sum(nil)
	provided, err := hex.DecodeString(envelope.MAC)
	if err != nil || len(provided) != len(expected) || subtle.ConstantTimeCompare(provided, expected) != 1 {
		return Status{}, errors.New("invalid Watch-ID group authentication")
	}
	return envelope.Status, nil
}

func groupNamespace(networkID string) string {
	sum := sha256.Sum256([]byte("pi-node-agent/p2p-group/v1\x00" + networkID))
	return hex.EncodeToString(sum[:16])
}

// StartInGroup starts discovery and status gossip only inside the supplied
// Watch-ID-derived NetworkID namespace. No global status topic is joined.
func StartInGroup(parent context.Context, agentID string, privateKey ed25519.PrivateKey, networkID, fcmToken string) (*Network, error) {
	key, err := crypto.UnmarshalEd25519PrivateKey(privateKey)
	if err != nil { return nil, err }
	networkID = strings.TrimSpace(networkID)
	if networkID == "" { return nil, errors.New("P2P group NetworkID is required") }
	if strings.TrimSpace(fcmToken) == "" { return nil, errors.New("P2P group authentication token is required") }
	groupTag := groupNamespace(networkID)
	groupAuthKey := deriveGroupAuthKey(networkID, fcmToken)
	topicName := topicNamePrefix + "/" + groupTag
	rendezvous := rendezvousPrefix + "/" + groupTag
	ctx, cancel := context.WithCancel(parent)
	port := strings.TrimSpace(os.Getenv("P2P_PORT"))
	if port == "" { port = "4001" }
	relayPeers, err := configuredRelayPeers()
	if err != nil { cancel(); return nil, err }
	options := []libp2p.Option{
		libp2p.Identity(key),
		libp2p.ListenAddrStrings("/ip4/0.0.0.0/tcp/"+port, "/ip4/0.0.0.0/udp/"+port+"/quic-v1"),
		libp2p.EnableHolePunching(),
	}
	if len(relayPeers) > 0 {
		options = append(options, libp2p.EnableAutoRelayWithStaticRelays(relayPeers))
	}
	h, err := libp2p.New(options...)
	if err != nil { cancel(); return nil, err }

	n := &Network{host:h, agentID:agentID, networkID:networkID, rendezvous:rendezvous, groupAuthKey:groupAuthKey, states:make(map[string]Status), cancel:cancel}
	n.states[agentID] = Status{AgentID:agentID, PeerID:h.ID().String(), State:"online", UpdatedAt:time.Now().UTC()}

	kad, err := dht.New(ctx, h, dht.Mode(dht.ModeAuto))
	if err != nil { h.Close(); cancel(); return nil, err }
	n.dht = kad
	if err = kad.Bootstrap(ctx); err != nil { log.Printf("p2p DHT bootstrap: %v", err) }

	ps, err := pubsub.NewGossipSub(ctx, h, pubsub.WithMaxMessageSize(MaxMessageBytes))
	if err != nil { kad.Close(); h.Close(); cancel(); return nil, err }
	topic, err := ps.Join(topicName)
	if err != nil { kad.Close(); h.Close(); cancel(); return nil, err }
	sub, err := topic.Subscribe()
	if err != nil { topic.Close(); kad.Close(); h.Close(); cancel(); return nil, err }
	n.topic, n.sub = topic, sub

	if os.Getenv("P2P_DISABLE_PEER_DISCOVERY") != "1" {
		mdnsService := mdns.NewMdnsService(h, rendezvous, &discoveryNotifee{h:h})
		if err := mdnsService.Start(); err != nil { log.Printf("p2p mDNS unavailable: %v", err) }
	}

	if raw := strings.TrimSpace(os.Getenv("P2P_BOOTSTRAP")); raw != "" {
		for _, addr := range strings.Split(raw, ",") {
			info, e := peer.AddrInfoFromString(strings.TrimSpace(addr))
			if e != nil { log.Printf("invalid P2P_BOOTSTRAP address: %v", e); continue }
			go func(pi peer.AddrInfo) {
				c, done := context.WithTimeout(ctx, 15*time.Second); defer done()
				if e := h.Connect(c, pi); e != nil { log.Printf("bootstrap connect: %v", e) }
			}(*info)
		}
	}

	if os.Getenv("P2P_DISABLE_PEER_DISCOVERY") != "1" {
		rd := routing.NewRoutingDiscovery(kad)
		go discoveryutil.Advertise(ctx, rd, rendezvous)
		go n.discoverDHT(ctx, rd)
	}
	go n.receive(ctx)
	go n.maintain(ctx)
	go n.publishLoop(ctx)
	return n, nil
}

func (n *Network) discoverDHT(ctx context.Context, rd *routing.RoutingDiscovery) {
	for {
		peers, err := discoveryutil.FindPeers(ctx, rd, n.rendezvous)
		if err == nil {
			for _, info := range peers {
				if info.ID == n.host.ID() { continue }
				if len(n.host.Network().ConnsToPeer(info.ID)) > 0 { continue }
				c, cancel := context.WithTimeout(ctx, 8*time.Second)
				err := n.host.Connect(c, info)
				cancel()
				if err != nil { log.Printf("p2p DHT peer connect: %v", err) }
			}
		}
		select { case <-ctx.Done(): return; case <-time.After(20*time.Second): }
	}
}

// validStatusOrigin binds a status claim to the authenticated libp2p
// publisher, not to the intermediate peer that forwarded the GossipSub message.
func validStatusOrigin(s Status, origin peer.ID) bool {
	return s.AgentID != "" && s.PeerID != "" && origin != "" && origin.String() == s.PeerID
}

func (n *Network) receive(ctx context.Context) {
	for {
		msg, err := n.sub.Next(ctx)
		if err != nil { return }
		if len(msg.Data) > MaxMessageBytes { continue }
		s, err := decodeAuthenticatedStatus(msg.Data, n.groupAuthKey[:])
		if err != nil { continue }
		// Freshness is computed by each receiver, never trusted from the wire.
		s.Freshness = ""
		// ReceivedFrom is the immediate forwarding peer. GetFrom is the
		// authenticated original publisher; checking ReceivedFrom here
		// breaks multi-hop GossipSub propagation.
		if !validStatusOrigin(s, msg.GetFrom()) { continue }
		if s.UpdatedAt.After(time.Now().Add(2*time.Minute)) || time.Since(s.UpdatedAt) > 2*time.Minute { continue }
		n.mu.Lock()
		old, ok := n.states[s.AgentID]
		// One AgentID must remain bound to the same authenticated libp2p PeerID.
		// Reject attempts to replace an existing Agent identity with another peer.
		if ok && old.PeerID != s.PeerID {
			n.mu.Unlock()
			continue
		}
		if !ok || s.UpdatedAt.After(old.UpdatedAt) { n.states[s.AgentID] = s }
		n.mu.Unlock()
	}
}

func (n *Network) publishLoop(ctx context.Context) {
	t := time.NewTicker(15*time.Second)
	defer t.Stop()
	for {
		n.publishLocalState()
		select { case <-ctx.Done(): return; case <-t.C: }
	}
}

// UpdateLocalStatus updates this Agent's live status. A nil value means RAM is unavailable.
func (n *Network) UpdateLocalStatus(ramUsagePercent *float64) {
	n.mu.Lock()
	s:=n.states[n.agentID]
	s.AgentID=n.agentID
	s.PeerID=n.host.ID().String()
	s.State="online"
	s.UpdatedAt=time.Now().UTC()
	s.RAMUsagePercent=ramUsagePercent
	n.states[n.agentID]=s
	n.mu.Unlock()
	n.publishLocalState()
}
// UpdateLocalPiNodeStatus replaces this Agent's current Pi Node status snapshot.
func (n *Network) UpdateLocalPiNodeStatus(status pinode.Status) {
	n.mu.Lock()
	s := n.states[n.agentID]
	s.AgentID = n.agentID
	s.PeerID = n.host.ID().String()
	s.State = "online"
	s.UpdatedAt = time.Now().UTC()
	s.PiNode = &status
	n.states[n.agentID] = s
	n.mu.Unlock()
	n.publishLocalState()
}

func encodeStatus(s Status, groupKey []byte) ([]byte, error) {
	s.Freshness = ""
	payload, err := json.Marshal(s)
	if err != nil { return nil, err }
	mac := hmac.New(sha256.New, groupKey)
	_, _ = mac.Write(payload)
	b, err := json.Marshal(signedStatus{Status:s, MAC:hex.EncodeToString(mac.Sum(nil))})
	if err != nil { return nil, err }
	if len(b) > MaxMessageBytes {
		return nil, fmt.Errorf("status message is %d bytes; maximum is %d", len(b), MaxMessageBytes)
	}
	return b, nil
}

func (n *Network) publishLocalState() {
	n.mu.RLock()
	s := n.states[n.agentID]
	n.mu.RUnlock()
	b, err := encodeStatus(s, n.groupAuthKey[:])
	if err != nil { log.Printf("p2p status not published: %v", err); return }
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := n.topic.Publish(ctx, b); err != nil { log.Printf("p2p publish status: %v", err) }
}

func (n *Network) publishState(state string) {
	s := Status{AgentID:n.agentID, PeerID:n.host.ID().String(), State:state, UpdatedAt:time.Now().UTC()}
	b, err := encodeStatus(s, n.groupAuthKey[:])
	if err != nil { log.Printf("p2p status not published: %v", err); return }
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := n.topic.Publish(ctx, b); err != nil { log.Printf("p2p publish status: %v", err) }
}

func (n *Network) maintain(ctx context.Context) {
	t := time.NewTicker(10*time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done(): return
		case <-t.C: n.enforceConnectionCaps()
		}
	}
}

func (n *Network) enforceConnectionCaps() {
	var inbound, outbound []network.Conn
	for _, c := range n.host.Network().Conns() {
		if c.Stat().Direction == network.DirInbound { inbound = append(inbound,c) } else if c.Stat().Direction == network.DirOutbound { outbound = append(outbound,c) }
	}
	closeExcess := func(conns []network.Conn, limit int) {
		if len(conns) <= limit { return }
		for _, c := range conns[limit:] { _ = c.Close() }
	}
	closeExcess(inbound, maxInbound)
	closeExcess(outbound, maxOutbound)
}

func (n *Network) PeerID() string { return n.host.ID().String() }

func (n *Network) Snapshot() []Status {
	n.mu.RLock()
	defer n.mu.RUnlock()
	out := make([]Status, 0, len(n.states))
	now := time.Now()
	for _, s := range n.states {
		age := now.Sub(s.UpdatedAt)
		if age < 0 || age <= statusFreshnessWindow {
			s.Freshness = "fresh"
		} else {
			// Keep the last known snapshot in RAM, but make its age explicit.
			s.Freshness = "stale"
		}
		out = append(out, s)
	}
	return out
}

// Representative selects the lexicographically smallest AgentID among fresh
// snapshots only. If no fresh Agent is known, there is no representative.
// This is a deterministic local choice, not a quorum election; network
// partitions can temporarily produce different representatives.
func (n *Network) Representative() string {
	states := n.Snapshot()
	leader := ""
	for _, s := range states {
		if s.Freshness != "fresh" {
			continue
		}
		if leader == "" || s.AgentID < leader {
			leader = s.AgentID
		}
	}
	return leader
}

func (n *Network) IsRepresentative() bool { return n.Representative() == n.agentID }

func (n *Network) Close() error {
	if n.cancel != nil { n.cancel() }
	if n.sub != nil { n.sub.Cancel() }
	if n.topic != nil { _ = n.topic.Close() }
	if n.dht != nil { _ = n.dht.Close() }
	if n.host != nil { return n.host.Close() }
	return nil
}
