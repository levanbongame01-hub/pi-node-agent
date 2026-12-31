package raftlead

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/hashicorp/raft"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
)

const raftStreamProtocol protocol.ID = "/pi-node-agent/raft/1.0.0"

type streamLayer struct {
	host host.Host
	protocol protocol.ID
	incoming chan net.Conn
	closed chan struct{}
	once sync.Once
	allowedPeers map[peer.ID]struct{}
}

func newStreamLayer(h host.Host, group string, allowed map[peer.ID]struct{}) *streamLayer {
	p := raftStreamProtocol
	if group != "" { p = protocol.ID(string(raftStreamProtocol) + "/" + group) }
	s := &streamLayer{host:h, protocol:p, incoming:make(chan net.Conn,64), closed:make(chan struct{}), allowedPeers:allowed}
	h.SetStreamHandler(p, s.handle)
	return s
}

func (s *streamLayer) handle(stream network.Stream) {
	if _, ok := s.allowedPeers[stream.Conn().RemotePeer()]; !ok { _ = stream.Reset(); return }
	conn := &streamConn{Stream:stream}
	select {
	case s.incoming <- conn:
	case <-s.closed: _ = stream.Reset()
	default: _ = stream.Reset()
	}
}

func (s *streamLayer) Accept() (net.Conn,error) {
	select {
	case conn := <-s.incoming: return conn,nil
	case <-s.closed: return nil,net.ErrClosed
	}
}

func (s *streamLayer) Close() error {
	s.once.Do(func(){ close(s.closed); s.host.RemoveStreamHandler(s.protocol) })
	return nil
}

func (s *streamLayer) Addr() net.Addr { return peerAddr(s.host.ID().String()) }

func (s *streamLayer) Dial(address raft.ServerAddress, timeout time.Duration) (net.Conn,error) {
	id,err:=peer.Decode(string(address)); if err!=nil { return nil,fmt.Errorf("invalid Raft peer address: %w",err) }
	if _,ok:=s.allowedPeers[id]; !ok { return nil,fmt.Errorf("Raft peer %s is not in the configured voter allowlist",id) }
	ctx:=context.Background()
	cancel:=func(){}
	if timeout>0 { ctx,cancel=context.WithTimeout(ctx,timeout) }
	defer cancel()
	stream,err:=s.host.NewStream(ctx,id,s.protocol)
	if err!=nil { return nil,err }
	if timeout>0 { _=stream.SetDeadline(time.Now().Add(timeout)) }
	return &streamConn{Stream:stream},nil
}

type streamConn struct { network.Stream }
func (c *streamConn) LocalAddr() net.Addr { return peerAddr(c.Stream.Conn().LocalPeer().String()) }
func (c *streamConn) RemoteAddr() net.Addr { return peerAddr(c.Stream.Conn().RemotePeer().String()) }
func (c *streamConn) SetDeadline(t time.Time) error { return c.Stream.SetDeadline(t) }
func (c *streamConn) SetReadDeadline(t time.Time) error { return c.Stream.SetReadDeadline(t) }
func (c *streamConn) SetWriteDeadline(t time.Time) error { return c.Stream.SetWriteDeadline(t) }

type peerAddr string
func (a peerAddr) Network() string { return "libp2p" }
func (a peerAddr) String() string { return string(a) }

var _ raft.StreamLayer = (*streamLayer)(nil)
var _ net.Conn = (*streamConn)(nil)
