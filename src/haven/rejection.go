package haven

import (
	"sync"
	"time"
)

// rejectionExpiry keeps someone who fixed the settings and comes back later from being rejected. OBS reconnects after 2 seconds by default.
const rejectionExpiry = 5 * time.Second

// publisherRejection rejects the next publisher once after one was disconnected for its encoder settings, because SRT can only send a reason while connecting.
type publisherRejection struct {
	mtx    sync.Mutex
	reason error
	setAt  time.Time
	// socketID is the rejected peer's socket, zero until one was rejected. Peers resend their handshake on slow links, which must not count as the next attempt.
	socketID uint32
}

func (r *publisherRejection) set(reason error) {
	r.mtx.Lock()
	defer r.mtx.Unlock()
	r.reason = reason
	r.setAt = time.Now()
	r.socketID = 0
}

func (r *publisherRejection) check(peerSocketID uint32) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()
	expired := r.socketID == 0 && time.Since(r.setAt) > rejectionExpiry
	if expired || (r.socketID != 0 && r.socketID != peerSocketID) {
		r.reason = nil
	}
	r.socketID = peerSocketID
	return r.reason
}
