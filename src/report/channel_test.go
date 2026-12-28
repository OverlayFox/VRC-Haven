package report_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/OverlayFox/VRC-Haven/src/report"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

func TestSendReceiveRoundTrip(t *testing.T) {
	var wire bytes.Buffer
	sender := report.NewChannel(&wire)
	receiver := report.NewChannel(nil)

	want := types.Report{Kind: types.ReportKindStats, Viewers: 42, MaxUploadMbps: 250.5}
	if err := sender.Send(want); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if wire.Len() > report.MaxSize {
		t.Fatalf("report is %d bytes, does not fit in one SRT packet", wire.Len())
	}

	got, err := receiver.Receive(wire.Bytes())
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if got != want {
		t.Fatalf("Receive = %+v, want %+v", got, want)
	}

	latest := receiver.Latest()
	if latest == nil {
		t.Fatal("Latest = nil after a report was received")
	}
	if latest.Report != want || latest.Stale {
		t.Fatalf("Latest = %+v, want fresh %+v", latest, want)
	}
}

func TestReceiveDamaged(t *testing.T) {
	valid, err := report.Encode(types.Report{Kind: types.ReportKindStats, Viewers: 1})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		data    []byte
		wantErr error
	}{
		{name: "empty", data: nil, wantErr: report.ErrNotReport},
		{name: "too short", data: []byte("VH"), wantErr: report.ErrNotReport},
		{name: "mpeg-ts", data: append([]byte{0x47, 0x40, 0x00}, make([]byte, 185)...), wantErr: report.ErrNotReport},
		{name: "newer version", data: append([]byte{'V', 'H', report.Version + 1}, valid[3:]...), wantErr: report.ErrUnsupportedVersion},
		{name: "truncated body", data: valid[:len(valid)-2]},
		{name: "no body", data: []byte{'V', 'H', report.Version}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := report.NewChannel(nil)
			_, err := c.Receive(tt.data)
			if err == nil {
				t.Fatal("Receive accepted a damaged report")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("Receive error = %v, want %v", err, tt.wantErr)
			}
			if c.Latest() != nil {
				t.Fatal("a damaged report was kept as the latest")
			}
		})
	}
}

func TestReceiveDamagedKeepsPrevious(t *testing.T) {
	c := report.NewChannel(nil)
	valid, _ := report.Encode(types.Report{Kind: types.ReportKindStats, Viewers: 7})
	if _, err := c.Receive(valid); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Receive([]byte("garbage")); err == nil {
		t.Fatal("Receive accepted garbage")
	}
	if got := c.Latest(); got == nil || got.Viewers != 7 {
		t.Fatalf("Latest = %+v, want the previous report", got)
	}
}

func TestDecodeIgnoresUnknownFields(t *testing.T) {
	data := append(bytes.Clone(report.Header), `{"kind":"stats","viewers":3,"added_later":true}`...)
	got, err := report.Decode(data)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got.Viewers != 3 {
		t.Fatalf("Viewers = %d, want 3", got.Viewers)
	}
}

func TestEncodeTooLarge(t *testing.T) {
	_, err := report.Encode(types.Report{Kind: types.ReportKindShutdown, Reason: strings.Repeat("x", report.MaxSize)})
	if !errors.Is(err, report.ErrTooLarge) {
		t.Fatalf("Encode error = %v, want %v", err, report.ErrTooLarge)
	}
}

func TestLatestMissing(t *testing.T) {
	c := report.NewChannel(nil)
	if c.Latest() != nil {
		t.Fatal("Latest != nil before any report arrived")
	}

	valid, _ := report.Encode(types.Report{Kind: types.ReportKindStats})
	if _, err := c.Receive(valid); err != nil {
		t.Fatal(err)
	}
	if got := report.LatestAt(c, report.StaleAfter); got.Stale {
		t.Fatal("report is stale before staleAfter passed")
	}
	if got := report.LatestAt(c, report.StaleAfter+time.Millisecond); !got.Stale {
		t.Fatal("report is not stale after no report arrived for staleAfter")
	}
}
