package haven_test

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/OverlayFox/VRC-Haven/src/haven"
)

func TestPublisherRejectionExpires(t *testing.T) {
	reason := errors.New("wrong settings")
	tests := map[string]struct {
		wait       time.Duration
		wantReject bool
	}{
		"reconnects in time":  {wait: 4900 * time.Millisecond, wantReject: true},
		"reconnects too late": {wait: 5100 * time.Millisecond},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var r haven.PublisherRejection
				r.Set(reason)
				time.Sleep(tt.wait)
				if got := r.Check(1) != nil; got != tt.wantReject {
					t.Fatalf("rejected after %s = %t, want %t", tt.wait, got, tt.wantReject)
				}
				// A handshake resent after the expiry still belongs to the rejected attempt
				time.Sleep(time.Second)
				if got := r.Check(1) != nil; got != tt.wantReject {
					t.Fatalf("resent handshake rejected = %t, want %t", got, tt.wantReject)
				}
				if err := r.Check(2); err != nil {
					t.Fatalf("the next attempt is rejected too: %v", err)
				}
			})
		})
	}
}
