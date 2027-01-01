//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/asticode/go-astits"
	gosrt "github.com/datarhei/gosrt"

	"github.com/OverlayFox/VRC-Haven/src/types"
)

// A publisher with the wrong codec alternates between being checked and being rejected with the SRT code.
func TestWrongCodecIsRejectedEverySecondTime(t *testing.T) {
	s := startServer(t)

	var stream bytes.Buffer
	muxer := astits.NewMuxer(context.Background(), &stream)
	if err := muxer.AddElementaryStream(astits.PMTElementaryStream{ElementaryPID: 256, StreamType: astits.StreamTypeH265Video}); err != nil {
		t.Fatal(err)
	}
	muxer.SetPCRPID(256)
	for range 2 {
		if _, err := muxer.WriteTables(); err != nil {
			t.Fatal(err)
		}
	}

	config := gosrt.DefaultConfig()
	config.StreamId = types.ConnectionTypePublisher.String() + ":" + testStreamID
	config.Passphrase = testPassphrase
	// gosrt shows the raw value in base 32, libsrt subtracts 1000 from it to get the reason
	wantCode := "REJECT (" + strconv.FormatUint(uint64(gosrt.REJX_NOTSUP_MEDIA+1000), 32) + ")"

	for attempt := range 3 {
		conn, err := gosrt.Dial("srt", s.srtAddr, config)
		if err != nil {
			t.Fatalf("attempt %d was not let through to the check: %v", attempt, err)
		}
		if _, err = conn.Write(stream.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err = conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, err = conn.ReadPacket(); err == nil || strings.Contains(err.Error(), "timeout") {
			t.Fatalf("attempt %d was not disconnected: %v", attempt, err)
		}
		_ = conn.Close()

		deadline := time.Now().Add(5 * time.Second)
		for {
			if _, err = s.haven.GetPublisher(); err != nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the publisher was not removed")
			}
			time.Sleep(10 * time.Millisecond)
		}

		if conn, err = gosrt.Dial("srt", s.srtAddr, config); err == nil {
			_ = conn.Close()
			t.Fatalf("the connection after attempt %d was not rejected", attempt)
		}
		if !strings.Contains(err.Error(), wantCode) {
			t.Fatalf("rejected with %v, want %s", err, wantCode)
		}
	}
}
