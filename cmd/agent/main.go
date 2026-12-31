package main

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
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
	net,err:=p2p.Start(ctx,id.AgentID,signingKey); if err!=nil { log.Fatalf("start P2P: %v",err) }; defer net.Close();
	// Publish only host OS RAM usage, never the Agent container limit.
	updateRAM:=func(){
		percent,err:=system.ReadRAMUsagePercent()
		if err!=nil{log.Printf("read host OS RAM usage: %v",err);net.UpdateLocalStatus(nil);return}
		net.UpdateLocalStatus(&percent)
	}
	updateRAM()
	updatePiNodeStatus := func() {
		status := pinode.Discover(ctx)
		if status.NodeStatus == "detected" {
			log.Printf("Pi Node detected: Horizon %s, sync %s, core ledger %d, ingest ledger %d, peer port %s", status.HorizonStatus, status.SyncStatus, status.CoreLedger, status.IngestLedger, status.PeerPortStatus)
		}
		net.UpdateLocalPiNodeStatus(status)
	}
	updatePiNodeStatus()
	go func(){
		ticker:=time.NewTicker(15*time.Second);defer ticker.Stop()
		for{select{case <-ctx.Done():return;case <-ticker.C:updateRAM();updatePiNodeStatus()}}
	}()


	port:=strings.TrimSpace(os.Getenv("PORT")); if port=="" { port="8080" }
	apiAddr:=strings.TrimSpace(os.Getenv("API_LISTEN_ADDR")); if apiAddr=="" { apiAddr="127.0.0.1:"+port }
	linkageManager:=linkage.NewManager()
	pairingCode,pairingExpires,pairingErr:=linkageManager.NewPairingCode(time.Now())
	if pairingErr!=nil { log.Fatalf("create initial pairing code: %v",pairingErr) }
	log.Printf("LOCAL PAIRING CODE: %s (expires %s; do not share publicly)",pairingCode,pairingExpires.UTC().Format(time.RFC3339))
	allowedOrigins:=[]string{}
	for _, origin:=range strings.Split(os.Getenv("WEBAPP_ALLOWED_ORIGINS"),",") { if strings.TrimSpace(origin)!="" { allowedOrigins=append(allowedOrigins,strings.TrimSpace(origin)) } }
	http.Handle("/api/v1/",linkage.NewAPI(linkageManager,allowedOrigins))
	http.HandleFunc("/healthz",func(w http.ResponseWriter,r *http.Request) { w.Header().Set("Content-Type","application/json"); _,_=w.Write([]byte(`{"status":"ok"}`)) })
	http.HandleFunc("/identity",func(w http.ResponseWriter,r *http.Request) {
		if r.Method!=http.MethodGet { http.Error(w,"method not allowed",http.StatusMethodNotAllowed); return }
		w.Header().Set("Content-Type","application/json"); _=json.NewEncoder(w).Encode(id)
	})
	http.HandleFunc("/p2p/status",func(w http.ResponseWriter,r *http.Request) {
		if r.Method!=http.MethodGet { http.Error(w,"method not allowed",http.StatusMethodNotAllowed); return }
		w.Header().Set("Content-Type","application/json")
		_ = json.NewEncoder(w).Encode(struct {
			Representative string `json:"representative_agent_id"`
			IsRepresentative bool `json:"is_representative"`
			ConnectedPeers int `json:"connected_peers"`
			Agents []p2p.Status `json:"agents"`
		}{net.Representative(),net.IsRepresentative(),len(net.Snapshot())-1,net.Snapshot()})
	})
	certFile:=strings.TrimSpace(os.Getenv("AGENT_TLS_CERT_FILE"))
	keyFile:=strings.TrimSpace(os.Getenv("AGENT_TLS_KEY_FILE"))
	if (certFile=="") != (keyFile=="") { log.Fatal("AGENT_TLS_CERT_FILE and AGENT_TLS_KEY_FILE must be configured together") }
	server:=&http.Server{Addr:apiAddr,Handler:http.DefaultServeMux,ReadHeaderTimeout:5*time.Second,IdleTimeout:60*time.Second}
	fmt.Printf("Pi Node Agent API listening on %s; libp2p peer %s\n",apiAddr,net.PeerID())
	if certFile!="" {
		log.Fatal(server.ListenAndServeTLS(certFile,keyFile))
	}
	host,_,splitErr:=stdnet.SplitHostPort(apiAddr)
	if splitErr!=nil { log.Fatalf("invalid API_LISTEN_ADDR: %v",splitErr) }
	ip:=stdnet.ParseIP(host)
	if host!="" && host!="localhost" && (ip==nil || !ip.IsLoopback()) { log.Fatal("refusing to expose Agent API without trusted TLS; configure AGENT_TLS_CERT_FILE and AGENT_TLS_KEY_FILE") }
	log.Printf("WARNING: Agent API is HTTP on loopback only; LAN pairing is unavailable until trusted TLS is configured")
	log.Fatal(server.ListenAndServe())
}
