package srt_test

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	gosrt "github.com/datarhei/gosrt"
	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/protocols/srt"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

const passphrase = "test-passphrase"

// stubHaven embeds the interface, so a call the test does not expect panics.
type stubHaven struct {
	types.Haven

	added chan types.ConnectionSRT
}

func (stubHaven) GetPassphrase() string { return passphrase }

func (h stubHaven) AddConnection(conn types.Connection) error {
	srtConn := conn.(types.ConnectionSRT)
	h.added <- srtConn
	srtConn.Read() // reading is what notices the disconnect and dials again
	return nil
}

// An escort's process exits right after Close, so the flagship must have been told by then and not be dialed again.
func TestCloseDisconnectsFromFlagship(t *testing.T) {
	flagship, err := gosrt.Listen("srt", "127.0.0.1:0", gosrt.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer flagship.Close()

	accepted := make(chan gosrt.Conn, 10)
	go func() {
		for {
			req, acceptErr := flagship.Accept2()
			if acceptErr != nil {
				return
			}
			if req.SetPassphrase(passphrase) != nil {
				req.Reject(gosrt.REJ_BADSECRET)
				continue
			}
			if conn, acceptErr := req.Accept(); acceptErr == nil {
				accepted <- conn
			}
		}
	}()

	h := stubHaven{added: make(chan types.ConnectionSRT, 1)}
	server, err := srt.New(t.Context(), zerolog.Nop(), srt.Config{Address: "127.0.0.1"}, h, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Dial(flagship.Addr().String(), "escort:ingest:127.0.0.1:8080", passphrase); err != nil {
		t.Fatal(err)
	}

	// Dial starts below the minimum latency and connects again to raise it, the second connection is the one in use
	<-accepted
	conn := <-accepted
	escortConn := <-h.added

	server.Close()
	// gosrt only fails writes once it has sent the shutdown. Each write on a closed connection has an even chance to be queued instead.
	var writeErr error
	for range 30 {
		if writeErr = escortConn.Reports().Send(types.Report{}); writeErr != nil {
			break
		}
	}
	if writeErr == nil {
		t.Fatal("connection to the flagship was still open when Close returned")
	}

	// Well below gosrt's peer idle timeout of 5s
	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ReadPacket(); !errors.Is(err, io.EOF) {
		t.Fatalf("flagship read after the escort closed = %v, want EOF", err)
	}

	select {
	case <-accepted:
		t.Fatal("escort reconnected to the flagship while closing")
	case <-time.After(500 * time.Millisecond):
	}

	if err := server.Dial(flagship.Addr().String(), "escort:ingest:127.0.0.1:8080", passphrase); !errors.Is(err, context.Canceled) {
		t.Fatalf("Dial after Close = %v, want context.Canceled", err)
	}
}

func TestCloseStopsRunningDial(t *testing.T) {
	// Never answers, so the handshake would run into gosrt's connection timeout of 3s
	silent, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()

	server, err := srt.New(t.Context(), zerolog.Nop(), srt.Config{Address: "127.0.0.1"}, stubHaven{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	dialed := make(chan error, 1)
	go func() { dialed <- server.Dial(silent.LocalAddr().String(), "escort:ingest:127.0.0.1:8080", passphrase) }()
	if _, _, err := silent.ReadFrom(make([]byte, 1500)); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	server.Close()
	if took := time.Since(start); took > time.Second {
		t.Fatalf("Close took %s while dialing", took)
	}
	select {
	case err := <-dialed:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Dial = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Dial still runs after Close")
	}
}
