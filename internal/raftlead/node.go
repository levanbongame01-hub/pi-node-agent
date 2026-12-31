package raftlead

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	raftboltdb "github.com/hashicorp/raft-boltdb/v2"
	"github.com/hashicorp/raft"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
)

type Voter struct {
	AgentID string
	PeerID string
}

type State struct {
	PriorityOrder []string `json:"priority_order,omitempty"`
}

type command struct {
	Type string `json:"type"`
	PriorityOrder []string `json:"priority_order,omitempty"`
}

type FSM struct {
	mu sync.RWMutex
	state State
}

func (f *FSM) Apply(entry *raft.Log) interface{} {
	var c command
	if err:=json.Unmarshal(entry.Data,&c); err!=nil { return err }
	switch c.Type {
	case "priority_order":
		seen:=make(map[string]struct{},len(c.PriorityOrder))
		for _,id:=range c.PriorityOrder {
			if strings.TrimSpace(id)=="" { return errors.New("priority order contains an empty Agent ID") }
			if _,ok:=seen[id];ok { return fmt.Errorf("priority order contains duplicate Agent ID %q",id) }
			seen[id]=struct{}{}
		}
		f.mu.Lock(); f.state.PriorityOrder=append([]string(nil),c.PriorityOrder...); f.mu.Unlock()
		return nil
	default: return fmt.Errorf("unknown Raft command %q",c.Type)
	}
}

type fsmSnapshot struct { state State }
func (f *FSM) Snapshot() (raft.FSMSnapshot,error) {
	f.mu.RLock(); defer f.mu.RUnlock()
	return &fsmSnapshot{state:State{PriorityOrder:append([]string(nil),f.state.PriorityOrder...)}},nil
}
func (s *fsmSnapshot) Persist(sink raft.SnapshotSink) error {
	data,err:=json.Marshal(s.state)
	if err==nil { _,err=sink.Write(data) }
	if err!=nil { _=sink.Cancel(); return err }
	return sink.Close()
}
func (s *fsmSnapshot) Release() {}
func (f *FSM) Restore(reader io.ReadCloser) error {
	defer reader.Close()
	var state State
	if err:=json.NewDecoder(reader).Decode(&state);err!=nil{return err}
	f.mu.Lock(); f.state=state; f.mu.Unlock()
	return nil
}
func (f *FSM) State() State {
	f.mu.RLock(); defer f.mu.RUnlock()
	return State{PriorityOrder:append([]string(nil),f.state.PriorityOrder...)}
}

type Node struct {
	raft *raft.Raft
	transport *raft.NetworkTransport
	store *raftboltdb.BoltStore
	fsm *FSM
	closeOnce sync.Once
	closeErr error
}

func ParseVoters(raw string) ([]Voter,error) {
	parts:=strings.Split(strings.TrimSpace(raw),",")
	out:=make([]Voter,0,len(parts))
	agents:=map[string]bool{}
	peers:=map[string]bool{}
	for _,part:=range parts {
		part=strings.TrimSpace(part); if part=="" { continue }
		pair:=strings.SplitN(part,"=",2)
		if len(pair)!=2 { return nil,fmt.Errorf("invalid voter %q: expected AgentID=PeerID",part) }
		v:=Voter{AgentID:strings.TrimSpace(pair[0]),PeerID:strings.TrimSpace(pair[1])}
		if v.AgentID=="" || v.PeerID=="" { return nil,fmt.Errorf("invalid voter %q: AgentID and PeerID are required",part) }
		if agents[v.AgentID] || peers[v.PeerID] { return nil,fmt.Errorf("duplicate AgentID or PeerID in voter list") }
		agents[v.AgentID]=true; peers[v.PeerID]=true; out=append(out,v)
	}
	sort.Slice(out,func(i,j int)bool{return out[i].AgentID<out[j].AgentID})
	if len(out)<2 { return nil,errors.New("initial Raft configuration requires at least two voters; a single Agent cannot authorize a cluster representative") }
	return out,nil
}

// Open starts a durable Raft node over authenticated libp2p streams. initialVoters
// is the configured voter allowlist and must match the committed voter set. Each
// item must be AgentID=libp2pPeerID; all Agents must use the same configuration.
func Open(ctx context.Context, h host.Host, agentID, dataDir, initialVoters, groupNamespace string) (*Node,error) {
	if h==nil { return nil,errors.New("libp2p host is required") }
	if strings.TrimSpace(agentID)=="" { return nil,errors.New("AgentID is required") }
	if strings.TrimSpace(dataDir)=="" { return nil,errors.New("durable Raft data directory is required") }
	if err:=os.MkdirAll(dataDir,0700);err!=nil{return nil,fmt.Errorf("create Raft data directory: %w",err)}
	if err:=os.Chmod(dataDir,0700);err!=nil{return nil,fmt.Errorf("secure Raft data directory: %w",err)}

	voters,parseErr:=ParseVoters(initialVoters)
	if parseErr!=nil { return nil,parseErr }
	allowedPeers:=make(map[peer.ID]struct{},len(voters))
	foundLocal:=false
	for _,v:=range voters {
		peerID,decodeErr:=peer.Decode(v.PeerID)
		if decodeErr!=nil { return nil,fmt.Errorf("invalid libp2p PeerID for voter %s: %w",v.AgentID,decodeErr) }
		allowedPeers[peerID]=struct{}{}
		if v.AgentID==agentID {
			foundLocal=true
			if v.PeerID!=h.ID().String() { return nil,errors.New("local AgentID is paired with a different libp2p PeerID in RAFT_INITIAL_VOTERS") }
		}
	}
	if !foundLocal { return nil,errors.New("local Agent is missing from RAFT_INITIAL_VOTERS") }
	store,err:=raftboltdb.NewBoltStore(filepath.Join(dataDir,"raft.db")); if err!=nil{return nil,fmt.Errorf("open durable Raft store: %w",err)}
	cleanup:=func(){_ = store.Close()}
	snapshots,err:=raft.NewFileSnapshotStore(dataDir,2,io.Discard); if err!=nil{cleanup();return nil,fmt.Errorf("open Raft snapshots: %w",err)}
	layer:=newStreamLayer(h,groupNamespace,allowedPeers)
	transport:=raft.NewNetworkTransport(layer,3,5*time.Second,io.Discard)
	fsm:=&FSM{}
	cfg:=raft.DefaultConfig()
	cfg.LocalID=raft.ServerID(agentID)
	cfg.ProtocolVersion=raft.ProtocolVersionMax
	cfg.HeartbeatTimeout=3*time.Second
	cfg.ElectionTimeout=3*time.Second
	cfg.LeaderLeaseTimeout=1500*time.Millisecond
	cfg.CommitTimeout=100*time.Millisecond
	cfg.SnapshotInterval=30*time.Second
	cfg.SnapshotThreshold=256
	cfg.TrailingLogs=256
	cfg.LogOutput=io.Discard

	hasState,err:=raft.HasExistingState(store,store,snapshots)
	if err!=nil { _=transport.Close();cleanup();return nil,fmt.Errorf("inspect durable Raft state: %w",err) }
	if !hasState {
		servers:=make([]raft.Server,0,len(voters))
		for _,v:=range voters {
			servers=append(servers,raft.Server{ID:raft.ServerID(v.AgentID),Address:raft.ServerAddress(v.PeerID),Suffrage:raft.Voter})
		}
		future:=raft.BootstrapCluster(cfg,store,store,snapshots,transport,raft.Configuration{Servers:servers})
		if err:=future.Error();err!=nil {_=transport.Close();cleanup();return nil,fmt.Errorf("bootstrap Raft cluster: %w",err)}
	}
	r,err:=raft.NewRaft(cfg,fsm,store,store,snapshots,transport)
	if err!=nil {_=transport.Close();cleanup();return nil,fmt.Errorf("start Raft node: %w",err)}
	configFuture:=r.GetConfiguration()
	if err:=configFuture.Error();err!=nil {_=r.Shutdown().Error();_=transport.Close();cleanup();return nil,fmt.Errorf("read committed Raft voter configuration: %w",err)}
	committed:=make(map[string]string,len(configFuture.Configuration().Servers))
	for _,server:=range configFuture.Configuration().Servers {
		if server.Suffrage!=raft.Voter { _=r.Shutdown().Error();_=transport.Close();cleanup();return nil,errors.New("current Raft configuration contains a non-voter; dynamic membership is not enabled in this build") }
		committed[string(server.ID)]=string(server.Address)
	}
	if len(committed)!=len(voters) { _=r.Shutdown().Error();_=transport.Close();cleanup();return nil,errors.New("RAFT_INITIAL_VOTERS does not match the committed Raft voter configuration") }
	for _,v:=range voters {
		if committed[v.AgentID]!=v.PeerID { _=r.Shutdown().Error();_=transport.Close();cleanup();return nil,errors.New("RAFT_INITIAL_VOTERS does not match the committed Raft voter configuration") }
	}
	select { case <-ctx.Done(): _=r.Shutdown().Error(); _=transport.Close();cleanup();return nil,ctx.Err(); default: }
	return &Node{raft:r,transport:transport,store:store,fsm:fsm},nil
}

func (n *Node) IsLeader() bool { return n!=nil && n.raft!=nil && n.raft.State()==raft.Leader }
func (n *Node) Leader() (agentID string, term uint64) {
	if n==nil || n.raft==nil { return "",0 }
	_,id:=n.raft.LeaderWithID()
	stats:=n.raft.Stats()
	var parsed uint64
	_,_=fmt.Sscan(stats["term"],&parsed)
	return string(id),parsed
}
func (n *Node) VerifyLeadership() error {
	if n==nil || n.raft==nil { return errors.New("Raft is not running") }
	if !n.IsLeader() { return raft.ErrNotLeader }
	return n.raft.VerifyLeader().Error()
}
func (n *Node) PriorityOrder() []string { if n==nil{return nil};return n.fsm.State().PriorityOrder }

// BackupCandidate returns the first voter in the committed priority order
// other than the current leader. It does not grant leadership or notification
// authority to that Agent.
func (n *Node) BackupCandidate() string {
	if n==nil || n.raft==nil { return "" }
	_,leaderID:=n.raft.LeaderWithID()
	if leaderID=="" { return "" }
	future:=n.raft.GetConfiguration()
	if err:=future.Error();err!=nil { return "" }
	voters:=make(map[string]struct{})
	for _,server:=range future.Configuration().Servers {
		if server.Suffrage==raft.Voter { voters[string(server.ID)]=struct{}{} }
	}
	for _,id:=range n.PriorityOrder() {
		if id==string(leaderID) { continue }
		if _,ok:=voters[id];ok { return id }
	}
	return ""
}

func (n *Node) SetPriorityOrder(_ context.Context,ids []string) error {
	if err:=n.VerifyLeadership();err!=nil{return err}
	future:=n.raft.GetConfiguration()
	if err:=future.Error();err!=nil{return err}
	voters:=make(map[string]struct{})
	for _,server:=range future.Configuration().Servers {
		if server.Suffrage==raft.Voter { voters[string(server.ID)]=struct{}{} }
	}
	if len(ids)!=len(voters) { return errors.New("priority order must contain every committed voter exactly once") }
	seen:=make(map[string]struct{},len(ids))
	for _,id:=range ids {
		if _,ok:=voters[id];!ok { return fmt.Errorf("priority order contains non-voter %q",id) }
		if _,ok:=seen[id];ok { return fmt.Errorf("priority order contains duplicate Agent ID %q",id) }
		seen[id]=struct{}{}
	}
	payload,err:=json.Marshal(command{Type:"priority_order",PriorityOrder:ids});if err!=nil{return err}
	return n.raft.Apply(payload,5*time.Second).Error()
}
func (n *Node) Close() error {
	if n==nil{return nil}
	n.closeOnce.Do(func(){
		if n.raft!=nil { n.closeErr=n.raft.Shutdown().Error() }
		if n.transport!=nil { if err:=n.transport.Close();n.closeErr==nil{n.closeErr=err} }
		if n.store!=nil { if err:=n.store.Close();n.closeErr==nil{n.closeErr=err} }
	})
	return n.closeErr
}
