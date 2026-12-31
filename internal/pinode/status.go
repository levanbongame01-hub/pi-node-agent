package pinode

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	horizonPort = "31401"
	peerPort = "31402"
)

type Status struct {
	NodeStatus     string    `json:"node_status"`
	HorizonStatus  string    `json:"horizon_status"`
	SyncStatus     string    `json:"sync_status"`
	CoreLedger     uint64    `json:"core_ledger"`
	IngestLedger   uint64    `json:"ingest_ledger"`
	PeerPortStatus string    `json:"peer_port_status"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type horizonRoot struct {
	NetworkPassphrase string `json:"network_passphrase"`
	CoreLatestLedger  uint64 `json:"core_latest_ledger"`
	IngestLatestLedger uint64 `json:"ingest_latest_ledger"`
}

// Discover checks only the local machine's standard Docker host names, default
// gateway, and loopback. It does not scan the LAN or access the Docker socket.
func Discover(ctx context.Context) Status {
	now := time.Now().UTC()
	result := Status{
		NodeStatus: "not_detected", HorizonStatus: "unreachable",
		SyncStatus: "unknown", PeerPortStatus: "unknown", UpdatedAt: now,
	}
	for _, host := range localHostCandidates() {
		root, err := readHorizon(ctx, host)
		if err != nil || !strings.HasPrefix(strings.ToLower(root.NetworkPassphrase), "pi ") {
			continue
		}
		result.NodeStatus = "detected"
		result.HorizonStatus = "online"
		result.CoreLedger = root.CoreLatestLedger
		result.IngestLedger = root.IngestLatestLedger
		result.SyncStatus = syncState(root.CoreLatestLedger, root.IngestLatestLedger)
		result.PeerPortStatus = checkTCP(ctx, net.JoinHostPort(host, peerPort))
		result.UpdatedAt = time.Now().UTC()
		return result
	}
	return result
}

func syncState(core, ingest uint64) string {
	if core == 0 && ingest == 0 {
		return "catching_up"
	}
	if core >= ingest && core-ingest > 5 || ingest > core && ingest-core > 5 {
		return "syncing"
	}
	return "synced"
}

func readHorizon(ctx context.Context, host string) (horizonRoot, error) {
	var root horizonRoot
	reqCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet,
		"http://"+net.JoinHostPort(host, horizonPort)+"/", nil)
	if err != nil { return root, err }
	resp, err := (&http.Client{Timeout: 1500*time.Millisecond}).Do(req)
	if err != nil { return root, err }
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK { return root, fmt.Errorf("Horizon returned %s", resp.Status) }
	if err := json.NewDecoder(resp.Body).Decode(&root); err != nil { return root, err }
	if root.NetworkPassphrase == "" { return root, errors.New("missing network passphrase") }
	return root, nil
}

func checkTCP(ctx context.Context, address string) string {
	d := net.Dialer{Timeout: 700*time.Millisecond}
	c, err := d.DialContext(ctx, "tcp", address)
	if err != nil { return "closed_or_unreachable" }
	_ = c.Close()
	return "open"
}

func localHostCandidates() []string {
	set := map[string]struct{}{"127.0.0.1": {}}
	for _, name := range []string{"host.docker.internal", "gateway.docker.internal"} {
		if ips, err := net.LookupIP(name); err == nil {
			for _, ip := range ips { if v := ip.To4(); v != nil { set[v.String()] = struct{}{} } }
		}
	}
	if gateway := defaultGateway(); gateway != "" { set[gateway] = struct{}{} }
	out := make([]string, 0, len(set))
	for host := range set { out = append(out, host) }
	sort.Strings(out)
	return out
}

func defaultGateway() string {
	b, err := os.ReadFile("/proc/net/route")
	if err != nil { return "" }
	for _, line := range strings.Split(string(b), "\n")[1:] {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[1] != "00000000" { continue }
		flags, err := strconv.ParseUint(fields[3], 16, 16)
		if err != nil || flags&2 == 0 { continue }
		raw, err := hex.DecodeString(fields[2])
		if err != nil || len(raw) != 4 { continue }
		return net.IPv4(raw[3], raw[2], raw[1], raw[0]).String()
	}
	return ""
}
