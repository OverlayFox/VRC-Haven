package srt_test

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	gosrt "github.com/datarhei/gosrt"
	"github.com/datarhei/gosrt/packet"
	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/protocols/srt"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

const passphrase = "test-passphrase"

// stubHaven embeds the interface, so a call the test does not expect panics.
type stubHaven struct {
	types.Haven

	added  chan types.ConnectionSRT
	egress chan (<-chan packet.Packet) // optional, gets the channel every added connection is read from
}

func (stubHaven) GetPassphrase() string { return passphrase }

func (h stubHaven) AddConnection(conn types.Connection) error {
	srtConn := conn.(types.ConnectionSRT)
	egress := srtConn.Read() // reading is what notices the disconnect and dials again
	if h.egress != nil {
		h.egress <- egress
	}
	h.added <- srtConn
	return nil
}

// startFlagship returns the listener's address and the connections it accepts.
func startFlagship(t *testing.T) (string, <-chan gosrt.Conn) {
	t.Helper()
	flagship, err := gosrt.Listen("srt", "127.0.0.1:0", gosrt.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(flagship.Close)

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
	return flagship.Addr().String(), accepted
}

// An escort's process exits right after Close, so the flagship must have been told by then and not be dialed again.
func TestCloseDisconnectsFromFlagship(t *testing.T) {
	flagshipAddr, accepted := startFlagship(t)

	h := stubHaven{added: make(chan types.ConnectionSRT, 1)}
	server, err := srt.New(t.Context(), zerolog.Nop(), srt.Config{Address: "127.0.0.1"}, h, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Dial(flagshipAddr, "escort:ingest:127.0.0.1:8080", passphrase); err != nil {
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

	if err := server.Dial(flagshipAddr, "escort:ingest:127.0.0.1:8080", passphrase); !errors.Is(err, context.Canceled) {
		t.Fatalf("Dial after Close = %v, want context.Canceled", err)
	}
}

// stubLocator only knows the addresses it holds, as network/IP. The network tells a connection's address (udp) from a looked up one (ip).
type stubLocator map[string]types.Location

func (l stubLocator) GetLocation(addr net.Addr) (types.Location, error) {
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		host = addr.String()
	}
	location, ok := l[addr.Network()+"/"+host]
	if !ok {
		return types.Location{}, errors.New("ip not found in database")
	}
	return location, nil
}

func TestEscortNeedsLocation(t *testing.T) {
	berlin := types.Location{Latitude: 52.5, Longitude: 13.4}
	newYork := types.Location{Latitude: 40.7, Longitude: -74}
	tests := []struct {
		name            string
		advertised      string
		locator         stubLocator
		acceptUnlocated bool
		want            types.Location // not set when the escort is rejected or accepted without a location
	}{
		{name: "connection address", advertised: "198.51.100.1:8080", locator: stubLocator{"udp/127.0.0.1": berlin, "ip/198.51.100.1": newYork}, want: berlin},
		{name: "advertised IP", advertised: "198.51.100.1:8080", locator: stubLocator{"ip/198.51.100.1": newYork}, want: newYork},
		{name: "advertised hostname", advertised: "localhost:8080", locator: stubLocator{"ip/127.0.0.1": newYork, "ip/::1": newYork}, want: newYork},
		{name: "neither", advertised: "198.51.100.1:8080", locator: stubLocator{}},
		{name: "neither in redirection-testing mode", advertised: "198.51.100.1:8080", locator: stubLocator{}, acceptUnlocated: true},
		{name: "located in redirection-testing mode", advertised: "198.51.100.1:8080", locator: stubLocator{"ip/198.51.100.1": newYork}, acceptUnlocated: true, want: newYork},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The server does not report the port it bound, so it needs a free one up front
			free, err := net.ListenPacket("udp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			addr := free.LocalAddr().(*net.UDPAddr)
			free.Close()

			h := stubHaven{added: make(chan types.ConnectionSRT, 1)}
			server, err := srt.New(t.Context(), zerolog.Nop(), srt.Config{Address: "127.0.0.1", Port: addr.Port, AcceptUnlocatedEscorts: tt.acceptUnlocated}, h, tt.locator)
			if err != nil {
				t.Fatal(err)
			}
			server.Start()
			defer server.Close()

			config := gosrt.DefaultConfig()
			config.StreamId = srt.EscortStreamID("ingest", tt.advertised)
			config.Passphrase = passphrase
			conn, err := gosrt.Dial("srt", addr.String(), config)
			if !tt.want.IsSet() && !tt.acceptUnlocated {
				if err == nil {
					conn.Close()
					t.Fatal("flagship accepted an escort without a location")
				}
				if !strings.Contains(err.Error(), "connection rejected") {
					t.Fatalf("dial = %v, want a rejection", err)
				}
				if len(h.added) != 0 {
					t.Fatal("escort without a location was added to the haven")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if got := (<-h.added).GetLocation(); got != tt.want {
				t.Fatalf("escort location = %v, want %v", got, tt.want)
			}
		})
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

func TestEscortRedialsAfterClosingTheConnectionItself(t *testing.T) {
	flagshipAddr, accepted := startFlagship(t)

	h := stubHaven{added: make(chan types.ConnectionSRT, 1), egress: make(chan (<-chan packet.Packet), 3)}
	server, err := srt.New(t.Context(), zerolog.Nop(), srt.Config{Address: "127.0.0.1"}, h, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if err := server.Dial(flagshipAddr, "escort:ingest:127.0.0.1:8080", passphrase); err != nil {
		t.Fatal(err)
	}
	<-accepted
	conn := <-accepted
	escortConn := <-h.added

	// Nobody consumes the packets, so the reader blocks on its full channel instead of in a read that Close would fail
	for range 300 {
		if _, err := conn.Write(make([]byte, 1316)); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond)
	}
	egress := <-h.egress
	for deadline := time.Now().Add(10 * time.Second); len(egress) < cap(egress); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("reader only got %d packets", len(egress))
		}
	}
	time.Sleep(100 * time.Millisecond) // let the reader pick up the packet it blocks on
	escortConn.Close()

	select {
	case <-h.added:
	case <-time.After(10 * time.Second):
		t.Fatal("escort did not reconnect to the flagship")
	}
	// Longer than the RTT probe of 1s that every dial waits for
	select {
	case <-h.added:
		t.Fatal("escort reconnected twice")
	case <-time.After(2 * time.Second):
	}
}
