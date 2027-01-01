package haven

type PublisherRejection = publisherRejection

func (r *publisherRejection) Set(reason error) { r.set(reason) }

func (r *publisherRejection) Check(peerSocketID uint32) error { return r.check(peerSocketID) }
