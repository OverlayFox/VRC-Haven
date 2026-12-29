package srt_test

import (
	"context"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	gosrt "github.com/datarhei/gosrt"
	"github.com/datarhei/gosrt/packet"
	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/protocols/srt"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

// stubConn blocks reads until it is closed.
type stubConn struct {
	gosrt.Conn

	closed    chan struct{}
	closeOnce sync.Once
}

func newStubConn() *stubConn { return &stubConn{closed: make(chan struct{})} }

func (*stubConn) RemoteAddr() net.Addr            { return &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1} }
func (*stubConn) SetReadDeadline(time.Time) error { return nil }

func (c *stubConn) ReadPacket() (packet.Packet, error) {
	<-c.closed
	return nil, io.EOF
}

func (c *stubConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}

type stubServer struct {
	types.ProtocolServer

	dialed chan struct{}
}

func (s stubServer) Dial(string, string, string) error {
	s.dialed <- struct{}{}
	return nil
}

func newEscortConnection(t *testing.T, server types.ProtocolServer) types.ConnectionSRT {
	t.Helper()
	conn, err := srt.NewConnection(t.Context(), zerolog.Nop(), stubHaven{}, newStubConn(), server, gosrt.Config{})
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func waitForEndOfStream(t *testing.T, pktCh <-chan packet.Packet) {
	t.Helper()
	select {
	case _, ok := <-pktCh:
		if ok {
			t.Fatal("got a packet from a closed connection")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("packet channel was not closed")
	}
}

// Only the race detector notices when Read and close overlap in the wrong way.
func TestReadWhileClosing(t *testing.T) {
	const connections = 1000

	server := stubServer{dialed: make(chan struct{}, 2*connections)}
	for range connections {
		conn := newEscortConnection(t, server)
		go conn.Close()
		waitForEndOfStream(t, conn.Read())
	}

	for i := range connections {
		select {
		case <-server.dialed:
		case <-time.After(5 * time.Second):
			t.Fatalf("escort only dialed %d times for %d closed connections", i, connections)
		}
	}
	select {
	case <-server.dialed:
		t.Fatal("escort dialed more than once for a closed connection")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestReadAfterClose(t *testing.T) {
	server := stubServer{dialed: make(chan struct{}, 2)}
	conn := newEscortConnection(t, server)
	conn.Close()
	if conn.GetCtx().Err() != context.Canceled {
		t.Fatal("connection context is not done after Close")
	}

	waitForEndOfStream(t, conn.Read())
	select {
	case <-server.dialed:
	case <-time.After(5 * time.Second):
		t.Fatal("escort did not reconnect to the flagship")
	}
}
