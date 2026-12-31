package main

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	stdnet "net" 
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/levanbongame01-hub/pi-node-agent/internal/linkage"
	"github.com/levanbongame01-hub/pi-node-agent/internal/p2p"
	"github.com/levanbongame01-hub/pi-node-agent/internal/pinode"
	"github.com/levanbongame01-hub/pi-node-agent/internal/system"
)

const (
	dmiDir = "/sys/class/dmi/id"
	keyInfo = "pi-node-agent/hardware-identity/v1"
)

type hardwareIdentity struct {
	Source string `json:"source"`
	Fingerprint string `json:"hardware_fingerprint"`
	PublicKey string `json:"public_key_ed25519"`
	AgentID string `json:"agent_id"`
	KeyStorage string `json:"private_key_storage"`
}

func readFirst(paths ...string) string {
	for _, p := range paths {
		b, err := os.ReadFile(filepath.Clean(p)); if err != nil { continue }
		v := strings.TrimSpace(string(b))
		if v != "" && !strings.EqualFold(v,"none") && !strings.EqualFold(v,"default string") && v != "00000000-0000-0000-0000-000000000000" { return strings.ToLower(v) }
	}
	return ""
}

func collectHardwareMaterial() ([]byte,string,error) {
	fields := []struct{name,value string}{
		{"product_uuid",readFirst(dmiDir+"/product_uuid")},
		{"product_serial",readFirst(dmiDir+"/product_serial")},
		{"board_serial",readFirst(dmiDir+"/board_serial")},
		{"chassis_serial",readFirst(dmiDir+"/chassis_serial")},
	}
	var parts []string
	for _, f := range fields { if f.value!="" { parts=append(parts,f.name+"="+f.value) } }
	if len(parts)==0 { return nil,"",errors.New("no stable DMI hardware identifier is visible; refusing to generate a weak identity") }
	material:=strings.Join(parts,"\n"); sum:=sha256.Sum256([]byte(material))
	return sum[:],"linux-dmi:"+strings.Join(fieldNames(parts),"+"),nil
}
func fieldNames(parts []string) []string {
	out:=make([]string,0,len(parts))
	for _,p:=range parts { if i:=strings.IndexByte(p,'='); i>=0 { out=append(out,p[:i]) } }
	return out
}
func deriveSeed(material []byte) []byte {
	extract:=hmac.New(sha256.New,[]byte(keyInfo)); _,_=extract.Write(material); prk:=extract.Sum(nil)
	expand:=hmac.New(sha256.New,prk); _,_=expand.Write([]byte("ed25519-seed-v1")); _,_=expand.Write([]byte{1})
	return expand.Sum(nil)[:ed25519.SeedSize]
}
func buildIdentity() (hardwareIdentity,ed25519.PrivateKey,error) {
	material,source,err:=collectHardwareMaterial(); if err!=nil { return hardwareIdentity{},nil,err }
	seed:=deriveSeed(material); defer zero(seed)
	priv:=ed25519.NewKeyFromSeed(seed); pub:=priv.Public().(ed25519.PublicKey)
	fp:=sha256.Sum256(material)
	return hardwareIdentity{Source:source,Fingerprint:hex.EncodeToString(fp[:]),PublicKey:hex.EncodeToString(pub),AgentID:"agent_"+hex.EncodeToString(fp[:8]),KeyStorage:"ephemeral RAM only; never written to disk"},priv,nil
}
func zero(b []byte) { for i:=range b { b[i]=0 } }

func main() {
	id,signingKey,err:=buildIdentity(); if err!=nil { log.Fatal(err) }; defer zero(signingKey)
	ctx,cancel:=context.WithCancel(context.Background()); defer cancel()
	linkageManager:=linkage.NewManager()
	pairingCode,pairingExpires,pairingErr:=linkageManager.NewPairingCode(time.Now())
	if pairingErr!=nil { log.Fatalf("create initial pairing code: %v",pairingErr) }
	log.Printf("LOCAL PAIRING CODE: %s (expires %s; do not share publicly)",pairingCode,pairingExpires.UTC().Format(time.RFC3339))

	var networkMu sync.RWMutex
	var p2pNet *p2p.Network
	activeNetworkID:=""
	desiredNetworkID:=""
	activateGroup:=func(networkID, _ string) {
		networkMu.Lock()
		defer networkMu.Unlock()
		if networkID=="" { return }
		desiredNetworkID=networkID
		if p2pNet!=nil && activeNetworkID==networkID { return }
		if p2pNet!=nil { _=p2pNet.Close(); p2pNet=nil }
		next,err:=p2p.StartInGroup(ctx,id.AgentID,signingKey,networkID)
		if err!=nil { activeNetworkID=""; log.Printf("start Watch-ID P2P group: %v",err); return }
		p2pNet=next
		activeNetworkID=networkID
		log.Printf("Agent joined isolated Watch-ID P2P group %s; peer %s",networkID,next.PeerID())
	}
	defer func(){ networkMu.Lock(); defer networkMu.Unlock(); if p2pNet!=nil { _=p2pNet.Close() } }()
	go func(){
		ticker:=time.NewTicker(15*time.Second); defer ticker.Stop()
		for {
			select {
			case <-ctx.Done(): return
			case <-ticker.C:
				networkMu.RLock(); current:=p2pNet; desired:=desiredNetworkID; networkMu.RUnlock()
				if current==nil { if desired!="" { activateGroup(desired,linkageManager.FCMToken()) }; continue }
				percent,err:=system.ReadRAMUsagePercent()
				if err!=nil { current.UpdateLocalStatus(nil) } else { current.UpdateLocalStatus(&percent) }
				current.UpdateLocalPiNodeStatus(pinode.Discover(ctx))
			}
		}
	}()

	port:=strings.TrimSpace(os.Getenv("PORT")); if port=="" { port="8080" }
	apiAddr:=strings.TrimSpace(os.Getenv("API_LISTEN_ADDR")); if apiAddr=="" { apiAddr="127.0.0.1:"+port }
	allowedOrigins:=[]string{}
	for _, origin:=range strings.Split(os.Getenv("WEBAPP_ALLOWED_ORIGINS"),",") { if strings.TrimSpace(origin)!="" { allowedOrigins=append(allowedOrigins,strings.TrimSpace(origin)) } }
	apiHooks:=linkage.APIHooks{
		OnLinked:activateGroup,
		Status:func() any {
			networkMu.RLock(); current:=p2pNet; networkMu.RUnlock()
			if current==nil { return map[string]any{"linked":false} }
			for _, status:=range current.Snapshot() { if status.AgentID==id.AgentID { return status } }
			return nil
		},
		Agents:func() []any {
			networkMu.RLock(); current:=p2pNet; networkMu.RUnlock()
			out:=[]any{}
			if current!=nil { for _, status:=range current.Snapshot() { out=append(out,status) } }
			return out
		},
		Network:func() any {
			networkMu.RLock(); current:=p2pNet; networkMu.RUnlock()
			if current==nil { return map[string]any{"linked":false,"connected_peers":0} }
			snapshot:=current.Snapshot()
			leader,term,authorized:=current.RaftLeadership()
			return map[string]any{"linked":true,"peer_id":current.PeerID(),"connected_peers":len(snapshot)-1,"representative_agent_id":leader,"backup_representative_agent_id":current.BackupRepresentative(),"priority_order":current.RaftPriorityOrder(),"raft_term":term,"raft_authorized_here":authorized}
		},
		PriorityOrder:func() []string {
			networkMu.RLock(); current:=p2pNet; networkMu.RUnlock()
			if current==nil { return nil }
			return current.RaftPriorityOrder()
		},
		BackupCandidate:func() string {
			networkMu.RLock(); current:=p2pNet; networkMu.RUnlock()
			if current==nil { return "" }
			return current.BackupRepresentative()
		},
		SetPriorityOrder:func(ctx context.Context,ids []string) error {
			networkMu.RLock(); current:=p2pNet; networkMu.RUnlock()
			if current==nil { return errors.New("P2P group is not active") }
			return current.SetRaftPriorityOrder(ctx,ids)
		},
	}
	http.Handle("/api/v1/",linkage.NewAPI(linkageManager,allowedOrigins,apiHooks))

	authLocalAPI:=func(r *http.Request) bool {
		const prefix="Bearer "
		value:=r.Header.Get("Authorization")
		if !strings.HasPrefix(value,prefix) { return false }
		return linkageManager.AuthenticateCredential(strings.TrimSpace(strings.TrimPrefix(value,prefix)))
	}
	http.HandleFunc("/healthz",func(w http.ResponseWriter,r *http.Request) { w.Header().Set("Content-Type","application/json"); _,_=w.Write([]byte(`{"status":"ok"}`)) })
	http.HandleFunc("/identity",func(w http.ResponseWriter,r *http.Request) {
		if r.Method!=http.MethodGet { http.Error(w,"method not allowed",http.StatusMethodNotAllowed); return }
		if !authLocalAPI(r) { http.Error(w,"unauthorized",http.StatusUnauthorized); return }
		w.Header().Set("Content-Type","application/json"); _=json.NewEncoder(w).Encode(id)
	})
	http.HandleFunc("/p2p/status",func(w http.ResponseWriter,r *http.Request) {
		if r.Method!=http.MethodGet { http.Error(w,"method not allowed",http.StatusMethodNotAllowed); return }
		if !authLocalAPI(r) { http.Error(w,"unauthorized",http.StatusUnauthorized); return }
		w.Header().Set("Content-Type","application/json")
		networkMu.RLock(); current:=p2pNet; networkMu.RUnlock()
		if current==nil { _=json.NewEncoder(w).Encode(map[string]any{"linked":false,"agents":[]any{}}); return }
		snapshot:=current.Snapshot()
		leader,term,authorized:=current.RaftLeadership()
		_ = json.NewEncoder(w).Encode(struct {
			Representative string `json:"representative_agent_id"`
			BackupRepresentative string `json:"backup_representative_agent_id"`
			PriorityOrder []string `json:"priority_order"`
			RaftTerm uint64 `json:"raft_term"`
			RaftAuthorizedHere bool `json:"raft_authorized_here"`
			ConnectedPeers int `json:"connected_peers"`
			Agents []p2p.Status `json:"agents"`
		}{leader,current.BackupRepresentative(),current.RaftPriorityOrder(),term,authorized,len(snapshot)-1,snapshot})
	})
	certFile:=strings.TrimSpace(os.Getenv("AGENT_TLS_CERT_FILE"))
	keyFile:=strings.TrimSpace(os.Getenv("AGENT_TLS_KEY_FILE"))
	if (certFile=="") != (keyFile=="") { log.Fatal("AGENT_TLS_CERT_FILE and AGENT_TLS_KEY_FILE must be configured together") }
	server:=&http.Server{Addr:apiAddr,Handler:http.DefaultServeMux,ReadHeaderTimeout:5*time.Second,ReadTimeout:15*time.Second,WriteTimeout:15*time.Second,IdleTimeout:60*time.Second,MaxHeaderBytes:16*1024,TLSConfig:&tls.Config{MinVersion:tls.VersionTLS12}}
	fmt.Printf("Pi Node Agent API listening on %s; P2P starts only after Watch-ID pairing\n",apiAddr)
	if certFile!="" {
		log.Fatal(server.ListenAndServeTLS(certFile,keyFile))
	}
	host,_,splitErr:=stdnet.SplitHostPort(apiAddr)
	if splitErr!=nil { log.Fatalf("invalid API_LISTEN_ADDR: %v",splitErr) }
	ip:=stdnet.ParseIP(host)
	isLoopback:=host=="localhost" || (ip!=nil && ip.IsLoopback())
	if !isLoopback { log.Fatal("refusing to expose Agent API without trusted TLS; configure AGENT_TLS_CERT_FILE and AGENT_TLS_KEY_FILE") }
	log.Printf("WARNING: Agent API is HTTP on loopback only; LAN pairing is unavailable until trusted TLS is configured")
	log.Fatal(server.ListenAndServe())
}
