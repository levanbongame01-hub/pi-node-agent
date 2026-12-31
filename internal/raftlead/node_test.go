package raftlead

import (
	"encoding/json"
	"testing"

	"github.com/hashicorp/raft"
)

func TestParseVotersRequiresTwoDistinctVoters(t *testing.T) {
	if _,err:=ParseVoters("a=peerA");err==nil { t.Fatal("single voter must not bootstrap a cluster") }
	if _,err:=ParseVoters("a=peerA,b=peerA");err==nil { t.Fatal("duplicate peer ID must be rejected") }
	if _,err:=ParseVoters("a=peerA,a=peerB");err==nil { t.Fatal("duplicate AgentID must be rejected") }
	got,err:=ParseVoters("b=peerB,a=peerA")
	if err!=nil { t.Fatal(err) }
	if len(got)!=2 || got[0].AgentID!="a" { t.Fatalf("voters were not normalized: %#v",got) }
}

func TestFSMCommitsPriorityOrderOnlyFromValidRaftCommand(t *testing.T) {
	f:=&FSM{}
	data,_:=json.Marshal(command{Type:"priority_order",PriorityOrder:[]string{"agent-b","agent-a"}})
	if result:=f.Apply(&raft.Log{Data:data});result!=nil { t.Fatalf("apply failed: %v",result) }
	got:=f.State().PriorityOrder
	if len(got)!=2 || got[0]!="agent-b" { t.Fatalf("unexpected priority order: %#v",got) }

	bad,_:=json.Marshal(command{Type:"priority_order",PriorityOrder:[]string{"agent-a","agent-a"}})
	if result:=f.Apply(&raft.Log{Data:bad});result==nil { t.Fatal("duplicate priority entries must be rejected") }
	if got=f.State().PriorityOrder;len(got)!=2 || got[0]!="agent-b" { t.Fatalf("invalid command changed FSM state: %#v",got) }
}

func TestFSMSnapshotRestore(t *testing.T) {
	f:=&FSM{}
	data,_:=json.Marshal(command{Type:"priority_order",PriorityOrder:[]string{"agent-x"}})
	f.Apply(&raft.Log{Data:data})
	snapshot,err:=f.Snapshot();if err!=nil{t.Fatal(err)}
	sink:=&memorySink{}
	if err:=snapshot.Persist(sink);err!=nil{t.Fatal(err)}
	restored:=&FSM{}
	if err:=restored.Restore(nopReadCloser{Reader:newBytesReader(sink.data)});err!=nil{t.Fatal(err)}
	if got:=restored.State().PriorityOrder;len(got)!=1 || got[0]!="agent-x" { t.Fatalf("snapshot restore failed: %#v",got) }
}

type memorySink struct { data []byte }
func (s *memorySink) ID() string { return "test" }
func (s *memorySink) Cancel() error { return nil }
func (s *memorySink) Close() error { return nil }
func (s *memorySink) Write(p []byte)(int,error){s.data=append(s.data,p...);return len(p),nil}

type nopReadCloser struct { *bytesReader }
func (r nopReadCloser) Close() error { return nil }
type bytesReader struct { data []byte; offset int }
func newBytesReader(data []byte)*bytesReader{return &bytesReader{data:data}}
func (r *bytesReader) Read(p []byte)(int,error){
	if r.offset>=len(r.data){return 0,io.EOF}
	n:=copy(p,r.data[r.offset:]);r.offset+=n;return n,nil
}
