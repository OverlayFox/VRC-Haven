package haven

import "sync"

// publisherRejection rejects the next publisher once after one was disconnected for its encoder settings, because SRT can only send a reason while connecting.
type publisherRejection struct {
	mtx    sync.Mutex
	reason error
	// socketID is the rejected peer's socket, zero until one was rejected. Peers resend their handshake on slow links, which must not count as the next attempt.
	socketID uint32
}

func (r *publisherRejection) set(reason error) {
	r.mtx.Lock()
	defer r.mtx.Unlock()
	r.reason = reason
	r.socketID = 0
}

func (r *publisherRejection) check(peerSocketID uint32) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()
	if r.socketID != 0 && r.socketID != peerSocketID {
		r.reason = nil
	}
	r.socketID = peerSocketID
	return r.reason
}
